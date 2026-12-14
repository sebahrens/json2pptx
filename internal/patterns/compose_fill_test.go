package patterns

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// Composition of a sparse exhibit (go-slide-creator-m273o, wave 18): sparse
// content takes the room by its type first (body 18 -> 20 -> 24, headings
// 24 -> 28) and by its row spacing second, never by empty box interiors. On a
// 16:9 content area the drawn block stands on at least composeMinUnion of the
// zone and none of its body text is under composeMinBodyPt.

const (
	composeMinUnion  = 0.60
	composeMinBodyPt = 16.0
)

// unionHeightPt is the height the grid's rows stand on: a growing row at the
// height it grows to (GrowMax), the others at their pinned height, plus the
// row gaps.
func unionHeightPt(g *jsonschema.ShapeGridInput) float64 {
	gap := g.RowGap
	if gap == 0 {
		gap = g.Gap
	}
	h := float64(len(g.Rows)-1) * gap
	for _, r := range g.Rows {
		row := r.MaxHeight
		if r.Grow > 0 && r.GrowMax > row {
			row = r.GrowMax
		}
		h += row
	}
	return h
}

// minBodyPt is the smallest text size of any cell that carries a paragraph of
// more than two words: the body copy of the exhibit, not a rule or a marker.
func minBodyPt(t *testing.T, g *jsonschema.ShapeGridInput) float64 {
	t.Helper()
	smallest := 1000.0
	var visit func(rows []jsonschema.GridRowInput)
	visit = func(rows []jsonschema.GridRowInput) {
		for _, row := range rows {
			for _, c := range row.Cells {
				if c == nil {
					continue
				}
				if c.Grid != nil {
					visit(c.Grid.Rows)
				}
				if c.Shape == nil || len(c.Shape.Text) == 0 {
					continue
				}
				for _, s := range paragraphSizesOf(t, c.Shape.Text) {
					smallest = min(smallest, s)
				}
			}
		}
	}
	visit(g.Rows)
	return smallest
}

func TestSparseExhibitsStandOnTheZoneAtBodyType(t *testing.T) {
	const w, h = 898.0, 360.0
	ctx := fillAreaCtx(w, h)

	pillars := StylishPanelsValues{
		{Title: "The board cannot see risks on one page", Body: []string{"Each function keeps its own register and reports to a different forum"}},
		{Title: "Cross-functional ownership is unclear", Body: []string{"Several risks cut across functions, and no single owner is named"}},
		{Title: "The second line sets policy and runs controls", Body: []string{"The same function writes the rules and operates the controls it checks"}},
	}
	roadmap := &PhaseRoadmapValues{}
	for i, d := range []string{"Selection by end of March", "Go-live before the 1 October freeze", "Build and go-live", "Decide on scaling to three more sites", "Full run-rate at the two sites"} {
		roadmap.Phases = append(roadmap.Phases, PhaseRoadmapPhase{Name: fmt.Sprintf("Phase %d", i+1), DateLabel: fmt.Sprintf("Q%d FY26", i%4+1), Description: d})
	}
	cards := `{"cells":[` + strings.Join([]string{
		`{"header":"Risk governance","body":"Who oversees, who decides, who challenges"}`,
		`{"header":"Risk appetite","body":"What the board will and will not accept"}`,
		`{"header":"Risk taxonomy","body":"One shared list of risk categories"}`,
		`{"header":"Assessment","body":"One method, one scale"}`,
		`{"header":"Controls","body":"Who owns a control, and how it is tested"}`,
		`{"header":"Monitoring","body":"What goes to which forum, and when"}`,
	}, ",") + `]}`
	timeline := TimelineHorizontalValues{
		{Label: "Foundation", Body: "Approve framework, taxonomy and appetite"},
		{Label: "Embed", Body: "One register and scale per division"},
		{Label: "Assure", Body: "Second-line challenge running"},
		{Label: "Mature", Body: "Risk information used in planning"},
	}

	cases := []struct {
		name string
		// pattern is true when the pattern's own rows are the whole block;
		// the dots timeline hands the rest of its height to the placement
		// policy's zoom (shapegrid compose.go), which the harness does not run.
		pattern bool
		grid    func() *jsonschema.ShapeGridInput
	}{
		{"three pillars", true, func() *jsonschema.ShapeGridInput {
			return mustExpand(t, &stylishPanels{}, ctx, &pillars, &StylishPanelsOverrides{Fill: true})
		}},
		{"five-phase roadmap", true, func() *jsonschema.ShapeGridInput {
			return mustExpand(t, &phaseRoadmap{}, ctx, roadmap, &PhaseRoadmapOverrides{})
		}},
		{"six open cards", true, func() *jsonschema.ShapeGridInput {
			p, _ := Default().Get("card-grid")
			vals := p.NewValues()
			if err := json.Unmarshal([]byte(cards), vals); err != nil {
				t.Fatal(err)
			}
			return mustExpand(t, p, ctx, vals, nil)
		}},
		{"four-stop timeline", false, func() *jsonschema.ShapeGridInput {
			return mustExpand(t, &timelineHorizontal{}, ctx, &timeline, &TimelineHorizontalOverrides{})
		}},
	}
	for _, c := range cases {
		grid := c.grid()
		if got := unionHeightPt(grid) / h; c.pattern && got < composeMinUnion {
			t.Errorf("%s: the block stands on %.0f%% of the content area, want at least %.0f%%", c.name, got*100, composeMinUnion*100)
		}
		if got := minBodyPt(t, grid); got < composeMinBodyPt {
			t.Errorf("%s: the smallest body text is %vpt, want at least %vpt", c.name, got, composeMinBodyPt)
		}
	}
}

// Sparse pillars step their body above the 18pt lead step, and the paragraphs
// at that step carry the figure mark that keeps shapegrid's snap from taking
// them back to 18pt.
func TestSparsePillarsStepAboveTheLeadAndKeepIt(t *testing.T) {
	ctx := fillAreaCtx(898, 360)
	vals := StylishPanelsValues{
		{Title: "One owner", Body: []string{"One global owner per process"}},
		{Title: "Standardise", Body: []string{"No variants of one process"}},
		{Title: "Control", Body: []string{"Built in, not added"}},
	}
	grid := mustExpand(t, &stylishPanels{}, ctx, &vals, &StylishPanelsOverrides{Fill: true})
	body := grid.Rows[len(grid.Rows)-1].Cells[0].Shape.Text
	sizes := paragraphSizesOf(t, body)
	if sizes[0] <= scaleLeadPt {
		t.Fatalf("sparse pillar bullets set at %vpt, want a step above the %vpt lead", sizes[0], scaleLeadPt)
	}
	if !strings.Contains(string(body), `"figure":true`) {
		t.Errorf("a body at %vpt is not marked figure, so the render snap would take it back to the lead step: %s", sizes[0], body)
	}
}
