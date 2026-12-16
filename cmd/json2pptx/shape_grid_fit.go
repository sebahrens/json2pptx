package main

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
)

// fitPlan is one grid of a slide block under the post-layout fit pass
// (shapegrid.FitTree): resolved but not yet written, with the plans of the
// grids nested in its cells. The pass fits the whole tree; emit then writes
// each grid from its fitted result, in the order the unfitted path writes them.
type fitPlan struct {
	prep     *preparedGrid
	result   *shapegrid.ResolveResult
	authored gridPathMapper
	// ids is the number of shape ids the grid's resolution took. A nested grid
	// is resolved on its own scratch allocator (ids 1..ids) and renumbered into
	// the slide's id space when it is written, so ids come out exactly as they
	// do when each nested grid is resolved after its parent is written.
	ids  uint32
	kids []fitKid
}

// fitKid is a nested grid and the cell of its parent that hosts it.
type fitKid struct {
	cell     int // index in the parent's result.Cells
	row, col int
	plan     *fitPlan
}

// resolveFittedShapeGrid resolves the slide block p (already resolved to
// result) with every nested grid, fits the tree, and writes it.
//
// The second result is false when the pass declined the tree (nothing above
// the as-resolved sizes fits): nothing is written then and the caller resolves
// the grid as the per-grid mechanisms leave it.
func resolveFittedShapeGrid(p *preparedGrid, result *shapegrid.ResolveResult, alloc *pptx.ShapeIDAllocator, slideWidth, slideHeight int64) (*ShapeGridResult, bool, error) {
	p.fillImages(result)
	root := &fitPlan{prep: p, result: result, authored: authoredCellPaths(p.input, p.slideIdx())}
	if err := root.resolveKids(slideWidth, slideHeight); err != nil {
		return nil, false, err
	}
	node := root.fitNode()
	if !gridgeom.RunFitTree(node, p.grid.FitFrame()).Accepted {
		return nil, false, nil
	}
	// The pass owns the slide only where it beats the per-grid mechanisms.
	legacy, err := legacyFitNode(p, slideWidth, slideHeight)
	if err != nil {
		return nil, false, err
	}
	if !shapegrid.FitBeatsLegacy(node, legacy, p.grid.FitFrame().CY) {
		return nil, false, nil
	}
	root.adopt(node)
	out, err := root.emit(alloc)
	return out, err == nil, err
}

// legacyFitNode is the tree of p resolved with the fit pass off: the root by the
// per-grid mechanisms and its nested grids in the cells that gives them.
func legacyFitNode(p *preparedGrid, slideWidth, slideHeight int64) (*shapegrid.FitNode, error) {
	g := *p.grid
	g.FitTree = false
	result, err := shapegrid.Resolve(&g, pptx.NewShapeIDAllocator(nil))
	if err != nil || result == nil {
		return nil, err
	}
	lp := *p
	lp.grid = &g
	plan := &fitPlan{prep: &lp, result: result, authored: authoredCellPaths(p.input, p.slideIdx())}
	if err := plan.resolveKids(slideWidth, slideHeight); err != nil {
		return nil, err
	}
	return plan.fitNode(), nil
}

// resolveKids resolves the grids nested in the plan's sub-grid cells, under
// the peer scope their parent's nested grids share, and theirs in turn.
func (n *fitPlan) resolveKids(slideWidth, slideHeight int64) error {
	input := n.prep.input
	peers := shapegrid.MergePeerScopes(n.prep.grid.Peers, nestedPeerScope(input, n.result.Cells, slideWidth, slideHeight))
	slideIdx := n.prep.slideIdx()
	for i, rc := range n.result.Cells {
		if rc.Kind != shapegrid.CellKindSubGrid || rc.RowIdx < 0 || rc.RowIdx >= len(input.Rows) {
			continue
		}
		src := gridCellAtResolved(input, rc.RowIdx, rc.ColIdx)
		if src == nil || src.Grid == nil {
			continue
		}
		inset := subGridBounds(rc.Bounds)
		kid, err := resolveFitKid(src.Grid, &inset, slideWidth, slideHeight, n.prep.diagCtx, peers)
		if err != nil {
			nested := nestedGridPaths(slideIdx, n.authored(slidepath.GridCell(slideIdx, rc.RowIdx, rc.ColIdx)))
			nested.refusal(err)
			return fmt.Errorf("nested sub-grid at row %d, column %d: %w", rc.RowIdx+1, rc.ColIdx+1, err)
		}
		if kid == nil {
			continue
		}
		if err := kid.resolveKids(slideWidth, slideHeight); err != nil {
			return err
		}
		n.kids = append(n.kids, fitKid{cell: i, row: rc.RowIdx, col: rc.ColIdx, plan: kid})
	}
	return nil
}

