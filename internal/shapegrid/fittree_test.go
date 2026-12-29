package shapegrid

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// fitZone is a 800 x 400pt content zone.
func fitZone() pptx.RectEmu {
	return pptx.RectEmu{X: 0, Y: PtToEMU(100), CX: PtToEMU(800), CY: PtToEMU(400)}
}

func fitText(paras ...map[string]any) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"paragraphs": paras})
	return raw
}

func para(content string, size float64, flags ...string) map[string]any {
	m := map[string]any{"content": content, "size": size}
	for _, f := range flags {
		m[f] = true
	}
	return m
}

func panel(text json.RawMessage) Cell {
	return Cell{Shape: &ShapeSpec{Geometry: "rect", Fill: json.RawMessage(`"accent1"`), Text: text}}
}

func plain(text json.RawMessage) Cell {
	return Cell{Shape: &ShapeSpec{Geometry: "rect", Text: text}}
}

func fitGrid(cols []float64, rows ...Row) *Grid {
	return &Grid{
		Bounds: fitZone(), Columns: cols, Rows: rows,
		VAlign: VAlignAuto, RowGap: 8, FitTree: true,
	}
}

func buildTree(t *testing.T, g *Grid, child func(parent *Grid, idx int, rc ResolvedCell) *Grid) *FitNode {
	t.Helper()
	n, err := BuildFitTree(g, pptx.NewShapeIDAllocator(nil), child)
	if err != nil || n == nil {
		t.Fatalf("build: %v", err)
	}
	return n
}

// sizesOfTree lists every paragraph size of the tree in cell order.
func sizesOfTree(n *FitNode) []float64 {
	var out []float64
	for i, c := range n.Res.Cells {
		if kid, ok := n.Children[i]; ok {
			out = append(out, sizesOfTree(kid)...)
			continue
		}
		if c.ShapeSpec != nil {
			for _, p := range textParagraphSizes(c.ShapeSpec.Text, true) {
				out = append(out, p.pt)
			}
		}
	}
	return out
}

func treeJSON(t *testing.T, n *FitNode) string {
	t.Helper()
	b, err := json.Marshal(n.Res)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, i := range sortedChildKeys(n.Children) {
		s += treeJSON(t, n.Children[i])
	}
	return s
}

// checkHierarchy: in every shape, two different word sizes are at least
// 1.15x apart (the 1.25x rule, up to the rounding of a ladder step).
func checkHierarchy(t *testing.T, n *FitNode) {
	t.Helper()
	for i, c := range n.Res.Cells {
		if kid, ok := n.Children[i]; ok {
			checkHierarchy(t, kid)
			continue
		}
		if c.ShapeSpec == nil {
			continue
		}
		var words []float64
		for _, p := range textParagraphSizes(c.ShapeSpec.Text, true) {
			if !p.figure {
				words = append(words, p.pt)
			}
		}
		for a := 0; a < len(words); a++ {
			for b := a + 1; b < len(words); b++ {
				lo, hi := math.Min(words[a], words[b]), math.Max(words[a], words[b])
				if hi > lo && hi/lo < 1.15 {
					t.Errorf("cell %d: sizes %.0f and %.0f closer than the hierarchy allows", i, lo, hi)
				}
			}
		}
	}
}

// noBrokenTokens re-checks the fitted tree against the tree resolved at scale 1.
func noBrokenTokens(t *testing.T, before, after *FitNode) {
	t.Helper()
	plan := &composePlan{rowScale: 1, labelWords: composeZoomLabelWords}
	walkFit(before, after, func(b, a ResolvedCell) {
		if b.ShapeSpec != nil && a.ShapeSpec != nil && hasNonEmptyText(a.ShapeSpec.Text) {
			stepFit(plan, b.ShapeSpec, a.ShapeSpec, a.Bounds, a.TextInsets)
		}
	})
	if plan.brokenToken {
		t.Error("the fitted tree breaks a word or wraps a label")
	}
	if plan.worst > composeFitMargin+1e-9 {
		t.Errorf("a cell needs %.2f of its box, over the %.2f margin", plan.worst, composeFitMargin)
	}
}

// fitAndCheck runs the pass and asserts its invariants.
func fitAndCheck(t *testing.T, root *FitNode) FitResult {
	t.Helper()
	before := sizesOfTree(root)
	orig := buildCopy(root)
	res, err := FitTree(root, DefaultFitParams(fitZone()))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("scale %.2f accepted %v fill %.2f resolves %d sizes %v", res.Scale, res.Accepted, res.Fill, res.Resolves, sizesOfTree(root))
	if res.Resolves > fitMaxResolves {
		t.Errorf("%d resolves, want at most %d", res.Resolves, fitMaxResolves)
	}
	if !res.Accepted {
		return res
	}
	after := sizesOfTree(root)
	if len(after) != len(before) {
		t.Fatalf("paragraph count changed: %v -> %v", before, after)
	}
	for i := range after {
		if after[i] < before[i] {
			t.Errorf("paragraph %d shrank %.0f -> %.0f", i, before[i], after[i])
		}
	}
	checkHierarchy(t, root)
	noBrokenTokens(t, orig, root)
	if res.Fill > 1.0001 {
		t.Errorf("fill %.2f beyond the zone", res.Fill)
	}
	return res
}

