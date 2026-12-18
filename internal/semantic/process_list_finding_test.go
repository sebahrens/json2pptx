package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// go-slide-creator-y6wo8: three or four described steps whose descriptions are
// too long for arrow steps degrade to numbered rows, and validate says so.
func TestProcessDegradedToListRaisesFinding(t *testing.T) {
	long := strings.Repeat("a description well past ninety characters ", 3)
	steps := []any{
		map[string]any{"label": "Identify", "description": long},
		map[string]any{"label": "Assess", "description": long},
		map[string]any{"label": "Respond", "description": long},
	}
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{{Kind: KindProcess, Body: map[string]any{"title": "Risks move through one cycle", "steps": steps}}}}
	_, result, err := Compile(spec, CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range result.Diagnostics {
		if d.Code == string(diagnostics.CodeSemanticLayoutRoute) && d.Details["shape"] == "numbered rows" {
			if !strings.Contains(d.Message, "90 characters") {
				t.Errorf("finding does not say what restores the arrows: %s", d.Message)
			}
			return
		}
	}
	t.Fatalf("no finding for a flow drawn as numbered rows: %+v", result.Diagnostics)
}
