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

// go-slide-creator-n4lzp: the item rows of a list that fits are elastic, the
// grid shares the slack up to nextStepsMinFillFrac; the rows are not
// precomputed to a stretched height.
func TestNextStepsItemRowsAreElastic(t *testing.T) {
	p, _ := Default().Get("next-steps")
	vals := &NextStepsValues{Actions: []NextStepsAction{
		{Action: "Appoint owners", Owner: "CFO", Date: "Q1"},
		{Action: "Start design", Owner: "PMO", Date: "Q2"},
	}}
	grid := mustExpand(t, p, fillCtx(4300000), vals, nil)
	if grid.GrowFill != nextStepsMinFillFrac {
		t.Fatalf("grow_fill = %v, want %v", grid.GrowFill, nextStepsMinFillFrac)
	}
	elastic := 0
	for _, r := range grid.Rows {
		if r.Grow > 0 {
			elastic++
			if r.GrowMax < r.MaxHeight || r.GrowMax > r.MaxHeight*contentStretchMax+0.1 {
				t.Errorf("grow_max %v outside (need %v, %vx need]", r.GrowMax, r.MaxHeight, contentStretchMax)
			}
		}
	}
	if elastic != len(vals.Actions) {
		t.Errorf("%d elastic rows, want one per action (%d)", elastic, len(vals.Actions))
	}
}
