package pipeline

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/types"
)

func numericTable(columns, rows int) *jsonschema.TableInput {
	table := &jsonschema.TableInput{}
	for c := 0; c < columns; c++ {
		table.Headers = append(table.Headers, fmt.Sprintf("Q%d", c))
	}
	for r := 0; r < rows; r++ {
		row := make([]jsonschema.TableCellInput, columns)
		for c := range row {
			row[c] = jsonschema.TableCellInput{Content: fmt.Sprintf("%d", r*c+10)}
		}
		table.Rows = append(table.Rows, row)
	}
	return table
}

// The column cap is a stand-in for "the columns do not fit": once the frame is
// known, up to TDRWideCols columns whose content fits are not flagged, so a
// 13 x 7 reading table is drawn, not refused (go-slide-creator-v2vu8).
func TestDensityGatesColumnsOnMeasuredFit(t *testing.T) {
	frame := types.BoundingBox{Width: 8229600, Height: 4400000}
	seven := numericTable(7, 8)
	if len(DetectTableDensity(seven, "table", frame.Width)) == 0 {
		t.Fatal("fixture: 7 columns must exceed the static cap")
	}
	if got := DetectTableDensityIn(seven, "table", frame, ""); len(got) != 0 {
		t.Errorf("7 short numeric columns in a roomy frame were flagged: %s", got[0].Message)
	}
	if got := DetectTableDensityIn(numericTable(jsonschema.TDRWideCols+1, 4), "table", frame, ""); len(got) == 0 {
		t.Error("past TDRWideCols columns the finding must stay")
	}
	// Columns that cannot hold their words keep the finding.
	crowded := numericTable(7, 4)
	for i := range crowded.Headers {
		crowded.Headers[i] = "Extraordinarily-long-header"
	}
	narrow := types.BoundingBox{Width: 3200000, Height: 4400000}
	if got := DetectTableDensityIn(crowded, "table", narrow, ""); len(got) == 0 {
		t.Error("seven columns that cannot hold their headers lost the finding")
	}
	// No measured frame: the static cap applies.
	if got := DetectTableDensityIn(seven, "table", types.BoundingBox{Width: frame.Width}, ""); len(got) == 0 {
		t.Error("with no frame height the static column cap must still apply")
	}
}

// The group header row counts toward the logical rows.
func TestDensityCountsTheGroupHeaderRow(t *testing.T) {
	table := numericTable(3, jsonschema.TDRMaxRows-1)
	if len(DetectTableDensity(table, "table", 8229600)) != 0 {
		t.Fatal("fixture must sit at the cap")
	}
	table.HeaderGroups = []jsonschema.TableHeaderGroupInput{{Label: "All", Span: 3}}
	if len(DetectTableDensity(table, "table", 8229600)) == 0 {
		t.Error("the group row must count toward the logical rows")
	}
}
