package deckplan

import (
	"os"
	"strings"
	"testing"
)

// go-slide-creator-xmsqa / go-slide-creator-1284x: a one-clause statement stays
// one point, and responsibilities by activity are a raci matrix (or a table led
// by the activity), never a table cut in front of "accountable".
func TestMemoLeadsAndResponsibilitiesStayWhole(t *testing.T) {
	lead, rest := memoLeadSupport("The hiring manager gives feedback the day after an interview.", 52)
	if rest != "" || lead != "The hiring manager gives feedback the day after an interview" {
		t.Errorf("one-clause statement was cut: %q | %q", lead, rest)
	}
	b, err := os.ReadFile("../../tests/quality/journey/fixtures/numberless-process-handbook.md")
	if err != nil {
		t.Fatal(err)
	}
	_, plan := memoKinds(t, string(b))
	sawRACI := false
	for _, s := range plan.DeckSpec.Slides {
		switch s["kind"] {
		case "raci":
			sawRACI = true
			if acts, _ := s["activities"].([]any); len(acts) != 6 {
				t.Errorf("raci activities = %v", s["activities"])
			}
		case "executive_summary":
			points, _ := s["points"].([]any)
			for _, p := range points {
				if m, ok := p.(map[string]any); ok && strings.HasSuffix(m["lead"].(string), " an") {
					t.Errorf("lead cut mid-phrase: %v", m)
				}
			}
		case "table":
			if h, _ := s["headers"].([]any); len(h) > 0 && h[0] == "Who" {
				t.Errorf("responsibilities drafted as a Who table: %v", s["rows"])
			}
		}
	}
	if !sawRACI {
		t.Error("responsibilities by activity were not planned as raci")
	}
	rb, err := os.ReadFile("../../tests/quality/journey/fixtures/numberless-risk-framework.md")
	if err != nil {
		t.Fatal(err)
	}
	_, plan = memoKinds(t, string(rb))
	for _, s := range plan.DeckSpec.Slides {
		if rows, _ := s["rows"].([]any); s["kind"] == "table" && len(rows) > 0 {
			if first, _ := rows[0].([]any); len(first) == 2 && strings.HasPrefix(first[1].(string), "approves") {
				t.Errorf("row cut in front of the verb: %v", first)
			}
		}
	}
}
