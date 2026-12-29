package patterns

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// go-slide-creator-hlzxw: the list treatments of the exec-summary pattern.

func shortPoints(n int) *ExecSummaryValues {
	all := []ExecSummaryPoint{
		{Lead: "Board", Support: "Approves risk appetite and the framework."},
		{Lead: "Board Risk Committee", Support: "Oversees the risk profile; reviews breaches of appetite."},
		{Lead: "Executive Risk Committee", Support: "Decides on risks above divisional authority."},
		{Lead: "Divisional risk forums", Support: "Review divisional registers and control testing."},
		{Lead: "Risk owners", Support: "Named executives for each principal risk."},
		{Lead: "Internal audit", Support: "Gives independent assurance to the committee."},
	}
	return &ExecSummaryValues{Points: all[:n]}
}

func TestExecSummaryCardsLayoutDrawsAGridOfCards(t *testing.T) {
	p, _ := Default().Get("exec-summary")
	for _, tc := range []struct {
		n, cols, cardRows int
	}{{4, 2, 2}, {5, 3, 2}} {
		ovr := &ExecSummaryOverrides{Layout: execSummaryLayoutCards, Marker: execSummaryMarkerDot}
		vals := shortPoints(tc.n)
		if err := p.Validate(vals, ovr, nil); err != nil {
			t.Fatalf("%d points: cards must validate: %v", tc.n, err)
		}
		grid := mustExpand(t, p, areaCtx(800, 330), vals, ovr)
		var cols []float64
		if err := json.Unmarshal(grid.Columns, &cols); err != nil || len(cols) != tc.cols {
			t.Fatalf("%d points: want %d columns, got %v (%v)", tc.n, tc.cols, cols, err)
		}
		cards := 0
		for _, row := range grid.Rows {
			for _, c := range row.Cells {
				if c == nil || c.Shape == nil || len(c.Shape.Text) == 0 {
					continue
				}
				cards++
				box := cellText(t, c.Shape.Text)
				last := box.Paragraphs[len(box.Paragraphs)-1]
				lead := box.Paragraphs[0]
				if last.Size < scaleSubheadPt || lead.Size < 1.25*last.Size {
					t.Errorf("%d points: card lead %vpt over support %vpt: want support >= 14pt and lead >= 1.25x", tc.n, lead.Size, last.Size)
				}
			}
		}
		if cards != tc.n {
			t.Errorf("%d points drew %d cards", tc.n, cards)
		}
	}
}

func TestExecSummaryCardsFillTheAreaByTypeBeforeAir(t *testing.T) {
	p, _ := Default().Get("exec-summary")
	ovr := &ExecSummaryOverrides{Layout: execSummaryLayoutCards}
	vals := shortPoints(4)
	small := cellText(t, mustExpand(t, p, areaCtx(800, 200), vals, ovr).Rows[0].Cells[0].Shape.Text)
	large := cellText(t, mustExpand(t, p, areaCtx(800, 420), vals, ovr).Rows[0].Cells[0].Shape.Text)
	if large.Paragraphs[0].Size <= small.Paragraphs[0].Size {
		t.Errorf("a taller area must take a larger card type step: %v vs %v", large.Paragraphs[0].Size, small.Paragraphs[0].Size)
	}
}

func TestExecSummaryRefusesSixPointsAndUnknownLayouts(t *testing.T) {
	p, _ := Default().Get("exec-summary")
	for _, layout := range []string{"", execSummaryLayoutCards} {
		if err := p.Validate(shortPoints(6), &ExecSummaryOverrides{Layout: layout}, nil); err == nil {
			t.Errorf("six points with layout %q must be refused", layout)
		}
	}
	if err := p.Validate(shortPoints(4), &ExecSummaryOverrides{Layout: "grid"}, nil); err == nil {
		t.Error("an unknown layout must be refused")
	}
}

func TestExecSummaryCardsReportAnOverfullGrid(t *testing.T) {
	p, _ := Default().Get("exec-summary")
	ctx := areaCtx(800, 90)
	w, ok := p.(interface {
		PostExpandWarnings(ExpandContext, any, any) []string
	})
	if !ok {
		t.Skip("pattern has no post-expand warnings")
	}
	if got := w.PostExpandWarnings(ctx, shortPoints(5), &ExecSummaryOverrides{Layout: execSummaryLayoutCards}); len(got) == 0 {
		t.Error("five cards in a 90pt area must be reported")
	}
}

