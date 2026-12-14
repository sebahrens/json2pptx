package patterns

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// Fill harness (go-slide-creator-m273o, owner review of the road to 9/10): a
// pattern that draws a panel draws it to its content. The harness expands a
// pattern at sparse, medium and dense content, reads the shapes it drew and
// asserts, for every filled panel that carries text:
//
//   - the text fills at least panelMinFill of the panel's inner height (the
//     panel's tallest possible height less its text margins), so no panel is a
//     tall pale slab around a line or two;
//   - the smallest paragraph is at least 12pt.

const panelMinFill = 0.5

type drawnPanel struct {
	row     int
	col     int
	textPt  float64 // height the text needs at the panel's width
	innerPt float64 // tallest the panel may draw, less its text margins
	minSize float64
}

// drawnPanels lists the filled text panels of a grid. colW is one column's
// text width; the panel's height is its row's grow cap when the row grows,
// else its max height.
func drawnPanels(t *testing.T, ctx ExpandContext, grid *jsonschema.ShapeGridInput, cols int) []drawnPanel {
	t.Helper()
	contentW, _ := contentAreaPt(ctx)
	gap := grid.ColGap
	if gap == 0 {
		gap = grid.Gap
	}
	colW := equalColumnWidthPt(contentW, cols, gap) - 2*defaultShapeInsetLRPt
	var out []drawnPanel
	for ri, row := range grid.Rows {
		h := row.MaxHeight
		if row.Grow > 0 && row.GrowMax > 0 {
			h = row.GrowMax
		}
		for ci, c := range row.Cells {
			if c == nil || c.Shape == nil || len(c.Shape.Text) == 0 {
				continue
			}
			fill := strings.TrimSpace(string(c.Shape.Fill))
			if fill == "" || fill == string(noFill) || fill == "null" {
				continue
			}
			// A heading ribbon is not a panel: only a row that grows or has
			// bullet text is read, and a ribbon is one short line.
			if !strings.Contains(string(c.Shape.Text), `"bullet"`) && row.Grow == 0 {
				continue
			}
			sizes := paragraphSizesOf(t, c.Shape.Text)
			minSize := sizes[0]
			for _, s := range sizes {
				minSize = min(minSize, s)
			}
			out = append(out, drawnPanel{
				row: ri, col: ci,
				textPt:  shapeTextHeightPt(ctx.Theme.BodyFont, c.Shape.Text, colW),
				innerPt: h - 2*defaultShapeInsetTBPt,
				minSize: minSize,
			})
		}
	}
	return out
}

func assertPanelsFilled(t *testing.T, label string, ctx ExpandContext, grid *jsonschema.ShapeGridInput, cols int) {
	t.Helper()
	panels := drawnPanels(t, ctx, grid, cols)
	if len(panels) == 0 {
		t.Fatalf("%s: no filled text panel was drawn", label)
	}
	for _, p := range panels {
		if p.innerPt <= 0 {
			continue
		}
		if ratio := p.textPt / p.innerPt; ratio < panelMinFill {
			t.Errorf("%s: panel r%dc%d text fills %.0f%% of its inner height (%.0fpt of %.0fpt), want at least %.0f%%",
				label, p.row, p.col, ratio*100, p.textPt, p.innerPt, panelMinFill*100)
		}
		if p.minSize < scaleBodyPt {
			t.Errorf("%s: panel r%dc%d text is %vpt, want at least %vpt", label, p.row, p.col, p.minSize, scaleBodyPt)
		}
	}
}

func TestPillarPanelsHugTheirTextAtEveryDensity(t *testing.T) {
	p := &stylishPanels{}
	bullets := func(n int, long bool) []string {
		var out []string
		for i := 0; i < n; i++ {
			b := fmt.Sprintf("Point %d of the pillar", i+1)
			if long {
				b = fmt.Sprintf("A long bullet %d that runs across several lines of the column", i+1)
			}
			out = append(out, b)
		}
		return out
	}
	densities := []struct {
		name  string
		items int
		n     int
		long  bool
	}{
		{"sparse", 3, 1, false}, {"medium", 3, 2, false}, {"dense", 3, 3, true}, {"four", 4, 2, true},
	}
	for _, area := range []struct {
		name string
		w, h float64
	}{{"16:9", 898, 360}, {"4:3", 612, 380}} {
		for _, d := range densities {
			var vals StylishPanelsValues
			for i := 0; i < d.items; i++ {
				vals = append(vals, StylishPanelsItem{Title: fmt.Sprintf("Pillar %d", i+1), Body: bullets(d.n, d.long)})
			}
			ctx := fillAreaCtx(area.w, area.h)
			grid := mustExpand(t, p, ctx, &vals, &StylishPanelsOverrides{Fill: true})
			assertPanelsFilled(t, area.name+" "+d.name, ctx, grid, d.items)
		}
	}
}

func TestPhaseRoadmapPanelsHoldDeliverablesAtEveryDensity(t *testing.T) {
	p := &phaseRoadmap{}
	desc := func(n int) string {
		var lines []string
		for i := 0; i < n; i++ {
			lines = append(lines, fmt.Sprintf("- Deliverable %d for the phase", i+1))
		}
		return strings.Join(lines, "\n")
	}
	for _, area := range []struct {
		name string
		w, h float64
	}{{"16:9", 898, 360}, {"4:3", 612, 380}} {
		for _, n := range []int{2, 3, 4} {
			vals := &PhaseRoadmapValues{}
			for i := 0; i < 4; i++ {
				vals.Phases = append(vals.Phases, PhaseRoadmapPhase{Name: fmt.Sprintf("Phase %d", i+1), DateLabel: "Q1", Description: desc(n)})
			}
			ctx := fillAreaCtx(area.w, area.h)
			grid := mustExpand(t, p, ctx, vals, &PhaseRoadmapOverrides{})
			assertPanelsFilled(t, fmt.Sprintf("%s %d deliverables", area.name, n), ctx, grid, 4)
		}
	}
}