// resolveFitKid resolves one nested grid in bounds on a scratch allocator.
func resolveFitKid(input *ShapeGridInput, bounds *pptx.RectEmu, slideWidth, slideHeight int64, diagCtx *GridDiagramContext, peers *shapegrid.PeerScope) (*fitPlan, error) {
	p, err := prepareShapeGrid(input, bounds, nil, slideWidth, slideHeight, diagCtx, false, peers)
	if p == nil || err != nil {
		return nil, err
	}
	scratch := pptx.NewShapeIDAllocator(nil)
	result, err := shapegrid.Resolve(p.grid, scratch)
	if err != nil {
		return nil, err
	}
	p.fillImages(result)
	return &fitPlan{prep: p, result: result, authored: authoredCellPaths(p.input, p.slideIdx()), ids: scratch.AllocN(0) - 1}, nil
}

// fitNode is the plan as the node of shapegrid.FitTree's tree.
func (n *fitPlan) fitNode() *shapegrid.FitNode {
	node := &shapegrid.FitNode{Grid: n.prep.grid, Res: n.result}
	for _, k := range n.kids {
		if node.Children == nil {
			node.Children = map[int]*shapegrid.FitNode{}
		}
		node.Children[k.cell] = k.plan.fitNode()
	}
	return node
}

// adopt takes the results the fit pass left in node (the tree fitNode built)
// as the plan's own, and its kids' in turn.
func (n *fitPlan) adopt(node *shapegrid.FitNode) {
	if node == nil || node.Res == nil {
		return
	}
	n.result = node.Res
	for _, k := range n.kids {
		k.plan.adopt(node.Children[k.cell])
	}
}

// emit writes the plan's grid, then each nested grid in cell order.
func (n *fitPlan) emit(alloc *pptx.ShapeIDAllocator) (*ShapeGridResult, error) {
	out, authored, err := n.prep.emit(n.result, alloc)
	if err != nil {
		return nil, err
	}
	slideIdx := n.prep.slideIdx()
	for _, k := range n.kids {
		k.plan.renumber(alloc)
		sub, err := k.plan.emit(alloc)
		nested := nestedGridPaths(slideIdx, authored(slidepath.GridCell(slideIdx, k.row, k.col)))
		if err != nil {
			nested.refusal(err)
			return nil, fmt.Errorf("nested sub-grid at row %d, column %d: %w", k.row+1, k.col+1, err)
		}
		mergeNestedGrid(out, sub, nested)
	}
	return out, nil
}

// renumber moves the ids of a scratch-resolved grid to the next free ids of
// the slide.
func (n *fitPlan) renumber(alloc *pptx.ShapeIDAllocator) {
	shiftResultIDs(n.result, alloc.AllocN(int(n.ids))-1)
}

// shiftResultIDs adds delta to every shape id a resolved grid carries (an id
// of 0 means none: an unattached connector end).
func shiftResultIDs(res *shapegrid.ResolveResult, delta uint32) {
	if delta == 0 {
		return
	}
	shift := func(id *uint32) {
		if *id != 0 {
			*id += delta
		}
	}
	for i := range res.Cells {
		shift(&res.Cells[i].ID)
	}
	for i := range res.Connectors {
		c := &res.Connectors[i]
		shift(&c.ID)
		shift(&c.SourceID)
		shift(&c.TargetID)
	}
	for i := range res.AccentBars {
		shift(&res.AccentBars[i].ID)
	}
	for i := range res.Bands {
		shift(&res.Bands[i].ID)
	}
}
