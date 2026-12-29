package shapegrid

import (
	"math"
	"sort"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// fitMaxResolves bounds the whole-tree resolves one FitTree call spends.
const fitMaxResolves = 20

// fitScaleDenom quantises scales: s is always k/fitScaleDenom.
const fitScaleDenom = 64

// fitMaxScale is the largest scale ever tried.
const fitMaxScale = 3.0

// fitPadsGeometry lets fillZone grow rows, gaps and insets beyond the type's
// own scale to reach FillTarget. It is off: a block fills the frame by larger
// type and real structure, not by padding, and content-sized blocks (KPI rows,
// card rows) hang from the body line at their content height.
const fitPadsGeometry = false

// fitHugSlack is how far below its floor (the panel floor, or the fill the
// panels began at when that was lower) a panel's text fill may fall before
// hugPanels takes the geometry back: type moves in steps (14 to 18pt is 1.29x)
// while the geometry follows the scale, so a block that grew with its type
// reads a few points emptier than it began without being padded. Geometry that
// grew with the type stays grown (within the zone) rather than snapping back to
// scale 1 over that difference.
const fitHugSlack = 0.85

// hugFloor is the least text fill hugPanels accepts in a painted panel: the
// panel floor, or the fill the panels began at when that was lower, less
// fitHugSlack.
func hugFloor(panelFloor, panelBase float64) float64 {
	return math.Min(panelFloor, panelBase) * fitHugSlack
}

// fitPanelHug is the share of a painted panel row's height its text fills
// after the normalising step.
const fitPanelHug = 0.55

// FitTree fits a resolved grid tree to p.Zone in one pass, replacing the
// per-grid compose, zoom and grow mechanisms (design: fitdesign.md).
//
// Contract:
//   - It runs after the root and every nested grid are resolved and before any
//     XML is written; it replaces the Res of each node (cells, row heights,
//     gaps, insets, child bounds, text sizes; shape IDs are kept) and leaves
//     each node's Grid as given.
//   - Each node's Grid is the grid as authored for that node, with Bounds as it
//     was resolved at; the pass re-resolves scaled copies of it. The root is
//     resolved in the vertical extent of p.Zone (its X and CX stay the Grid's).
//     Grids nested in a cell are resolved in that cell's Bounds.
//   - It is deterministic: fixed iteration counts, scales quantised to 1/64,
//     children visited in ascending cell index, no map-order dependence.
//   - It never produces body text below its authored size, body above
//     BodyMaxPt, a heading below 1.25x its body peers, a broken token, or a
//     block taller than Zone. Paragraphs with Pin set (and text under type
//     scale "compact") keep their size.
//   - Grids whose Grid.FitPolicy is FitNone are left as resolved; FitTypeOnly
//     grids keep their geometry. Policies only get stricter down the tree.
//   - Fixed cells (CellKindTable, Icon, Image, Diagram) keep their content and
//     scale only with the frame their grid gives them.
//   - If no scale above 1 fits, it returns Accepted=false and leaves the tree
//     as is. Otherwise it picks the largest scale that fits (so the tree fills
//     as much of the zone as the type ladder allows), narrows the geometry
//     where painted panels would go emptier than PanelFloor, and places the
//     block at the optical centre of Zone (top, with TakeawayBelow).
//   - It spends at most fitMaxResolves whole-tree resolves.
//
// The Grid.FitTree flag tells Resolve to leave per-cell growth to this pass;
// callers set it on every grid of the tree before the first resolve.
func FitTree(root *FitNode, p FitParams) (FitResult, error) {
	out := FitResult{Scale: 1, Fill: currentFill(root, p)}
	if root == nil || root.Res == nil || root.Grid == nil || p.Zone.CY <= 0 {
		return out, nil
	}
	work, err := buildFitWork(root, root.Grid.FitPolicy)
	if err != nil || work.pol == FitNone {
		return out, err
	}
	run := &fitRun{p: p, work: work, lv: collectLevels(work, p)}
	base := run.trial(1, 1)
	if base == nil || !base.fits {
		out.Resolves = run.n
		return out, nil
	}
	sMax := run.maxScale()
	best := run.search(base, sMax)
	out.Resolves = run.n
	if best == base {
		return out, nil
	}
	// A block the composition policy set at the optical centre stays there
	// when the pass grows it: a trial resolves without the policy and hangs
	// from the body line, which placed one exhibit differently from template
	// to template by whether its face had room to grow
	// (go-slide-creator-lwxly). Any other block stays where its own alignment
	// and body line put it, except a content-sized box fitted in the slide's
	// free zone, which sits at the zone's optical centre.
	if root.Res.Composed {
		run.place(best)
		best.tree.Res.Composed = true
	}
	run.centerBox(best)
	centerOpenRows(best.tree)
	trimTreeDividers(best.tree)
	if err := applyFit(root, best.tree); err != nil {
		return out, err
	}
	out.Scale, out.Accepted, out.Fill = best.s, true, currentFill(root, p)
	return out, nil
}

// currentFill is the fraction of p.Zone's height the tree's resolved cells
// span (0 for an empty tree or zone).
func currentFill(root *FitNode, p FitParams) float64 {
	if root == nil || root.Res == nil || p.Zone.CY <= 0 {
		return 0
	}
	top, bottom, ok := treeExtent(root)
	if !ok {
		return 0
	}
	return float64(bottom-top) / float64(p.Zone.CY)
}

// BuildFitTree resolves g (with Resolve) and, below it, the grid child returns
// for each CellKindSubGrid cell of every result: child is called with the
// parent grid, the cell's index in the parent's Res.Cells and the resolved
// cell, and returns the nested grid (nil for none). The nested grid's Bounds
// are set to the cell's Bounds on a copy. The returned tree is what FitTree
// takes.
func BuildFitTree(g *Grid, alloc *pptx.ShapeIDAllocator, child func(parent *Grid, idx int, rc ResolvedCell) *Grid) (*FitNode, error) {
	res, err := Resolve(g, alloc)
	if err != nil || res == nil {
		return nil, err
	}
	node := &FitNode{Grid: g, Res: res}
	for i, rc := range res.Cells {
		if rc.Kind != CellKindSubGrid || child == nil {
			continue
		}
		cg := child(g, i, rc)
		if cg == nil {
			continue
		}
		c := *cg
		c.Bounds = rc.Bounds
		kid, err := BuildFitTree(&c, alloc, child)
		if err != nil {
			return nil, err
		}
		if kid == nil {
			continue
		}
		if node.Children == nil {
			node.Children = map[int]*FitNode{}
		}
		node.Children[i] = kid
	}
	return node, nil
}

// fitWork is a node of the tree the pass works on: the node's grid after the
// normalising step, its effective policy and its children.
type fitWork struct {
	orig *FitNode
	grid *Grid
	pol  FitPolicy
	kids map[int]*fitWork
	// inset is how far the node's resolved Bounds sit inside its host cell on
	// every side (a nested grid's frame is its cell less an inset).
	inset int64
}

func sortedKeys(m map[int]*fitWork) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}

