package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-gprh9: a table whose type is enlarged to the column budget
// is not reported as table_font_scaled (which describes a reduction).
func TestDetectTablePreflight_EnlargedFontIsNotReported(t *testing.T) {
	for _, cols := range []int{5, 6} {
		headers := make([]string, cols)
		row := make([]types.TableCell, cols)
		for i := range headers {
			headers[i] = "H"
			row[i] = types.TableCell{Content: "x"}
		}
		findings := DetectTablePreflight(TablePreflightInput{
			Path:    "/slides/0/content/0",
			Headers: headers,
			Rows:    [][]types.TableCell{row},
			Bounds:  types.BoundingBox{Width: 9144000, Height: 4000000},
		})
		for _, f := range findings {
			if f.Code == patterns.ErrCodeTableFontScaled && f.Fix != nil && f.Fix.Params["reason"] == "columns" {
				t.Errorf("%d columns: %s", cols, f.Message)
			}
		}
	}
}