// buildCopy is a deep copy of the tree's results (text specs are shared; the
// pass replaces them, it does not edit them).
func buildCopy(n *FitNode) *FitNode {
	res := *n.Res
	res.Cells = append([]ResolvedCell(nil), n.Res.Cells...)
	out := &FitNode{Grid: n.Grid, Res: &res}
	for _, i := range sortedChildKeys(n.Children) {
		if out.Children == nil {
			out.Children = map[int]*FitNode{}
		}
		out.Children[i] = buildCopy(n.Children[i])
	}
	return out
}

func TestFitTreeNilAndZeroValues(t *testing.T) {
	if _, err := FitTree(nil, DefaultFitParams(fitZone())); err != nil {
		t.Fatal(err)
	}
	if (Grid{}).FitPolicy != FitFull || (Grid{}).FitTree {
		t.Fatal("zero Grid must be FitFull with FitTree off")
	}
}

func kpiRow(n int, valuePt float64) Row {
	row := Row{MaxHeight: 110}
	for i := 0; i < n; i++ {
		row.Cells = append(row.Cells, panel(fitText(para("$4.2M", valuePt, "figure"), para("Recurring revenue", 12))))
	}
	return row
}

func TestFitTreeKPIStripScalesToFigureCap(t *testing.T) {
	root := buildTree(t, fitGrid([]float64{33.3, 33.3, 33.4}, kpiRow(3, 44)), nil)
	res := fitAndCheck(t, root)
	if !res.Accepted || res.Scale <= 1 {
		t.Fatalf("not fitted: %+v", res)
	}
	sizes := sizesOfTree(root)
	if sizes[0] > 60 || sizes[0] < 52 {
		t.Errorf("value size %.0f, want it near the 60pt figure cap", sizes[0])
	}
	if sizes[0] != sizes[2] || sizes[1] != sizes[3] {
		t.Errorf("peers differ: %v", sizes)
	}
	if res.Fill < 0.70 && res.Scale < 60.0/44-0.03 {
		t.Errorf("fill %.2f with scale %.2f: neither the fill target nor the maximum scale", res.Fill, res.Scale)
	}
}

func TestFitTreeFourNestedCards(t *testing.T) {
	card := &Grid{
		Columns: []float64{100}, VAlign: VAlignTop, RowGap: 4, FitTree: true,
		Rows: []Row{
			{MaxHeight: 40, Cells: []Cell{plain(fitText(para("Pipeline", 14)))}},
			{MaxHeight: 70, Cells: []Cell{plain(fitText(para("Qualified leads grew in every region", 12)))}},
		},
	}
	parent := fitGrid([]float64{50, 50},
		Row{Cells: []Cell{{Placeholder: true}, {Placeholder: true}}},
		Row{Cells: []Cell{{Placeholder: true}, {Placeholder: true}}},
	)
	root := buildTree(t, parent, func(*Grid, int, ResolvedCell) *Grid { c := *card; return &c })
	if len(root.Children) != 4 {
		t.Fatalf("%d nested grids, want 4", len(root.Children))
	}
	res := fitAndCheck(t, root)
	if !res.Accepted {
		t.Fatalf("not fitted: %+v", res)
	}
	sizes := sizesOfTree(root)
	for i := 2; i < len(sizes); i += 2 {
		if sizes[i] != sizes[0] || sizes[i+1] != sizes[1] {
			t.Errorf("cards differ: %v", sizes)
		}
	}
	for i, kid := range root.Children {
		pc := root.Res.Cells[i].Bounds
		for _, c := range kid.Res.Cells {
			if c.Bounds.Y < pc.Y || c.Bounds.Y+c.Bounds.CY > pc.Y+pc.CY {
				t.Errorf("nested cell leaves its parent cell: %v in %v", c.Bounds, pc)
			}
		}
	}
}

