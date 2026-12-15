package semantic

import (
	"testing"
)

func exhibitKind(t *testing.T, slide SlideSpec) string {
	t.Helper()
	ds := exhibitFindings(t, slide, StrictnessWarn)
	if len(ds) != 1 {
		return ""
	}
	value, _ := ds[0].Fix.Params["value"].(map[string]any)
	k, _ := value["kind"].(string)
	return k
}

// go-slide-creator-rzdmr: the round-two decks' tables and lists now get their
// exhibit offered with a patch that validates.
func TestExhibitUpgradeRoundTwoShapes(t *testing.T) {
	cases := []struct {
		name  string
		slide SlideSpec
		kind  string
	}{
		{"risk table with long names and mitigations", tableSlide("Five risks; the workforce transition is the most likely",
			[]any{"Risk", "Likelihood", "Impact", "Mitigation"},
			row("Go-live slips into peak season", "Medium", "High", "Hard freeze 1 October"),
			row("Workforce transition: 310 roles change, 140 removed", "High", "Medium", "Works council engaged"),
			row("Integration with warehouse management system", "Medium", "High", "Test environment funded")), "risk_heatmap"},
		{"financial table by year", tableSlide("Revenue grows from EUR 4.2m to EUR 26.0m",
			[]any{"Year", "Revenue", "EBIT"},
			row("2027", "4.2", "-2.3"), row("2028", "11.8", "0.1"), row("2029", "19.5", "2.7"), row("2030", "26.0", "4.9")), "chart_insight"},
		{"bullet raci", SlideSpec{Kind: KindPillars, Body: map[string]any{"title": "Who does what", "pillars": []any{
			map[string]any{"title": "Setting appetite", "body": []any{"Board approves", "CRO proposes", "Business informed"}},
			map[string]any{"title": "Maintaining the register", "body": []any{"Risk owner accountable", "Risk lead responsible", "Second line consulted"}},
			map[string]any{"title": "Testing a control", "body": []any{"Control owner responsible", "Second line reviews", "Audit informed"}},
		}}}, "raci"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := exhibitKind(t, tc.slide); got != tc.kind {
				t.Fatalf("offered %q, want %q", got, tc.kind)
			}
		})
	}
	// A table of words, or one with a text column among the numbers, stays a table.
	text := tableSlide("Owners", []any{"Item", "Owner"}, row("a", "Ann"), row("b", "Bo"), row("c", "Cy"))
	if got := exhibitKind(t, text); got != "" {
		t.Errorf("a table of words was offered %q", got)
	}
}

// A deck is nudged, not nagged: at most three exhibit or split suggestions.
func TestSuggestionsAreCappedPerDeck(t *testing.T) {
	risk := func() SlideSpec {
		return tableSlide("Top risks", []any{"Risk", "Likelihood", "Impact"},
			row("Cyber attack", "High", "High"), row("Vendor outage", "Medium", "High"), row("Fraud", "Medium", "Low"))
	}
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{risk(), risk(), risk(), risk(), risk()}}
	n := 0
	for _, d := range Validate(spec, StrictnessWarn) {
		if d.Code == "SEMANTIC_EXHIBIT_AVAILABLE" {
			n++
		}
	}
	if n != suggestionsPerDeck {
		t.Errorf("%d exhibit suggestions on a five-table deck, want %d", n, suggestionsPerDeck)
	}
}

// go-slide-creator-kf2yy: the upgrade keeps the authored letters; a lone
// responsible role with no accountable one is not relabelled R/A.
func TestRACIUpgradeKeepsAuthoredLetters(t *testing.T) {
	scores := raciScores([]raciCell{{"Risk lead", "R"}, {"Second line", "C"}}, []string{"Risk lead", "Second line", "Audit"})
	want := []any{"R", "C", "-"}
	for i := range want {
		if scores[i] != want[i] {
			t.Fatalf("scores = %v, want %v", scores, want)
		}
	}
}
