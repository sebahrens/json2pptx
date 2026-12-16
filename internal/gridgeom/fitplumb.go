package gridgeom

import (
	"runtime"
	"sync"
	"weak"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// FitTreeEnvVar is the internal switch that forces the post-layout fit pass
// (shapegrid.FitTree) on for every slide-block grid, in generation and in
// preflight alike; "0" turns it off. The pass is on by default (go-slide-creator-3871a).
const FitTreeEnvVar = shapegrid.FitTreeEnvVar

// FitTreeForced reports whether slide-block grids are fitted by the fit pass.
func FitTreeForced() bool { return shapegrid.FitTreeOn() }

// FitPolicyOfInput is the shapegrid.FitPolicy stamped on a grid by its pattern
// (jsonschema.ShapeGridInput.FitPolicy); an unstamped grid is FitFull.
func FitPolicyOfInput(grid *jsonschema.ShapeGridInput) shapegrid.FitPolicy {
	if grid == nil {
		return shapegrid.FitFull
	}
	switch grid.FitPolicy {
	case "type-only":
		return shapegrid.FitTypeOnly
	case "none":
		return shapegrid.FitNone
	}
	return shapegrid.FitFull
}

// RunFitTree is the one call both generation and preflight make: it fits the
// resolved tree of a slide-block grid to the grid's own bounds (the content
// zone the grid was resolved in). A failing pass leaves the tree as resolved.
func RunFitTree(root *shapegrid.FitNode, bounds pptx.RectEmu) shapegrid.FitResult {
	params := shapegrid.DefaultFitParams(bounds)
	if root != nil && root.Grid != nil {
		params.TakeawayBelow = root.Grid.TakeawayBelow
	}
	res, err := fitTree(root, params)
	if err != nil {
		return shapegrid.FitResult{Scale: 1}
	}
	return res
}

// fitTree is the pass RunFitTree runs; tests swap it (SetFitTreeForTest).
var fitTree = shapegrid.FitTree

// SetFitTreeForTest replaces the fit pass with fn until the returned function
// is called. It exists so tests can prove that what a pass writes into the
// tree reaches both the generated shapes and the preflight walkers; it is not
// safe for parallel tests.
func SetFitTreeForTest(fn func(*shapegrid.FitNode, shapegrid.FitParams) (shapegrid.FitResult, error)) (restore func()) {
	prev := fitTree
	fitTree = fn
	return func() { fitTree = prev }
}

// FitStructural builds the fit tree of a resolved slide-block grid (root and
// every nested grid, resolved as the preflight walkers resolve them), runs
// FitTree on it, and registers the fitted nested results so that a walker
// descending into a sub-grid cell through ResolveGridForStructural reads the
// fitted grid instead of resolving it afresh. peers is the scope the root's
// nested grids share (the root result's SubGridPeers). It reports whether the
// pass fitted the tree; when it did not, nothing is registered and the caller
// resolves the grid as the per-grid mechanisms leave it.
func FitStructural(grid *jsonschema.ShapeGridInput, sgGrid *shapegrid.Grid, result *shapegrid.ResolveResult, peers *shapegrid.PeerScope, slideWidth, slideHeight int64) bool {
	if grid == nil || sgGrid == nil || result == nil {
		return false
	}
	root := &shapegrid.FitNode{Grid: sgGrid, Res: result}
	var kids []fittedKid
	buildStructuralKids(grid, root, peers, slideWidth, slideHeight, 0, &kids)
	if !RunFitTree(root, sgGrid.FitFrame()).Accepted {
		return false
	}
	// The pass owns the slide only where it beats the per-grid mechanisms.
	if !shapegrid.FitBeatsLegacy(root, legacyStructuralTree(grid, sgGrid, slideWidth, slideHeight), sgGrid.FitFrame().CY) {
		return false
	}
	FillDefaultFitImages(result, DefaultFitImageSpecs(grid.Rows, sgGrid.Rows))
	for _, k := range kids {
		k.register()
	}
	return true
}

// legacyStructuralTree is the tree of grid resolved with the fit pass off, as
// generation falls back to it; nil when it does not resolve.
func legacyStructuralTree(grid *jsonschema.ShapeGridInput, sgGrid *shapegrid.Grid, slideWidth, slideHeight int64) *shapegrid.FitNode {
	g := *sgGrid
	g.FitTree = false
	res, err := shapegrid.Resolve(&g, pptx.NewShapeIDAllocator(nil))
	if err != nil || res == nil {
		return nil
	}
	res.SubGridPeers = shapegrid.MergePeerScopes(g.Peers, NestedPeerScope(grid, res.Cells, slideWidth, slideHeight))
	root := &shapegrid.FitNode{Grid: &g, Res: res}
	var kids []fittedKid
	buildStructuralKids(grid, root, res.SubGridPeers, slideWidth, slideHeight, 0, &kids)
	return root
}

// fittedKid is a nested grid of the structural tree and where it sits.
type fittedKid struct {
	input  *jsonschema.ShapeGridInput
	parent *shapegrid.FitNode
	cell   int
	node   *shapegrid.FitNode
}

// register records the nested result under the frame a walker will resolve it
// in: its host cell, as fitted, less the sub-grid inset.
func (k fittedKid) register() {
	if k.cell < 0 || k.cell >= len(k.parent.Res.Cells) {
		return
	}
	// The fit pass re-resolved the grid, so the image cells that set no fit are
	// back at shapegrid's centred square; let them fill their cell again, as
	// the generator and the unfitted structural resolve do.
	FillDefaultFitImages(k.node.Res, DefaultFitImageSpecs(k.input.Rows, k.node.Grid.Rows))
	storeFitted(k.input, SubGridBounds(k.parent.Res.Cells[k.cell].Bounds), k.node.Res)
}

func buildStructuralKids(grid *jsonschema.ShapeGridInput, node *shapegrid.FitNode, peers *shapegrid.PeerScope, sw, sh int64, depth int, kids *[]fittedKid) {
	if depth >= MaxGeomNestingDepth {
		return
	}
	for i, rc := range node.Res.Cells {
		if rc.Kind != shapegrid.CellKindSubGrid {
			continue
		}
		src := GridCellAtResolved(grid, rc.RowIdx, rc.ColIdx)
		if src == nil || src.Grid == nil {
			continue
		}
		b := SubGridBounds(rc.Bounds)
		sg, res := resolveStructural(src.Grid, &b, nil, sw, sh, FitTreeForced(), peers)
		if res == nil {
			continue
		}
		child := &shapegrid.FitNode{Grid: sg, Res: res}
		if node.Children == nil {
			node.Children = map[int]*shapegrid.FitNode{}
		}
		node.Children[i] = child
		*kids = append(*kids, fittedKid{input: src.Grid, parent: node, cell: i, node: child})
		buildStructuralKids(src.Grid, child, res.SubGridPeers, sw, sh, depth+1, kids)
	}
}

// fittedEntry is a nested grid as the fit pass left it.
type fittedEntry struct {
	bounds pptx.RectEmu
	res    *shapegrid.ResolveResult
}

// fittedNested maps an authored nested grid to its fitted result. Keys are weak
// so an entry goes with the parsed deck it belongs to.
var fittedNested = struct {
	mu sync.Mutex
	m  map[weak.Pointer[jsonschema.ShapeGridInput]]fittedEntry
}{m: map[weak.Pointer[jsonschema.ShapeGridInput]]fittedEntry{}}

func storeFitted(input *jsonschema.ShapeGridInput, bounds pptx.RectEmu, res *shapegrid.ResolveResult) {
	key := weak.Make(input)
	fittedNested.mu.Lock()
	_, seen := fittedNested.m[key]
	fittedNested.m[key] = fittedEntry{bounds: bounds, res: res}
	fittedNested.mu.Unlock()
	if !seen {
		runtime.AddCleanup(input, func(k weak.Pointer[jsonschema.ShapeGridInput]) {
			fittedNested.mu.Lock()
			delete(fittedNested.m, k)
			fittedNested.mu.Unlock()
		}, key)
	}
}

// lookupFitted returns the fitted result of a nested grid resolved in bounds.
func lookupFitted(input *jsonschema.ShapeGridInput, bounds pptx.RectEmu) *shapegrid.ResolveResult {
	fittedNested.mu.Lock()
	e, ok := fittedNested.m[weak.Make(input)]
	fittedNested.mu.Unlock()
	if !ok || e.bounds != bounds {
		return nil
	}
	return e.res
}
