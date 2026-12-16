package main

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

func chartOverTextRows() *jsonschema.ShapeGridInput {
	grid := regionsStackGrid("Bossard leads with 9.1%", "Market grows 4% a year")
	grid.Rows[0].Cells[0].Pattern = nil
	grid.Rows[0].Cells[0].Diagram = &types.DiagramSpec{Type: "line_chart", Data: map[string]any{
		"categories": []any{"Q1", "Q2"}, "series": []any{map[string]any{"name": "x"}},
	}}
	return grid
}

// A rows slide whose frame is too shallow to give the chart its plot and the
// text a readable share is arranged as columns instead of refused; a frame
// that holds the stack keeps the rows (go-slide-creator-wod11).
func TestShallowRowsFlipToColumns(t *testing.T) {
	ctx := patterns.ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}

	tall := chartOverTextRows()
	if flipShallowRowsToColumns(tall, ctx, pptx.RectEmu{CX: 760 * 12700, CY: 420 * 12700}) {
		t.Error("a frame that holds the stack was rearranged")
	}
	if len(tall.Rows) != 2 || tall.Source != jsonschema.CompilerRegionsStackSource {
		t.Errorf("the tall stack changed: %d rows, source %q", len(tall.Rows), tall.Source)
	}

	short := chartOverTextRows()
	if !flipShallowRowsToColumns(short, ctx, pptx.RectEmu{CX: 760 * 12700, CY: 170 * 12700}) {
		t.Fatal("a frame too shallow for a chart over a text kept the rows")
	}
	if len(short.Rows) != 1 || len(short.Rows[0].Cells) != 2 || short.Source != jsonschema.CompilerRegionsColumnsSource {
		t.Fatalf("flipped grid = %d rows, %d cells, source %q", len(short.Rows), len(short.Rows[0].Cells), short.Source)
	}
	var cols []float64
	if err := json.Unmarshal(short.Columns, &cols); err != nil || len(cols) != 2 {
		t.Errorf("columns = %s (%v), want two shares", short.Columns, err)
	}
	if !regionCellIsChart(short.Rows[0].Cells[0]) {
		t.Error("the chart is not the first column: region order changed")
	}

	// Too narrow for columns: the rows stay and the refusal says why.
	narrow := chartOverTextRows()
	if flipShallowRowsToColumns(narrow, ctx, pptx.RectEmu{CX: 300 * 12700, CY: 170 * 12700}) {
		t.Error("columns narrower than a readable text were made")
	}
}
