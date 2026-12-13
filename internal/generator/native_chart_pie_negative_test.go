package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The native pie agrees with chart.negative_pie_slice ("excluded"): the
// negative slice is not in the part or the workbook (go-slide-creator-h4jqf).
func TestNativePieDropsNegativeSlices(t *testing.T) {
	spec := &types.DiagramSpec{Type: "pie_chart", Data: map[string]any{
		"labels": []any{"x", "y", "z"},
		"values": []any{0.0, -3.0, 20.0},
	}}
	c, reason, ok := nativeChartFromSpec(spec)
	if !ok || c == nil {
		t.Fatalf("pie not converted: ok=%v reason=%q", ok, reason)
	}
	if got := c.Categories; len(got) != 2 || got[0] != "x" || got[1] != "z" {
		t.Errorf("categories = %v, want [x z]", got)
	}
	if got := c.Series[0].Values; len(got) != 2 || got[0] != 0 || got[1] != 20 {
		t.Errorf("values = %v, want [0 20]", got)
	}
}
