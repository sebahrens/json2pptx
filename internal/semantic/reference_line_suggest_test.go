package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func referenceFindings(slides ...SlideSpec) []diagnostics.Diagnostic {
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: slides}
	var out []diagnostics.Diagnostic
	for _, d := range Validate(spec, StrictnessWarn) {
		if d.Code == string(diagnostics.CodeSemanticReferenceLineAvailable) {
			out = append(out, d)
		}
	}
	return out
}

func costChart(extra map[string]any, insights ...any) SlideSpec {
	data := map[string]any{
		"categories": []any{"FY22", "FY23", "FY24", "FY25"},
		"series":     []any{map[string]any{"name": "Cost per order line", "values": []any{0.84, 0.89, 0.97, 1.06}}},
	}
	for k, v := range extra {
		data[k] = v
	}
	return SlideSpec{Kind: KindChartInsight, Body: map[string]any{
		"title":    "Cost per order line rose every year to EUR 1.06",
		"chart":    map[string]any{"type": "bar", "data": data},
		"insights": insights,
	}}
}

// An insight that names a benchmark the chart does not draw is offered the
// reference line (go-slide-creator-pe5c2).
func TestReferenceLineIsOfferedForANamedBenchmark(t *testing.T) {
	got := referenceFindings(costChart(nil,
		map[string]any{"title": "Benchmark EUR 0.78", "description": "Comparable operators run at EUR 0.78 per line."},
		"Peak labour is drying up."))
	if len(got) != 1 {
		t.Fatalf("%d findings, want 1: %+v", len(got), got)
	}
	d := got[0]
	if d.Severity != diagnostics.SeverityInfo {
		t.Errorf("severity %q, want info", d.Severity)
	}
	if d.Fix == nil || d.Fix.Kind != "provide_value" || d.Fix.Params["path"] != "/slides/0/chart/data/annotations" {
		t.Fatalf("fix = %+v", d.Fix)
	}
	list, _ := d.Fix.Params["value"].([]any)
	line, _ := list[0].(map[string]any)
	if line["kind"] != "reference_line" || line["value"] != 0.78 || !strings.Contains(line["label"].(string), "0.78") {
		t.Errorf("annotation = %v", line)
	}
}

func TestReferenceLineIsNotOfferedWhenItIsDrawnOrTheFigureIsAnotherMeasure(t *testing.T) {
	named := map[string]any{"title": "Benchmark EUR 0.78"}
	drawn := map[string]any{"annotations": []any{map[string]any{"kind": "reference_line", "value": 0.78, "label": "Benchmark"}}}
	if got := referenceFindings(costChart(drawn, named)); len(got) != 0 {
		t.Errorf("a chart that draws its line is offered another: %+v", got)
	}
	// 41 is not on a 0.84 - 1.06 scale.
	if got := referenceFindings(costChart(nil, "Volume target of 41m order lines.")); len(got) != 0 {
		t.Errorf("a figure far outside the chart's range was offered as a line: %+v", got)
	}
	if got := referenceFindings(costChart(nil, "Benchmark: 1.06 is the FY25 cost.")); len(got) != 0 {
		t.Errorf("a value the chart already plots was offered as a line: %+v", got)
	}
	if got := referenceFindings(costChart(nil, "We plan to cut cost by 0.9 next year.")); len(got) != 0 {
		t.Errorf("the verb \"plan\" was read as a plan figure: %+v", got)
	}
}

func TestReferenceLineReadsAPlanFigureAndAPercentTarget(t *testing.T) {
	got := referenceFindings(costChart(nil, "Plan: 0.90 per line, missed by 0.16."))
	if len(got) != 1 {
		t.Fatalf("plan: %d findings", len(got))
	}
	got = referenceFindings(costChart(nil, "The target is 0.95 per line."))
	if len(got) != 1 || !strings.Contains(got[0].Message, "Target 0.95") {
		t.Errorf("target: %+v", got)
	}
}

func TestReferenceLineRespectsPlanScope(t *testing.T) {
	for _, tc := range []struct {
		text string
		want int
	}{
		{"Q4 plan: 0.90", 0}, {"The target is 0.90 for the fourth quarter only.", 0},
		{"Annual benchmark: 0.90 per line in every period.", 1},
	} {
		t.Run(tc.text, func(t *testing.T) {
			if got := referenceFindings(costChart(nil, tc.text)); len(got) != tc.want {
				t.Fatalf("got %v, want %d suggestions", got, tc.want)
			}
		})
	}
	marked := map[string]any{"annotations": []any{map[string]any{"kind": "marker", "x": "FY25", "y": 0.90, "label": "Plan"}}}
	if got := referenceFindings(costChart(marked, "Plan: 0.90")); len(got) > 0 {
		t.Fatalf("would erase the marker: %v", got)
	}
}
