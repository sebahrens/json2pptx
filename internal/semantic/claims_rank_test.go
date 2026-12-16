package semantic

import (
	"strings"
	"testing"
)

func TestClaimExecutiveSummaryPointsAreClaims(t *testing.T) {
	deck := func(point string) string {
		return `
slides:
  - kind: kpi_snapshot
    title: The numbers
    kpis:
      - { value: "42%", label: "Net revenue retention" }
      - { value: "$48M", label: "ARR" }
  - kind: executive_summary
    title: Summary
    points:
      - ` + point + `
      - Second point
      - Third point
`
	}
	if got := claimFindings(t, deck("Net revenue retention reached 42% this year")); len(got) != 0 {
		t.Fatalf("agreeing point flagged: %v", got)
	}
	got := claimFindings(t, deck("Net revenue retention reached 35% this year"))
	if len(got) != 1 || got[0].Path != "slides[1].points[0]" {
		t.Fatalf("want a finding on the summary point, got %v", got)
	}
}

func TestClaimBridgeAndOptionPayloadsAreEvidence(t *testing.T) {
	bridge := func(title string) string {
		return `
slides:
  - kind: bridge
    title: ` + title + `
    caption: EBITDA, EUR M
    unit: M
    columns:
      - { label: "EBITDA 2026", type: total, value: 46 }
      - { label: "Storage installs", type: delta, value: 19 }
      - { label: "Launch costs", type: delta, value: -6 }
      - { label: "EBITDA 2030", type: total, value: 59 }
`
	}
	if got := claimFindings(t, bridge("Storage installs add EUR 19M and EBITDA gains EUR 13M")); len(got) != 0 {
		t.Fatalf("agreeing bridge flagged: %v", got)
	}
	got := claimFindings(t, bridge("Storage installs add EUR 25M"))
	if len(got) != 1 || !strings.Contains(got[0].Details["evidence_path"].(string), "columns[1]") {
		t.Fatalf("want the storage column named, got %v", got)
	}
	opt := func(title string) string {
		return `
slides:
  - kind: option_matrix
    title: ` + title + `
    options:
      - { name: "B. Model plus interviews", detail: "EUR 320k, 4 weeks", scores: [3, 3] }
      - { name: "C. Survey", detail: "EUR 410k, 5 weeks", scores: [2, 2] }
    criteria: [Speed, Depth]
`
	}
	if got := claimFindings(t, opt("Model plus interviews costs EUR 320k")); len(got) != 0 {
		t.Fatalf("agreeing option flagged: %v", got)
	}
	if got := claimFindings(t, opt("Model plus interviews costs EUR 250k")); len(got) != 1 {
		t.Fatalf("want one finding on the option cost, got %v", got)
	}
}

func TestClaimRanking(t *testing.T) {
	deck := func(title string) string {
		return `
slides:
  - kind: chart_insight
    title: ` + title + `
    insight: x
    chart:
      type: bar_chart
      title: Cost per unit by site
      data:
        categories: [Alpha, Beta, Gamma, Delta]
        series:
          - name: Cost per unit
            values: [12, 30, 22, 30]
`
	}
	for _, ok := range []string{
		"Beta has the highest cost per unit",
		"Beta and Delta are the worst sites",
		"Alpha has the lowest cost",
		"Gamma is a site",
		"Beta has the highest growth in cost",
	} {
		if got := claimFindings(t, deck(ok)); len(got) != 0 {
			t.Errorf("%q flagged: %v", ok, got)
		}
	}
	got := claimFindings(t, deck("Alpha and Gamma are the worst sites on cost"))
	if len(got) != 1 || got[0].Details["unit"] != "ranking" {
		t.Fatalf("want the two-site ranking flagged, got %v", got)
	}
	if got := claimFindings(t, deck("Gamma has the highest cost per unit")); len(got) != 1 {
		t.Fatalf("highest flagged %d", len(got))
	}
	neutral := strings.ReplaceAll(deck("Alpha is the worst site"), "Cost per unit", "Widgets made")
	if got := claimFindings(t, neutral); len(got) != 0 {
		t.Errorf("unknown polarity flagged: %v", got)
	}
}
