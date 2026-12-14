package patterns

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-1mvzr (reverses the 75% floor of go-slide-creator-itzg1):
// pillars with a few short lines (overrides.fill, set by the pillars kind) are
// content-sized, not stretched to the content area: a tinted tile under each
// heading that hugs its lines, with the bullets at the deck body step (14pt
// narrow, 18pt wide at three panels) or no less than 12pt when many panels
// narrow the columns, whether the lines carry numbers or not.
func TestStylishPanelsFillHugsItsContent(t *testing.T) {
	numeric := StylishPanelsValues{
		{Title: "Pricing", Body: []string{"+EUR 14m from list-price reset", "3 of 5 regions repriced in 2027"}},
		{Title: "Procurement", Body: []string{"+EUR 11m from category consolidation", "Top 40 suppliers renegotiated"}},
		{Title: "Footprint", Body: []string{"+EUR 8m from two plant closures"}},
		{Title: "Overheads", Body: []string{"+EUR 5m from shared services", "Headcount down 6%"}},
		{Title: "Working capital", Body: []string{"+EUR 4m of interest saved"}},
	}
	numberless := StylishPanelsValues{
		{Title: "One process, one owner", Body: []string{"One global owner per process"}},
		{Title: "Partner close, process remote", Body: []string{"Partnering stays with the business"}},
		{Title: "Standardise before automating", Body: []string{"No automating four variants"}},
		{Title: "Decide once, at the lowest level", Body: []string{"Decisions where the trade-off is seen"}},
		{Title: "Controls built in", Body: []string{"Controls designed into processes"}},
	}
	sizeRe := regexp.MustCompile(`"size":([0-9.]+)`)
	p := &stylishPanels{}
	for _, area := range []struct {
		name string
		w, h float64
	}{{"wide", 898, 360}, {"narrow", 612, 300}} {
		for name, items := range map[string]StylishPanelsValues{"numeric": numeric, "numberless": numberless} {
			for _, n := range []int{3, 4, 5} {
				ctx := testThemeCtx()
				ctx.LayoutBounds = LayoutBounds{Width: int64(area.w * types.EMUPerPoint), Height: int64(area.h * types.EMUPerPoint)}
				vals := append(StylishPanelsValues(nil), items[:n]...)
				grid := mustExpand(t, p, ctx, &vals, &StylishPanelsOverrides{Fill: true})
				// A narrow area's columns wrap their headings, so type at the body
				// step may take most of it; a wide one stays content-sized, up to
				// the 85% fill a tall tile may grow to when its text is a real
				// block (go-slide-creator-v0q2z: fill is a slide-level duty).
				limit := 1.0
				if area.name == "wide" {
					limit = 0.86
				}
				if got := blockHeightPt(grid) / area.h; got > limit {
					t.Errorf("%s %s n=%d: sparse block is %.0f%% of the content area, want content-sized (<= %.0f%%)", area.name, name, n, got*100, limit*100)
				}
				body := grid.Rows[len(grid.Rows)-1]
				for i, c := range body.Cells {
					if string(c.Shape.Fill) == `"none"` {
						t.Errorf("%s %s n=%d column %d: body has no tile", area.name, name, n, i)
					}
					for _, m := range sizeRe.FindAllStringSubmatch(string(c.Shape.Text), -1) {
						if sz, _ := strconv.ParseFloat(m[1], 64); sz < scaleBodyPt {
							t.Errorf("%s %s n=%d column %d: bullets at %.0fpt, want >= %.0fpt", area.name, name, n, i, sz, scaleBodyPt)
						}
					}
				}
			}
		}
	}
	// Dense pillars are unchanged: long bullets still need the area.
	dense := StylishPanelsValues{}
	for i := 0; i < 4; i++ {
		dense = append(dense, StylishPanelsItem{Title: "Panel", Body: []string{"A long first bullet that runs across several lines of the column", "A second long bullet that also runs across several lines", "A third bullet of similar length to the other two bullets"}})
	}
	dctx := testThemeCtx()
	dctx.LayoutBounds = LayoutBounds{Width: int64(898 * types.EMUPerPoint), Height: int64(260 * types.EMUPerPoint)}
	if got := blockHeightPt(mustExpand(t, p, dctx, &dense, &StylishPanelsOverrides{Fill: true})) / 360; got < 0.6 || got > 1.0 {
		t.Errorf("dense pillars are %.0f%% of the content area, want 60-100%%", got*100)
	}
	// Narrow areas raise sparse bullets to the 18pt lead step too (road to
	// 9/10, decision 3: sparse content steps its type up before it leaves
	// whitespace; go-slide-creator-m273o).
	nctx := testThemeCtx()
	nctx.LayoutBounds = LayoutBounds{Width: int64(612 * types.EMUPerPoint), Height: int64(260 * types.EMUPerPoint)}
	three := append(StylishPanelsValues(nil), numberless[:3]...)
	ng := mustExpand(t, p, nctx, &three, &StylishPanelsOverrides{Fill: true})
	// A step whose heading is not 1.25x its body is not drawn
	// (TYPE_HIERARCHY_FLAT; W19AUTOFIT): the bullets take the 18pt step only
	// under a heading that holds at 24pt, else the 14pt step under 18pt.
	bm := sizeRe.FindStringSubmatch(string(ng.Rows[len(ng.Rows)-1].Cells[0].Shape.Text))
	hm := sizeRe.FindStringSubmatch(string(ng.Rows[0].Cells[0].Shape.Text))
	if bm == nil || hm == nil {
		t.Fatalf("narrow sparse pillars: no sizes (bullets %v, heading %v)", bm, hm)
	}
	body, _ := strconv.ParseFloat(bm[1], 64)
	head, _ := strconv.ParseFloat(hm[1], 64)
	if body < 14 || head < stylishHierarchyMinRatio*body-1e-9 {
		t.Errorf("narrow sparse pillars: heading %.0fpt over bullets %.0fpt, want bullets >= 14pt and heading >= %.2fx", head, body, stylishHierarchyMinRatio)
	}
	// Without fill the block still hugs its content (the open default).
	ctx := testThemeCtx()
	ctx.LayoutBounds = LayoutBounds{Width: int64(898 * types.EMUPerPoint), Height: int64(260 * types.EMUPerPoint)}
	vals := append(StylishPanelsValues(nil), numberless...)
	if got := blockHeightPt(mustExpand(t, p, ctx, &vals, nil)) / 360; got >= 0.75 {
		t.Errorf("default open panels fill %.0f%%; the fill is the pillars kind's override", got*100)
	}
}

