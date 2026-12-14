package patterns

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-m273o (road to 9/10, decision 3): a sparse exhibit uses the
// room. Type steps up the ladder before whitespace is left, and a set whose
// type is at the ceiling still stands on most of the content area.

func fillAreaCtx(w, h float64) ExpandContext {
	ctx := testThemeCtx()
	ctx.LayoutBounds = LayoutBounds{Width: int64(w * types.EMUPerPoint), Height: int64(h * types.EMUPerPoint)}
	return ctx
}

func TestSparsePillarsFillTheContentArea(t *testing.T) {
	p := &stylishPanels{}
	items := StylishPanelsValues{
		{Title: "One process, one owner", Body: []string{"One global owner per process"}},
		{Title: "Partner close, process remote", Body: []string{"Partnering stays with the business"}},
		{Title: "Standardise before automating", Body: []string{"No automating four variants"}},
		{Title: "Decide once, at the lowest level", Body: []string{"Decisions where the trade-off is seen"}},
		{Title: "Controls built in", Body: []string{"Controls designed into processes"}},
	}
	for _, area := range []struct {
		name string
		w, h float64
	}{{"wide", 898, 360}, {"narrow", 612, 300}} {
		for _, n := range []int{3, 4, 5} {
			vals := append(StylishPanelsValues(nil), items[:n]...)
			grid := mustExpand(t, p, fillAreaCtx(area.w, area.h), &vals, &StylishPanelsOverrides{Fill: true})
			if got := blockHeightPt(grid) / area.h; got < 0.55 {
				t.Errorf("%s n=%d: sparse pillars stand on %.0f%% of the content area, want at least 55%%", area.name, n, got*100)
			}
		}
	}
}

func TestSparsePanelsOnANarrowAreaStepTheirTypeUp(t *testing.T) {
	p := &stylishPanels{}
	vals := StylishPanelsValues{
		{Title: "Own the risks", Body: []string{"Run the controls"}},
		{Title: "Challenge", Body: []string{"Set the policy"}},
		{Title: "Assure", Body: []string{"Test independently"}},
	}
	grid := mustExpand(t, p, fillAreaCtx(612, 300), &vals, &StylishPanelsOverrides{Fill: true})
	if got := maxTextSize(t, grid.Rows[len(grid.Rows)-1].Cells[0].Shape.Text); got < scaleLeadPt {
		t.Errorf("sparse bullets on a narrow area = %vpt, want the lead step %vpt", got, scaleLeadPt)
	}
}

func TestSparseQuotesTakeTheLeadStep(t *testing.T) {
	p, _ := Default().Get("quote-cluster")
	vals := &QuoteClusterValues{Quotes: []QuoteClusterItem{
		{Text: "My nurses are ready. They want to know someone stands next to them at three in the morning.", Name: "Lead surgical matron"},
		{Text: "I will not sign until I have watched a discharge go from the ward to the robot.", Name: "Chief pharmacist"},
	}}
	// quoteSize is the quote's own size: the smallest paragraph of its cell
	// (the mark line above it is set larger).
	quoteSize := func(ctx ExpandContext) float64 {
		grid := mustExpand(t, p, ctx, vals, &QuoteClusterOverrides{Style: "open"})
		for _, row := range grid.Rows {
			for _, c := range row.Cells {
				if c != nil && c.Shape != nil && strings.Contains(string(c.Shape.Text), "nurses") {
					sizes := paragraphSizesOf(t, c.Shape.Text)
					best := sizes[0]
					for _, s := range sizes {
						best = min(best, s)
					}
					return best
				}
			}
		}
		t.Fatal("quote cell not found")
		return 0
	}
	ctx := fillAreaCtx(898, 360)
	if got := quoteSize(ctx); got < scaleLeadPt {
		t.Errorf("two short quotes are set at %vpt, want at least the lead step %vpt", got, scaleLeadPt)
	}
	ctx.TypeScale = typeScaleCompact
	if got := quoteSize(ctx); got > scaleSubheadPt {
		t.Errorf("a compact deck sets the quote at %vpt, want at most %vpt", got, scaleSubheadPt)
	}
}

func TestChecklistStateIsAStatusColumn(t *testing.T) {
	out, err := expandVisual(t, "checklist", `{"items":[{"label":"Staff trained","state":"done"},{"label":"Interface retested","state":"open"},{"label":"Rota filled","state":"blocked"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"done", "open", "blocked"} {
		if !strings.Contains(out, `"content":"`+word+`"`) {
			t.Errorf("state %q is not a cell of its own: %s", word, out)
		}
	}
	if strings.Contains(out, " — ") {
		t.Errorf("a state is a trailing dash on its label: %s", out)
	}
}
