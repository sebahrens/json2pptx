package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// A headcount that sits in the chart's numeric range is not a value on the
// chart's scale: "target 28 FTE" gets no reference line (go-slide-creator-memk3).
func TestReferenceLineIgnoresACountOfSomethingElse(t *testing.T) {
	chart := SlideSpec{Kind: KindChartInsight, Body: map[string]any{
		"title": "Support cost per order line rose every year",
		"chart": map[string]any{"type": "bar", "data": map[string]any{
			"categories": []any{"FY22", "FY23", "FY24", "FY25"},
			"series":     []any{map[string]any{"name": "Headcount", "values": []any{21.0, 24.0, 26.0, 31.0}}},
		}},
		"insights": []any{map[string]any{"title": "Target 28 FTE", "description": "The plan holds the team at the target of 28 FTE."}},
	}}
	if got := referenceFindings(chart); len(got) != 0 {
		t.Fatalf("a headcount was read as a chart level: %+v", got)
	}
	unit := SlideSpec{Kind: KindChartInsight, Body: map[string]any{
		"title": "Cost per order line rose every year",
		"chart": map[string]any{"type": "bar", "data": map[string]any{
			"categories": []any{"FY22", "FY23", "FY24", "FY25"},
			"series":     []any{map[string]any{"name": "Cost", "values": []any{0.84, 0.89, 0.97, 1.06}}},
		}},
		"insights": []any{"Benchmark EUR 0.78 per line is the peer level."},
	}}
	if got := referenceFindings(unit); len(got) != 1 {
		t.Fatalf("a benchmark in the chart's unit still gets its line: %d findings", len(got))
	}
}

func TestClaimIsDerivedFromFactsAcceptsDifferencesAndSums(t *testing.T) {
	money := func(v float64) claimFact {
		return claimFact{claimFigure: claimFigure{value: v, unit: unitMoney}}
	}
	facts := []claimFact{money(410000), money(320000)}
	for name, v := range map[string]float64{"difference": 90000, "sum": 730000} {
		if !claimIsDerivedFromFacts(claimFigure{value: v, unit: unitMoney}, facts) {
			t.Errorf("a figure equal to the %s of two exhibit values is not a mismatch", name)
		}
	}
	if claimIsDerivedFromFacts(claimFigure{value: 150000, unit: unitMoney}, facts) {
		t.Error("a figure that is neither a difference nor a sum must still be checked")
	}
	if claimIsDerivedFromFacts(claimFigure{value: 90000, unit: unitPct}, facts) {
		t.Error("a figure in another unit than the exhibit values is not derived from them")
	}
}

// A risk heatmap, pillars and an option matrix are three treatments, not four
// "comparison" slides in a row (go-slide-creator-jbu6e).
func TestRhythmFamiliesComeFromTheKind(t *testing.T) {
	for kind, want := range map[SlideKind]VisualFamily{
		KindPillars: FamilyPillars, KindRiskHeatmap: FamilyMatrix, KindMatrix2x2: FamilyMatrix,
		KindOptionMatrix: FamilyOptions, KindComparison: FamilyComparison,
	} {
		got := kindPlanRegistry[kind].family
		if got != want {
			t.Errorf("%s family = %q, want %q", kind, got, want)
		}
	}
}

func TestWaiversAcceptAdvisoryCodesButNeverFitCodes(t *testing.T) {
	for _, code := range []string{"SEMANTIC_RHYTHM_MONOTONY", "semantic_claim_mismatch", "INPUT.contrast_autofixed", "pattern_overcrowded"} {
		if _, ok := CanonicalWaivableCode(code); !ok {
			t.Errorf("%q should be waivable", code)
		}
	}
	for _, code := range []string{"BODY_TOO_LONG", "TEXT_BELOW_READABLE_MIN", "SLIDE_NEARLY_EMPTY"} {
		if _, ok := CanonicalWaivableCode(code); ok {
			t.Errorf("%q must stay unwaivable", code)
		}
	}
	for _, code := range WaivableAdvisoryCodes() {
		if !IsAdvisoryWaiver(code) {
			t.Errorf("IsAdvisoryWaiver(%q) = false", code)
		}
		if meta, ok := diagnostics.Describe(code); !ok || meta == nil {
			t.Errorf("waivable advisory %q is not a known finding code", code)
		}
	}
}

func TestLayoutHostNamesAreQuotedAndListed(t *testing.T) {
	h := LayoutHost{Slide: 3, Kind: "process", Layout: "Content Tall Rail", Drawn: true, Hosts: []string{"One Content", "Title Only"}}
	got := h.String()
	if !strings.Contains(got, `try layout: "One Content", "Title Only"`) || strings.Contains(got, "|") {
		t.Errorf("hosts line = %q: want each name quoted and listed, no pipe", got)
	}
}
