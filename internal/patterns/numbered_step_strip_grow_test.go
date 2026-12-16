package patterns

import (
	"encoding/json"
	"testing"
)

// A sparse chevron strip takes its descriptions above the 14pt step when the
// room allows, independently of the label step (go-slide-creator-m273o).
func TestNumberedStepStripChevronDescriptionsGrowBeyondTheBodyStep(t *testing.T) {
	p, _ := Default().Get("numbered-step-strip")
	v := &NumberedStepStripValues{Style: "chevron", Steps: []NumberedStepStripStep{
		{Label: "Risk owner", Body: "Same day."},
		{Label: "Executive Risk Committee", Body: "Within the week."},
		{Label: "Board Risk Committee", Body: "Next meeting, or sooner if the chair asks."},
	}}
	grid := mustExpand(t, p, fillCtx(4300000), v, nil)
	if len(grid.Rows) != 2 {
		t.Fatalf("want chevron row + detail row, got %d rows", len(grid.Rows))
	}
	for i, cell := range grid.Rows[1].Cells {
		var text struct {
			Paragraphs []struct {
				Size float64 `json:"size"`
			} `json:"paragraphs"`
		}
		if err := json.Unmarshal(cell.Shape.Text, &text); err != nil {
			t.Fatalf("desc text: %v", err)
		}
		if got := text.Paragraphs[0].Size; got < 14 {
			t.Errorf("description %d at %.0fpt, want at least 14 in an empty strip", i, got)
		}
	}
}
