package shapegrid

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// Wave 19 rule, as Wave 20 applies it (go-slide-creator-1hdn1): type grows into
// the room a cell was given. Grown text settles onto a scale step, so the fit is
// measured at the sizes it is written at: a 14pt heading over 12pt detail that
// has room for 14 / 14 is not held at 14 / 12 because 16 / 14pt, a size that is
// never written, would not fit.
func TestGrownTextFitIsMeasuredAtTheSnappedSizes(t *testing.T) {
	text := `{"paragraphs":[{"content":"Heading","size":14,"bold":true},{"content":"Detail","size":12}]}`
	// 69pt less the 0.5 cm insets leaves room for 14 / 14pt (33.6pt of the 80%
	// share the policy allows) but not for 16.3 / 14pt, the unsnapped step.
	grow := func() float64 {
		grid := &Grid{
			Bounds:  pptx.RectEmu{CX: PtToEMU(800), CY: PtToEMU(69)},
			Columns: []float64{100}, TypeScale: "comfortable",
			Rows: []Row{{Cells: []Cell{{Shape: &ShapeSpec{Geometry: "rect", Text: json.RawMessage(text)}}}}},
		}
		resolved, err := Resolve(grid, pptx.NewShapeIDAllocator(nil))
		if err != nil {
			t.Fatal(err)
		}
		tb, err := ResolveTextInput(resolved.Cells[0].ShapeSpec.Text)
		if err != nil || len(tb.Paragraphs) < 2 {
			t.Fatalf("text = %v, %v", tb, err)
		}
		return float64(tb.Paragraphs[1].Runs[0].FontSize) / 100
	}
	if got := grow(); got != 14 {
		t.Errorf("detail grew to %gpt, want the 14pt step the cell has room for", got)
	}
}
