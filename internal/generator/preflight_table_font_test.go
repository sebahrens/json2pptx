package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The renderer measures a placeholder table in the placeholder or theme body
// font; the preflight measured in Calibri whatever the template used, so for a
// wider face it predicted fewer hidden rows than the render truncates
// (go-slide-creator-jb5nd).
func TestDetectTablePreflight_MeasuresInTheTemplateFont(t *testing.T) {
	headers := []string{"Initiative", "Commentary"}
	var rows [][]types.TableCell
	for i := 0; i < 14; i++ {
		rows = append(rows, []types.TableCell{
			{Content: "Programme " + strings.Repeat("x", i%3)},
			{Content: "Regional consolidation of shared services and vendor contracts, with the governance model that goes with them"},
		})
	}
	hidden := func(font string, height int64) int {
		for _, f := range DetectTablePreflight(TablePreflightInput{
			Path:        "/slides/0/content/0",
			Headers:     headers,
			Rows:        rows,
			Bounds:      types.BoundingBox{Width: 5000000, Height: height},
			DefaultSize: 1200,
			Font:        font,
		}) {
			if f.Code == patterns.ErrCodeTableRowsTruncated {
				return f.Fix.Params["hidden_rows"].(int)
			}
		}
		return 0
	}
	flipped := false
	for h := int64(1500000); h <= 6000000; h += 25000 {
		narrow, wide := hidden("Calibri", h), hidden("Courier New", h)
		if wide < narrow {
			t.Fatalf("height %d: Courier New hides %d rows, fewer than Calibri's %d", h, wide, narrow)
		}
		if wide > narrow {
			flipped = true
		}
		// An unset font measures as the engine default, Calibri.
		if got := hidden("", h); got != narrow {
			t.Errorf("height %d: empty Font hides %d rows, want the Calibri %d", h, got, narrow)
		}
	}
	if !flipped {
		t.Fatal("no height where a wide template font predicts more hidden rows than Calibri")
	}
}
