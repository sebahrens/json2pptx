package generator

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// The slide takeaway is the shared takeaway component (patterns.Takeaway*,
// go-slide-creator-7b5o6): a flush 3pt accent1 bar the full height of the
// band, and 14pt bold text in the theme's dk1 ink 12pt from the bar,
// top-anchored. No fill and no stroke.
//
// Its band rectangle comes from the chrome frame
// (template.ResolveChromeFrameForTakeaway), which reserves the band the text
// needs — one line or two — with 16pt of air above it and 12pt below it to
// the source line or the footer. Inside that rectangle the band takes the
// height its text needs, so the bar never runs past the words.

// takeawayFontSize is the takeaway font size in hundredths of a point.
var takeawayFontSize = int(patterns.TakeawaySizePt * 100)

// takeawayStyle carries the per-slide inputs the band cannot know on its own.
type takeawayStyle struct {
	// FontName is the theme body font, used to measure the wrap.
	FontName string
	// InkHex, when set, replaces the dk1 scheme ink: the layout's background
	// would leave dk1 unreadable (a dark layout) and the contrast pass has
	// already run by the time the takeaway is injected.
	InkHex string
	// Accent is the scheme colour of the bar: the template's primary fill,
	// the accent every pattern's takeaway bar takes, so one deck draws one
	// bar colour (go-slide-creator-saxwr). Empty means accent1.
	Accent string
	// Frame is the slide's frame scale (shapegrid.FrameScaleFor): the band
	// is set Frame times as large on a poster or an oversize canvas. 0 or 1
	// is the reference size (go-slide-creator-8gvch).
	Frame float64
}

func (s takeawayStyle) k() float64 {
	if s.Frame <= 0 {
		return 1
	}
	return s.Frame
}

func (s takeawayStyle) accentFill() pptx.Fill {
	if s.Accent != "" {
		return pptx.SchemeFill(s.Accent)
	}
	return pptx.SchemeFill("accent1")
}

// takeawayBandHeight returns the band height (EMU) the text needs in a band
// bounds.CX wide, capped at bounds.CY.
func takeawayBandHeight(text string, bounds pptx.RectEmu, style takeawayStyle) int64 {
	lines := template.TakeawayLinesAt(text, style.FontName, bounds.CX, 1, style.k())
	return min(template.TakeawayTextHeightEMUAt(lines, style.k()), bounds.CY)
}

// generateTakeawayShapesInBounds returns the band's two shapes — the accent
// bar and the text — for the chrome takeaway rectangle bounds. firstID and
// firstID+1 must be unique within the slide's shape tree.
func generateTakeawayShapesInBounds(takeawayText string, firstID uint32, bounds pptx.RectEmu, style takeawayStyle) string {
	band := bounds
	band.CY = takeawayBandHeight(takeawayText, bounds, style)
	k := style.k()
	barW := int64(patterns.TakeawayBarPt * k * types.EMUPerPoint)

	bar, err := pptx.GenerateShape(pptx.ShapeOptions{
		ID:       firstID,
		Name:     "Takeaway Bar",
		Bounds:   pptx.RectEmu{X: band.X, Y: band.Y, CX: barW, CY: band.CY},
		Geometry: pptx.GeomRect,
		Fill:     style.accentFill(),
		Line:     pptx.NoLine(),
	})
	if err != nil {
		return ""
	}

	ink := pptx.SchemeFill(patterns.TakeawayInk)
	if style.InkHex != "" {
		ink = pptx.SolidFill(strings.TrimPrefix(style.InkHex, "#"))
	}
	pad := int64(patterns.TakeawayPadPt * k * types.EMUPerPoint)
	text, err := pptx.GenerateShape(pptx.ShapeOptions{
		ID:   firstID + 1,
		Name: "Takeaway",
		// The text box spans the whole band (so the band's x is the body
		// column, as the chrome frame and portability checks expect) and
		// clears the bar with its left inset.
		Bounds:   band,
		Geometry: pptx.GeomRect,
		Fill:     pptx.NoFill(),
		Line:     pptx.NoLine(),
		TxBox:    true,
		Text: &pptx.TextBody{
			Wrap:   "square",
			Anchor: "t",
			Insets: [4]int64{barW + int64(patterns.TakeawayTextInsetPt*k*types.EMUPerPoint), pad, 0, pad},
			Paragraphs: []pptx.Paragraph{{
				Align: "l",
				Runs: []pptx.Run{{
					Text:     takeawayText,
					Lang:     "en-US",
					FontSize: framedHPt(takeawayFontSize, k),
					Bold:     true,
					Dirty:    true,
					Color:    ink,
				}},
			}},
		},
	})
	if err != nil {
		return ""
	}
	return string(bar) + string(text)
}

// xfrmRE reads the offset and extent of a shape transform in slide XML.
var xfrmRE = regexp.MustCompile(`<a:off x="(-?\d+)" y="(-?\d+)"\s*/>\s*<a:ext cx="(\d+)" cy="(\d+)"\s*/>`)

