package semantic

import (
	"strings"
	"testing"
)

func TestPlanVarianceIsNotTimeSeriesGrowth(t *testing.T) {
	for _, tc := range []struct {
		name, insight, mismatch string
	}{
		{"reported example", "Q4 finished at $48m against a plan of $42m (+$6m or +14.3%)", ""},
		{"direct comparator", "Q4 revenue was +14.3% above the plan", ""},
		{"separate growth", "Q4 finished at $48m against a plan of $42m (+$6m or +14.3%), up 28% QoQ", "28%"},
		{"plan mentioned without comparison", "Our plan held and Q4 revenue grew +14.3% QoQ", "+14.3%"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deck := chartDeck("Quarterly revenue", tc.insight)
			deck = strings.NewReplacer(
				`["Q3", "Q4", "Q1", "Q2"]`, `["Q1", "Q2", "Q3", "Q4"]`,
				"[8.5, 9.4, 10.2, 12.0]", "[34, 40, 44, 48]",
			).Replace(deck)
			got := claimFindings(t, deck)
			if tc.mismatch == "" {
				if len(got) != 0 {
					t.Fatalf("unexpected claim mismatches: %v", got)
				}
			} else if len(got) != 1 || got[0].Details["claim"] != tc.mismatch {
				t.Fatalf("wanted one mismatch for %q, got %v", tc.mismatch, got)
			}
		})
	}
}
