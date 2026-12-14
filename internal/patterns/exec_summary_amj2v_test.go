package patterns

import (
	"strings"
	"testing"
)

// go-slide-creator-amj2v: the bold lead of an executive summary is never no
// larger than the detail under it, at any size the pattern settles on.
func TestExecSummaryLeadStaysAboveSupport(t *testing.T) {
	p, _ := Default().Get("exec-summary")
	vals := func(n int, lead, support string) *ExecSummaryValues {
		v := &ExecSummaryValues{BottomLine: "We ask the committee to endorse the principles and governance."}
		for i := 0; i < n; i++ {
			v.Points = append(v.Points, ExecSummaryPoint{Lead: lead, Support: support})
		}
		return v
	}
	for _, tc := range []struct {
		name string
		v    *ExecSummaryValues
		h    float64
	}{
		{"short four", vals(4, "Four units run one finance model", "Each unit has its own team and chart of accounts."), 330},
		{"dense five", vals(5, strings.Repeat("A conclusion that runs on ", 2), strings.Repeat("Supporting evidence for it. ", 3)), 330},
		{"roomy three", vals(3, "Cost is flat", "Unit cost held."), 400},
	} {
		grid := mustExpand(t, p, areaCtx(828, tc.h), tc.v, &ExecSummaryOverrides{})
		var lead, support float64
		for _, row := range grid.Rows {
			for ci, c := range row.Cells {
				if c == nil || c.Shape == nil || len(c.Shape.Text) == 0 {
					continue
				}
				box := cellText(t, c.Shape.Text)
				for _, para := range box.Paragraphs {
					switch {
					case ci == 1 && para.Bold && lead == 0:
						lead = para.Size
					case ci >= 1 && !para.Bold && support == 0:
						support = para.Size
					}
				}
			}
		}
		if lead < 1.15*support {
			t.Errorf("%s: lead %vpt, support %vpt: the lead must stay clearly above the detail", tc.name, lead, support)
		}
	}
}

// The dot marker draws an open list: accent dots in place of the numbers and
// rules that draw nothing.
func TestExecSummaryDotMarkerIsAnOpenList(t *testing.T) {
	p, _ := Default().Get("exec-summary")
	v := &ExecSummaryValues{Points: []ExecSummaryPoint{
		{Lead: "Grown by acquisition", Support: "Each unit kept its own team."},
		{Lead: "Duplicated work", Support: "Each unit runs its own chart of accounts."},
		{Lead: "Unclear ownership", Support: "Responsibility between group and units is not clear."},
	}}
	grid := mustExpand(t, p, areaCtx(828, 330), v, &ExecSummaryOverrides{Marker: "dot"})
	first := string(grid.Rows[0].Cells[0].Shape.Text)
	if !strings.Contains(first, execSummaryDotGlyph) || strings.Contains(first, `"1"`) {
		t.Errorf("first marker cell = %s, want a dot", first)
	}
	if rule := grid.Rows[1].Cells[0].Shape; string(rule.Fill) != string(noFill) {
		t.Errorf("rule fill = %s, want no fill", rule.Fill)
	}
	if err := p.Validate(v, &ExecSummaryOverrides{Marker: "star"}, nil); err == nil {
		t.Errorf("marker star must be refused")
	}
}

func TestKeepLastWordsTogether(t *testing.T) {
	for in, want := range map[string]string{
		"Decision today: approve EUR 6.8m by March 2027.": "Decision today: approve EUR 6.8m by March 2027.",
		"Approve the plan": "Approve the plan",
		"Approve the plan and the budget transformation": "Approve the plan and the budget transformation",
	} {
		if got := keepLastWordsTogether(in); got != want {
			t.Errorf("keepLastWordsTogether(%q) = %q, want %q", in, got, want)
		}
	}
}