// Beside the exhibit the takeaway is a panel, not a hairline callout: a tinted
// slab with the accent bar on its left edge, as tall as the exhibit it
// answers and no shorter than its text needs, the text centred in it
// (go-slide-creator-3bjk7). The panel is never more than besidePanelMaxRatio
// times its text, so a chart that fills the content rows does not turn three
// lines into a wall of tint.
const (
	// besidePanelPadPt is the air between the panel's edges and its text.
	besidePanelPadPt = 10.0
	// besidePanelMaxRatio caps the panel height as a multiple of the height
	// its text needs.
	besidePanelMaxRatio = 2.5
)

// besideTakeawayBounds is the rectangle of a takeaway panel set beside the
// exhibit: the frame's side panel, as tall as what the slide actually draws in
// the exhibit column (a three-row table does not fill the content area) but
// never shorter than the text needs nor taller than besidePanelMaxRatio times
// it, centred on that extent. With nothing measurable in the column the panel
// is the text's height, centred on the content area.
func besideTakeawayBounds(slideData []byte, text string, frame template.ChromeFrame, style takeawayStyle) pptx.RectEmu {
	panel := frame.Takeaway.Rect()
	h := besidePanelTextHeight(text, panel, style)
	top, bottom := frame.Content.Y, frame.Content.Bottom()
	exTop, exBottom, found := int64(0), int64(0), false
	left, right := frame.Content.X, frame.Content.X+frame.Content.CX
	for _, m := range xfrmRE.FindAllSubmatch(slideData, -1) {
		x, _ := strconv.ParseInt(string(m[1]), 10, 64)
		y, _ := strconv.ParseInt(string(m[2]), 10, 64)
		cx, _ := strconv.ParseInt(string(m[3]), 10, 64)
		cy, _ := strconv.ParseInt(string(m[4]), 10, 64)
		// Only shapes of the exhibit: inside the column and the content
		// rows (the title, footers and source line sit outside them).
		if cx <= 0 || cy <= 0 || x+cx <= left || x >= right || y+cy <= top || y >= bottom {
			continue
		}
		if !found || y < exTop {
			exTop = y
		}
		if !found || y+cy > exBottom {
			exBottom = y + cy
		}
		found = true
	}
	if !found {
		h = min(h, bottom-top)
		y := (top+bottom)/2 - h/2
		return pptx.RectEmu{X: panel.X, Y: max(top, min(y, bottom-h)), CX: panel.CX, CY: h}
	}
	exTop, exBottom = max(exTop, top), min(exBottom, bottom)
	height := min(max(exBottom-exTop, h), int64(float64(h)*besidePanelMaxRatio), bottom-top)
	height = max(height, min(h, bottom-top))
	y := (exTop+exBottom)/2 - height/2
	y = max(top, min(y, bottom-height))
	return pptx.RectEmu{X: panel.X, Y: y, CX: panel.CX, CY: height}
}

// besidePanelTextHeight is the height a takeaway panel panel wide needs: its
// text wrapped between the bar and the right padding, plus the padding above
// and below.
func besidePanelTextHeight(text string, panel pptx.RectEmu, style takeawayStyle) int64 {
	k := style.k()
	pad := int64(besidePanelPadPt * k * types.EMUPerPoint)
	lines := template.TakeawayLinesAt(text, style.FontName, panel.CX-pad, 1, k)
	textH := template.TakeawayTextHeightEMUAt(lines, k) - int64(2*patterns.TakeawayPadPt*k*types.EMUPerPoint)
	return textH + 2*pad
}

// generateBesideTakeawayShapes returns the panel's two shapes: the tinted text
// panel with its text centred, and the flush accent bar down its left edge.
func generateBesideTakeawayShapes(takeawayText string, firstID uint32, panel pptx.RectEmu, style takeawayStyle) string {
	k := style.k()
	barW := int64(patterns.TakeawayBarPt * k * types.EMUPerPoint)
	pad := int64(besidePanelPadPt * k * types.EMUPerPoint)
	tint := int(patterns.TakeawaySubtleTint * 1000)
	ink := pptx.SchemeFill(patterns.TakeawayInk)
	fill := pptx.SchemeFill(patterns.TakeawayInk, pptx.Alpha(tint))
	if style.InkHex != "" {
		hex := strings.TrimPrefix(style.InkHex, "#")
		ink = pptx.SolidFill(hex)
		fill = pptx.SolidFillWithAlpha(hex, tint)
	}
	text, err := pptx.GenerateShape(pptx.ShapeOptions{
		ID:       firstID,
		Name:     "Takeaway",
		Bounds:   panel,
		Geometry: pptx.GeomRect,
		Fill:     fill,
		Line:     pptx.NoLine(),
		TxBox:    true,
		Text: &pptx.TextBody{
			Wrap:   "square",
			Anchor: "ctr",
			Insets: [4]int64{barW + int64(patterns.TakeawayTextInsetPt*k*types.EMUPerPoint), pad, pad, pad},
			Paragraphs: []pptx.Paragraph{{
				Align: "l",
				Runs: []pptx.Run{{
					Text:     takeawayText,
					Lang:     "en-US",
					FontSize: framedHPt(takeawayFontSize, k),
					Bold:     true,
					Dirty:    true,
					Color:    ink,
				}},
			}},
		},
	})
	if err != nil {
		return ""
	}
	bar, err := pptx.GenerateShape(pptx.ShapeOptions{
		ID:       firstID + 1,
		Name:     "Takeaway Bar",
		Bounds:   pptx.RectEmu{X: panel.X, Y: panel.Y, CX: barW, CY: panel.CY},
		Geometry: pptx.GeomRect,
		Fill:     style.accentFill(),
		Line:     pptx.NoLine(),
	})
	if err != nil {
		return ""
	}
	return string(text) + string(bar)
}

