package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A stack of a chart over a text region holds no pattern, so the text kept the
// share the compiler wrote without font metrics while the chart stayed small
// (go-slide-creator-2kee4). The text takes its measured need and the chart,
// which fills any height it is given, takes the rest.
func TestRegionsStackGivesAChartTheSlackOfItsTextRegion(t *testing.T) {
	ctx := patterns.ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	bounds := pptx.RectEmu{CX: 340 * 12700, CY: 256 * 12700}

	grid := regionsStackGrid("Bossard leads with 9.1%", "Market grows 4% a year")
	// The visual row becomes a chart; the text row keeps its 60% share.
	grid.Rows[0].Cells[0].Pattern = nil
	grid.Rows[0].Cells[0].Diagram = &types.DiagramSpec{Type: "line_chart"}
	if !hasRegionsStack(grid) || !regionCellIsChart(grid.Rows[0].Cells[0]) {
		t.Fatal("the stack is not recognised as chart over text")
	}
	rebalanceRegionsStack(grid, ctx, bounds)
	if v := grid.Rows[0]; v.Height != 0 || v.Flex <= 0 {
		t.Errorf("the chart row must be elastic (flex, no height), got height=%v flex=%v", v.Height, v.Flex)
	}
	if got := stackShare(grid, 1); got >= 50 || got < 25 {
		t.Errorf("two one-line bullets keep %.1f%% of the stack, want their measured need (about a third)", got)
	}
	if sum := stackShare(grid, 0) + stackShare(grid, 1); sum < 99.9 || sum > 100.1 {
		t.Errorf("the shares sum to %.1f, want 100", sum)
	}
	if stackShare(grid, 0) < regionsStackOtherMinPct {
		t.Errorf("the chart keeps %.1f%%, under its minimum %.0f%%", stackShare(grid, 0), regionsStackOtherMinPct)
	}
}
