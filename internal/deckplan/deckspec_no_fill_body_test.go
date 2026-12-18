package deckplan

import (
	"encoding/json"
	"strings"
	"testing"
)

// k6g7p: a drafted exhibit slide's body fields (takeaway, insights) are drafted
// from the brief or omitted, never the __FILL__ placeholder.
func TestDeckSpecDraftBodyFieldsAreNeverPlaceholders(t *testing.T) {
	p := BuildDeckSpecPlan(Params{Brief: "Create 6 slides. Slides: title, executive summary, market chart, comparison of options, recommendation, next steps. Revenue is EUR 212m. EBITDA is EUR 31m. Margin is 14.6%."})
	raw, err := json.Marshal(p.DeckSpec)
	if err != nil {
		t.Fatal(err)
	}
	var draft struct {
		Slides []map[string]any `json:"slides"`
	}
	if err := json.Unmarshal(raw, &draft); err != nil {
		t.Fatal(err)
	}
	for i, s := range draft.Slides {
		for _, field := range []string{"takeaway", "insights"} {
			if v, ok := s[field]; ok && strings.Contains(string(mustJSON(t, v)), "__FILL__") {
				t.Errorf("slide %d (%v) carries a __FILL__ %s", i, s["kind"], field)
			}
		}
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
