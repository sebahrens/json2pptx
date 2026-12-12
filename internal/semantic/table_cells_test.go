package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// go-slide-creator-lz9rz: a key a table cell object cannot carry is reported
// at its path instead of being dropped silently.
func TestTableCellUnknownKeyIsReported(t *testing.T) {
	body := map[string]any{"title": "Sites", "headers": []any{"Site", "Score"}, "highlight_rows": []any{"Nowhere"},
		"rows": []any{[]any{"Lyon", map[string]any{"content": "9", "bold": true, "colour": "red", "emphasis": "great"}}}}
	spec := &DeckSpec{Meta: DeckMeta{Title: "Sites", Template: "midnight-blue"}, Slides: []SlideSpec{{Kind: KindTable, Body: body}}}
	var unknown, emphasis, unresolved bool
	for _, d := range Validate(spec, StrictnessStrict) {
		switch {
		case d.Code == diagnostics.CodeSemanticUnknownField && d.Path == "slides[0].rows[0][1].colour":
			unknown = true
		case d.Path == "slides[0].rows[0][1].emphasis":
			emphasis = true
		case d.Code == diagnostics.CodeSemanticReferenceUnresolved && d.Path == "slides[0].highlight_rows":
			unresolved = true
		case d.Path == "slides[0].rows[0][1].bold":
			t.Errorf("bold is a cell key, got %v", d)
		}
	}
	if !unknown || !emphasis || !unresolved {
		t.Errorf("unknown=%v emphasis=%v unresolved=%v, want all reported", unknown, emphasis, unresolved)
	}
}
