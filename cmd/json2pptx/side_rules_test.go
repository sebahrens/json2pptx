package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A colour map that sends tx2 to a pale slot does not erase the side rules
// (go-slide-creator-7qcnr).
func TestSideRuleFillFollowsColorMap(t *testing.T) {
	input := &ShapeGridInput{Rows: []GridRowInput{{Rule: "sides", Cells: []*GridCellInput{
		{Shape: &ShapeSpecInput{Geometry: "rect", Fill: []byte(`{"color":"dk1","lumMod":4000,"lumOff":96000}`)}},
	}}}}
	diagCtx := &GridDiagramContext{
		ThemeColors: []types.ThemeColor{
			{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
			{Name: "dk2", RGB: "#595959"}, {Name: "lt2", RGB: "#EEEEEE"},
		},
		ColorMap: map[string]string{"bg1": "lt1", "tx1": "dk1", "tx2": "lt2"},
	}
	if got := string(sideRuleFill(input, nil, diagCtx)); strings.Contains(got, "tx2") || got != `"dk2"` {
		t.Errorf("side rule fill = %s, want \"dk2\"", got)
	}
	input.Rows[0].Rule = ""
	if got := sideRuleFill(input, nil, diagCtx); got != nil {
		t.Errorf("unruled grid got side rule fill %s", got)
	}
}
