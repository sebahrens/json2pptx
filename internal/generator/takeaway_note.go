package generator

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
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
}

// takeawayBandHeight returns the band height (EMU) the text needs in a band
// bounds.CX wide, capped at bounds.CY.
func takeawayBandHeight(text string, bounds pptx.RectEmu, style takeawayStyle) int64 {
	lines := template.TakeawayLines(text, style.FontName, bounds.CX, 1)
	return min(template.TakeawayTextHeightEMU(lines), bounds.CY)
}

// generateTakeawayShapesInBounds returns the band's two shapes — the accent
// bar and the text — for the chrome takeaway rectangle bounds. firstID and
// firstID+1 must be unique within the slide's shape tree.
func generateTakeawayShapesInBounds(takeawayText string, firstID uint32, bounds pptx.RectEmu, style takeawayStyle) string {
	band := bounds
	band.CY = takeawayBandHeight(takeawayText, bounds, style)
	barW := int64(patterns.TakeawayBarPt * types.EMUPerPoint)

	bar, err := pptx.GenerateShape(pptx.ShapeOptions{
		ID:       firstID,
		Name:     "Takeaway Bar",
		Bounds:   pptx.RectEmu{X: band.X, Y: band.Y, CX: barW, CY: band.CY},
		Geometry: pptx.GeomRect,
		Fill:     pptx.SchemeFill("accent1"),
		Line:     pptx.NoLine(),
	})
	if err != nil {
		return ""
	}

	ink := pptx.SchemeFill(patterns.TakeawayInk)
	if style.InkHex != "" {
		ink = pptx.SolidFill(strings.TrimPrefix(style.InkHex, "#"))
	}
	pad := int64(patterns.TakeawayPadPt * types.EMUPerPoint)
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
			Insets: [4]int64{barW + int64(patterns.TakeawayTextInsetPt*types.EMUPerPoint), pad, 0, pad},
			Paragraphs: []pptx.Paragraph{{
				Align: "l",
				Runs: []pptx.Run{{
					Text:     takeawayText,
					Lang:     "en-US",
					FontSize: takeawayFontSize,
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

// besideTakeawayBounds is the rectangle of a takeaway set beside the exhibit:
// the frame's side panel, at the height the text needs, centred on the
// vertical extent of what the slide actually draws in the exhibit column
// (a three-row table does not fill the content area, and a callout centred
// on the area would hang below it). With nothing measurable in the column
// it is centred on the content area.
func besideTakeawayBounds(slideData []byte, text string, frame template.ChromeFrame, style takeawayStyle) pptx.RectEmu {
	panel := frame.Takeaway.Rect()
	h := takeawayBandHeight(text, panel, style)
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
		exTop, exBottom = top, bottom
	}
	y := (max(exTop, top)+min(exBottom, bottom))/2 - h/2
	y = max(top, min(y, bottom-h))
	return pptx.RectEmu{X: panel.X, Y: y, CX: panel.CX, CY: h}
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
	layoutData, err := ctx.readLayoutFile(layoutID)
	if err != nil {
		return ""
	}
	themeColors := ctx.themeForLayout(layoutID).colors
	bgHex := inheritedTemplateBackgroundHex(layoutData, ctx.masterXMLForLayout(layoutID), themeColors, ctx.slideWidth, ctx.slideHeight)
	inkHex := resolveSchemeColorToHex(patterns.TakeawayInk, themeColors)
	return chromeColorVerdict(bgHex, inkHex, themeColors, 0).hex
}