func TestFitTreeStretchedPanelRowHugsItsText(t *testing.T) {
	row := Row{Cells: []Cell{
		panel(fitText(para("Plan", 14, "bold"), para("Scope the work", 12))),
		panel(fitText(para("Build", 14, "bold"), para("Ship the work", 12))),
		panel(fitText(para("Run", 14, "bold"), para("Own the work", 12))),
	}}
	g := fitGrid([]float64{33.3, 33.3, 33.4}, row)
	g.VAlign = VAlignStretch
	root := buildTree(t, g, nil)
	before := root.Res.Cells[0].Bounds.CY
	res := fitAndCheck(t, root)
	if !res.Accepted {
		t.Fatalf("not fitted: %+v", res)
	}
	// The panels began at a 0.39 text fill: they may end at that less the hug slack.
	if got := panelFillMin(root); got < 0.39*fitHugSlack-0.005 {
		t.Errorf("panel text fills %.2f of its box, want at least the 0.39 it began at less the %.2f hug slack", got, fitHugSlack)
	}
	if root.Res.Cells[0].Bounds.CY >= before {
		t.Errorf("panel row stayed %d EMU tall", root.Res.Cells[0].Bounds.CY)
	}
	if sizesOfTree(root)[1] < 18 {
		t.Errorf("body %.0f, want a sparse panel's text to step up", sizesOfTree(root)[1])
	}
}

func TestFitTreeFivePointTwoColumnList(t *testing.T) {
	var rows []Row
	for i := 0; i < 3; i++ {
		rows = append(rows, Row{MaxHeight: 60, Cells: []Cell{
			plain(fitText(para("Reduce churn in the mid-market segment", 12))),
			plain(fitText(para("Raise net revenue retention above 110%", 12))),
		}})
	}
	rows[2].Cells = rows[2].Cells[:1]
	root := buildTree(t, fitGrid([]float64{50, 50}, rows...), nil)
	res := fitAndCheck(t, root)
	if !res.Accepted || sizesOfTree(root)[0] < 18 {
		t.Fatalf("five short points stayed small: %+v %v", res, sizesOfTree(root))
	}
	if res.Fill < 0.70 && res.Scale < 2-0.03 {
		t.Errorf("fill %.2f, scale %.2f: neither the fill target nor the maximum scale", res.Fill, res.Scale)
	}
}

func TestFitTreeLeadAndSupport(t *testing.T) {
	var rows []Row
	for _, lead := range []string{"Revenue is ahead of plan", "Margin is under pressure", "Churn is stable"} {
		rows = append(rows, Row{MaxHeight: 70, Cells: []Cell{
			plain(fitText(para(lead, 14), para("Supporting evidence for the point", 12))),
		}})
	}
	root := buildTree(t, fitGrid([]float64{100}, rows...), nil)
	res := fitAndCheck(t, root)
	if !res.Accepted {
		t.Fatalf("not fitted: %+v", res)
	}
	sizes := sizesOfTree(root)
	if sizes[1] < 14 || sizes[0]/sizes[1] < 1.25-1e-9 {
		t.Errorf("lead %.0f over support %.0f, want a 1.25x hierarchy", sizes[0], sizes[1])
	}
}

func TestFitTreePinnedParagraphKeepsItsSize(t *testing.T) {
	row := Row{MaxHeight: 90, Cells: []Cell{
		plain(fitText(para("Pinned by the author", 12, "pin"))),
		plain(fitText(para("Free to grow", 12))),
	}}
	root := buildTree(t, fitGrid([]float64{50, 50}, row), nil)
	res := fitAndCheck(t, root)
	if !res.Accepted {
		t.Fatalf("not fitted: %+v", res)
	}
	sizes := sizesOfTree(root)
	if sizes[0] != 12 || sizes[1] <= 12 {
		t.Errorf("sizes %v: the pinned paragraph must stay 12 while its sibling grows", sizes)
	}
}

func TestFitTreeCompactAndNoneStay(t *testing.T) {
	cells := func() []Cell {
		return []Cell{panel(fitText(para("A short point", 12))), panel(fitText(para("Another", 12)))}
	}
	compact := fitGrid([]float64{50, 50}, Row{MaxHeight: 60, Cells: cells()})
	compact.TypeScale = "compact"
	root := buildTree(t, compact, nil)
	want := treeJSON(t, root)
	if res := fitAndCheck(t, root); res.Accepted && treeJSON(t, root) != want {
		t.Errorf("compact text moved: %+v", res)
	}
	none := fitGrid([]float64{50, 50}, Row{MaxHeight: 60, Cells: cells()})
	none.FitPolicy = FitNone
	root = buildTree(t, none, nil)
	want = treeJSON(t, root)
	if res := fitAndCheck(t, root); res.Accepted || treeJSON(t, root) != want {
		t.Errorf("FitNone tree changed: %+v", res)
	}
}

