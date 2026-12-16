package shapegrid

import (
	"math"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// stripBox is a chevron-strip-like grid whose Bounds is a content-sized box
// (a pattern's own height cap) inside the slide's taller free zone: a label row
// and a description row held as percentages of the box.
func stripBox(withZone bool) *Grid {
	zone := fitZone()
	box := pptx.RectEmu{X: zone.X, Y: zone.Y, CX: zone.CX, CY: PtToEMU(144)}
	label := func(s string) Cell {
		return Cell{Shape: &ShapeSpec{Geometry: "rect", Fill: []byte(`"accent1"`), Text: fitText(para(s, 14, "bold"))}}
	}
	desc := func(s string) Cell { return plain(fitText(para(s, 14))) }
	g := &Grid{
		Bounds: box, Columns: []float64{33.3, 33.3, 33.4}, VAlign: VAlignAuto, RowGap: 8, FitTree: true,
		Rows: []Row{
			{Height: 40, Cells: []Cell{label("Risk owner"), label("Committee"), label("Board")}},
			{Cells: []Cell{desc("Same day."), desc("Within the week."), desc("Next meeting")}},
		},
	}
	g.AnchorY = zone.Y // the template's body line: a top-placed block hangs from it
	if withZone {
		g.FitZone = zone
	}
	return g
}

func extentShare(n *FitNode, zone pptx.RectEmu) float64 {
	top, bottom, _ := treeExtent(n)
	return float64(bottom-top) / float64(zone.CY)
}

// A content-sized box is fitted in the slide's free zone, not in its own
// height: the type and the rows grow into the room (harbor risk framework
// escalation strip: a 144pt zone of 265pt free left the bottom 40% empty).
func TestFitTreeFitsABoxInTheFreeZoneNotItsOwnHeight(t *testing.T) {
	zone := fitZone()
	boxed := stripBox(false)
	if got := boxed.FitFrame(); got != boxed.Bounds {
		t.Fatalf("no FitZone: frame %v, want the box %v", got, boxed.Bounds)
	}
	root := buildTree(t, boxed, nil)
	if _, err := FitTree(root, DefaultFitParams(boxed.FitFrame())); err != nil {
		t.Fatal(err)
	}
	inBox := extentShare(root, zone)

	g := stripBox(true)
	if got := g.FitFrame(); got != zone {
		t.Fatalf("FitZone set: frame %v, want the zone %v", got, zone)
	}
	root = buildTree(t, g, nil)
	res, err := FitTree(root, DefaultFitParams(g.FitFrame()))
	if err != nil || !res.Accepted {
		t.Fatalf("fit in the free zone: %+v %v", res, err)
	}
	inZone := extentShare(root, zone)
	t.Logf("extent share: in the box %.2f, in the free zone %.2f (scale %.2f)", inBox, inZone, res.Scale)
	if inZone <= inBox+0.1 {
		t.Errorf("block spans %.2f of the zone, no more than %.2f in its own box", inZone, inBox)
	}
	if inZone > 1.0001 {
		t.Errorf("block spans %.2f of the zone: taller than it", inZone)
	}
	// The block is balanced in the zone, not hung from its top edge with the
	// rest empty: the gap above it is at least a fifth of the free room.
	top, bottom, _ := treeExtent(root)
	above, below := float64(top-zone.Y), float64(zone.Y+zone.CY-bottom)
	if free := above + below; free > 0.1*float64(zone.CY) && above < 0.2*free {
		t.Errorf("block hangs at the top of the zone: %.0f EMU above, %.0f below", above, below)
	}
	// The label row keeps its proportion to the description row: rows were
	// pinned at their box heights, not stretched to the zone.
	var label, desc int64
	for _, c := range root.Res.Cells {
		if c.RowIdx == 0 {
			label = c.CellBounds.CY
		} else {
			desc = c.CellBounds.CY
		}
	}
	if float64(label) > 0.75*float64(desc)+float64(PtToEMU(120)) {
		t.Errorf("label row %.0fpt against description row %.0fpt: the box rows were stretched", float64(label)/12700, float64(desc)/12700)
	}
}

// A framed or canvas-scaled grid keeps its box: its point rows are resolved in
// another frame than the fit trials.
func TestFitFrameIgnoresZoneOfScaledGrids(t *testing.T) {
	g := stripBox(true)
	g.FrameScale = 1.5
	if g.FitFrame() != g.Bounds {
		t.Error("a framed grid must fit in its own box")
	}
	g = stripBox(true)
	g.CanvasScale = 1.2
	if g.FitFrame() != g.Bounds {
		t.Error("a canvas-scaled grid must fit in its own box")
	}
}

// hugPanels gives back the geometry a block grew only when its painted panels
// end emptier than they began: a chevron row that began at 35% text fill and
// ends at 31% because the type's step (14 to 18pt) lags the scale keeps the
// grown rows, where the strict floor took them back to scale 1 and ended the
// block at half its zone. Panels that began near the floor keep it exactly.
func TestHugFloorKeepsGrownGeometryOfPanelsThatBeganEmpty(t *testing.T) {
	const floor = 0.45
	cases := []struct{ base, want float64 }{
		{0.35, 0.35 * fitHugSlack}, // began under the floor: its own fill, less the slack
		{0.246, 0.246 * fitHugSlack},
		{0.60, floor * fitHugSlack}, // began above it: the floor, less the slack
	}
	for _, c := range cases {
		if got := hugFloor(floor, c.base); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("hugFloor(%.2f, %.3f) = %.4f, want %.4f", floor, c.base, got, c.want)
		}
	}
	// A candidate at 31% passes the slack floor of a 35% panel and fails the
	// strict one.
	if cand := 0.31; cand < hugFloor(floor, 0.35) || cand >= 0.35 {
		t.Errorf("a 31%% panel must pass the slack floor %.3f and fail the strict 0.35", hugFloor(floor, 0.35))
	}
}
