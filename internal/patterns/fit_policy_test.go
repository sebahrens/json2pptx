package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

func TestFitPolicyTable(t *testing.T) {
	want := map[string]shapegrid.FitPolicy{
		"stat-hero": shapegrid.FitFull, "pull-quote": shapegrid.FitNone,
		"spectrum": shapegrid.FitNone, "kpi-inline": shapegrid.FitNone,
		"before-after-compact": shapegrid.FitNone, "process-flow-compact": shapegrid.FitFull,
		"exec-summary": shapegrid.FitFull, "kpi-3up": shapegrid.FitFull, "phase-roadmap": shapegrid.FitFull,
	}
	reg := Default()
	for name, policy := range want {
		p, ok := reg.Get(name)
		if !ok {
			t.Fatalf("pattern %q not registered", name)
		}
		if got := FitPolicyOf(p); got != policy {
			t.Errorf("%s: FitPolicyOf = %d, want %d", name, got, policy)
		}
	}
	// Not alone on the slide, every supporting band keeps its geometry.
	for _, name := range []string{"process-flow-compact", "kpi-inline", "spectrum", "before-after-compact"} {
		p, _ := reg.Get(name)
		if got := FitPolicyForNested(p); got != shapegrid.FitNone {
			t.Errorf("%s nested: %d, want FitNone", name, got)
		}
	}
	p, _ := reg.Get("stat-hero")
	if FitPolicyForNested(p) != shapegrid.FitFull {
		t.Error("a nested stat-hero stays FitFull")
	}
}

func compactGrid() *jsonschema.ShapeGridInput {
	cell := func() *jsonschema.GridCellInput {
		return &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{TypeScale: "compact"}}
	}
	return &jsonschema.ShapeGridInput{Rows: []jsonschema.GridRowInput{
		{Cells: []*jsonschema.GridCellInput{cell(), {Grid: &jsonschema.ShapeGridInput{Rows: []jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{cell()}}}}}}},
	}}
}

func TestReleasePeerPinsOnlyUnderFitTree(t *testing.T) {
	deferToFit = true
	t.Cleanup(func() { deferToFit = false })
	g := compactGrid()
	ReleasePeerPins(ExpandContext{}, "exec-summary", g)
	if g.Rows[0].Cells[0].Shape.TypeScale != "compact" {
		t.Fatal("FitTree off: the peer pin must stay (byte-identical output)")
	}
	g = compactGrid()
	ReleasePeerPins(ExpandContext{FitTree: true}, "exec-summary", g)
	if g.Rows[0].Cells[0].Shape.TypeScale != "" || g.Rows[0].Cells[1].Grid.Rows[0].Cells[0].Shape.TypeScale != "" {
		t.Error("FitTree on: the peer pin becomes a preferred size, nested grids included")
	}
	g = compactGrid()
	ReleasePeerPins(ExpandContext{FitTree: true, TypeScale: "compact"}, "exec-summary", g)
	if g.Rows[0].Cells[0].Shape.TypeScale != "compact" {
		t.Error("an authored compact keeps its meaning under FitTree")
	}
	g = compactGrid()
	ReleasePeerPins(ExpandContext{FitTree: true}, "pyramid", g)
	if g.Rows[0].Cells[0].Shape.TypeScale != "compact" {
		t.Error("a pattern outside the peer-pinned set is untouched")
	}
}

func TestPinAuthoredSizes(t *testing.T) {
	text := textBox{Paragraphs: []textPara{{Content: "a", Size: 20}, {Content: "b", Size: 14}}}.json()
	grid := func() *jsonschema.ShapeGridInput {
		return &jsonschema.ShapeGridInput{Rows: []jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{{Shape: &jsonschema.ShapeSpecInput{Text: text}}}}}}
	}
	ovr := map[string]any{"header_size": 20, "big_size": 14}
	g := grid()
	PinAuthoredSizes(ExpandContext{}, ovr, g)
	if string(g.Rows[0].Cells[0].Shape.Text) != string(text) {
		t.Fatal("FitTree off: text must be byte-identical")
	}
	PinAuthoredSizes(ExpandContext{FitTree: true}, ovr, g)
	got := string(g.Rows[0].Cells[0].Shape.Text)
	if strings.Count(got, `"pin":true`) != 1 {
		t.Fatalf("exactly the header_size paragraph is pinned (big_size is a start size): %s", got)
	}
	var back textBox
	if err := json.Unmarshal(g.Rows[0].Cells[0].Shape.Text, &back); err != nil {
		t.Fatal(err)
	}
}

func TestFitTreeKeepsStylishTilesContentSized(t *testing.T) {
	deferToFit = true
	t.Cleanup(func() { deferToFit = false })
	// A sparse-but-real set whose tile the grown path takes toward the area.
	vals := StylishPanelsValues{
		{Title: "Pricing", Body: []string{"+EUR 14m from list-price reset across the five largest regions", "3 of 5 regions repriced in 2027 with a floor", "Contract renewals reset on the new list"}},
		{Title: "Procurement", Body: []string{"+EUR 11m from category consolidation of tail suppliers", "Top 40 suppliers renegotiated", "Single-source risks reviewed"}},
		{Title: "Footprint", Body: []string{"+EUR 8m from two plant closures in the north", "Lease exits phased over 18 months", "Sites mothballed first"}},
	}
	p := &stylishPanels{}
	height := func(on bool) float64 {
		ctx := testThemeCtx()
		ctx.LayoutBounds = LayoutBounds{Width: int64(898 * types.EMUPerPoint), Height: int64(480 * types.EMUPerPoint)}
		ctx.FitTree = on
		v := vals
		return blockHeightPt(mustExpand(t, p, ctx, &v, &StylishPanelsOverrides{Fill: true}))
	}
	off, on := height(false), height(true)
	if on > off {
		t.Errorf("FitTree tile block %.1fpt exceeds the grown one %.1fpt", on, off)
	}
	t.Logf("fill off=%.1fpt on=%.1fpt", off, on)
}
