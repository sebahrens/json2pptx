package deckplan

import (
	"encoding/json"
	"strings"
	"testing"
)

const numberedAsksBrief = "Hiring process deck for the process forum, December 2026. " +
	"Six stages: Request (manager describes the role), Approve (finance confirms budget), Attract (recruiter publishes the role), " +
	"Select (interviews and references), Offer (recruiter makes the offer), Onboard (equipment and access ready). " +
	"Standards we commit to: every candidate hears from us after every stage; no more than three interviews. " +
	"Asks of the forum: 1 adopt the six-stage process as the standard; 2 confirm the recruiter as owner of the candidate experience; 3 retire the local variants."

func draftSlides(plan *DeckSpecPlan) []map[string]any {
	out := append([]map[string]any{}, plan.DeckSpec.Slides...)
	if st := plan.DeckSpec.Structure; st != nil {
		out = append(out, st.Cover)
		for _, sec := range st.Sections {
			out = append(out, sec.Slides...)
		}
		if st.Closing != nil {
			out = append(out, st.Closing)
		}
	}
	return out
}

// The ordinals of a numbered list are not figures: they must not become the
// values of a KPI slide (go-slide-creator-k6g7p).
func TestNumberedAsksAreNotKPIValues(t *testing.T) {
	plan := BuildDeckSpecPlan(Params{Brief: numberedAsksBrief, SlideBudget: 10})
	for _, s := range draftSlides(plan) {
		if s["kind"] != "kpi_snapshot" {
			continue
		}
		raw, _ := json.Marshal(s["kpis"])
		t.Errorf("a kpi_snapshot was drafted from a numbered list of asks: %s", raw)
	}
	facts := extractBriefFacts(numberedAsksBrief)
	for _, f := range facts {
		if f.numeric && strings.Contains(f.text, "adopt the six-stage") {
			t.Errorf("an enumerated ask is a metric: %+v", f)
		}
		if strings.HasPrefix(strings.TrimSpace(f.text), "2 ") || strings.Contains(f.text, ": 1 adopt") {
			t.Errorf("the list ordinal was kept in the fact: %q", f.text)
		}
	}
	// A count that is a figure stays one.
	for _, f := range extractBriefFacts("Fleet review. We run 14 depots and 1200 people serve them.") {
		if strings.Contains(f.text, "14 depots") && !f.numeric {
			t.Errorf("a count lost its quantity: %+v", f)
		}
	}
}

// The draft carries no placeholder in a title, the deck title, the date or the
// cover subtitle: each is the brief's own words, or left out.
func TestDraftHasNoPlaceholderTitlesOrDate(t *testing.T) {
	for _, brief := range []string{numberedAsksBrief, "Board update on SMB churn. Churn rose to 4.2%."} {
		plan := BuildDeckSpecPlan(Params{Brief: brief, SlideBudget: 8, Audience: "the board"})
		raw, _ := json.Marshal(plan.DeckSpec)
		for _, key := range []string{`"title":"__FILL__"`, `"date":"__FILL__"`, `"subtitle":"__FILL__"`} {
			if strings.Contains(string(raw), key) {
				t.Errorf("draft still carries %s: %s", key, raw)
			}
		}
	}
	plan := BuildDeckSpecPlan(Params{Brief: numberedAsksBrief, SlideBudget: 8})
	if got := plan.DeckSpec.Meta["date"]; got != "December 2026" {
		t.Errorf("meta.date = %v, want the date the brief names", got)
	}
	plan = BuildDeckSpecPlan(Params{Brief: "Board update on SMB churn. Churn rose to 4.2%.", SlideBudget: 6})
	if _, ok := plan.DeckSpec.Meta["date"]; ok {
		t.Errorf("meta.date = %v for a brief that names no date; the key should be left out", plan.DeckSpec.Meta["date"])
	}
}

// A deck of six or more slides keeps its executive summary slot even when the
// brief names more slides than the budget holds: validate reports
// NO_EXECUTIVE_SUMMARY as blocking.
func TestExecutiveSummarySurvivesNamedSlides(t *testing.T) {
	plan := BuildDeckSpecPlan(Params{Brief: numberedAsksBrief, SlideBudget: 6})
	found := false
	for _, s := range draftSlides(plan) {
		if s["kind"] == "executive_summary" {
			found = true
		}
	}
	if !found {
		t.Errorf("no executive summary in a %d-slide draft: %+v", len(draftSlides(plan)), plan.Budget)
	}
}

func TestHeadPhraseCutsAtAWholeWord(t *testing.T) {
	long := "Quarterly business review of the consolidated European industrial fasteners distribution portfolio for the investment committee"
	got := headPhrase(long, 80)
	if len([]rune(got)) > 80 || !strings.HasPrefix(long, got) || strings.HasSuffix(got, " of") || strings.HasSuffix(got, " the") {
		t.Errorf("headPhrase = %q", got)
	}
	if got := headPhrase("Board update on SMB churn", 80); got != "Board update on SMB churn" {
		t.Errorf("a short clause is kept whole, got %q", got)
	}
}
