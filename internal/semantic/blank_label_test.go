package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// A whitespace-only label is an empty one: it used to pass the pattern schemas'
// minLength and draw an exhibit with no words (go-slide-creator-2yo9k).
func TestBlankLabelsAreRefusedLikeEmptyOnes(t *testing.T) {
	for _, kind := range []string{"pyramid", "raci"} {
		t.Run(kind, func(t *testing.T) {
			body := map[string]any{"title": "Three levels connect strategy to delivery", "tiers": []any{" ", " ", " "}}
			if kind == "raci" {
				body = map[string]any{
					"title": "Every activity has one accountable owner",
					"roles": []any{"  ", "  ", "  "},
					"activities": []any{
						map[string]any{"activity": "   ", "scores": []any{"R", "A", "C"}},
						map[string]any{"activity": "   ", "scores": []any{"R", "A", "C"}},
						map[string]any{"activity": "   ", "scores": []any{"R", "A", "C"}},
					},
				}
			}
			m := map[string]any{"kind": kind}
			for k, v := range body {
				m[k] = v
			}
			spec := buildSlideSpec("slides[0]", m, &Diagnostics{})
			if got := spec.Body["title"]; got == "" {
				t.Fatalf("a real title was blanked: %v", spec.Body)
			}
			if tiers, ok := spec.Body["tiers"].([]any); ok && tiers[0] != "" {
				t.Errorf("tiers[0] = %q, want it read as empty", tiers[0])
			}
			ds := Validate(&DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{spec}}, StrictnessWarn)
			if len(findingsWithCode(ds, diagnostics.CodeSemanticFieldType)) == 0 && len(findingsWithCode(ds, diagnostics.CodeSemanticRequired)) == 0 {
				t.Errorf("a blank-labelled %s slide drew no finding: %+v", kind, ds)
			}
		})
	}
}
