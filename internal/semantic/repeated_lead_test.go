package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func TestRepeatedLeadOnTheNextSlideIsFlagged(t *testing.T) {
	lead := "Margin recovers to 31% once the Northgate depot closes in March"
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{
		{Kind: KindExecutiveSummary, Body: map[string]any{"title": "Summary of the year", "takeaway": lead, "points": []any{"a", "b", "c"}}},
		{Kind: KindPlainList, Body: map[string]any{"title": lead, "items": []any{"x", "y"}}},
	}}
	var got string
	for _, d := range Validate(spec, StrictnessWarn) {
		if d.Code == string(diagnostics.CodeSemanticDuplicateCallout) && strings.Contains(d.Message, "previous slide's lead") {
			got = d.Path
		}
	}
	if got != "slides[1].title" {
		t.Errorf("repeat path = %q, want slides[1].title", got)
	}
}
