package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// go-slide-creator-3o5om: three small financial tables then their
// recommendation are one argument; the rhythm check must not call them a dense
// run to reorder, while large tables still count as dense.
func TestRhythmSparseTablesAreNotADenseRun(t *testing.T) {
	small := func(title string) SlideSpec {
		return SlideSpec{Kind: KindTable, Body: map[string]any{
			"title":   title,
			"columns": []any{"Item", "FY24", "FY25"},
			"rows":    []any{[]any{"Revenue", "10", "12"}, []any{"Cost", "6", "7"}, []any{"Margin", "4", "5"}},
		}}
	}
	big := func(title string) SlideSpec {
		row := []any{"a", "1", "2", "3", "4", "5"}
		return SlideSpec{Kind: KindTable, Body: map[string]any{
			"title":   title,
			"columns": []any{"A", "B", "C", "D", "E", "F"},
			"rows":    []any{row, row, row, row, row, row, row, row},
		}}
	}
	dense := func(slides ...SlideSpec) bool {
		ir := Normalize(&DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: slides})
		for _, w := range ir.RhythmWarnings() {
			if w.Code == string(diagnostics.CodeSemanticRhythmDensity) {
				return true
			}
		}
		return false
	}
	if dense(small("Forecast"), small("Cost base"), small("Bridge"), small("Plan")) {
		t.Error("four sparse tables in a row were reported as a dense run")
	}
	if !dense(big("Forecast"), big("Cost base"), big("Bridge")) {
		t.Error("three large tables in a row should still be reported as a dense run")
	}
}