func buildFitWork(n *FitNode, parent FitPolicy) (*fitWork, error) {
	if n.Grid == nil || n.Res == nil {
		return nil, errFitNode
	}
	w := &fitWork{orig: n, pol: max(parent, n.Grid.FitPolicy)}
	w.grid = n.Grid
	if w.pol == FitFull {
		w.grid = hugPanelRows(n.Grid, n.Res)
	}
	if hasWiderZone(n.Grid) {
		w.grid = freezeBoxRows(w.grid, n.Res)
	}
	for _, i := range sortedChildKeys(n.Children) {
		if i < 0 || i >= len(n.Res.Cells) {
			return nil, errFitNode
		}
		kid, err := buildFitWork(n.Children[i], w.pol)
		if err != nil {
			return nil, err
		}
		if in := n.Children[i].Grid.Bounds.X - n.Res.Cells[i].Bounds.X; in > 0 && n.Children[i].Grid.Bounds.CX == n.Res.Cells[i].Bounds.CX-2*in {
			kid.inset = in
		}
		if w.kids == nil {
			w.kids = map[int]*fitWork{}
		}
		w.kids[i] = kid
	}
	return w, nil
}

func sortedChildKeys(m map[int]*FitNode) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}

type fitError string

func (e fitError) Error() string { return string(e) }

