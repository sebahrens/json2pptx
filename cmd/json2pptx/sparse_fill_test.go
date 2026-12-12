package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/fitfindings"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// sparseFillCase is a pattern with the sparse content an agent writes when the
// idea is short (a label per step, two markers on an axis) and the share of
// the content frame the exhibit must cover for it: the product bar is an
// exhibit that uses the frame the way a designed one does, not a thin band in
// the middle of the slide (go-slide-creator-yuw4b, go-slide-creator-ivzyl).
type sparseFillCase struct {
	name, pattern, values string
	// minShare is the least share of the frame's area the ink's bounding box
	// takes, minSpanY the least share of its height, maxAbove the most empty
	// above it (as a share of the frame height).
	minShare, minSpanY, maxAbove float64
	// minTextPt is the smallest worded text the exhibit may set.
	minTextPt float64
}

// A lone card-grid card is not a case: one heading and one sentence are a
// statement, and no geometry honestly fills a frame with it (the engine
// already sets it at the display / lead steps). It stays reported as
// EXHIBIT_FLOATING so an agent merges it or picks a statement kind.
var sparseFillCases = []sparseFillCase{
	{name: "spectrum of two markers", pattern: "spectrum",
		values:   `{"left_label":"Centralised","right_label":"Distributed","markers":[{"label":"Today","position":0.25},{"label":"Target","position":0.75}],"highlight":"Target"}`,
		minShare: 0.15, minSpanY: 0.8, maxAbove: 0.15, minTextPt: 18},
	{name: "timeline of four stops", pattern: "timeline-horizontal",
		values:   `[{"label":"Discovery","date":"Q1"},{"label":"Pilot","date":"Q2"},{"label":"Scale-up","date":"Q3"},{"label":"Handover","date":"Q4"}]`,
		minShare: 0.48, minSpanY: 0.6, maxAbove: 0.2, minTextPt: 18},
	{name: "process-flow of four long labels", pattern: "process-flow",
		values:   `{"steps":[{"label":"Team files the change request with an impact assessment","type":"step"},{"label":"Security and architecture review the design","type":"step","highlight":true},{"label":"Change board approves a release window","type":"step"},{"label":"Release is deployed and monitored for a week","type":"step"}]}`,
		minShare: 0.55, minSpanY: 0.55, maxAbove: 0.2, minTextPt: 14},
	{name: "card-grid of two", pattern: "card-grid",
		values:   `{"cells":[{"header":"Starter","body":"For individuals and small teams starting out"},{"header":"Professional","body":"For growing teams that need more power"}]}`,
		minShare: 0.6, minSpanY: 0.6, maxAbove: 0.2, minTextPt: 14},
	{name: "pillars of three", pattern: "stylish-panels",
		values:   `[{"title":"Strategy","body":["Market analysis","Growth targets"]},{"title":"Execution","body":["Sprint planning","Risk management"]},{"title":"Measurement","body":["KPI tracking","Quarterly reviews"]}]`,
		minShare: 0.55, minSpanY: 0.6, maxAbove: 0.2, minTextPt: 14},
	{name: "kpi-5up row", pattern: "kpi-5up",
		values:   `[{"big":"$4.2M","small":"ARR"},{"big":"127%","small":"NRR"},{"big":"12d","small":"Sales cycle"},{"big":"98%","small":"CSAT"},{"big":"42","small":"NPS"}]`,
		minShare: 0.5, minSpanY: 0.5, maxAbove: 0.25, minTextPt: 14},
	{name: "kpi-3up row", pattern: "kpi-3up",
		values:   `[{"big":"$4.2M","small":"ARR"},{"big":"127%","small":"NRR"},{"big":"12d","small":"Sales cycle"}]`,
		minShare: 0.5, minSpanY: 0.5, maxAbove: 0.25, minTextPt: 14},
	{name: "decision-tree of three", pattern: "decision-tree",
		values:   `{"nodes":[{"id":"root","label":"What drives the gap?"},{"edge":"Market","id":"demand","label":"Demand","parent":"root","status":"open"},{"edge":"Execution","id":"delivery","label":"Delivery","parent":"root","status":"confirmed"}]}`,
		minShare: 0.45, minSpanY: 0.6, maxAbove: 0.2, minTextPt: 12},
	{name: "arch-stack of three tiers", pattern: "arch-stack",
		values:   `{"tiers":[{"label":"Channels","components":["Web","Mobile app"]},{"label":"Services","components":["Orders","Pricing","Billing"]},{"label":"Data","components":["Operational DB","Lakehouse"]}]}`,
		minShare: 0.55, minSpanY: 0.6, maxAbove: 0.2, minTextPt: 14},
}

