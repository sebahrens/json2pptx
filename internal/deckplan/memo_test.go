package deckplan

import (
	"strings"
	"testing"
)

const memoBrief = `# Memo: Depot automation programme — decision for the board (14 January)

From: Operations strategy team. To: COO, CFO.

## Why now
Harbourline fulfils orders from five depots. Cost per order line rose every year: FY22 EUR 0.84, FY23 EUR 0.89, FY24 EUR 0.97, FY25 EUR 1.06. The market benchmark is EUR 0.78.

## Performance by site (FY25)
| Depot | Lines (m) | Cost per line (EUR) |
|---|---|---|
| Rotterdam | 17.2 | 0.94 |
| Leipzig | 13.5 | 1.02 |
| Lyon | 10.9 | 1.08 |

## Options we assessed
1. **Continue as is, add labour.** No capex. Cost per line reaches EUR 1.15.
2. **Automate two sites, then scale.** Capex EUR 38m. Payback 3.4 years.
3. **Outsource to a 3PL.** No capex, exit costs EUR 9m.

## Recommendation
Option 2. It fixes the two worst sites first and is fundable inside the current facility.

## Economics (EUR m)
Labour savings 14.6; lower error handling 2.1; additional maintenance -4.3; depreciation -3.8. Net improvement to EBIT 8.6.

## Plan
- Q1 FY26: vendor selection and detailed design
- Q2-Q4 FY26: first site build and go-live (before the 1 October freeze)
- Q3 FY27: stage gate on scaling

## Main risks
- Go-live slips into peak season (likelihood medium, impact high): hard freeze date.
- Vendor delay (medium, medium): two shortlisted vendors.
- Workforce transition — 310 roles change (high likelihood, medium impact): works council engaged.

## What we ask the board to decide
1. Approve option 2 and release EUR 38m.
2. Mandate vendor selection by end of March.
`

func memoKinds(t *testing.T, brief string) ([]string, *DeckSpecPlan) {
	t.Helper()
	plan := BuildDeckSpecPlan(Params{Brief: brief, SlideBudget: 10})
	var kinds []string
	for _, s := range plan.DeckSpec.Slides {
		kinds = append(kinds, s["kind"].(string))
	}
	return kinds, plan
}

func TestMemoBriefIsReadBySection(t *testing.T) {
	kinds, plan := memoKinds(t, memoBrief)
	want := []string{"title", "executive_summary", "chart_insight", "table", "option_matrix", "bridge", "roadmap", "risk_heatmap", "next_steps"}
	if strings.Join(kinds, ",") != strings.Join(want, ",") {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}
	slides := plan.DeckSpec.Slides
	if title := plan.DeckSpec.Meta["title"]; title != "Depot automation programme" {
		t.Errorf("deck title = %q; markdown markers and the Memo: tag are not part of it", title)
	}
	if strings.Contains(slides[0]["title"].(string), "#") {
		t.Errorf("cover title %q carries a markdown marker", slides[0]["title"])
	}

	chart := slides[2]["chart"].(map[string]any)
	data := chart["data"].(map[string]any)
	if cats := data["categories"].([]any); len(cats) != 4 || cats[0] != "FY22" {
		t.Errorf("the FY22-FY25 series is a chart seed, got categories %v", cats)
	}

	if headers := slides[3]["headers"].([]any); len(headers) != 3 || headers[0] != "Depot" {
		t.Errorf("table headers = %v", headers)
	}
	if rows := slides[3]["rows"].([]any); len(rows) != 3 {
		t.Errorf("table rows = %d, want 3", len(rows))
	}

	options := slides[4]["options"].([]any)
	if len(options) != 3 || options[1].(map[string]any)["name"] != "Automate two sites, then scale" {
		t.Errorf("options = %v", options)
	}
	if slides[4]["recommended"] != "Automate two sites, then scale" {
		t.Errorf("recommended = %v, want the option the Recommendation section names", slides[4]["recommended"])
	}

	cols := slides[5]["columns"].([]any)
	if last := cols[len(cols)-1].(map[string]any); last["type"] != "total" || last["value"] != 8.6 {
		t.Errorf("bridge total = %v", last)
	}

	phases := slides[6]["phases"].([]any)
	if len(phases) != 3 || phases[0].(map[string]any)["date_label"] != "Q1 FY26" {
		t.Errorf("phases = %v", phases)
	}

	risks := slides[7]["items"].([]any)
	if len(risks) != 3 {
		t.Fatalf("risks = %v", risks)
	}
	if r := risks[2].(map[string]any); r["name"] != "Workforce transition" || r["likelihood"] != "high" || r["impact"] != "medium" {
		t.Errorf("risk 3 = %v", r)
	}

	if decisions := slides[8]["decisions"].([]any); len(decisions) != 2 {
		t.Errorf("decisions = %v", decisions)
	}

	// Nothing the memo says is dropped into a pile of fragments.
	if len(plan.UnplacedFacts) != 0 {
		t.Errorf("unplaced facts = %v", plan.UnplacedFacts)
	}
	for _, s := range plan.DeckSpec.Slides {
		if s["kind"] == "kpi_snapshot" || s["kind"] == "decision" {
			t.Errorf("a %s slide came from keyword matching, not from the memo's sections", s["kind"])
		}
	}
}

func TestBriefWithoutMemoSectionsIsNotAMemo(t *testing.T) {
	for name, brief := range map[string]string{
		"plain prose":      "Pitch our Series B to investors: market EUR 4bn, 3 customers, ask EUR 10m.",
		"one heading":      "# Notes\n\n## Only section\nCost rose FY22 EUR 1, FY23 EUR 2, FY24 EUR 3.",
		"title and bullet": "# Pitch\n- problem\n- solution\n- ask",
	} {
		if parseMemo(brief) != nil {
			t.Errorf("%s: read as a memo", name)
		}
	}
}

func TestMemoRiskRatings(t *testing.T) {
	cases := map[string][3]string{
		"Slip (likelihood medium, impact high): fallback": {"Slip", "medium", "high"},
		"Delay (medium, low): clauses":                    {"Delay", "medium", "low"},
		"Churn (high likelihood, medium impact): works":   {"Churn", "high", "medium"},
		"Loss (impact high, probability low)":             {"Loss", "low", "high"},
	}
	for item, want := range cases {
		items, _ := memoRiskItems([]string{item})
		if len(items) != 1 {
			t.Errorf("%q: no risk read", item)
			continue
		}
		got := items[0].(map[string]any)
		if got["name"] != want[0] || got["likelihood"] != want[1] || got["impact"] != want[2] {
			t.Errorf("%q = %v, want %v", item, got, want)
		}
	}
	if items, _ := memoRiskItems([]string{"Vendor delay: two shortlisted vendors", "Slip (soon)"}); len(items) != 0 {
		t.Errorf("an item with no ratings is a risk: %v", items)
	}
}

func TestMemoSeriesNeedsThreePeriods(t *testing.T) {
	if sd := memoSeries("Cost rose from FY22 EUR 0.84 to FY25 EUR 1.06."); sd != nil {
		t.Errorf("two periods are a comparison, not a series: %+v", sd)
	}
	if sd := memoSeries("Volumes grew: 2022 41m, 2023 47m, 2024 52m."); sd == nil || len(sd.categories) != 3 {
		t.Errorf("year series not read: %+v", sd)
	}
}
