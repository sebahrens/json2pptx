package patterns

import (
	"encoding/json"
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

// 0.48: the 14pt step under an 18pt heading (the flat 18/18 step is no longer drawn, W19AUTOFIT) hugs at 49%.
const panelMinFill = 0.48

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

// Medium-density pillars (three two-line bullets in each of three panels) take
// the lead step: 18pt bullets over an 18pt heading, so the set stands on most
// of the content area instead of setting 14pt in a short band over an empty
// lower half (go-slide-creator-m273o, owner review).
func TestDensePillarsTakeTheLeadStep(t *testing.T) {
	p := &stylishPanels{}
	var vals StylishPanelsValues
	for _, title := range []string{"Panel one", "Panel two", "Panel three"} {
		vals = append(vals, StylishPanelsItem{Title: title, Body: []string{
			"A long first bullet that runs across several lines of the column",
			"A second long bullet that also runs across several lines",
			"A third bullet of similar length to the other two bullets",
		}})
	}
	ctx := fillAreaCtx(860, 320)
	grid := mustExpand(t, p, ctx, &vals, &StylishPanelsOverrides{Fill: true})
	body := grid.Rows[len(grid.Rows)-1].Cells[0]
	for _, size := range paragraphSizesOf(t, body.Shape.Text) {
		if size != scaleLeadPt {
			t.Fatalf("medium-density pillar bullets set at %vpt, want the %vpt lead step", size, scaleLeadPt)
		}
	}
	if got := blockHeightPt(grid) / 320; got > 0.9 {
		t.Errorf("pillars at the lead step stand on %.0f%% of the content area, want under 90%%", got*100)
	}
}

// One rule for every exhibit whose panels hug their text: the block hangs from
// the top of the content zone under the title, it does not float at the
// optical centre with a gap above and below it.
func TestHuggingExhibitsHangFromTheTop(t *testing.T) {
	ctx := fillAreaCtx(898, 360)
	pillars := StylishPanelsValues{
		{Title: "One owner", Body: []string{"One global owner per process"}},
		{Title: "Standardise", Body: []string{"No variants of one process"}},
		{Title: "Control", Body: []string{"Built in, not added"}},
	}
	grid := mustExpand(t, &stylishPanels{}, ctx, &pillars, &StylishPanelsOverrides{Fill: true})
	if grid.VerticalAlign != hugVerticalAlign {
		t.Errorf("hugging pillars vertical_align = %q, want %q", grid.VerticalAlign, hugVerticalAlign)
	}
	roadmap := &PhaseRoadmapValues{}
	for i := 0; i < 4; i++ {
		roadmap.Phases = append(roadmap.Phases, PhaseRoadmapPhase{Name: fmt.Sprintf("Phase %d", i+1), DateLabel: "Q1", Description: "- Deliverable one\n- Deliverable two"})
	}
	grid = mustExpand(t, &phaseRoadmap{}, ctx, roadmap, &PhaseRoadmapOverrides{})
	if grid.VerticalAlign != hugVerticalAlign {
		t.Errorf("roadmap with panels vertical_align = %q, want %q", grid.VerticalAlign, hugVerticalAlign)
	}
}

// A card or a comparison row never stands in a tile taller than its text
// needs: at sparse, medium and dense content every filled text cell is at
// least panelMinFill full, and no text sets under 12pt.
func TestCardAndComparisonTilesHugAtEveryDensity(t *testing.T) {
	long := "A longer point that runs across several lines of the column width"
	cards := func(n int, body string) string {
		var cs []string
		for i := 0; i < n; i++ {
			c := fmt.Sprintf(`{"header":"Card %d"`, i+1)
			if body != "" {
				c += fmt.Sprintf(`,"body":%q`, body)
			}
			cs = append(cs, c+"}")
		}
		return `{"cells":[` + strings.Join(cs, ",") + `]}`
	}
	cmp := func(n int, s string) string {
		var rs []string
		for i := 0; i < n; i++ {
			rs = append(rs, fmt.Sprintf(`{"left":%q,"right":%q}`, s, s))
		}
		return `{"headers":["Build","Buy"],"rows":[` + strings.Join(rs, ",") + `]}`
	}
	cases := []struct{ pattern, name, values string }{
		{"card-grid", "names", cards(3, "")},
		{"card-grid", "one-line bodies", cards(3, "One line body")},
		{"card-grid", "long bodies", cards(3, long+". "+long)},
		{"comparison-2col", "sparse", cmp(1, "Short point")},
		{"comparison-2col", "medium", cmp(3, "Short point")},
		{"comparison-2col", "dense", cmp(5, long)},
	}
	for _, area := range []struct {
		name string
		w, h float64
	}{{"16:9", 898, 360}, {"4:3", 612, 380}} {
		for _, c := range cases {
			p, ok := Default().Get(c.pattern)
			if !ok {
				t.Fatalf("%s is not registered", c.pattern)
			}
			vals := p.NewValues()
			if err := json.Unmarshal([]byte(c.values), vals); err != nil {
				t.Fatalf("%s %s: %v", c.pattern, c.name, err)
			}
			ctx := fillAreaCtx(area.w, area.h)
			grid := mustExpand(t, p, ctx, vals, nil)
			cols := 1
			_ = json.Unmarshal(grid.Columns, &cols)
			for _, pn := range drawnTiles(t, ctx, grid, max(cols, 1)) {
				if pn.innerPt > 0 && pn.textPt/pn.innerPt < panelMinFill {
					t.Errorf("%s %s %s: tile r%dc%d text fills %.0f%% of its inner height (%.0fpt of %.0fpt), want at least %.0f%%",
						area.name, c.pattern, c.name, pn.row, pn.col, pn.textPt/pn.innerPt*100, pn.textPt, pn.innerPt, panelMinFill*100)
				}
				if pn.minSize < scaleBodyPt {
					t.Errorf("%s %s %s: tile r%dc%d text is %vpt, want at least %vpt", area.name, c.pattern, c.name, pn.row, pn.col, pn.minSize, scaleBodyPt)
				}
			}
		}
	}
}

// drawnTiles lists every filled cell that holds text and sits in a row with a
// pinned height: the tile is that row's height, not a cell's own.
func drawnTiles(t *testing.T, ctx ExpandContext, grid *jsonschema.ShapeGridInput, cols int) []drawnPanel {
	t.Helper()
	contentW, _ := contentAreaPt(ctx)
	gap := grid.ColGap
	if gap == 0 {
		gap = grid.Gap
	}
	colW := equalColumnWidthPt(contentW, cols, gap) - 2*defaultShapeInsetLRPt
	var out []drawnPanel
	for ri, row := range grid.Rows {
		if row.MaxHeight <= 0 {
			continue
		}
		for ci, c := range row.Cells {
			if c == nil || c.Shape == nil || len(c.Shape.Text) == 0 || c.ColSpan > 1 {
				continue
			}
			fill := strings.TrimSpace(string(c.Shape.Fill))
			if fill == "" || fill == string(noFill) || fill == "null" {
				continue
			}
			sizes := paragraphSizesOf(t, c.Shape.Text)
			minSize := sizes[0]
			for _, s := range sizes {
				minSize = min(minSize, s)
			}
			out = append(out, drawnPanel{row: ri, col: ci, minSize: minSize,
				textPt:  shapeTextHeightPt(ctx.Theme.BodyFont, c.Shape.Text, colW),
				innerPt: row.MaxHeight - 2*defaultShapeInsetTBPt})
		}
	}
	return out
}