// sparseFillMeasure is where a sparse exhibit's ink sits in the content frame.
type sparseFillMeasure struct {
	share, spanY, above, below float64
	minPt                      float64
	floating, small            int
}

func measureSparseFill(t *testing.T, tpl string, c sparseFillCase) sparseFillMeasure {
	t.Helper()
	a := loadTemplateAnalysis(t, tpl)
	deck := PresentationInput{Slides: []SlideInput{titledPatternSlide(c.pattern, json.RawMessage(c.values))}}
	// The ink is what the engine's own findings measure: the visible
	// rectangles (a text block, not the tall cell around it), so a hairline
	// axis in a tall cell does not count as filled.
	m := sparseFillMeasure{minPt: math.Inf(1)}
	measured := false
	findings := fitfindings.CollectGeometry(&deck, a.Layouts, a.SlideWidth, a.SlideHeight, &a.Theme, func(u fitfindings.SlideUsage) {
		measured = true
		m.share, m.spanY, m.below = u.Frac, u.Span, u.LowerBand
		m.above = math.Max(1-u.Span-u.LowerBand, 0)
	})
	if !measured {
		t.Fatalf("%s on %s: no usage measured", c.name, tpl)
	}
	for _, f := range findings {
		switch f.Code {
		case patterns.ErrCodeExhibitFloating:
			m.floating++
		case patterns.ErrCodeExhibitTextSmall:
			m.small++
		}
	}
	// The smallest worded size, from the resolved cells.
	slide := deck.Slides[0]
	grid := expandSlidePatternGrid(&slide, 0, a.SlideWidth, a.SlideHeight, &a.Theme)
	slide.ShapeGrid = grid
	geom := resolveGridGeometry(slide, a.Layouts, a.SlideWidth, a.SlideHeight)
	if res := resolveGridForStructural(grid, geom.OverrideBounds, geom.Zone, a.SlideWidth, a.SlideHeight); res != nil {
		for _, cell := range res.Cells {
			if cell.Kind == shapegrid.CellKindShape && cell.ShapeSpec != nil {
				for _, pt := range sparseExhibitWordSizes(cell.ShapeSpec.Text) {
					m.minPt = math.Min(m.minPt, pt)
				}
			}
		}
	}
	return m
}

// A sparse exhibit alone on a slide uses the frame: it covers the share the
// case names, starts near the top of the frame, sets text at the template's
// body size or more, and raises neither EXHIBIT_FLOATING nor
// EXHIBIT_TEXT_SMALL on the engine's own output.
func TestSparseExhibitsUseTheFrame(t *testing.T) {
	templates := []string{"midnight-blue", "p-style"}
	for _, tpl := range templates {
		if _, err := os.Stat(filepath.Join("..", "..", "templates", tpl+".pptx")); err != nil {
			t.Logf("template %s not present; skipped", tpl)
			continue
		}
		for _, c := range sparseFillCases {
			m := measureSparseFill(t, tpl, c)
			t.Log(fmt.Sprintf("FILL %-14s %-34s share=%3.0f%% spanY=%3.0f%% above=%3.0f%% below=%3.0f%% minPt=%4.1f floating=%d small=%d",
				tpl, c.name, 100*m.share, 100*m.spanY, 100*m.above, 100*m.below, m.minPt, m.floating, m.small))
			if m.share < c.minShare {
				t.Errorf("%s on %s: the exhibit covers %.0f%% of the frame, want at least %.0f%%", c.name, tpl, 100*m.share, 100*c.minShare)
			}
			if m.spanY < c.minSpanY {
				t.Errorf("%s on %s: the exhibit spans %.0f%% of the frame's height, want at least %.0f%%", c.name, tpl, 100*m.spanY, 100*c.minSpanY)
			}
			if m.above > c.maxAbove {
				t.Errorf("%s on %s: %.0f%% of the frame is empty above the exhibit, want at most %.0f%%", c.name, tpl, 100*m.above, 100*c.maxAbove)
			}
			if m.minPt < c.minTextPt {
				t.Errorf("%s on %s: the smallest text is %.1fpt, want at least %.0fpt", c.name, tpl, m.minPt, c.minTextPt)
			}
			if m.floating > 0 || m.small > 0 {
				t.Errorf("%s on %s: EXHIBIT_FLOATING x%d, EXHIBIT_TEXT_SMALL x%d on the engine's own output", c.name, tpl, m.floating, m.small)
			}
		}
	}
}
