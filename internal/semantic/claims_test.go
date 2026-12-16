package semantic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func claimFindings(t *testing.T, yaml string) []diagnostics.Diagnostic {
	t.Helper()
	var out []diagnostics.Diagnostic
	for _, d := range Check("claims.yaml", []byte(yaml), StrictnessWarn) {
		if d.Code == string(diagnostics.CodeSemanticClaimMismatch) {
			out = append(out, d)
		}
	}
	return out
}

const claimChartDeck = `
slides:
  - kind: chart_insight
    title: %TITLE%
    insight: %INSIGHT%
    chart:
      type: bar_chart
      title: Quarterly revenue ($M)
      data:
        categories: ["Q3", "Q4", "Q1", "Q2"]
        series:
          - name: Quarterly revenue
            values: [8.5, 9.4, 10.2, 12.0]
`

func chartDeck(title, insight string) string {
	return strings.NewReplacer("%TITLE%", title, "%INSIGHT%", insight).Replace(claimChartDeck)
}

func TestClaimChartChangeMismatch(t *testing.T) {
	// 8.5 -> 12.0 is +41%; +18% matches 10.2 -> 12.0 (17.6%).
	if got := claimFindings(t, chartDeck("Quarterly revenue rose 41% in four quarters", "The Q2 step-up was +18% on Q1")); len(got) != 0 {
		t.Fatalf("agreeing claims flagged: %v", got)
	}
	got := claimFindings(t, chartDeck("Quarterly revenue rose 55% in four quarters", "The Q2 step-up was +18% on Q1"))
	if len(got) != 1 {
		t.Fatalf("want one finding, got %v", got)
	}
	d := got[0]
	if d.Path != "slides[0].title" || d.Severity != diagnostics.SeverityInfo {
		t.Errorf("path/severity = %s %s", d.Path, d.Severity)
	}
	if !strings.Contains(d.Details["evidence_path"].(string), "slides[0].chart.data.series[0].values") {
		t.Errorf("evidence_path = %v", d.Details["evidence_path"])
	}
	if d.Details["claim"] != "55%" || d.Details["scope"] != "slide" {
		t.Errorf("details = %v", d.Details)
	}
}

func TestClaimWrongDirection(t *testing.T) {
	if got := claimFindings(t, chartDeck("Quarterly revenue fell 41% in four quarters", "Revenue is up")); len(got) != 1 {
		t.Fatalf("a fall stated over a rise must be flagged, got %v", got)
	}
}

func TestClaimKPITileMismatch(t *testing.T) {
	deck := func(title string) string {
		return `
slides:
  - kind: kpi_snapshot
    title: ` + title + `
    kpis:
      - { value: "42%", label: "Net revenue retention" }
      - { value: "$48M", label: "ARR" }
`
	}
	if got := claimFindings(t, deck("Net revenue retention reached 42% this year")); len(got) != 0 {
		t.Fatalf("agreeing figure flagged: %v", got)
	}
	if got := claimFindings(t, deck("Net revenue retention reached 42.4% this year")); len(got) != 0 {
		t.Fatalf("rounding flagged: %v", got)
	}
	got := claimFindings(t, deck("Net revenue retention reached 40% this year"))
	if len(got) != 1 || got[0].Details["evidence_value"] != "42%" {
		t.Fatalf("want the 42%% tile named, got %v", got)
	}
}

func TestClaimDeckWideTile(t *testing.T) {
	spec := `
slides:
  - kind: kpi_snapshot
    title: The numbers
    kpis:
      - { value: "14%", label: "Battery attach rate" }
      - { value: "61", label: "NPS" }
  - kind: plain_list
    title: Our battery attach rate is 12% and rising
    points: [one, two]
`
	got := claimFindings(t, spec)
	if len(got) != 1 || got[0].Details["scope"] != "deck" || got[0].Path != "slides[1].title" {
		t.Fatalf("want a deck-wide finding on slide 1, got %v", got)
	}
}

func TestClaimGuards(t *testing.T) {
	// Years, counts, page numbers, ranges and figures naming nothing shown.
	for _, title := range []string{
		"By 2030 the market reaches 3 segments across 12 sites",
		"Page 7: the plan takes 5-10% of budget",
		"A 6% share matters",
	} {
		if got := claimFindings(t, chartDeck(title, "Revenue grows")); len(got) != 0 {
			t.Errorf("%q flagged: %v", title, got)
		}
	}
	if figs := extractFigures("FY26 Q3 2030, 5 sites, 3 of 12, 5–10%"); len(figs) != 0 {
		t.Errorf("figures read from years, counts or a range: %+v", figs)
	}
}

func TestClaimOffWhenAdvisoriesAre(t *testing.T) {
	ds := Check("c.yaml", []byte(chartDeck("Quarterly revenue rose 55% in four quarters", "x")), StrictnessOff)
	for _, d := range ds {
		if d.Code == string(diagnostics.CodeSemanticClaimMismatch) {
			t.Fatalf("emitted under off: %v", d)
		}
	}
}

// TestBundledExamplesRaiseNoClaimMismatch: the shipped examples and playbooks
// are decks agents copy; none may carry a figure that contradicts its exhibit.
func TestBundledExamplesRaiseNoClaimMismatch(t *testing.T) {
	var files []string
	for _, pat := range []string{"*.yaml", filepath.Join("playbooks", "*.yaml")} {
		m, err := filepath.Glob(filepath.Join("..", "..", "examples", "semantic", pat))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	if len(files) < 5 {
		t.Fatalf("only %d example decks found", len(files))
	}
	for _, f := range files {
		if strings.Contains(filepath.Base(f), "invalid") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range Check(filepath.Base(f), data, StrictnessWarn) {
			if d.Code == string(diagnostics.CodeSemanticClaimMismatch) {
				t.Errorf("%s: %s %s", filepath.Base(f), d.Path, d.Message)
			}
		}
	}
}
