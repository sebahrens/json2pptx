package semantic

import (
	"fmt"
	"strings"
	"testing"
)

func TestQuarterlyChartClaimsUseThePeriodAndMoneyScale(t *testing.T) {
	const fixture = `meta:
  title: Network Renewal Investment
  chart_output: native
slides:
  - kind: chart_insight
    title: Revenue Exceeds Q4 Plan Target
    takeaway: %q
    insights:
      - %q
    chart:
      type: line
      title: %q
%s      data:
        categories: [Q1, Q2, Q3, Q4]
        series:
          - name: %s
            values: [34, 40, 44, 48]
`
	const format = `      value_format:
        style: plain
        prefix: "$"
        suffix: M
`
	for _, tc := range []struct {
		name, title, series, format, takeaway, insight, want string
	}{
		{"Haiku final", "Revenue Trend ($ millions)", "Actual", format,
			"Actual Q4 of $48M exceeds plan; growth rate consistent, not accelerating",
			"Q4 actual revenue reaches $48M, surpassing the $42M plan target", ""},
		{"Gemini plan and variance", "Quarterly Revenue Trend ($M)", "Revenue", "",
			"Q4 revenue exceeded the $42M plan by $6M, following consistent growth throughout the year.", "", ""},
		{"Wrong period amount", "Revenue Trend ($ millions)", "Actual", format,
			"Q4 actual revenue was $34M", "", "$48M"},
		{"Wrong value with plural scale from title", "Revenue Trend ($ millions)", "Actual", "",
			"Q4 actual revenue was $51M", "", "48"},
		{"Correct value with affixes only", "Revenue Trend", "Actual", format,
			"Q4 actual revenue was $48M", "", ""},
		{"No guess without a period", "Revenue Trend ($ millions)", "Actual", format,
			"Actual revenue was $51M", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := claimFindings(t, fmt.Sprintf(fixture, tc.takeaway, tc.insight, tc.title, tc.format, tc.series))
			if tc.want == "" {
				if len(got) != 0 {
					t.Errorf("unexpected claim mismatch: %+v", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("expected one claim mismatch, got %+v", got)
			}
			d := got[0]
			if d.Details["evidence_value"] != tc.want ||
				d.Details["evidence_path"] != "slides[0].chart.data.series[0].values[3]" ||
				!strings.Contains(d.Message, "Actual for Q4 on this slide shows "+tc.want) {
				t.Errorf("mismatch should cite the fourth-quarter evidence, got %+v", d)
			}
		})
	}
}
