package generator

import (
	"fmt"
	"math"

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

// scrimReadMargin is the contrast the ink must clear against the scrimmed
// darkest and lightest tenth: the large-text bar plus room for the estimate
// (the extremes are known as luminances, not colours).
const scrimReadMargin = 0.3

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
func planTextScrim(r imageRegion, themeColors []types.ThemeColor) (scrim textScrim, seen imageRegion, ok bool) {
	for _, slot := range []string{"dk1", "lt1"} {
		hex := resolveSchemeColorToHex(slot, themeColors)
		panel, err := svggen.ParseColor(hex)
		if hex == "" || err != nil {
			continue
		}
		for _, a := range scrimAlphas {
			seen = scrimmedRegion(r, panel, a)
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
	ctx.textScrims[slideNum] = append(ctx.textScrims[slideNum], s)
}
