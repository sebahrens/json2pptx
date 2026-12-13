package generator

import (
	"fmt"
	"math"
	"slices"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// A scrim under text on a picture with no single reading ink
// (go-slide-creator-zpmwi).
//
// When the pixels under a text frame run from dark to light, no one theme
// ink reads across them and the contrast pass can only warn. A translucent
// panel of the theme's dark (else light) colour between the picture and the
// text narrows that range until one ink does, so the slide is legible and the
// warning stays only for the picture no panel of the theme's own colours can
// calm.

// scrimAlphas are the opacities tried, lightest touch first.
var scrimAlphas = []float64{0.45, 0.6, 0.75}

// textScrim is a translucent panel drawn between a picture and the text on it.
type textScrim struct {
	bounds types.BoundingBox
	hex    string
	alpha  float64
}

// scrimmedRegion is r seen through a panel of colour scrim at alpha a. The
// panel is blended in sRGB (as the renderer does); the darkest and lightest
// tenths are known only as luminances and are blended as greys.
func scrimmedRegion(r imageRegion, scrim svggen.Color, a float64) imageRegion {
	blend := func(c svggen.Color) svggen.Color {
		mix := func(s, p uint8) uint8 { return uint8(math.Round(a*float64(s) + (1-a)*float64(p))) }
		return svggen.Color{R: mix(scrim.R, c.R), G: mix(scrim.G, c.G), B: mix(scrim.B, c.B), A: 1}
	}
	return imageRegion{
		Mean:     blend(r.Mean),
		DarkLum:  blend(greyOfLuminance(r.DarkLum)).Luminance(),
		LightLum: blend(greyOfLuminance(r.LightLum)).Luminance(),
	}
}

// greyOfLuminance is the sRGB grey whose relative luminance is l.
func greyOfLuminance(l float64) svggen.Color {
	g := 12.92 * l
	if l > 0.0031308 {
		g = 1.055*math.Pow(l, 1/2.4) - 0.055
	}
	v := uint8(math.Round(math.Max(0, math.Min(1, g)) * 255))
	return svggen.Color{R: v, G: v, B: v, A: 1}
}

// planTextScrim finds the lightest panel in the theme's dark, then light,
// colour under which one theme ink reads across the region. ok is false when
// none does.
func planTextScrim(r imageRegion, page pageShare, themeColors []types.ThemeColor) (scrim textScrim, seen imageRegion, ok bool) {
	for _, slot := range []string{"dk1", "lt1"} {
		hex := resolveSchemeColorToHex(slot, themeColors)
		panel, err := svggen.ParseColor(hex)
		if hex == "" || err != nil {
			continue
		}
		for _, a := range scrimAlphas {
			seen = page.join(scrimmedRegion(r, panel, a))
			ink := pickThemeTextColor(seen.Mean, themeColors, svggen.WCAGAANormal).Color
			l := ink.Luminance()
			if contrastOfLuminances(l, seen.DarkLum) >= svggen.WCAGAALarge+scrimReadMargin &&
				contrastOfLuminances(l, seen.LightLum) >= svggen.WCAGAALarge+scrimReadMargin {
				return textScrim{hex: hex, alpha: a}, seen, true
			}
		}
	}
	return textScrim{}, imageRegion{}, false
}

// insertTextScrims draws the panels planned for a slide, above the pictures
// and below every text shape: they go in at the start of the shape tree
// before the pictures do (a later insertion at the start lies beneath).
func (ctx *singlePassContext) insertTextScrims(slideNum int, slideData []byte) ([]byte, error) {
	panels := ctx.textScrims[slideNum]
	if len(panels) == 0 {
		return slideData, nil
	}
	var shapes [][]byte
	for i := len(panels) - 1; i >= 0; i-- {
		p := panels[i]
		id := pptx.NewShapeIDAllocator(slideData).Alloc() + uint32(len(shapes))
		rect := pptx.RectEmu{X: p.bounds.X, Y: p.bounds.Y, CX: p.bounds.Width, CY: p.bounds.Height}
		xml, err := shapegrid.GenerateImageOverlayXML(&shapegrid.OverlaySpec{Color: p.hex, Alpha: p.alpha}, id, rect)
		if err != nil {
			return nil, fmt.Errorf("slide %d: text scrim: %w", slideNum, err)
		}
		shapes = append(shapes, xml)
	}
	return insertRawShapes(slideData, shapes)
}

func (ctx *singlePassContext) addTextScrim(slideNum int, s textScrim) {
	if ctx.textScrims == nil {
		ctx.textScrims = map[int][]textScrim{}
	}
	panels := ctx.textScrims[slideNum]
	for merged := true; merged; {
		merged = false
		for i, p := range panels {
			if m, ok := mergeScrims(p, s); ok {
				s, merged = m, true
				panels = slices.Delete(panels, i, i+1)
				break
			}
		}
	}
	ctx.textScrims[slideNum] = append(panels, s)
}

// scrimMergeGap is the distance under which two panels are one: 0.2in.
const scrimMergeGap int64 = 182880

// scrimMergeSlack is how much larger than the two panels together the panel
// that replaces them may be: a union of panels of unlike widths dims a little
// picture that has no text on it, which is fine only up to a point.
const scrimMergeSlack = 1.35

// mergeScrims joins two panels of one colour that overlap or touch into the
// one panel that covers both, at the stronger opacity, so adjacent texts sit on
// one panel and not two with a seam or a double-dark overlap between them
// (go-slide-creator-0bjr3).
func mergeScrims(a, b textScrim) (textScrim, bool) {
	if a.hex != b.hex {
		return textScrim{}, false
	}
	grown := types.BoundingBox{X: a.bounds.X - scrimMergeGap, Y: a.bounds.Y - scrimMergeGap, Width: a.bounds.Width + 2*scrimMergeGap, Height: a.bounds.Height + 2*scrimMergeGap}
	if !boxesOverlap(grown, b.bounds) {
		return textScrim{}, false
	}
	x0, y0 := min(a.bounds.X, b.bounds.X), min(a.bounds.Y, b.bounds.Y)
	x1 := max(a.bounds.X+a.bounds.Width, b.bounds.X+b.bounds.Width)
	y1 := max(a.bounds.Y+a.bounds.Height, b.bounds.Y+b.bounds.Height)
	union := types.BoundingBox{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}
	if float64(union.Width)*float64(union.Height) > scrimMergeSlack*(float64(a.bounds.Width)*float64(a.bounds.Height)+float64(b.bounds.Width)*float64(b.bounds.Height)) {
		return textScrim{}, false
	}
	return textScrim{bounds: union, hex: a.hex, alpha: math.Max(a.alpha, b.alpha)}, true
}
