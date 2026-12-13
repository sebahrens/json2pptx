package pipeline

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-ltphp: density_exceeded and table_rows_truncated about one
// table name the same split row, and that row is one repair_slide can apply and
// that leaves every page inside both limits (12 against 13 before).
func TestTableFindingsAgreeOnTheSplitRow(t *testing.T) {
	const n = 25
	table := makeDensityTable(n, 3)
	density := DetectTableDensity(table, "/slides/4/content/0")
	if len(density) != 1 {
		t.Fatalf("expected one density finding, got %v", density)
	}
	densityRow, _ := density[0].Fix.Params["row"].(int)

	rows := make([][]types.TableCell, n)
	for i := range rows {
		rows[i] = []types.TableCell{{Content: "x"}, {Content: "y"}, {Content: "z"}}
	}
	var trunc *patterns.FitFinding
	for _, f := range generator.DetectTablePreflight(generator.TablePreflightInput{
		Path:    "/slides/4/content/0",
		Headers: []string{"A", "B", "C"},
		Rows:    rows,
		Bounds:  types.BoundingBox{Width: 9144000, Height: 4200000},
	}) {
		if f.Code == patterns.ErrCodeTableRowsTruncated {
			f := f
			trunc = &f
		}
	}
	if trunc == nil {
		t.Fatal("expected a table_rows_truncated finding")
	}
	for _, key := range []string{"row", "split_at_row"} {
		if got, _ := trunc.Fix.Params[key].(int); got != densityRow {
			t.Errorf("table_rows_truncated %s = %v, density_exceeded row = %d: they must agree", key, trunc.Fix.Params[key], densityRow)
		}
	}
	if densityRow <= 0 || densityRow > jsonschema.TDRMaxRows-1 {
		t.Errorf("split row %d leaves a page over the %d-row ceiling (header included)", densityRow, jsonschema.TDRMaxRows)
	}
}
