package patterns

import (
	"encoding/json"
	"strings"
	"testing"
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
	if got := maxTextSize(t, lead); got < scaleLeadPt {
		t.Errorf("short summary lead = %vpt, want at least %vpt", got, scaleLeadPt)
	}
	dense := &ExecSummaryValues{}
	for i := 0; i < 5; i++ {
		dense.Points = append(dense.Points, ExecSummaryPoint{Lead: strings.Repeat("A conclusion that runs on ", 3), Support: strings.Repeat("Supporting evidence for the conclusion. ", 4)})
	}
	grid = mustExpand(t, p, fillCtx(4300000), dense, &ExecSummaryOverrides{})
	// A dense summary sets the tight step: a lead of at most the 18pt lead step,
	// still 1.25x the 12pt support (go-slide-creator-amj2v).
	if got := maxTextSize(t, grid.Rows[0].Cells[1].Shape.Text); got > scaleLeadPt || got < 1.25*scaleBodyPt {
		t.Errorf("dense summary lead = %vpt, want between %vpt and %vpt", got, 1.25*scaleBodyPt, scaleLeadPt)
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
	text := grid.Rows[0].Cells[0]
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

// go-slide-creator-ola3n / byh7s: three typical points, each a full sentence
// with its evidence, stack the support under the lead and take the lead step;
// the deck's type scale sets the ceiling.
func tomSummary() *ExecSummaryValues {
	return &ExecSummaryValues{Points: []ExecSummaryPoint{
		{Lead: "The same work is done four ways.", Support: "Each unit keeps its own chart of accounts, close calendar and way of working with the business."},
		{Lead: "Ownership between group and units is unclear.", Support: "Nobody has authority over an end-to-end process across all four units."},
		{Lead: "Controllers produce numbers instead of advising on them.", Support: "Business partnering and transaction processing sit in the same roles."},
	}, BottomLine: "Endorse the principles, the three-layer model and the decision rights so detailed design can start."}
}

func TestExecSummaryThreePointsPairLeadWithSupport(t *testing.T) {
	p, _ := Default().Get("exec-summary")
	grid := mustExpand(t, p, fillCtx(4300000), tomSummary(), &ExecSummaryOverrides{})
	row := grid.Rows[0]
	if len(row.Cells) != 2 {
		t.Fatalf("a stacked point row is number + text, got %d cells", len(row.Cells))
	}
	box := cellText(t, row.Cells[1].Shape.Text)
	if len(box.Paragraphs) != 2 || box.Paragraphs[0].Size < 20 || box.Paragraphs[1].Size < scaleSubheadPt || box.Paragraphs[0].Size < 1.25*box.Paragraphs[1].Size {
		t.Fatalf("lead and support share one cell: lead 20pt or more, support 14pt or more, lead at least 1.25x support (go-slide-creator-hlzxw), got %+v", box.Paragraphs)
	}
	// Four points keep the two columns.
	four := tomSummary()
	four.Points = append(four.Points, ExecSummaryPoint{Lead: "Cost is flat", Support: "Unit cost held."})
	grid = mustExpand(t, p, fillCtx(4300000), four, &ExecSummaryOverrides{})
	if got := len(grid.Rows[0].Cells); got != 3 {
		t.Errorf("four points keep number, lead and support columns, got %d cells", got)
	}
}

func TestExecSummaryGrowthFollowsTypeScale(t *testing.T) {
	p, _ := Default().Get("exec-summary")
	size := func(mode string) (lead, support float64) {
		ctx := fillCtx(4700000)
		ctx.TypeScale = mode
		grid := mustExpand(t, p, ctx, tomSummary(), &ExecSummaryOverrides{})
		box := cellText(t, grid.Rows[0].Cells[1].Shape.Text)
		return box.Paragraphs[0].Size, box.Paragraphs[1].Size
	}
	if l, s := size("compact"); l > execSummaryTightLeadPt || s > scaleSubheadPt || l < 1.25*s {
		t.Errorf("compact must not grow: %v/%v", l, s)
	}
	if l, s := size("comfortable"); l < scaleLeadPt || s < scaleSubheadPt || l < s+4 {
		t.Errorf("comfortable = %v/%v, want a lead 4pt above a support of at least 14 on a wide slide", l, s)
	}
	if l, s := size("presentation"); l < scaleLeadPt || s < scaleSubheadPt || l < s+4 {
		t.Errorf("presentation = %v/%v, want a lead 4pt above a support of at least 14", l, s)
	}
}
