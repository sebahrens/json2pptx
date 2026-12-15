package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A chart's floor is a height in points measured on the 215pt reference frame,
// so on a shorter stack it is a larger share and the chart takes it before the
// text does, while a taller stack keeps the percentage floor
// (go-slide-creator-vbs4p).
func TestChartFrameMinPctGrowsOnShortStacks(t *testing.T) {
	cell := &jsonschema.GridCellInput{Diagram: &types.DiagramSpec{
		Type: "bar_chart", Title: "Revenue",
		Data: map[string]any{"categories": []any{"A", "B"}, "series": []any{map[string]any{"name": "x"}}},
	}}
	base := regionsStackOtherMinPct
	tall := chartFrameMinPct(cell, base, 400)
	ref := chartFrameMinPct(cell, base, 215)
	short := chartFrameMinPct(cell, base, 150)
	if tall != base && tall < base {
		t.Errorf("a tall stack lowered the floor to %.1f", tall)
	}
	if ref <= base {
		t.Errorf("a titled two-series bar needs more than the %.0f%% design floor on the reference frame, got %.1f", base, ref)
	}
	if short <= ref {
		t.Errorf("a shorter stack must raise the floor: ref %.1f, short %.1f", ref, short)
	}
	if short > regionsStackChartMaxMinPct {
		t.Errorf("the floor %.1f exceeds its cap %.0f", short, regionsStackChartMaxMinPct)
	}
	if got := chartFrameMinPct(&jsonschema.GridCellInput{}, base, 150); got != base {
		t.Errorf("a cell with no chart keeps its floor, got %.1f", got)
	}
}
