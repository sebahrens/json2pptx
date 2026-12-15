package generator

import (
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// Table cell emphasis (good / bad / neutral) must read as what it says on any
// template. A template's positive / negative semantic accents are brand hues,
// not status hues (a green theme's positive can be pink-tinted, its negative
// peach), so the accent is used only when its resolved colour passes a hue
// check; otherwise the status palette every status-bearing pattern draws with
// (patterns.StatusColor) stands in (go-slide-creator-gdc01).

// emphasisTintRatio is the share of the status colour kept in the cell fill:
// the same 20% tint the conditional-format fills use.
const emphasisTintRatio = 0.2

// emphasisFill turns a cell's semantic emphasis into the conditional fill the
// renderer resolves: the template's positive / negative accent when its hue
// reads as green / red, else the shared status colour; a light grey for
// neutral. The fill is returned as a resolved tint (hex) so the contrast of
// the cell text can be checked against what is really drawn.
func emphasisFill(emphasis string, config TableRenderConfig) *types.ConditionalFormat {
	fill := emphasisTintHex(emphasis, config.Theme)
	if fill == "" {
		return nil
	}
	return &types.ConditionalFormat{Rule: types.ConditionalRuleAlways, Fill: fill}
}

// emphasisTintHex returns the "#RRGGBB" tint for an emphasis, or "".
func emphasisTintHex(emphasis string, theme *types.ThemeInfo) string {
	var role, fallbackRole string
	switch emphasis {
	case "good":
		role, fallbackRole = "positive", "good"
	case "bad":
		role, fallbackRole = "negative", "bad"
	case "neutral":
		fallbackRole = "neutral"
	default:
		return ""
	}
	base := ""
	if role != "" && theme != nil {
		if c, ok := themeColorRGB(theme.SemanticAccents[role], theme); ok && emphasisHueOK(emphasis, c) {
			base = rgbHex(c)
		}
	}
	if base == "" {
		base = patterns.StatusColor(fallbackRole)
	}
	c, err := svggen.ParseColor(base)
	if err != nil {
		return ""
	}
	return rgbHex(tintToward(c, emphasisTintRatio, paperColor(theme)))
}

// emphasisInk picks the text colour for a cell on an emphasis tint: the
// theme's dark or light ink, whichever contrasts more with the fill.
func emphasisInk(tintHex string, theme *types.ThemeInfo) string {
	fill, err := svggen.ParseColor(tintHex)
	if err != nil {
		return ""
	}
	dark := svggen.Color{A: 1}
	light := svggen.Color{R: 255, G: 255, B: 255, A: 1}
	if c, ok := themeColorRGB("dk1", theme); ok {
		dark = c
	}
	if c, ok := themeColorRGB("lt1", theme); ok {
		light = c
	}
	if fill.ContrastWith(dark) >= fill.ContrastWith(light) {
		return "dk1"
	}
	return "lt1"
}

func themeColorRGB(ref string, theme *types.ThemeInfo) (svggen.Color, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return svggen.Color{}, false
	}
	if !strings.HasPrefix(ref, "#") && types.IsHex6(ref) {
		ref = "#" + ref
	}
	return headerFillColor(strings.ToLower(ref), theme)
}

// paperColor is the colour a tint is mixed toward: white, or the template's
// lt1 when it declares one.
func paperColor(theme *types.ThemeInfo) svggen.Color {
	if c, ok := themeColorRGB("lt1", theme); ok {
		return c
	}
	return svggen.Color{R: 255, G: 255, B: 255, A: 1}
}

func tintToward(c svggen.Color, keep float64, paper svggen.Color) svggen.Color {
	mix := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a)*keep + float64(b)*(1-keep)))
	}
	return svggen.Color{R: mix(c.R, paper.R), G: mix(c.G, paper.G), B: mix(c.B, paper.B), A: 1}
}

func rgbHex(c svggen.Color) string {
	const digits = "0123456789ABCDEF"
	b := []byte{'#', 0, 0, 0, 0, 0, 0}
	for i, v := range []uint8{c.R, c.G, c.B} {
		b[1+i*2], b[2+i*2] = digits[v>>4], digits[v&15]
	}
	return string(b)
}

// emphasisHueOK reports whether a colour reads as the emphasis it would carry:
// a saturated green for good, a saturated red for bad, a low-chroma grey for
// neutral.
func emphasisHueOK(emphasis string, c svggen.Color) bool {
	h, s, l := rgbToHSL(c)
	if s < 0.25 || l < 0.15 || l > 0.8 {
		return false
	}
	switch emphasis {
	case "good":
		return h >= 80 && h <= 165
	case "bad":
		return h <= 15 || h >= 345
	}
	return false
}

func rgbToHSL(c svggen.Color) (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2
	d := mx - mn
	if d == 0 {
		return 0, 0, l
	}
	if l > 0.5 {
		s = d / (2 - mx - mn)
	} else {
		s = d / (mx + mn)
	}
	switch mx {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60, s, l
}
