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

// A long label ("Executive Risk Committee") no longer holds the strip's labels
// at the small default: they take the larger step on two lines, wrapped at word
// boundaries (go-slide-creator-2wl9u).
func TestNumberedStepStripChevronLongLabelsWrapAtWordsAndStayLarge(t *testing.T) {
	p, _ := Default().Get("numbered-step-strip")
	v := &NumberedStepStripValues{Style: "chevron", Steps: []NumberedStepStripStep{
		{Label: "Risk owner", Body: "Told the same day that a risk is outside appetite."},
		{Label: "Executive Risk Governance Committee", Body: "Within the week, for risks above divisional authority."},
		{Label: "Board Risk Committee", Body: "At its next meeting, or sooner if the chair asks."},
	}}
	grid := mustExpand(t, p, fillCtx(4300000), v, nil)
	for i, cell := range grid.Rows[0].Cells {
		var text struct {
			Paragraphs []struct {
				Size float64 `json:"size"`
			} `json:"paragraphs"`
		}
		if err := json.Unmarshal(cell.Shape.Text, &text); err != nil {
			t.Fatalf("label text: %v", err)
		}
		if got := text.Paragraphs[1].Size; got < 13 {
			t.Errorf("label %d at %.0fpt, want at least 13: long labels wrap instead of shrinking", i, got)
		}
	}
}
