package semantic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func TestScopedQuarterPlanAnnotationReview(t *testing.T) {
	for _, tc := range []struct {
		name, categories, series, annotation string
		wantReview                           bool
	}{
		{
			name: "Haiku finance", categories: "[Q1, Q2, Q3, Q4]", series: "Actual",
			annotation: `{kind: reference_line, value: 42, label: "Plan (Q4): $42m"}`, wantReview: true,
		},
		{
			name: "GPT finance 2", categories: "[Q1, Q2, Q3, Q4]", series: "Revenue",
			annotation: `{kind: reference_line, value: 42, label: "Q4 plan $42m"}`, wantReview: true,
		},
		{
			name: "annual benchmark", categories: "[Q1, Q2, Q3, Q4]", series: "Revenue",
			annotation: `{kind: reference_line, value: 42, label: "Annual benchmark $42m"}`,
		},
		{
			name: "explicit across-period benchmark", categories: "[Q1, Q2, Q3, Q4]", series: "Revenue",
			annotation: `{kind: reference_line, value: 42, label: "Q4 plan used as full-year benchmark"}`,
		},
		{
			name: "quarter-anchored callout", categories: "[Q1, Q2, Q3, Q4]", series: "Revenue",
			annotation: `{kind: callout, x: Q4, y: 42, label: "Q4 plan $42m"}`,
		},
		{
			name: "quarter-axis reference line", categories: "[Q1, Q2, Q3, Q4]", series: "Revenue",
			annotation: `{kind: reference_line, axis: x, value: 3, label: "Q4 plan $42m"}`,
		},
		{
			name: "non-quarter axis", categories: "[North, East, South, West]", series: "Revenue",
			annotation: `{kind: reference_line, value: 42, label: "Q4 plan $42m"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := fmt.Sprintf(`        categories: %s
        series:
          - name: %s
            values: [34, 40, 44, 48]
        annotations:
          - %s
`, tc.categories, tc.series, tc.annotation)
			spec, parseDiags := ParseYAML([]byte(strings.Replace(chartSpecYAML(data), "type: bar", "type: line", 1)))
			if len(parseDiags) != 0 {
				t.Fatalf("parse spec: %v", parseDiags)
			}
			finding := findCode(Validate(spec, StrictnessWarn), diagnostics.CodeChartScopedPlanObservations)
			if (finding != nil) != tc.wantReview {
				t.Fatalf("want review=%t, got %+v", tc.wantReview, finding)
			}
			if finding == nil {
				return
			}
			if finding.Severity != diagnostics.SeverityWarning || finding.Path != "slides[1].chart.data.annotations[0]" {
				t.Fatalf("expected review at the authored annotation, got %+v", finding)
			}
			for _, want := range []string{"Q4", "$42m", "remove the full-width line", "visible insight", "editable", "point callout"} {
				if !strings.Contains(finding.Message, want) {
					t.Errorf("review %q does not mention %q", finding.Message, want)
				}
			}
		})
	}
}