// The band under the leads is never set larger than them, and it keeps the
// one takeaway weight and anchor at every lead size (go-slide-creator-kt9b4).
func TestExecSummaryBottomLineNeverOutweighsTheLeads(t *testing.T) {
	for _, lead := range []float64{14, 16, 18, 22} {
		spec := execSummaryTakeaway("Approve the plan.", "accent1", "", scaleLeadPt, lead)
		if spec.SizePt > lead {
			t.Errorf("lead %vpt: band at %vpt", lead, spec.SizePt)
		}
		ctx := themeCtx()
		for _, emphasis := range []string{"", TakeawayEmphasisBand} {
			spec.Emphasis = emphasis
			for _, cell := range takeawayCells(TakeawayGrid(ctx, spec, 800, 0, 60)) {
				var txt textBox
				if err := json.Unmarshal(cell.Shape.Text, &txt); err != nil {
					t.Fatal(err)
				}
				if !txt.Paragraphs[0].Bold || txt.VerticalAlign != "ctr" {
					t.Errorf("lead %vpt %q: bold=%v anchor=%q, want bold, centred", lead, emphasis, txt.Paragraphs[0].Bold, txt.VerticalAlign)
				}
			}
		}
	}
}

// Point rows keep one pitch: a lead that wraps no longer makes its row taller
// than its neighbours.
func TestExecSummaryRowsKeepOnePitch(t *testing.T) {
	p, _ := Default().Get("exec-summary")
	vals := &ExecSummaryValues{Points: []ExecSummaryPoint{
		{Lead: "Short", Support: "One line."},
		{Lead: "A much longer lead that has to wrap onto a second line in its column", Support: "Support that also runs to a second line because it is rather longer than the first."},
		{Lead: "Short too", Support: "One line."},
		{Lead: "And again", Support: "One line."},
	}}
	grid := mustExpand(t, p, areaCtx(800, 600), vals, &ExecSummaryOverrides{Marker: execSummaryMarkerDot})
	var heights []float64
	for i, row := range grid.Rows {
		if i%2 == 0 {
			heights = append(heights, row.MinHeight)
		}
	}
	for _, h := range heights {
		if h != heights[0] {
			t.Fatalf("point rows differ in height: %v", heights)
		}
	}
}

// The lead column is sized to the longest lead, not fixed wide: short leads are
// not followed by a gutter before their support.
func TestExecSummaryLeadColumnFollowsTheLongestLead(t *testing.T) {
	ctx := areaCtx(800, 400)
	short := &ExecSummaryValues{Points: []ExecSummaryPoint{
		{Lead: "Board", Support: "Approves the framework."},
		{Lead: "Committee", Support: "Oversees the risk profile."},
		{Lead: "Owners", Support: "Named for each principal risk."},
		{Lead: "Audit", Support: "Independent assurance."},
	}}
	cols, _ := layoutExecSummary(ctx, short, &ExecSummaryOverrides{Marker: execSummaryMarkerDot})
	if lead := cols[1]; lead >= execSummaryLeadColPct {
		t.Errorf("short leads still take a %v%% lead column", lead)
	}
	long := &ExecSummaryValues{Points: []ExecSummaryPoint{
		{Lead: "The cost base is 12% above the peer median", Support: "Five of six categories."},
		{Lead: "Two quick wins release EUR 3.2M this year", Support: "No new team."},
		{Lead: "FinOps holds the saving after the clean-up", Support: "Tagging and commitments."},
		{Lead: "Re-platforming is not yet justified today", Support: "Returns after 24 months."},
	}}
	cols, _ = layoutExecSummary(ctx, long, &ExecSummaryOverrides{Marker: execSummaryMarkerDot})
	if lead := cols[1]; lead < 32 {
		t.Errorf("long leads were squeezed into a %v%% column", lead)
	}
}

func takeawayCells(g *jsonschema.ShapeGridInput) []*jsonschema.GridCellInput {
	var out []*jsonschema.GridCellInput
	for _, row := range g.Rows {
		for _, c := range row.Cells {
			if c != nil && c.Shape != nil {
				out = append(out, c)
			}
		}
	}
	return out
}