const errFitNode = fitError("shapegrid: FitTree node without Grid or Res, or child index outside its cells")

// fitRun is one FitTree search.
type fitRun struct {
	p    FitParams
	work *fitWork
	lv   *fitLevels
	n    int
	// baseline panel fill: a tree whose panels start emptier than PanelFloor is
	// held to no worse than it began.
	panelBase float64
	// baseline is the tree at scale 1: the "before" of every comparison.
	baseline *FitNode
	// baseExtent is the height of the tree at scale 1.
	baseExtent int64
}

// fitCand is one resolved trial.
type fitCand struct {
	tree     *FitNode
	s, g     float64
	fits     bool
	top, bot int64
	panelMin float64
}

// trial resolves the whole tree at text scale s and geometry scale g.
func (r *fitRun) trial(s, g float64) *fitCand {
	if r.n >= fitMaxResolves {
		return nil
	}
	r.n++
	sizes, ok := r.lv.sizeMap(s, r.p.BodyMaxPt)
	if !ok {
		return nil
	}
	t := &fitTrial{p: r.p, sizes: sizes, s: s, g: g}
	bounds := r.work.orig.Grid.Bounds
	bounds.Y, bounds.CY = r.p.Zone.Y, r.p.Zone.CY
	tree, err := t.resolve(r.work, bounds)
	if err != nil {
		return nil
	}
	c := &fitCand{tree: tree, s: s, g: g}
	c.top, c.bot, _ = treeExtent(tree)
	if r.baseline == nil {
		// The baseline is its own "before": text is compared with itself.
		c.fits = sameShape(r.work.orig, tree)
		c.panelMin = panelFillMin(tree)
		r.panelBase = c.panelMin
		r.baseline = tree
		r.baseExtent = c.bot - c.top
		return c
	}
	ok2, panel := checkFit(r.baseline, tree, g)
	c.panelMin = panel
	c.fits = ok2 && sameShape(r.work.orig, tree) && c.bot-c.top <= r.p.Zone.CY
	return c
}

// maxScale is the largest scale worth trying: body text up to BodyMaxPt,
// figures up to FigureCapPt, the block no taller than the zone.
func (r *fitRun) maxScale() float64 {
	if len(r.lv.words) == 0 && r.lv.maxFig == 0 {
		return 1 // nothing here can grow: scaling the boxes alone is only air
	}
	s := fitMaxScale
	if r.lv.minBody > 0 {
		s = math.Min(s, r.p.BodyMaxPt/r.lv.minBody)
	}
	if r.lv.maxFig > 0 {
		s = math.Min(s, r.p.FigureCapPt/r.lv.maxFig)
	}
	// The zone bounds the block through the fit predicate, not here: nested
	// grids hang inside cells the parent fixes, so the block does not grow
	// linearly with s.
	return s
}

// search finds the largest scale that fits (bisection over 1/64 steps), then
// narrows the geometry where panels would be left emptier than PanelFloor. It
// returns base when nothing above 1 fits.
func (r *fitRun) search(base *fitCand, sMax float64) *fitCand {
	kMax := int(math.Ceil(sMax*fitScaleDenom - 1e-9))
	if kMax <= fitScaleDenom {
		return r.fillZone(base)
	}
	best := base
	if c := r.trial(float64(kMax)/fitScaleDenom, float64(kMax)/fitScaleDenom); c != nil && c.fits {
		best = c
	} else {
		lo, hi := fitScaleDenom, kMax
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			s := float64(mid) / fitScaleDenom
			c := r.trial(s, s)
			if c == nil && r.n >= fitMaxResolves {
				break
			}
			if c != nil && c.fits {
				lo, best = mid, c
			} else {
				hi = mid
			}
		}
	}
	if best == base {
		return r.fillZone(base)
	}
	if best = r.hugPanels(best); best == nil {
		return r.fillZone(base)
	}
	return r.fillZone(best)
}

