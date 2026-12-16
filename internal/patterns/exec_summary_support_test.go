package patterns

import "testing"

// go-slide-creator-7fn58: a dense four-point summary on a short content area
// keeps its support at the 14pt subhead step. The bottom line gives way (18pt
// to the 14pt takeaway size) before the support drops to the 12pt floor, and
// the lead stays clearly above the support.
func TestExecSummaryDenseSupportKeepsSubheadStep(t *testing.T) {
	p, _ := Default().Get("exec-summary")
	v := &ExecSummaryValues{
		BottomLine: "Approve the framework, the level-1 taxonomy and the appetite statements for board adoption.",
		Points: []ExecSummaryPoint{
			{Lead: "Risk management has grown piecemeal.", Support: "Each function keeps its own register and scale, and reports to a different forum."},
			{Lead: "The regulator's last review found three gaps.", Support: "The board cannot see risks on one page, ownership of cross-functional risks is unclear, and the second line sets policy and runs controls."},
			{Lead: "We propose one framework.", Support: "Six elements, one taxonomy, one appetite statement and three lines of defence."},
			{Lead: "The committee is asked to approve four things.", Support: "The framework, the level-1 taxonomy, the appetite statements and the line separation."},
		},
	}
	for _, area := range []contentArea{{"studio-like", 640, 371}, {"stress-short", 687, 330}} {
		grid := mustExpand(t, p, areaCtx(area.w, area.h), v, &ExecSummaryOverrides{})
		var lead, support float64
		for _, row := range grid.Rows {
			for ci, c := range row.Cells {
				if c == nil || c.Shape == nil || len(c.Shape.Text) == 0 || len(row.Cells) < 3 {
					continue
				}
				box := cellText(t, c.Shape.Text)
				for _, para := range box.Paragraphs {
					switch {
					case ci == 1 && para.Bold && lead == 0:
						lead = para.Size
					case ci == 2 && !para.Bold && support == 0:
						support = para.Size
					}
				}
			}
		}
		if support < scaleSubheadPt {
			t.Errorf("%s: support set at %vpt, want at least the %vpt subhead step", area.name, support, scaleSubheadPt)
		}
		if lead < 1.15*support {
			t.Errorf("%s: lead %vpt over support %vpt, want the lead clearly above", area.name, lead, support)
		}
	}
}
