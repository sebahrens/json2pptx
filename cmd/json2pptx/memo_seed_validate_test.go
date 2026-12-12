package main

import (
	"encoding/json"
	"os"
	"testing"
)

// go-slide-creator-h4kyd: the seeds plan_deck drafts for a conceptual memo are
// fields the kinds accept: with action titles filled in, the drafted deck
// validates with no blocking finding and no field-shape error.
func TestMemoPlanSeedsValidate(t *testing.T) {
	for _, name := range []string{"numberless-operating-model", "numberless-risk-framework", "numberless-process-handbook", "numberless-strategy-on-a-page"} {
		b, err := os.ReadFile("../../tests/quality/journey/fixtures/" + name + ".md")
		if err != nil {
			t.Fatal(err)
		}
		mc := newTestMC(t, withDeckHandles())
		var plan struct {
			DeckSpec map[string]any `json:"deck_spec"`
		}
		structuredInto(t, mustCall(t, mc.handlePlanDeck, map[string]any{"brief": string(b), "format": "deckspec"}).StructuredContent, &plan)
		slides, _ := plan.DeckSpec["slides"].([]any)
		for i, s := range slides {
			slide := s.(map[string]any)
			if slide["title"] == "__FILL__" {
				slide["title"] = "The framework gives each theme one accountable owner"
			}
			slides[i] = slide
		}
		meta, _ := plan.DeckSpec["meta"].(map[string]any)
		meta["template"] = "midnight-blue"
		spec, _ := json.Marshal(plan.DeckSpec)
		var out struct {
			Findings []struct {
				Code     string `json:"code"`
				Path     string `json:"path"`
				Message  string `json:"message"`
				Severity string `json:"severity"`
			} `json:"findings"`
		}
		structuredInto(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": string(spec), "template": "midnight-blue"}).StructuredContent, &out)
		for _, f := range out.Findings {
			if f.Code == "INPUT.SEMANTIC_FIELD_TYPE" || f.Code == "INPUT.SEMANTIC_UNKNOWN_FIELD" || f.Code == "INPUT.SEMANTIC_PATTERN_DEGRADED" {
				// A required field the memo has no content for (a big_statement's
				// statement, an option_matrix's criteria) is the author's to write.
				t.Errorf("%s: drafted seed drew %s at %s: %s", name, f.Code, f.Path, f.Message)
			}
		}
	}
}