// fillZone grows the geometry of best (rows, gaps, insets; the text stays at
// its snapped sizes) until the tree fills FillTarget of the zone, as far as the
// tree still fits and painted panels keep their text fill. Tiles and rows take
// the room the type cannot: a short row of figures grows into the zone instead
// of floating in it. It returns best when nothing larger is better.
func (r *fitRun) fillZone(best *fitCand) *fitCand {
	if !fitPadsGeometry {
		return best
	}
	zone := float64(r.p.Zone.CY)
	fillOf := func(c *fitCand) float64 { return float64(c.bot-c.top) / zone }
	floor := math.Min(r.p.PanelFloor, best.panelMin)
	lo, hi := best, (*fitCand)(nil)
	gHi := fitMaxScale
	for j := 0; j < 5 && fillOf(lo) < r.p.FillTarget; j++ {
		g := lo.g * r.p.FillTarget / math.Max(fillOf(lo), 0.05)
		if hi != nil {
			g = (lo.g + gHi) / 2
		}
		g = math.Min(math.Max(g, lo.g+1.0/fitScaleDenom), gHi)
		g = math.Round(g*fitScaleDenom) / fitScaleDenom
		if g <= lo.g {
			break
		}
		c := r.trial(best.s, g)
		if c == nil {
			break
		}
		if c.fits && c.panelMin >= floor {
			lo = c
		} else {
			hi, gHi = c, g
		}
	}
	return lo
}

// hugPanels lowers the geometry scale of best, a step at a time, until the
// painted panels' text fills PanelFloor of them (or as much as they did at
// scale 1), keeping the first candidate that fits.
func (r *fitRun) hugPanels(best *fitCand) *fitCand {
	floor := hugFloor(r.p.PanelFloor, r.panelBase)
	if best.panelMin >= floor {
		return best
	}
	for j := 1; j <= 4; j++ {
		g := best.s - (best.s-1)*float64(j)/4
		g = math.Round(g*fitScaleDenom) / fitScaleDenom
		c := r.trial(best.s, g)
		if c == nil {
			break
		}
		if c.fits && c.panelMin >= floor {
			return c
		}
	}
	return nil
}

// place moves the fitted tree to the optical centre of the zone (or keeps it
// at the top with a takeaway band below it).
func (r *fitRun) place(c *fitCand) {
	g := r.work.grid
	if !r.work.orig.Grid.Compose || g.VAlign == VAlignStretch || r.p.TakeawayBelow {
		// Only a block the composition policy places is centred; any other
		// block stays where its own vertical alignment and body line put it.
		return
	}
	used := c.bot - c.top
	if r.baseExtent <= 0 || !IsSparseBlock(r.baseExtent, r.p.Zone.CY) {
		// A block the policy would not have called sparse before the pass
		// hangs where its alignment and body line put it.
		return
	}
	anchor := max(g.AnchorY-r.p.Zone.Y, 0)
	want := r.p.Zone.Y + ComposedTopOffset(used, r.p.Zone.CY, anchor)
	if d := want - c.top; d != 0 {
		shiftTree(c.tree, d)
		c.top += d
		c.bot += d
	}
}

// fitTrial resolves the work tree at one (s, g).
type fitTrial struct {
	p     FitParams
	sizes map[float64]float64
	s, g  float64
}

