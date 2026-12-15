package generator

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// heatmapThemes are the bundled templates' palettes. The heatmap paints its
// cells in tints of accent1 (sequential) or accent1/accent2 (diverging), so
// those and the two text roles are what decide legibility.
var heatmapThemes = map[string][]types.ThemeColor{
	"midnight-blue": {
		{Name: "dk1", RGB: "000000"}, {Name: "lt1", RGB: "FFFFFF"},
		{Name: "accent1", RGB: "2E5090"}, {Name: "accent2", RGB: "D4463A"},
	},
	"studio-rail": {
		{Name: "dk1", RGB: "211C18"}, {Name: "lt1", RGB: "FAF9F6"},
		{Name: "accent1", RGB: "1F7A78"}, {Name: "accent2", RGB: "C8553D"},
	},
	"atlas-multimaster": {
		{Name: "dk1", RGB: "14171C"}, {Name: "lt1", RGB: "FFFFFF"},
		{Name: "accent1", RGB: "0B5CAD"}, {Name: "accent2", RGB: "E4572E"},
	},
	"harbor-artwork": {
		{Name: "dk1", RGB: "0F2230"}, {Name: "lt1", RGB: "F8FAFA"},
		{Name: "accent1", RGB: "0B7A9E"}, {Name: "accent2", RGB: "F26B38"},
	},
	"warm-coral": {
		{Name: "dk1", RGB: "000000"}, {Name: "lt1", RGB: "FFFFFF"},
		{Name: "accent1", RGB: "E64A19"}, {Name: "accent2", RGB: "5D4037"},
	},
}

// schemeHex resolves a scheme name against a test palette.
func schemeHex(t *testing.T, scheme string, colors []types.ThemeColor) svggen.Color {
	t.Helper()
	c, err := svggen.ParseColor(resolveSchemeColorToHex(scheme, colors))
	if err != nil {
		t.Fatalf("resolve %q: %v", scheme, err)
	}
	return c
}

// Every cell value was written in dk1, so "92" on the darkest tile of a
// sequential scale was near-black on dark green or dark blue — invisible, on an
// engine that advertises WCAG AA enforcement everywhere else. The diagram's own
// text never passed through the contrast pass (go-slide-creator-vdvs).
func TestHeatmapValueContrastOnEveryTheme(t *testing.T) {
	// The value range of the reported fixture (heatmap__real.json).
	values := []float64{92, 85, 78, 71, 64, 52, 41, 33, 20, 12}
	minVal, maxVal := 12.0, 92.0

	for name, colors := range heatmapThemes {
		t.Run(name, func(t *testing.T) {
			white := schemeHex(t, "lt1", colors)
			for _, scale := range []string{"sequential", "diverging"} {
				for _, v := range values {
					tone := heatmapCellFill(v, minVal, maxVal, scale)
					textScheme := heatmapValueColor(tone, colors)

					base := schemeHex(t, tone.scheme, colors)
					cell := patterns.EffectiveColorMods(base, diagramTintMods(tone.lumMod, tone.lumOff), white)
					var text svggen.Color
					if strings.HasPrefix(textScheme, "#") {
						text = svggen.MustParseColor(textScheme)
					} else {
						text = schemeHex(t, textScheme, colors)
					}

					if ratio := text.ContrastWith(cell); ratio < svggen.WCAGAANormal {
						t.Errorf("%s %s value %.0f: %s on %s reads at %.2f:1, want >= %.1f",
							name, scale, v, textScheme, cell.Hex(), ratio, svggen.WCAGAANormal)
					}
				}
			}
		})
	}
}

// The saturated end of the scale must flip to light text and the pale end must
// stay dark: a rule that answered "lt1" everywhere would pass the ratio check
// above while making the light tiles unreadable.
func TestHeatmapValueColorFlipsWithTheTint(t *testing.T) {
	colors := heatmapThemes["midnight-blue"]
	darkest := heatmapCellFill(92, 12, 92, "sequential")
	palest := heatmapCellFill(12, 12, 92, "sequential")

	if got := heatmapValueColor(darkest, colors); got != "lt1" {
		t.Errorf("the darkest tile prints its value in %q, want lt1", got)
	}
	if got := heatmapValueColor(palest, colors); got != "dk1" {
		t.Errorf("the palest tile prints its value in %q, want dk1", got)
	}
}

