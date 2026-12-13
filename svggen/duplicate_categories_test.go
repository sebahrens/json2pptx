package svggen

import (
	"regexp"
	"testing"
)

// Repeated category labels each get their own band instead of drawing on top
// of the first occurrence (go-slide-creator-wb0x4).
func TestRepeatedCategoryLabelsGetOwnBands(t *testing.T) {
	cats := []any{"Q1", "Q2", "Q3", "Q4", "Q1", "Q2", "Q3", "Q4"}
	vals := []any{10.0, 12.0, 14.0, 16.0, 18.0, 20.0, 22.0, 24.0}
	for _, typ := range []string{"bar_chart", "line_chart"} {
		svg := string(mustRender(t, &RequestEnvelope{
			Type: typ,
			Data: map[string]any{
				"categories": cats,
				"series":     []any{map[string]any{"name": "Revenue", "values": vals}},
			},
			Output: OutputSpec{Width: 800, Height: 400},
		}).Content)
		xs := map[string]bool{}
		for _, m := range regexp.MustCompile(`<tspan x="([0-9.]+)"[^>]*>Q[1-4]`).FindAllStringSubmatch(svg, -1) {
			xs[m[1]] = true
		}
		if len(xs) != 8 {
			t.Errorf("%s: %d distinct x positions for 8 category labels, want 8", typ, len(xs))
		}
	}
	if got := uniqueCategoryLabels([]string{"A", "A", "A", "A"}); got[0] == got[1] || got[1] == got[2] || got[2] == got[3] || got[0] == got[3] {
		t.Errorf("identical labels stay equal: %q", got)
	}
	in := []string{"X", "Y"}
	if got := uniqueCategoryLabels(in); &got[0] != &in[0] {
		t.Errorf("unique labels should be returned unchanged")
	}
}