func (t *fitTrial) resolve(w *fitWork, bounds pptx.RectEmu) (*FitNode, error) {
	s, g, sizes := t.s, t.g, t.sizes
	switch w.pol {
	case FitNone:
		s, g, sizes = 1, 1, nil
	case FitTypeOnly:
		g = 1
	}
	grid := scaledGrid(w.grid, g)
	for i := range grid.Rows {
		for j := range grid.Rows[i].Cells {
			t.scaleCell(&grid.Rows[i].Cells[j], grid, sizes, s)
		}
	}
	grid.Bounds = bounds
	grid.Compose, grid.ComposeGrow, grid.ComposeBand = false, false, false
	grid.ComposeBandSquare, grid.ComposeZoom = false, false
	grid.FitTree, grid.Peers, grid.MeasurePeers = true, nil, false
	grid.fitKeep = map[float64]bool{24: true}
	res, err := Resolve(grid, pptx.NewShapeIDAllocator(nil))
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, errFitNode
	}
	node := &FitNode{Grid: grid, Res: res}
	for _, i := range sortedKeys(w.kids) {
		if i >= len(res.Cells) {
			return nil, errFitNode
		}
		kid, err := t.resolve(w.kids[i], insetBounds(res.Cells[i].Bounds, w.kids[i].inset))
		if err != nil {
			return nil, err
		}
		if node.Children == nil {
			node.Children = map[int]*FitNode{}
		}
		node.Children[i] = kid
	}
	return node, nil
}

// scaleCell writes the scaled text into the (already copied) cell.
func (t *fitTrial) scaleCell(c *Cell, grid *Grid, sizes map[float64]float64, s float64) {
	if sizes == nil && s == 1 {
		return
	}
	keep := grid.KeepTextSizes
	if fitSteppable(c.Shape, grid) {
		c.Shape = scaleFitText(c.Shape, keep, sizes, s, t.p.FigureCapPt)
	}
	if c.Composite != nil && fitSteppable(c.Composite.Text, grid) {
		comp := *c.Composite
		comp.Text = scaleFitText(comp.Text, keep, sizes, s, t.p.FigureCapPt)
		c.Composite = &comp
	}
	if len(c.Layers) > 0 {
		layers := make([]Layer, len(c.Layers))
		copy(layers, c.Layers)
		for i := range layers {
			if fitSteppable(layers[i].Shape, grid) {
				layers[i].Shape = scaleFitText(layers[i].Shape, keep, sizes, s, t.p.FigureCapPt)
			}
		}
		c.Layers = layers
	}
}

// hugPanelRows returns grid with its rows of painted text panels made as tall
// as their text needs at fitPanelHug of the panel (never taller than they
// were), so a stretched panel row hangs from its content and growth has
// something to fill. Other rows and grids are returned unchanged.
func hugPanelRows(grid *Grid, res *ResolveResult) *Grid {
	var out *Grid
	for r, row := range grid.Rows {
		if row.Height > 0 || row.AutoHeight || !isPanelRow(row) {
			continue
		}
		need, cur := panelRowNeedPt(res, r)
		if need <= 0 || cur <= 0 {
			continue
		}
		target := math.Max(need/fitPanelHug, row.MinHeight)
		if row.MaxHeight > 0 && row.MaxHeight <= target || target >= cur-1 {
			continue
		}
		if out == nil {
			c := *grid
			c.Rows = append([]Row(nil), grid.Rows...)
			out = &c
		}
		out.Rows[r].MaxHeight = target
		out.Rows[r].Grow, out.Rows[r].GrowMax = 0, 0
	}
	if out == nil {
		return grid
	}
	if out.VAlign == VAlignStretch {
		out.VAlign = VAlignTop
	}
	return out
}

// isPanelRow reports a row of painted shapes that carry text.
func isPanelRow(row Row) bool {
	if len(row.Cells) == 0 {
		return false
	}
	for _, c := range row.Cells {
		if c.Shape == nil || c.RowSpan > 1 || c.Placeholder || c.TableSpec != nil || c.Icon != nil || c.Image != nil || c.DiagramSpec != nil || c.Composite != nil {
			return false
		}
		if !isPaintedFill(c.Shape.Fill) || !hasNonEmptyText(c.Shape.Text) {
			return false
		}
	}
	return true
}

func isPaintedFill(fill []byte) bool {
	s := string(fill)
	return s != "" && s != "null" && s != `"none"` && s != `"transparent"`
}

// panelRowNeedPt is the height the text of row r's shapes needs (insets
// included) and the height the row has, in points.
func panelRowNeedPt(res *ResolveResult, r int) (need, cur float64) {
	for _, c := range res.Cells {
		if c.RowIdx != r || c.Layer || c.Kind != CellKindShape || c.ShapeSpec == nil {
			continue
		}
		cur = math.Max(cur, float64(c.CellBounds.CY)/types.EMUPerPoint)
		if h, _, ok := cellTextHeightPt(c); ok {
			need = math.Max(need, h)
		}
	}
	return need, cur
}

