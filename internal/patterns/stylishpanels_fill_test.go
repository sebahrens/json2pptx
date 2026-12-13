package patterns

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-itzg1: five pillars with a few short lines (overrides.fill,
// set by the pillars kind) stand on at least 75% of the content area with a
// tinted tile under each heading and bullets at no less than the 12pt body
// step, on a wide and on a narrow slide, whether the lines carry numbers or
// not.
func TestStylishPanelsFillStandsOnTheContentArea(t *testing.T) {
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
				if got := blockHeightPt(grid) / area.h; got < 0.75 || got > 1.0 {
					t.Errorf("%s %s n=%d: block is %.0f%% of the content area, want 75-100%%", area.name, name, n, got*100)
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
	// Without fill the block still hugs its content (the open default).
	ctx := testThemeCtx()
	ctx.LayoutBounds = LayoutBounds{Width: int64(898 * types.EMUPerPoint), Height: int64(360 * types.EMUPerPoint)}
	vals := append(StylishPanelsValues(nil), numberless...)
	if got := blockHeightPt(mustExpand(t, p, ctx, &vals, nil)) / 360; got >= 0.75 {
		t.Errorf("default open panels fill %.0f%%; the fill is the pillars kind's override", got*100)
	}
}
