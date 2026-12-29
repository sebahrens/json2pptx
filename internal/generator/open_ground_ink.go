package generator

import (
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// One ink for the open ground (go-slide-creator-cvt6e).
//
// On a picture or gradient ground the tone differs from box to box, so judging
// each box alone gives one slide black and white text side by side. The slide
// takes one ink instead: the template's own (tx1) unless it fails on most of
// the ground under the text, else the opposite theme extreme. Neutral text of
// the other polarity, and accent text that misses 3:1, take that ink; so do
// dark rules that would vanish. A page with one colour is left alone.

const (
	// openInkBar is what a colour must reach to stay: the large-text bar, and
	// for the template's own ink the tolerance it gets over its own artwork.
	openInkBar = svggen.WCAGAALarge
	// openTemplateFails is where the template's own ink stops counting as its
	// design: it paints its titles with it on this ground, so only an ink that
	// is really lost there gives way.
	openTemplateFails = 2.0
	// neutralChroma is the RGB spread under which a colour is a grey.
	neutralChroma = 40
	// surfaceRatio is how far a fill must move the ground before text on it is
	// judged against the fill, not the open ground.
	surfaceRatio = 1.5
	// ruleMaxEMU is the widest a textless rectangle can be and still be a rule.
	ruleMaxEMU = 45720
)

var (
	openShapeRE = regexp.MustCompile(`(?s)<p:(?:sp|cxnSp|pic)>.*?</p:(?:sp|cxnSp|pic)>`)
	openInkRE   = regexp.MustCompile(`(?s)<a:(solidFill|buClr)>\s*<a:(schemeClr|srgbClr) val="([^"]+)"\s*(?:/>|>.*?</a:(?:schemeClr|srgbClr)>)\s*</a:(?:solidFill|buClr)>`)
	openLineRE  = regexp.MustCompile(`(?s)<a:ln(?:>|\s[^>]*[^/]>).*?</a:ln>`)
)

type openBox struct {
	shape int // index into the openShapeRE matches
	tone  svggen.Color
	// darkest and lightest are the luminances of the frame's extreme tenths:
	// an accent has to read on the worst of them.
	darkest, lightest float64
	area              float64
}

// uniformOpenGroundInk gives the text and dark rules on the open ground of one
// slide one ink. It runs last, over everything written on the slide, and drops
// the per-box repairs that it overrides.
func (ctx *singlePassContext) uniformOpenGroundInk(slideNum int, slideData []byte) []byte {
	spec, ok := ctx.slideContentMap[slideNum]
	if !ok || spec.Background != nil || (spec.ContrastCheck != nil && !*spec.ContrastCheck) {
		return slideData
	}
	if _, panel := ctx.scrimCanvasHex(slideNum); panel {
		return slideData
	}
	ground := ctx.groundForLayout(spec.LayoutID)
	if ground == nil {
		return slideData
	}
	if pageHex, _ := ctx.layoutCanvasHex(spec.LayoutID); pageHex != "" && !ground.Painted() {
		return slideData
	}
	theme := ctx.themeForLayout(spec.LayoutID)
	colorMap := ctx.colorMapForLayout(spec.LayoutID)
	slot := ctx.templateInkSlot(spec.LayoutID, slideData, colorMap, theme.colors)
	bounds := func(name string) (bandRect, bool) {
		if ctx.profile == nil {
			return bandRect{}, false
		}
		if layout := ctx.profile.Layout(spec.LayoutID); layout != nil {
			for _, m := range layout.Placeholders {
				if m.ID == name {
					return bandRect{m.Bounds.X, m.Bounds.Y, m.Bounds.Width, m.Bounds.Height}, true
				}
			}
		}
		return bandRect{}, false
	}
	slideIndex := slideNum - ctx.calculateStartingSlideNum()
	out, swaps, ink := inkOpenGround(slideData, ground, theme.colors, colorMap, slot, bounds)
	if ink == nil {
		return slideData
	}
	// A per-box repair to the other polarity is no longer what the slide shows.
	light := ink.Luminance() > 0.4
	ctx.contrastSwaps = slices.DeleteFunc(ctx.contrastSwaps, func(s ContrastSwap) bool {
		c, err := svggen.ParseColor(s.ReplacedColor)
		return s.SlideIndex == slideIndex && err == nil && chromaOf(c) <= neutralChroma && (c.Luminance() > 0.4) != light
	})
	annotateContrastSwaps(swaps, slideIndex, slidepath.Slide(slideIndex), "slide_text")
	ctx.contrastSwaps = append(ctx.contrastSwaps, swaps...)
	return out
}

// templateInkSlot is the theme slot of the ink this slide already writes on
// the layout's ground: its title's colour, as repaired or else as inherited,
// when that is a grey or an extreme; else what tx1 maps to.
func (ctx *singlePassContext) templateInkSlot(layoutID string, slideData []byte, colorMap map[string]string, colors []types.ThemeColor) string {
	slot := colorMap["tx1"]
	if slot == "" {
		slot = "dk1"
	}
	var hex string
	for _, shape := range openShapeRE.FindAll(slideData, -1) {
		m := openTitleRE.FindSubmatch(shape)
		if m == nil {
			continue
		}
		if run := openInkRE.FindStringSubmatch(shapeTextBody(shape)); run != nil && run[1] == "solidFill" {
			if hex = "#" + run[3]; run[2] == "schemeClr" {
				hex = resolveSchemeColorMapped(run[3], colorMap, colors)
			}
		} else if layoutData, err := ctx.readLayoutFile(layoutID); err == nil {
			if styles := ctx.inheritedTextStylesForLayout(layoutID, layoutData); styles != nil {
				hex, _ = resolvedInheritedColor(styles.Level(string(m[1]), nil, 1), colorMap, colors)
			}
		}
		break
	}
	c, err := svggen.ParseColor(hex)
	if err != nil || chromaOf(c) > neutralChroma {
		return slot
	}
	for _, name := range []string{"lt1", "dk1"} {
		ink, err := svggen.ParseColor(resolveSchemeColorToHex(name, colors))
		if err == nil && (ink.Luminance() > 0.4) == (c.Luminance() > 0.4) {
			return name
		}
	}
	return slot
}

var openTitleRE = regexp.MustCompile(`<p:ph\b[^>]*\btype="(title|ctrTitle)"`)

func chromaOf(c svggen.Color) int {
	return int(max(c.R, c.G, c.B)) - int(min(c.R, c.G, c.B))
}

// inkOpenGround rewrites the open-ground text and rules of one slide in one
// ink. templateSlot is the theme slot tx1 maps to; bounds names the frame of a
// placeholder that inherits its own. ink is nil when nothing on the slide sits
// on the open ground.
func inkOpenGround(slideData []byte, ground *template.Ground, colors []types.ThemeColor, colorMap map[string]string, templateSlot string, bounds func(string) (bandRect, bool)) ([]byte, []ContrastSwap, *svggen.Color) {
	shapes := openShapeRE.FindAll(slideData, -1)
	type surface struct {
		r     bandRect
		shape []byte // nil for a picture
	}
	var surfaces []surface
	var boxes []openBox
	var rules []openBox
	for i, shape := range shapes {
		s := string(shape)
		r, placed := parseBandRect(bandXfrmRE, s)
		isPic := strings.HasPrefix(s, "<p:pic>")
		ph := strings.Contains(s, "<p:ph")
		text := !isPic && shapeXMLHasText(shape)
		if !placed && ph && text {
			if m := openNameRE.FindStringSubmatch(s); m != nil {
				r, placed = bounds(m[1])
			}
		}
		if !placed {
			continue
		}
		if isPic {
			surfaces = append(surfaces, surface{r: r})
			continue
		}
		tone, ok := ground.Under(r.x, r.y, r.cx, r.cy)
		rule := !text && min(r.cx, r.cy) <= ruleMaxEMU
		if ok && (text || rule || strings.Contains(s, "<a:ln")) {
			// The ground as seen through the fills behind the box and its own.
			bg := tone.Color
			covered := false
			through := func(fill []byte) {
				if hex := extractShapeFillHex(fill, colors, canvasOf(bg.Hex())); hex != "" {
					if c, err := svggen.ParseColor(hex); err == nil {
						bg = c
					}
				}
			}
			for _, under := range surfaces {
				if !under.r.contains(r.x+r.cx/2, r.y+r.cy/2) {
					continue
				}
				if under.shape == nil {
					covered = true
					break
				}
				through(under.shape)
			}
			if !rule {
				through(shape)
			}
			open := !covered && contrastOfLuminances(bg.Luminance(), tone.Color.Luminance()) <= surfaceRatio
			switch {
			case !open || openSkipped(s):
			case rule:
				rules = append(rules, openBox{shape: i, tone: tone.Color, darkest: tone.Dark, lightest: tone.Light})
			default:
				box := openBox{shape: i, tone: tone.Color, darkest: tone.Dark, lightest: tone.Light}
				if text {
					box.area = float64(r.cx) * float64(r.cy)
				}
				boxes = append(boxes, box)
			}
		}
		if !rule && extractShapeFillHex(shape, colors, canvasOf("#000000")) != "" {
			surfaces = append(surfaces, surface{r: r, shape: shape})
		}
	}

	templateInk, err := svggen.ParseColor(resolveSchemeColorToHex(templateSlot, colors))
	if err != nil {
		return slideData, nil, nil
	}
	var total, fails float64
	for _, b := range boxes {
		total += b.area
		if templateInk.ContrastWith(b.tone) < openTemplateFails {
			fails += b.area
		}
	}
	if total == 0 {
		return slideData, nil, nil
	}
	ink, slot := templateInk, templateSlot
	if fails*2 > total {
		other := "lt1"
		if templateInk.Luminance() > 0.4 {
			other = "dk1"
		}
		if c, err := svggen.ParseColor(resolveSchemeColorToHex(other, colors)); err == nil {
			ink, slot = c, other
		}
	}
	light := ink.Luminance() > 0.4

	var swaps []ContrastSwap
	// repaint replaces each colour in frag that does not stay on tone.
	repaint := func(frag string, b openBox, rule bool) string {
		tone := b.tone
		return openInkRE.ReplaceAllStringFunc(frag, func(match string) string {
			m := openInkRE.FindStringSubmatch(match)
			hex := "#" + m[3]
			if m[2] == "schemeClr" {
				hex = resolveSchemeColorMapped(m[3], colorMap, colors)
				hex = applyShapeFillModifiers(hex, []byte(match), colors, canvasOf(tone.Hex()))
			}
			c, err := svggen.ParseColor(hex)
			// A rule follows the ink only when it is drawn in a text colour.
			if err != nil || rule && !strings.HasPrefix(m[3], "dk") && !strings.HasPrefix(m[3], "tx") {
				return match
			}
			neutral := chromaOf(c) <= neutralChroma || m[3] == "dk1" || m[3] == "lt1"
			ratio := c.ContrastWith(tone)
			switch {
			case neutral && (c.Luminance() > 0.4) == light && (ratio >= openInkBar || math.Abs(c.Luminance()-ink.Luminance()) < 0.05):
				return match
			case !neutral && min(contrastOfLuminances(c.Luminance(), b.darkest), contrastOfLuminances(c.Luminance(), b.lightest)) >= openInkBar:
				return match
			}
			swaps = append(swaps, ContrastSwap{
				OriginalColor: c.Hex(), ReplacedColor: ink.Hex(), BackgroundColor: tone.Hex(),
				RatioBefore: math.Round(ratio*100) / 100, RatioAfter: math.Round(ink.ContrastWith(tone)*100) / 100,
			})
			return "<a:" + m[1] + `><a:schemeClr val="` + slot + `"/></a:` + m[1] + ">"
		})
	}
	line := func(s string, b openBox) string {
		return openLineRE.ReplaceAllStringFunc(s, func(ln string) string {
			if strings.Contains(ln, "<a:alpha ") {
				return ln // a faint separator is meant to be faint
			}
			return repaint(ln, b, false)
		})
	}

	edited := map[int]string{}
	for _, b := range boxes {
		s := string(shapes[b.shape])
		if i := strings.Index(s, "<p:spPr"); i >= 0 {
			if j := strings.Index(s, "</p:spPr>"); j > i {
				s = s[:i] + line(s[i:j], b) + s[j:]
			}
		}
		if i := strings.Index(s, "<p:txBody>"); i >= 0 {
			s = s[:i] + repaint(s[i:], b, false)
		}
		edited[b.shape] = s
	}
	for _, b := range rules {
		s := string(shapes[b.shape])
		if !strings.Contains(s, "<a:alpha ") {
			s = repaint(s, b, true)
		}
		edited[b.shape] = s
	}
	i := -1
	out := openShapeRE.ReplaceAllFunc(slideData, func(shape []byte) []byte {
		i++
		if s, ok := edited[i]; ok {
			return []byte(s)
		}
		return shape
	})
	return out, swaps, &ink
}

var openNameRE = regexp.MustCompile(`<p:cNvPr\b[^>]*\bname="([^"]*)"`)

// openSkipped reports the template's own chrome, whose ink is its own: titles
// and footer placeholders.
func openSkipped(s string) bool {
	m := bandPhTypeRE.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	switch m[1] {
	case "title", "ctrTitle", "sldNum", "ftr", "dt":
		return true
	}
	return false
}