// cellTextHeightPt is the height the shape's text needs including its vertical
// insets, and the height of its text rectangle, in points.
func cellTextHeightPt(c ResolvedCell) (needPt, innerPt float64, ok bool) {
	if c.Kind != CellKindShape || c.ShapeSpec == nil || !hasNonEmptyText(c.ShapeSpec.Text) {
		return 0, 0, false
	}
	tb, err := ResolveTextInput(c.ShapeSpec.Text)
	if err != nil || tb == nil {
		return 0, 0, false
	}
	paras := scaleParagraphs(tb, c.ShapeSpec.ThemeFonts)
	width, height := scaledTextRect(c.Bounds, tb, c.TextInsets)
	if len(paras) == 0 || width <= 0 || height <= 0 {
		return 0, 0, false
	}
	block := blockHeightPt(paras, width)
	if math.IsInf(block, 1) {
		return 0, 0, false
	}
	inner := float64(height) / types.EMUPerPoint
	pad := float64(c.Bounds.CY)/types.EMUPerPoint - inner
	return block + pad, inner, true
}

// panelFillMin is the least share of its text rectangle a painted panel's text
// fills across the tree (1 when there is none).
func panelFillMin(n *FitNode) float64 {
	least := 1.0
	for i, c := range n.Res.Cells {
		if _, ok := n.Children[i]; ok || c.Layer || !isPaintedFill(cellFill(c)) {
			continue
		}
		if need, inner, ok := cellTextHeightPt(c); ok && inner > 0 {
			pad := float64(c.Bounds.CY)/types.EMUPerPoint - inner
			least = math.Min(least, (need-pad)/inner)
		}
	}
	for _, i := range sortedChildKeys(n.Children) {
		least = math.Min(least, panelFillMin(n.Children[i]))
	}
	return least
}

// cellFill is the fill of the cell's shape (nil when it has none).
func cellFill(c ResolvedCell) []byte {
	if c.ShapeSpec == nil {
		return nil
	}
	return c.ShapeSpec.Fill
}

// checkFit compares a trial with the baseline trial cell by cell: no word that
// fit its line may break, no short label may wrap, and no text may need more
// than composeFitMargin of its box (a box that was already over is held to no
// worse than before). It returns the least panel fill of the trial.
func checkFit(before, after *FitNode, g float64) (bool, float64) {
	plan := &composePlan{rowScale: g, labelWords: composeZoomLabelWords}
	walkFit(before, after, func(b, a ResolvedCell) {
		if b.Kind == CellKindShape && a.Kind == CellKindShape && b.ShapeSpec != nil && a.ShapeSpec != nil && hasNonEmptyText(a.ShapeSpec.Text) {
			stepFit(plan, b.ShapeSpec, a.ShapeSpec, a.Bounds, a.TextInsets)
		}
	})
	ok := !plan.brokenToken && plan.worst <= composeFitMargin
	return ok, panelFillMin(after)
}

// walkFit visits the cells of two trees of the same shape in step.
func walkFit(before, after *FitNode, f func(b, a ResolvedCell)) {
	for i := range after.Res.Cells {
		if i < len(before.Res.Cells) {
			f(before.Res.Cells[i], after.Res.Cells[i])
		}
	}
	for _, i := range sortedChildKeys(after.Children) {
		if b, ok := before.Children[i]; ok {
			walkFit(b, after.Children[i], f)
		}
	}
}

// sameShape reports that the trial has the cells, shapes and nested grids the
// original has, so shape IDs can be carried over.
func sameShape(orig, trial *FitNode) bool {
	a, b := orig.Res, trial.Res
	if len(a.Cells) != len(b.Cells) || len(a.Connectors) != len(b.Connectors) ||
		len(a.AccentBars) != len(b.AccentBars) || len(a.Bands) != len(b.Bands) ||
		len(orig.Children) != len(trial.Children) {
		return false
	}
	for _, i := range sortedChildKeys(orig.Children) {
		t, ok := trial.Children[i]
		if !ok || !sameShape(orig.Children[i], t) {
			return false
		}
	}
	return true
}