// A set of pillars that stands on well under 70% of the area at the 18/14 lead
// step, yet is too tall for the 24/18 step, takes the 20/16 step between them
// (go-slide-creator-v0q2z): the heading stays 1.25x the bullets, the block
// grows towards the room it has.
func TestStylishPanelsFillTakesTheIntermediateStep(t *testing.T) {
	vals := StylishPanelsValues{
		{Title: "Partnering", Body: []string{"Sits in the units, with unit management", "Owns performance dialogue, pricing and investment advice", "Consumes reporting; does not produce it"}},
		{Title: "Expertise", Body: []string{"Small group teams: tax, treasury, technical accounting, planning methodology, controls", "Set policy and standards; handle the complex cases"}},
		{Title: "Services", Body: []string{"Transaction processing, period-end close, master data and standard reporting", "Delivered from two hubs under service agreements with the units"}},
	}
	ctx := testThemeCtx()
	ctx.LayoutBounds = LayoutBounds{Width: int64(828 * types.EMUPerPoint), Height: int64(260 * types.EMUPerPoint)}
	grid := mustExpand(t, &stylishPanels{}, ctx, &vals, &StylishPanelsOverrides{Fill: true})
	body := grid.Rows[len(grid.Rows)-1].Cells[0].Shape.Text
	sizes := regexp.MustCompile(`"size":([0-9.]+)`).FindAllStringSubmatch(string(body), -1)
	if len(sizes) == 0 {
		t.Fatal("no bullet sizes")
	}
	if sz, _ := strconv.ParseFloat(sizes[0][1], 64); sz != stylishMidBodyPt {
		t.Errorf("bullets at %.0fpt, want the %.0fpt intermediate step", sz, stylishMidBodyPt)
	}
}