func TestFitTreeIsDeterministicAndKeepsIDs(t *testing.T) {
	mk := func() *FitNode {
		return buildTree(t, fitGrid([]float64{33.3, 33.3, 33.4}, kpiRow(3, 44)), nil)
	}
	a, b := mk(), mk()
	ids := map[uint32]bool{}
	for _, c := range a.Res.Cells {
		ids[c.ID] = true
	}
	if _, err := FitTree(a, DefaultFitParams(fitZone())); err != nil {
		t.Fatal(err)
	}
	if _, err := FitTree(b, DefaultFitParams(fitZone())); err != nil {
		t.Fatal(err)
	}
	if treeJSON(t, a) != treeJSON(t, b) {
		t.Error("two runs on the same input differ")
	}
	for _, c := range a.Res.Cells {
		if !ids[c.ID] {
			t.Errorf("shape ID %d is new", c.ID)
		}
	}
}

func TestFitTreeKeepsTheBlockInsideTheZone(t *testing.T) {
	cells := []Cell{panel(fitText(para("Short", 12))), panel(fitText(para("Short", 12)))}
	root := buildTree(t, fitGrid([]float64{50, 50}, Row{MaxHeight: 60, Cells: cells}), nil)
	res := fitAndCheck(t, root)
	z := fitZone()
	top, bottom, _ := treeExtent(root)
	if res.Accepted && (top < z.Y || bottom > z.Y+z.CY) {
		t.Errorf("block %d..%d outside zone %d..%d", top, bottom, z.Y, z.Y+z.CY)
	}
}

// A shape marked TypeScalePeer is held at its authored size by the per-cell
// growth mechanisms, as "compact" is, and scaled by FitTree like any other
// text, every peer to one size (go-slide-creator-3871a).
func TestFitTreePeerMarkerScalesTogether(t *testing.T) {
	mk := func(mode string) *FitNode {
		cells := []Cell{plain(fitText(para("A short point", 12))), plain(fitText(para("Another one", 12))), plain(fitText(para("A third point", 12)))}
		for i := range cells {
			cells[i].Shape.TypeScale = mode
		}
		return buildTree(t, fitGrid([]float64{33, 33, 34}, Row{MaxHeight: 60, Cells: cells}), nil)
	}
	root := mk(TypeScalePeer)
	res := fitAndCheck(t, root)
	if !res.Accepted {
		t.Fatalf("peer text was not scaled: %+v", res)
	}
	sizes := sizesOfTree(root)
	if sizes[0] <= 12 || sizes[0] != sizes[1] || sizes[1] != sizes[2] {
		t.Errorf("peers must grow to one size above 12pt, got %v", sizes)
	}
	// "compact" stays put under FitTree.
	root = mk("compact")
	want := treeJSON(t, root)
	if res := fitAndCheck(t, root); res.Accepted && treeJSON(t, root) != want {
		t.Errorf("compact text moved: %+v", res)
	}
	// A deck pinned to compact keeps the peers too.
	peers := mk(TypeScalePeer)
	peers.Grid.TypeScale = "compact"
	want = treeJSON(t, peers)
	if res := fitAndCheck(t, peers); res.Accepted && treeJSON(t, peers) != want {
		t.Errorf("a compact grid scaled its peers: %+v", res)
	}
}

func TestPeerMarkerHoldsUnderPerCellGrowth(t *testing.T) {
	for _, mode := range []string{"compact", TypeScalePeer} {
		if !holdsTextSizes(mode) {
			t.Errorf("%q must hold its text sizes under the per-cell mechanisms", mode)
		}
	}
	for _, mode := range []string{"", "comfortable", "presentation"} {
		if holdsTextSizes(mode) {
			t.Errorf("%q must not hold its text sizes", mode)
		}
	}
}

// A block the composition policy set at the optical centre stays there when the
// pass grows it, instead of hanging from the body line
// (go-slide-creator-lwxly).
func TestFitTreeKeepsAComposedBlockCentred(t *testing.T) {
	g := fitGrid([]float64{50, 50}, Row{MaxHeight: 80, Cells: []Cell{
		panel(fitText(para("Request", 12))), panel(fitText(para("Deploy", 12))),
	}})
	g.Compose, g.AnchorY = true, g.Bounds.Y+PtToEMU(1)
	root := buildTree(t, g, nil)
	if !root.Res.Composed {
		t.Fatal("block is not composed")
	}
	res, err := FitTree(root, DefaultFitParams(g.Bounds))
	if err != nil || !res.Accepted {
		t.Fatalf("fit: %+v, %v", res, err)
	}
	top, bottom, _ := treeExtent(root)
	want := g.Bounds.Y + ComposedTopOffset(bottom-top, g.Bounds.CY, g.AnchorY-g.Bounds.Y)
	if d := top - want; d < -PtToEMU(1) || d > PtToEMU(1) {
		t.Errorf("block top = %d, want the optical centre %d", top, want)
	}
	if !root.Res.Composed {
		t.Error("the fitted result lost its Composed mark")
	}
}