// treeExtent is the vertical span of the tree's cells: a cell that holds a
// nested grid counts through the nested grid's cells.
func treeExtent(n *FitNode) (top, bottom int64, ok bool) {
	for i, c := range n.Res.Cells {
		if kid, has := n.Children[i]; has {
			t, b, kok := treeExtent(kid)
			if !kok {
				continue
			}
			top, bottom = joinSpan(top, bottom, ok, t, b)
			ok = true
			continue
		}
		top, bottom = joinSpan(top, bottom, ok, c.Bounds.Y, c.Bounds.Y+c.Bounds.CY)
		ok = true
	}
	return top, bottom, ok
}

// joinSpan widens the span [top, bottom] (valid when ok) to take in [t, b].
func joinSpan(top, bottom int64, ok bool, t, b int64) (int64, int64) {
	if !ok {
		return t, b
	}
	return min(top, t), max(bottom, b)
}

// shiftTree moves every shape of the tree down by dy EMU.
func shiftTree(n *FitNode, dy int64) {
	r := n.Res
	for i := range r.Cells {
		c := &r.Cells[i]
		c.Bounds.Y += dy
		c.CellBounds.Y += dy
		if c.IconBounds.CX != 0 || c.IconBounds.CY != 0 {
			c.IconBounds.Y += dy
		}
	}
	for i := range r.Connectors {
		r.Connectors[i].Bounds.Y += dy
	}
	for i := range r.AccentBars {
		r.AccentBars[i].Bounds.Y += dy
	}
	for i := range r.Bands {
		r.Bands[i].Bounds.Y += dy
	}
	for _, i := range sortedChildKeys(n.Children) {
		shiftTree(n.Children[i], dy)
	}
}

// applyFit writes the fitted tree into the original nodes, keeping the shape
// IDs the original resolve allocated.
func applyFit(orig, fitted *FitNode) error {
	old, nw := orig.Res, fitted.Res
	idMap := map[uint32]uint32{}
	pair := func(o, n []uint32) {
		sort.Slice(o, func(i, j int) bool { return o[i] < o[j] })
		sort.Slice(n, func(i, j int) bool { return n[i] < n[j] })
		for i := range n {
			idMap[n[i]] = o[i]
		}
	}
	pair(resultIDs(old), resultIDs(nw))
	for i := range nw.Cells {
		nw.Cells[i].ID = idMap[nw.Cells[i].ID]
	}
	for i := range nw.Connectors {
		c := &nw.Connectors[i]
		c.ID, c.SourceID, c.TargetID = idMap[c.ID], idMap[c.SourceID], idMap[c.TargetID]
	}
	for i := range nw.AccentBars {
		nw.AccentBars[i].ID = idMap[nw.AccentBars[i].ID]
	}
	for i := range nw.Bands {
		nw.Bands[i].ID = idMap[nw.Bands[i].ID]
	}
	nw.SubGridPeers = old.SubGridPeers
	orig.Res = nw
	for _, i := range sortedChildKeys(orig.Children) {
		if err := applyFit(orig.Children[i], fitted.Children[i]); err != nil {
			return err
		}
	}
	return nil
}

func resultIDs(r *ResolveResult) []uint32 {
	var ids []uint32
	for _, c := range r.Cells {
		ids = append(ids, c.ID)
	}
	for _, c := range r.Connectors {
		ids = append(ids, c.ID)
	}
	for _, c := range r.AccentBars {
		ids = append(ids, c.ID)
	}
	for _, c := range r.Bands {
		ids = append(ids, c.ID)
	}
	return ids
}

// insetBounds is cell less inset on every side, or the whole cell when that
// leaves nothing (gridgeom.SubGridBounds).
func insetBounds(cell pptx.RectEmu, inset int64) pptx.RectEmu {
	in := pptx.RectEmu{X: cell.X + inset, Y: cell.Y + inset, CX: cell.CX - 2*inset, CY: cell.CY - 2*inset}
	if inset == 0 || in.CX <= 0 || in.CY <= 0 {
		return cell
	}
	return in
}

