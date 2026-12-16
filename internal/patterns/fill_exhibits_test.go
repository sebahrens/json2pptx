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

// A sparse set of pillars is a band of hugging tiles, not a tall tile around
// one line: the type steps up, the tile follows its text (panel_fill_harness_test.go
// asserts the text fills at least half of each tile).
func TestSparsePillarsHugTheirText(t *testing.T) {
	p := &stylishPanels{}
	vals := StylishPanelsValues{
		{Title: "One owner", Body: []string{"One global owner per process"}},
		{Title: "Standardise", Body: []string{"No variants of one process"}},
		{Title: "Control", Body: []string{"Built in, not added"}},
	}
	ctx := fillAreaCtx(898, 360)
	grid := mustExpand(t, p, ctx, &vals, &StylishPanelsOverrides{Fill: true})
	if got := blockHeightPt(grid) / 360; got > 0.55 {
		t.Errorf("sparse pillars stand on %.0f%% of the content area, want a hugging band under 55%%", got*100)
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
	// quoteSize is the size of the paragraph that holds the quote's words, not
	// the mark above it or the attribution under it.
	quoteSize := func(ctx ExpandContext) float64 {
		grid := mustExpand(t, p, ctx, vals, &QuoteClusterOverrides{Style: "open"})
		for _, row := range grid.Rows {
			for _, c := range row.Cells {
				if c != nil && c.Shape != nil && strings.Contains(string(c.Shape.Text), "nurses") {
					for _, para := range quoteCellParas(t, c).Paragraphs {
						if strings.Contains(para.Content, "nurses") {
							return para.Size
						}
					}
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
