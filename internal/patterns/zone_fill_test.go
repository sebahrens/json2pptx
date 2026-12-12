package patterns

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

func TestElasticCappedRows(t *testing.T) {
	grid := &jsonschema.ShapeGridInput{Rows: []jsonschema.GridRowInput{
		{MaxHeight: 30}, {MaxHeight: 1}, {MaxHeight: 30},
	}}
	elasticCappedRows(grid, 0.60, func(i int) bool { return i != 1 })
	if grid.GrowFill != 0.60 {
		t.Errorf("grow_fill = %v, want 0.60", grid.GrowFill)
	}
	if r := grid.Rows[1]; r.Grow != 0 || r.GrowMax != 0 || r.MaxHeight != 1 {
		t.Errorf("divider should remain fixed: %+v", r)
	}
	for _, i := range []int{0, 2} {
		r := grid.Rows[i]
		if r.Grow != 1 || r.GrowMax != 30*contentStretchMax {
			t.Errorf("row %d: grow=%v grow_max=%v, want 1 and %v (rows capped at %.1fx)", i, r.Grow, r.GrowMax, 30*contentStretchMax, contentStretchMax)
		}
		if r.MaxHeight != 30 {
			t.Errorf("row %d natural height changed to %v", i, r.MaxHeight)
		}
	}
}

func TestElasticCappedRowsLeavesFlexAndAutoRowsAlone(t *testing.T) {
	for name, rows := range map[string][]jsonschema.GridRowInput{
		"flex": {{MaxHeight: 30}, {}},
		"auto": {{MaxHeight: 30}, {AutoHeight: true}},
		"none": nil,
	} {
		grid := &jsonschema.ShapeGridInput{Rows: rows}
		elasticCappedRows(grid, 0.60, func(int) bool { return true })
		if grid.GrowFill != 0 {
			t.Errorf("%s: grow_fill = %v, want the grid untouched", name, grid.GrowFill)
		}
		for i, r := range grid.Rows {
			if r.Grow != 0 || r.GrowMax != 0 {
				t.Errorf("%s: row %d made elastic: %+v", name, i, r)
			}
		}
	}
}
