package pipeline

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/types"
)

func wrappedGlossary(rows int) *jsonschema.TableInput {
	table := &jsonschema.TableInput{Headers: []string{"Term", "Meaning"}, ColumnWidths: []float64{1, 3}}
	for i := 0; i < rows; i++ {
		table.Rows = append(table.Rows, []jsonschema.TableCellInput{
			{Content: "Accountable owner"},
			{Content: "Named owner reviews, resolves, and records the final decision for the item."},
		})
	}
	return table
}

// density_exceeded counts logical rows after wrapping; once the frame is
// known the renderer's row plan decides, so a table whose wrapped rows all fit
// is not blocked, and one the plan cannot hold keeps the finding
// (go-slide-creator-a0vmu).
func TestDensityGatesOnMeasuredFitNotLogicalRows(t *testing.T) {
	table := wrappedGlossary(8)
	const width = 3600000 // narrow body: every meaning wraps
	if len(DetectTableDensity(table, "table", width)) == 0 {
		t.Fatal("fixture must exceed the logical-row cap at this width")
	}
	roomy := types.BoundingBox{Width: width, Height: 5200000}
	if got := DetectTableDensityIn(table, "table", roomy, ""); len(got) != 0 {
		t.Errorf("a table that fits its frame was blocked: %v", got[0].Message)
	}
	short := types.BoundingBox{Width: width, Height: 1500000}
	if got := DetectTableDensityIn(table, "table", short, ""); len(got) == 0 {
		t.Error("a table the frame cannot hold lost its density finding")
	}
	if got := DetectTableDensityIn(table, "table", types.BoundingBox{Width: width}, ""); len(got) == 0 {
		t.Error("with no frame height the static cap must still apply")
	}
}
