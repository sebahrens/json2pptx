package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// go-slide-creator-byh7s / go-slide-creator-yuw4b: a pattern whose content is
// short grows its type to the next scale step instead of leaving the slide to
// air; dense content keeps the ladder it was measured on.

func fillCtx(h int64) ExpandContext {
	ctx := themeCtx()
	ctx.LayoutBounds = LayoutBounds{Width: 10500000, Height: h}
	return ctx
}

func maxTextSize(t *testing.T, raw json.RawMessage) float64 {
	t.Helper()
	best := 0.0
	for _, s := range paragraphSizesOf(t, raw) {
		best = max(best, s)
	}
	return best
}

func TestExecSummaryShortPointsGrowTheLead(t *testing.T) {
	p, _ := Default().Get("exec-summary")
	short := &ExecSummaryValues{Points: []ExecSummaryPoint{
		{Lead: "Cost is flat", Support: "Unit cost held."},
		{Lead: "Quality is up", Support: "Defects fell."},
		{Lead: "Risk is low", Support: "No open findings."},
	}}
	grid := mustExpand(t, p, fillCtx(4300000), short, &ExecSummaryOverrides{})
	lead := grid.Rows[0].Cells[1].Shape.Text
	if got := maxTextSize(t, lead); got != scaleLeadPt {
		t.Errorf("short summary lead = %vpt, want %vpt", got, scaleLeadPt)
	}
	dense := &ExecSummaryValues{}
	for i := 0; i < 5; i++ {
		dense.Points = append(dense.Points, ExecSummaryPoint{Lead: strings.Repeat("A conclusion that runs on ", 3), Support: strings.Repeat("Supporting evidence for the conclusion. ", 4)})
	}
	grid = mustExpand(t, p, fillCtx(4300000), dense, &ExecSummaryOverrides{})
	if got := maxTextSize(t, grid.Rows[0].Cells[1].Shape.Text); got > scaleSubheadPt {
		t.Errorf("dense summary lead = %vpt, want at most %vpt", got, scaleSubheadPt)
	}
}

func TestNextStepsShortListGrowsItsType(t *testing.T) {
	p, _ := Default().Get("next-steps")
	vals := &NextStepsValues{Actions: []NextStepsAction{{Action: "Appoint owners", Owner: "CFO"}, {Action: "Start design", Owner: "PMO"}}}
	grid := mustExpand(t, p, fillCtx(4300000), vals, &NextStepsOverrides{})
	var action float64
	for _, row := range grid.Rows {
		for _, c := range row.Cells {
			if c != nil && c.Shape != nil && strings.Contains(string(c.Shape.Text), "Appoint owners") {
				action = maxTextSize(t, c.Shape.Text)
			}
		}
	}
	if action != scaleLeadPt {
		t.Errorf("short next-steps action = %vpt, want %vpt", action, scaleLeadPt)
	}
}

func TestProcessFlowFewLongLabelsTakeTheSubheadSize(t *testing.T) {
	p, _ := Default().Get("process-flow")
	vals := &ProcessFlowValues{Steps: []ProcessFlowStep{
		{Label: "Risk owner escalates the same day", Type: "chevron"},
		{Label: "Executive committee reviews within the week", Type: "chevron"},
		{Label: "Board committee decides at its next meeting", Type: "chevron"},
	}}
	ctx := fillCtx(4300000)
	grid := mustExpand(t, p, ctx, vals, &ProcessFlowOverrides{})
	if got := maxTextSize(t, grid.Rows[0].Cells[0].Shape.Text); got != scaleSubheadPt {
		t.Errorf("three long chevron labels = %vpt, want %vpt", got, scaleSubheadPt)
	}
	_, contentH := contentAreaPt(ctx)
	if h := grid.Rows[0].MaxHeight; h > contentH*processFlowMaxHeightFrac+1 {
		t.Errorf("row grew to %vpt past the cap of %vpt", h, contentH*processFlowMaxHeightFrac)
	}
}

func TestTimelineVerticalShortStopsGrowTheirType(t *testing.T) {
	p, _ := Default().Get("timeline-vertical")
	v := map[string]any{"stops": []any{
		map[string]any{"date": "Q1", "title": "Align"},
		map[string]any{"date": "Q2", "title": "Pilot"},
		map[string]any{"date": "Q3", "title": "Scale"},
	}}
	grid := mustExpand(t, p, fillCtx(4300000), &v, nil)
	var text *jsonschema.GridCellInput = grid.Rows[0].Cells[0]
	found := false
	for _, l := range text.Layers {
		if l.Shape != nil && strings.Contains(string(l.Shape.Text), "Align") {
			found = true
			if got := maxTextSize(t, l.Shape.Text); got != scaleLeadPt {
				t.Errorf("short vertical timeline = %vpt, want %vpt", got, scaleLeadPt)
			}
		}
	}
	if !found {
		t.Fatal("stop text missing")
	}
}
