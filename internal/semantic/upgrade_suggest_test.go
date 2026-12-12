package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func exhibitFindings(t *testing.T, slide SlideSpec, strict Strictness) []diagnostics.Diagnostic {
	t.Helper()
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{slide}}
	var out []diagnostics.Diagnostic
	for _, d := range Validate(spec, strict) {
		if d.Code == string(diagnostics.CodeSemanticExhibitAvailable) {
			out = append(out, d)
		}
	}
	return out
}

func tableSlide(title string, headers []any, rows ...[]any) SlideSpec {
	r := make([]any, len(rows))
	for i, row := range rows {
		r[i] = row
	}
	return SlideSpec{Kind: KindTable, Body: map[string]any{"title": title, "headers": headers, "rows": r}}
}

func row(cells ...any) []any { return cells }

func TestExhibitUpgradeFires(t *testing.T) {
	cases := []struct {
		name  string
		slide SlideSpec
		kind  string
	}{
		{"raci", tableSlide("Who does what",
			[]any{"Activity", "Sponsor", "Lead", "Team"},
			row("Agree scope", "A", "R", "C"), row("Approve case", "A", "R", "I"), row("Deliver pilot", "I", "A", "R")), "raci"},
		{"risk_heatmap", tableSlide("Top risks",
			[]any{"Risk", "Likelihood", "Impact"},
			row("Cyber attack", "High", "High"), row("Vendor outage", "Medium", "High"), row("Fraud", "Medium", "Low")), "risk_heatmap"},
		{"org", tableSlide("Governance",
			[]any{"Body", "Remit", "Reports to"},
			row("Board", "Oversight", ""), row("Steering group", "Decisions", "Board"), row("Design authority", "Architecture", "Steering group")), "org"},
		{"spectrum", tableSlide("Where decisions sit",
			[]any{"Stage", "Centralised ↔ Distributed"},
			row("Today", "25"), row("Target", "75%")), "spectrum"},
		{"issue_tree_table", tableSlide("Why is delivery late?",
			[]any{"Question", "Sub-question"},
			row("Is demand higher?", "Did volumes grow?"), row("", "Did mix change?"), row("Is capacity lower?", "Did attrition rise?")), "issue_tree"},
		{"issue_tree_list", SlideSpec{Kind: KindExecutiveSummary, Body: map[string]any{
			"title":  "Where is the gap?",
			"points": []any{"Why is delivery late?", "Did volumes grow?", "Did attrition rise?"}}}, "issue_tree"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, strict := range []Strictness{StrictnessWarn, StrictnessStrict} {
				ds := exhibitFindings(t, tc.slide, strict)
				if len(ds) != 1 {
					t.Fatalf("strict=%s: want 1 finding, got %d", strict, len(ds))
				}
				d := ds[0]
				if d.Severity != diagnostics.SeverityInfo {
					t.Errorf("severity %q, want info (never blocking)", d.Severity)
				}
				if d.Fix == nil || d.Fix.Kind != "provide_value" {
					t.Fatalf("fix = %+v", d.Fix)
				}
				value, _ := d.Fix.Params["value"].(map[string]any)
				if value["kind"] != tc.kind || d.Details["kind"] != tc.kind {
					t.Errorf("kind = %v / %v, want %s", value["kind"], d.Details["kind"], tc.kind)
				}
				// The patch is a usable slide: it validates with no findings above info.
				patch := SlideSpec{Kind: SlideKind(tc.kind), Body: map[string]any{}}
				for k, v := range value {
					if k != "kind" {
						patch.Body[k] = v
					}
				}
				for _, pd := range Validate(&DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{patch}}, StrictnessWarn) {
					if pd.Severity != diagnostics.SeverityInfo {
						t.Errorf("patch finding %s %s: %s", pd.Severity, pd.Code, pd.Message)
					}
				}
			}
			if ds := exhibitFindings(t, tc.slide, StrictnessOff); len(ds) != 0 {
				t.Errorf("strictness off must stay silent, got %d", len(ds))
			}
		})
	}
}

func TestExhibitUpgradeSilentOnOrdinaryTables(t *testing.T) {
	cases := map[string]SlideSpec{
		"vendors": tableSlide("Vendors",
			[]any{"Vendor", "Price", "Term"},
			row("Acme", "100", "3 years"), row("Globex", "120", "5 years"), row("Initech", "90", "2 years")),
		"cost series": tableSlide("Cost by year",
			[]any{"Year", "Cost"},
			row("FY22", "1.2"), row("FY23", "1.4"), row("FY24", "1.7")),
		"letters but prose": tableSlide("Notes",
			[]any{"Item", "Owner", "Status"},
			row("Scope", "Ann", "R"), row("Budget", "Bob", "A"), row("Plan", "Cy", "C")),
		"raci with prose cell": tableSlide("Who does what",
			[]any{"Activity", "Sponsor", "Lead"},
			row("Agree scope", "A", "R"), row("Approve case", "A", "see note"), row("Deliver pilot", "I", "A")),
		"risk columns but no name": tableSlide("Scores",
			[]any{"Likelihood", "Impact"},
			row("high", "high"), row("low", "low"), row("medium", "low")),
		"risk ratings off the grid": tableSlide("Risks",
			[]any{"Risk", "Likelihood", "Impact"},
			row("A", "sometimes", "big"), row("B", "often", "small"), row("C", "rarely", "huge")),
		"reports to two roots": tableSlide("Governance",
			[]any{"Name", "Reports to"},
			row("Ann", ""), row("Bob", ""), row("Cy", "Ann")),
		"reports to unknown": tableSlide("Governance",
			[]any{"Name", "Reports to"},
			row("Ann", ""), row("Bob", "Ann"), row("Cy", "Nobody")),
		"poles but non numeric": tableSlide("Where",
			[]any{"Stage", "Centralised ↔ Distributed"},
			row("Today", "mostly central"), row("Target", "mostly local")),
		"poles out of range": tableSlide("Where",
			[]any{"Stage", "Centralised ↔ Distributed"},
			row("Today", "250"), row("Target", "75")),
		"question title but plain columns": tableSlide("Why is delivery late?",
			[]any{"Factor", "Evidence"},
			row("Demand", "Volumes up"), row("Capacity", "Attrition up")),
		"sub columns but statement title": tableSlide("Delivery drivers",
			[]any{"Question", "Sub-question"},
			row("Is demand higher?", "Did volumes grow?"), row("Is capacity lower?", "Did attrition rise?")),
		"short grid": tableSlide("Who does what",
			[]any{"Activity", "Sponsor", "Lead"},
			row("Agree scope", "A", "R"), row("Approve case", "A", "I")),
		"list with one question": {Kind: KindExecutiveSummary, Body: map[string]any{
			"title": "Summary", "points": []any{"Why is delivery late?", "Volumes grew", "Attrition rose"}}},
		"list of statements": {Kind: KindExecutiveSummary, Body: map[string]any{
			"title": "Summary", "points": []any{"Revenue grew", "Costs fell", "Margin rose"}}},
	}
	for name, slide := range cases {
		t.Run(name, func(t *testing.T) {
			if ds := exhibitFindings(t, slide, StrictnessWarn); len(ds) != 0 {
				t.Errorf("fired on an ordinary slide: %s", ds[0].Message)
			}
		})
	}
}
