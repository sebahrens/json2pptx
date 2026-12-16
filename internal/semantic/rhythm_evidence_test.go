package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// go-slide-creator-3o5om: a dense run of evidence exhibits is one argument; the
// advice is to lighten them, never to insert a break or reorder the sequence.
func TestRhythmDensityKeepsAnEvidenceSequence(t *testing.T) {
	big := func(title string) SlideSpec {
		cols := []any{"A", "B", "C", "D", "E"}
		row := []any{"1", "2", "3", "4", "5"}
		return SlideSpec{Kind: KindTable, Body: map[string]any{"title": title, "columns": cols, "rows": []any{row, row, row, row, row}}}
	}
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{
		kpiSlide(), big("Revenue"), big("Margin"), big("Cash"), kpiSlide(),
	}}
	ir := Normalize(spec)
	var got *RhythmWarning
	for _, w := range ir.RhythmWarnings() {
		if w.Code == string(diagnostics.CodeSemanticRhythmDensity) {
			w := w
			got = &w
		}
	}
	if got == nil {
		t.Fatalf("expected a density warning, got %+v", ir.RhythmWarnings())
	}
	if got.InsertBefore != "" || !strings.Contains(got.Message, "keep their order") {
		t.Errorf("an evidence run must not be told to break: %+v", got)
	}
}
