package generator

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// A one-series chart with no highlight takes the template's primary fill; other
// charts keep their palette (go-slide-creator-dqtmb).
func TestSingleSeriesChartTakesPrimaryFill(t *testing.T) {
	theme := []svggen.ThemeColorInput{{Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk1", RGB: "#000000"}, {Name: "accent1", RGB: "#1F3A5F"}, {Name: "accent2", RGB: "#E64A19"}}
	series := map[string]any{"name": "A", "values": []any{1.0, 2.0}}
	for name, tc := range map[string]struct {
		data    map[string]any
		primary bool
	}{
		"single":      {map[string]any{"series": []any{series}}, true},
		"multi":       {map[string]any{"series": []any{series, series}}, false},
		"highlighted": {map[string]any{"series": []any{series}, "highlight": []any{1}}, false},
	} {
		style := svggen.StyleSpec{ThemeColors: theme, DataPalette: []string{"#E64A19", "#777777"}}
		applyChartHighlight(&style, &types.DiagramSpec{Type: "bar", Data: tc.data}, "#FFFFFF")
		if got := style.DataPalette[0] == style.HighlightColor; got != tc.primary {
			t.Errorf("%s: palette = %v, highlight %s", name, style.DataPalette, style.HighlightColor)
		}
		if !slices.Contains(style.DataPalette, "#777777") {
			t.Errorf("%s: palette lost a colour: %v", name, style.DataPalette)
		}
	}
}

// Words in an unfilled box over a pale panel are judged against the panel,
// blended when it is translucent (go-slide-creator-dqtmb).
func TestGridTextOverPanelReadsOnThePanel(t *testing.T) {
	colors := []types.ThemeColor{{Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk1", RGB: "#000000"}}
	box := `<a:xfrm><a:off x="100" y="100"/><a:ext cx="1000" cy="500"/></a:xfrm>`
	panel := []byte(`<p:sp><p:spPr>` + box + `<a:solidFill><a:srgbClr val="FFFFFF"><a:alpha val="50000"/></a:srgbClr></a:solidFill></p:spPr></p:sp>`)
	text := []byte(`<p:sp><p:spPr>` + box + `<a:noFill/></p:spPr><p:txBody><a:bodyPr/><a:p><a:r><a:rPr sz="1400"><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:rPr><a:t>Qualify</a:t></a:r></a:p></p:txBody></p:sp>`)
	got := panelUnder([][]byte{panel}, text, colors, nil, "#336666")
	bg, err := svggen.ParseColor(got)
	if err != nil {
		t.Fatalf("panel colour %q: %v", got, err)
	}
	fixed, swaps := fixShapeXMLContrast(text, colors, nil, canvasOf(got))
	if len(swaps) != 1 {
		t.Fatalf("swaps = %v on %s", swaps, got)
	}
	ink, err := svggen.ParseColor(swaps[0].ReplacedColor)
	if err != nil || ink.ContrastWith(bg) < svggen.WCAGAANormal {
		t.Errorf("ink %q on %s reads under 4.5:1: %s", swaps[0].ReplacedColor, got, fixed)
	}
}