// insertBesideTakeaway inserts the takeaway panel set beside the exhibit.
func insertBesideTakeaway(slideData []byte, takeawayText string, panel pptx.RectEmu, style takeawayStyle) ([]byte, error) {
	shapesXML := generateBesideTakeawayShapes(takeawayText, findMaxShapeID(slideData)+1, panel, style)
	return pptx.InsertIntoSpTree(slideData, []byte(shapesXML), pptx.InsertAtEnd)
}

func insertStyledTakeaway(slideData []byte, takeawayText string, bounds pptx.RectEmu, style takeawayStyle) ([]byte, error) {
	// Allocate slide-unique IDs above any existing shape so the band cannot
	// collide with content shapes or other late injections.
	shapesXML := generateTakeawayShapesInBounds(takeawayText, findMaxShapeID(slideData)+1, bounds, style)
	return pptx.InsertIntoSpTree(slideData, []byte(shapesXML), pptx.InsertAtEnd)
}

// takeawayInkForLayout returns "" when dk1 reads on the layout's canvas
// (the common case: keep the scheme ink) or the theme colour that does when
// it would not. It records no finding — the chrome pass owns those.
func (ctx *singlePassContext) takeawayInkForLayout(layoutID string) string {
	if layoutID == "" {
		return ""
	}
	themeColors := ctx.themeForLayout(layoutID).colors
	bgHex, ok := ctx.layoutCanvasHex(layoutID)
	if !ok {
		return ""
	}
	if bgHex == "" {
		return ctx.takeawayInkOverBands(layoutID, themeColors)
	}
	inkHex := resolveSchemeColorToHex(patterns.TakeawayInk, themeColors)
	return chromeColorVerdict(bgHex, inkHex, themeColors, 0).hex
}

// layoutCanvasHex is the solid background the layout (or, absent its own,
// its master) paints, "" when it is not a solid colour. ok is false when the
// layout cannot be read.
func (ctx *singlePassContext) layoutCanvasHex(layoutID string) (string, bool) {
	layoutData, err := ctx.readLayoutFile(layoutID)
	if err != nil {
		return "", false
	}
	themeColors := ctx.themeForLayout(layoutID).colors
	return inheritedTemplateBackgroundHex(layoutData, ctx.masterXMLForLayout(layoutID), themeColors, ctx.slideWidth, ctx.slideHeight), true
}

// takeawayInkOverBands picks the takeaway ink for a gradient or picture
// layout from the tones measured under the band (the bottom of the slide): the
// theme ink that reads best against the worst of them, "" (keep dk1) when the
// background cannot be measured or dk1 already reads on all of them.
func (ctx *singlePassContext) takeawayInkOverBands(layoutID string, themeColors []types.ThemeColor) string {
	if !patterns.DarkPageRulesEnabled() {
		return ""
	}
	bands := ctx.backgroundBandsForLayout(layoutID)
	if len(bands) == 0 {
		// Unmeasurable (a picture the sampler cannot read): a master that
		// maps bg1 to a dark slot draws light text.
		if ctx.darkCanvasForLayout(layoutID) != nil {
			return resolveSchemeColorToHex("lt1", themeColors)
		}
		return ""
	}
	var tones []svggen.Color
	for _, b := range bands {
		if b.Y1 <= 0.7 {
			continue
		}
		for _, hex := range []string{b.Light, b.Dark} {
			if c, err := svggen.ParseColor(hex); err == nil {
				tones = append(tones, c)
			}
		}
	}
	if len(tones) == 0 {
		return ""
	}
	worst := func(ink svggen.Color) float64 {
		w := 21.0
		for _, t := range tones {
			w = min(w, ink.ContrastWith(t))
		}
		return w
	}
	bestHex, best, dk1 := "", 0.0, 0.0
	for _, slot := range []string{"dk1", "lt1", "dk2", "lt2"} {
		hex := resolveSchemeColorToHex(slot, themeColors)
		c, err := svggen.ParseColor(hex)
		if err != nil {
			continue
		}
		r := worst(c)
		if slot == "dk1" {
			dk1 = r
		}
		if r > best {
			bestHex, best = hex, r
		}
	}
	if dk1 >= best || dk1 >= 4.5 {
		return ""
	}
	return bestHex
}