// centerOpenRows sets, in every grid of the tree, the text of a row of open
// (unpainted) top-anchored text shapes where the row's tallest block is
// centred in the row: the shapes keep the whole grown row, so the hairlines
// between them grow with it, and a short block hangs in the middle of its
// column rather than at the top of an empty one. One inset serves the whole
// row so its values keep one baseline. Painted panels are left as they are:
// they hug their text instead (hugPanelRows).
// Rows at one height across sibling grids are one visual row (two text panels
// side by side), so they take one inset and their text starts on one line
// (go-slide-creator-56991).
func centerOpenRows(root *FitNode) {
	groups := map[visualRowKey][]visualRow{}
	var keys []visualRowKey // in tree order, for a deterministic pass
	var walk func(n *FitNode)
	walk = func(n *FitNode) {
		rows := map[int][]int{}
		for i, c := range n.Res.Cells {
			if _, nested := n.Children[i]; nested || c.Layer {
				continue
			}
			rows[c.RowIdx] = append(rows[c.RowIdx], i)
		}
		idx := make([]int, 0, len(rows))
		for r := range rows {
			idx = append(idx, r)
		}
		sort.Ints(idx)
		for _, r := range idx {
			b := n.Res.Cells[rows[r][0]].Bounds
			key := visualRowKey{b.Y, b.CY}
			if _, seen := groups[key]; !seen {
				keys = append(keys, key)
			}
			groups[key] = append(groups[key], visualRow{n.Res, rows[r]})
		}
		for _, i := range sortedChildKeys(n.Children) {
			walk(n.Children[i])
		}
	}
	walk(root)
	for _, key := range keys {
		centerOpenRow(groups[key])
	}
}

// visualRowKey is the vertical extent a row of cells stands at.
type visualRowKey struct{ y, cy int64 }

// visualRow is one grid's cells of a row.
type visualRow struct {
	res   *ResolveResult
	cells []int
}

// openRowMinInsetPt is the least centring inset worth writing.
const openRowMinInsetPt = 3.0

func centerOpenRow(group []visualRow) {
	extra := math.Inf(1)
	var open []visualRow
	for _, row := range group {
		if slack, ok := openRowSlackPt(row); ok {
			extra, open = math.Min(extra, slack), append(open, row)
		}
	}
	top := math.Floor(extra / 2)
	if len(open) == 0 || top < openRowMinInsetPt {
		return
	}
	for _, row := range open {
		for _, i := range row.cells {
			c := &row.res.Cells[i]
			if !hasNonEmptyText(c.ShapeSpec.Text) {
				continue
			}
			if shape := withTopInset(c.ShapeSpec, top); shape != nil {
				c.ShapeSpec = shape
			} else {
				c.TextInsets[1] += int64(top * types.EMUPerPoint)
			}
		}
	}
}

// openRowSlackPt is the height the fullest cell of a row of open text leaves
// free, and whether the row is one: every cell a shape, its text unpainted and
// top-anchored.
func openRowSlackPt(row visualRow) (float64, bool) {
	extra, found := math.Inf(1), false
	for _, i := range row.cells {
		c := row.res.Cells[i]
		if c.Kind != CellKindShape || c.ShapeSpec == nil {
			return 0, false
		}
		if !hasNonEmptyText(c.ShapeSpec.Text) {
			continue // a divider or rule of the row
		}
		tb, err := ResolveTextInput(c.ShapeSpec.Text)
		if err != nil || tb == nil || tb.Anchor != "t" || isPaintedFill(c.ShapeSpec.Fill) {
			return 0, false
		}
		need, inner, ok := cellTextHeightPt(c)
		if !ok {
			return 0, false
		}
		pad := float64(c.Bounds.CY)/types.EMUPerPoint - inner
		extra, found = math.Min(extra, inner-(need-pad)), true
	}
	return extra, found
}
