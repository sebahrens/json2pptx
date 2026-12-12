package patterns

import (
	"strings"
	"testing"
)

func nextStepsActionSize(t *testing.T, ctx ExpandContext, vals *NextStepsValues, needle string) float64 {
	t.Helper()
	p, _ := Default().Get("next-steps")
	grid := mustExpand(t, p, ctx, vals, &NextStepsOverrides{})
	for _, row := range grid.Rows {
		for _, c := range row.Cells {
			if c != nil && c.Shape != nil && strings.Contains(string(c.Shape.Text), needle) {
				return maxTextSize(t, c.Shape.Text)
			}
		}
	}
	t.Fatalf("%q not found", needle)
	return 0
}

// go-slide-creator-byh7s: a three-action closer with owners and dates is
// typical, not short. It still takes the lead step when the rows fit, and a
// compact deck keeps the ladder.
func TestNextStepsThreeActionsGrowUnlessCompact(t *testing.T) {
	vals := &NextStepsValues{Actions: []NextStepsAction{
		{Action: "Appoint the four global process owners", Owner: "Group CFO", Date: "Q1"},
		{Action: "Convene the Finance Design Authority", Owner: "Group CFO", Date: "Q1"},
		{Action: "Start process and chart-of-accounts design", Owner: "Process owners", Date: "Q2"},
	}}
	ctx := fillCtx(4300000)
	if got := nextStepsActionSize(t, ctx, vals, "Appoint"); got != scaleLeadPt {
		t.Errorf("comfortable action = %vpt, want %vpt", got, scaleLeadPt)
	}
	ctx.TypeScale = "compact"
	if got := nextStepsActionSize(t, ctx, vals, "Appoint"); got > scaleSubheadPt {
		t.Errorf("compact action = %vpt, want at most %vpt", got, scaleSubheadPt)
	}
}
