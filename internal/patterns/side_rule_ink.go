package patterns

import (
	"encoding/json"
	"math"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// sideRuleMinContrast is what a side rule must reach against the page and
// against every panel it frames (WCAG's floor for a graphical object).
const sideRuleMinContrast = 3.0

// sideRuleCandidates are the colours a side rule may take, in order of
// preference: the second text colour, the theme's other dark and light slots,
// then greys for a page and panels that no theme colour separates from both.
var sideRuleCandidates = []string{
	"tx2", "dk2", "tx1", "dk1", "lt1", "accent1",
	"#767676", "#8C8C8C", "#5E5E5E", "#A6A6A6", "#000000", "#FFFFFF",
}

// SideRuleInk is the colour of the solid borders beside the panels of a
// chevron-led row (shapegrid.RowRuleSides): the first candidate that reaches
// 3:1 against the page and every panel fill, else the one whose weakest
// contrast is highest (go-slide-creator-7qcnr). Scheme names resolve through
// the master's colour map, so tx2 mapped to lt2 is judged as the pale colour
// it paints. pageHexes are the page's tones; with none the page is bg1.
// panels are shape fills as a grid writes them; unfilled ones are skipped.
func SideRuleInk(theme types.ThemeInfo, pageHexes []string, panels []json.RawMessage) string {
	ctx := ExpandContext{Theme: theme}
	var grounds []svggen.Color
	for _, hex := range pageHexes {
		if c, err := svggen.ParseColor(hex); err == nil {
			grounds = append(grounds, c)
		}
	}
	if len(grounds) == 0 {
		page, ok := resolveThemeColor(ctx, "bg1")
		if !ok {
			return "tx2" // no theme to measure against
		}
		grounds = append(grounds, page)
	}
	page := grounds[0]
	for _, raw := range panels {
		if c, ok := shapeFillColor(ctx, raw, page); ok {
			grounds = append(grounds, c)
		}
	}
	best, bestRatio := "tx2", 0.0
	for _, name := range sideRuleCandidates {
		ink, ok := resolveThemeColor(ctx, name)
		if !ok {
			continue
		}
		ratio := math.Inf(1)
		for _, g := range grounds {
			ratio = math.Min(ratio, ink.ContrastWith(g))
		}
		if ratio >= sideRuleMinContrast {
			return name
		}
		if ratio > bestRatio {
			best, bestRatio = name, ratio
		}
	}
	return best
}

// shapeFillColor is the colour a shape fill paints over page: a colour string
// or the object form with alpha and colour modifiers. ok is false for no fill.
func shapeFillColor(ctx ExpandContext, raw json.RawMessage, page svggen.Color) (svggen.Color, bool) {
	var fill struct {
		Color  string  `json:"color"`
		Alpha  float64 `json:"alpha"`
		LumMod int     `json:"lumMod"`
		LumOff int     `json:"lumOff"`
		Tint   int     `json:"tint"`
		Shade  int     `json:"shade"`
	}
	if json.Unmarshal(raw, &fill.Color) != nil && json.Unmarshal(raw, &fill) != nil {
		return svggen.Color{}, false
	}
	base, ok := resolveThemeColor(ctx, fill.Color)
	if !ok {
		return svggen.Color{}, false
	}
	alpha := 1.0
	if fill.Alpha > 0 && fill.Alpha < 100 {
		alpha = fill.Alpha / 100
	}
	return EffectiveColorMods(base, ColorMods{
		LumMod: fill.LumMod, LumOff: fill.LumOff,
		Tint: fill.Tint, Shade: fill.Shade, Alpha: alpha,
	}, page), true
}
