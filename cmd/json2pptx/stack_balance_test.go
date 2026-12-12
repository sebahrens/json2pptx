package main

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

// go-slide-creator-2kee4: panes that all have a ceiling hold less than the
// area, and the slack is spread as even gaps with the same gap above and below.
func TestLayoutStackPanesSpreadsSlackAsEvenGaps(t *testing.T) {
	panes := []stackPane{{min: 80, limit: 120}, {min: 60, limit: 60}}
	h, gap, ok := layoutStackPanes(400, 8, panes)
	if !ok {
		t.Fatal("two panes that fit were refused")
	}
	if h[0] != 120 || h[1] != 60 {
		t.Errorf("heights = %v, want each at its limit [120 60]", h)
	}
	if want := (400.0 - 180) / 3; math.Abs(gap-want) > 1e-9 {
		t.Errorf("gap = %.2f, want the slack over three slots %.2f", gap, want)
	}
	// One gap between the panes, one above the first and one below the last.
	if total := h[0] + h[1] + 3*gap; math.Abs(total-400) > 1e-6 {
		t.Errorf("panes and gaps sum to %.2f, want the 400pt stack", total)
	}

	// A stack that holds more than its area is left to the grid.
	if _, _, ok := layoutStackPanes(100, 8, panes); ok {
		t.Error("panes whose minima exceed the area were laid out")
	}

	// A text takes its larger step before a table takes row pitch.
	grown := []stackPane{
		{min: 40, grow: func(room float64) float64 { return 40 + math.Min(room, 30) }},
		{min: 60, limit: 200},
	}
	h, _, ok = layoutStackPanes(300, 8, grown)
	if !ok || h[0] != 70 {
		t.Errorf("text height = %v (ok=%v), want its step of 70 first", h, ok)
	}
}

// A regions stack of a table over a statement that cannot fill the area keeps
// both rows at their ceiling and spreads the rest as even gaps, with the block
// centred, instead of hanging the table from the top.
func TestRegionsStackOfTableOverStatementIsBalanced(t *testing.T) {
	ctx := patterns.ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	bounds := pptx.RectEmu{CX: 800 * 12700, CY: 400 * 12700}
	text := regionsStackGrid("").Rows[1]
	text.Cells[0] = &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`),
		Text: json.RawMessage(`{"paragraphs":[{"content":"We lost SMB accounts because the first month felt slow."}],"align":"l","vertical_align":"t"}`)}}
	text.Height = 50
	table := jsonschema.GridRowInput{Height: 50, Cells: []*jsonschema.GridCellInput{{Table: &jsonschema.TableInput{
		Headers: []string{"A", "B"}, Rows: [][]jsonschema.TableCellInput{{{Content: "x"}, {Content: "1"}}, {{Content: "y"}, {Content: "2"}}}}}}}
	grid := &jsonschema.ShapeGridInput{Source: jsonschema.CompilerRegionsStackSource, Columns: json.RawMessage("1"), TypeScale: "comfortable",
		Rows: []jsonschema.GridRowInput{table, text}}
	rebalanceRegionsStack(grid, ctx, bounds)
	if grid.VerticalAlign != "center" {
		t.Fatalf("vertical_align = %q, want the block centred", grid.VerticalAlign)
	}
	if grid.RowGap <= regionsStackDefaultGapPt {
		t.Errorf("row_gap = %.1f, want the slack spread over the gaps (more than %.0f)", grid.RowGap, regionsStackDefaultGapPt)
	}
	sum := 0.0
	for i, r := range grid.Rows {
		if r.Height <= 0 || r.Flex != 0 || r.MaxHeight <= 0 {
			t.Errorf("row %d is not a content-sized fixed row: height=%v flex=%v max=%v", i, r.Height, r.Flex, r.MaxHeight)
		}
		sum += r.Height
	}
	if sum >= 100 {
		t.Errorf("the rows fill %.1f%% of the stack, want less so the gaps can be even", sum)
	}
}

// A table beside a chart keeps the chart as the row that takes the slack: the
// stack has no ceiling, so nothing is re-spaced.
func TestRegionsStackWithAChartIsNotBalanced(t *testing.T) {
	ctx := patterns.ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	bounds := pptx.RectEmu{CX: 800 * 12700, CY: 400 * 12700}
	text := regionsStackGrid("One short line").Rows[1]
	text.Height = 30
	table := jsonschema.GridRowInput{Height: 30, Cells: []*jsonschema.GridCellInput{{Table: &jsonschema.TableInput{
		Headers: []string{"A", "B"}, Rows: [][]jsonschema.TableCellInput{{{Content: "x"}, {Content: "1"}}}}}}}
	chart := jsonschema.GridRowInput{Height: 40, Cells: []*jsonschema.GridCellInput{{Diagram: nil, Image: &jsonschema.GridImageInput{Path: "x.png"}}}}
	grid := &jsonschema.ShapeGridInput{Source: jsonschema.CompilerRegionsStackSource, Columns: json.RawMessage("1"), TypeScale: "comfortable",
		Rows: []jsonschema.GridRowInput{text, table, chart}}
	rebalanceRegionsStack(grid, ctx, bounds)
	if grid.VerticalAlign != "" || grid.RowGap != 0 {
		t.Errorf("a stack with an image was re-spaced: vertical_align=%q row_gap=%v", grid.VerticalAlign, grid.RowGap)
	}
}