// Without a theme there is nothing to measure, so the historical dk1 stands.
func TestHeatmapValueColorWithoutTheme(t *testing.T) {
	tone := heatmapCellFill(92, 12, 92, "sequential")
	if got := heatmapValueColor(tone, nil); got != "dk1" {
		t.Errorf("with no theme the value colour is %q, want dk1", got)
	}
}

func TestHeatmapRedScaleUsesFixedRedRampAndReadableValues(t *testing.T) {
	colors := heatmapThemes["midnight-blue"]
	white := svggen.Color{R: 255, G: 255, B: 255, A: 1}
	base, err := svggen.ParseColor("#B91C1C")
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []float64{0, 50, 100} {
		tone := heatmapCellFill(value, 0, 100, "red")
		if tone.scheme != "#B91C1C" {
			t.Errorf("value %.0f: base = %s, want fixed red", value, tone.scheme)
		}
		cell := patterns.EffectiveColorMods(base, diagramTintMods(tone.lumMod, tone.lumOff), white)
		var xml bytes.Buffer
		tone.fill().WriteTo(&xml)
		if !strings.Contains(xml.String(), `val="`+strings.TrimPrefix(cell.Hex(), "#")+`"`) {
			t.Errorf("value %.0f: fill %s does not contain expected %s", value, xml.String(), cell.Hex())
		}
		text := schemeHex(t, heatmapValueColor(tone, colors), colors)
		if ratio := text.ContrastWith(cell); ratio < svggen.WCAGAANormal {
			t.Errorf("value %.0f: value contrast %.2f:1 on %s", value, ratio, cell.Hex())
		}
	}
	if got := heatmapCellFill(5, 5, 5, "red").scheme; got != "#B91C1C" {
		t.Errorf("constant-value red heatmap uses %q", got)
	}
}

func TestHeatmapColorScaleRejectsUnsupportedValues(t *testing.T) {
	for _, value := range []any{"viridis", "", 42, nil} {
		_, err := parseHeatmapData(map[string]any{"values": []any{[]any{1.0}}, "color_scale": value})
		if err == nil || !strings.Contains(err.Error(), "color_scale") {
			t.Errorf("color_scale %v: expected actionable error, got %v", value, err)
		}
	}
	parsed, err := parseHeatmapData(map[string]any{"values": []any{[]any{1.0}}, "color_scale": "red"})
	if err != nil || parsed.colorScale != "red" {
		t.Errorf("red scale: parsed %q, error %v", parsed.colorScale, err)
	}
}

func TestHeatmapTintAndValueContrastOnSaturatedAccents(t *testing.T) {
	colors := []types.ThemeColor{
		{Name: "dk1", RGB: "000000"}, {Name: "lt1", RGB: "FFFFFF"},
		{Name: "accent1", RGB: "0097A7"}, {Name: "accent2", RGB: "E60000"},
	}
	white := schemeHex(t, "lt1", colors)
	for _, scale := range []string{"sequential", "diverging"} {
		for _, value := range []float64{0, 25, 50, 75, 100} {
			tone := heatmapCellFill(value, 0, 100, scale)
			var xml bytes.Buffer
			tone.fill().WriteTo(&xml)
			if tone.lumOff > 0 && !strings.Contains(xml.String(), `<a:lumOff val="`) {
				t.Errorf("%s %.0f: expected a lumMod / lumOff tint, got %s", scale, value, xml.String())
			}
			if strings.Contains(xml.String(), "<a:tint") {
				t.Errorf("%s %.0f: linear-light tint still present: %s", scale, value, xml.String())
			}
			base := schemeHex(t, tone.scheme, colors)
			cell := patterns.EffectiveColorMods(base, diagramTintMods(tone.lumMod, tone.lumOff), white)
			text := schemeHex(t, heatmapValueColor(tone, colors), colors)
			if ratio := text.ContrastWith(cell); ratio < svggen.WCAGAANormal {
				t.Errorf("%s %.0f: value contrast %.2f:1 on %s", scale, value, ratio, cell.Hex())
			}
		}
	}
}
