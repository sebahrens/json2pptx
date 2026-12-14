package shapegrid

import "github.com/sebahrens/json2pptx/internal/pptx"

// FitPolicy says how much of the post-layout fit pass (FitTree) may touch a
// grid. The zero value means "unset" and is treated as FitFull for a slide's
// own block grids; callers opt a grid out by setting FitTypeOnly or FitNone.
type FitPolicy int

const (
	// FitFull (also the zero value) lets the pass scale type and geometry:
	// row heights, gaps, insets and nested bounds.
	FitFull FitPolicy = iota
	// FitTypeOnly lets the pass step text sizes but leaves the grid's
	// geometry as resolved.
	FitTypeOnly
	// FitNone leaves the grid exactly as resolved (optical placement only):
	// supporting bands, pull-quote-like heroes, authored grids with Bounds.
	FitNone
)

// FitNode is one grid in the tree FitTree fits: a resolved grid and the
// resolved grids nested in its cells.
//
// Children is keyed by cell index in the parent's cell order: the position of
// the cell in Res.Cells (row-major, as Resolve emits them, one entry per
// ResolvedCell including layer and composite cells), so Children[i] is the
// nested sub-grid drawn inside Res.Cells[i]. Cells with no nested grid have no
// entry. A nil map means a leaf.
type FitNode struct {
	Grid     *Grid
	Res      *ResolveResult
	Children map[int]*FitNode
}

// FitParams are the inputs of one FitTree run. Every field is in points except
// Zone (EMU, the same rect type Resolve takes as Grid.Bounds) and the
// dimensionless ratios.
type FitParams struct {
	// Zone is the area the whole tree may occupy: the slide's content zone
	// minus any band reserved for a takeaway below it.
	Zone pptx.RectEmu
	// BodySteps and HeadingSteps are the type ladders word text snaps onto,
	// ascending. Figures (large numbers) are continuous up to FigureCapPt.
	BodySteps    []float64
	HeadingSteps []float64
	// FigureCapPt caps figure text (KPI values, hero numbers).
	FigureCapPt float64
	// BodyMaxPt caps body text; no body text is scaled above it.
	BodyMaxPt float64
	// FillTarget is the fraction of Zone height the fitted tree should
	// occupy; the pass accepts a scale at or above it, or its maximum scale.
	FillTarget float64
	// PanelFloor is the least fraction of a painted panel's inner height its
	// text may fill; geometry growth is capped so panels do not go emptier.
	PanelFloor float64
	// TakeawayBelow is true when a takeaway band sits below the zone: a block
	// that is not fitted is then top-aligned rather than optically centred.
	TakeawayBelow bool
}

// DefaultFitParams returns the fit parameters of the design for a content zone.
func DefaultFitParams(zone pptx.RectEmu) FitParams {
	return FitParams{
		Zone:          zone,
		BodySteps:     []float64{12, 14, 18, 24},
		HeadingSteps:  []float64{14, 18, 24, 28},
		FigureCapPt:   60,
		BodyMaxPt:     24,
		FillTarget:    0.70,
		PanelFloor:    0.45,
		TakeawayBelow: false,
	}
}

// FitResult reports what FitTree did.
type FitResult struct {
	// Scale is the global scale applied to the tree (1 = unchanged). One
	// scale for the whole tree keeps peer text equal across cells and grids.
	Scale float64
	// Accepted is true when the tree was rewritten at Scale; false means the
	// tree is untouched and only optical placement applies.
	Accepted bool
	// Fill is the fraction of Zone height the tree occupies after the call.
	Fill float64
}

// FitTree fits a resolved grid tree to p.Zone in one pass, replacing the
// per-grid compose, zoom and grow mechanisms (design: fitdesign.md).
//
// Contract:
//   - It runs after the root and every nested grid are resolved and before any
//     XML is written; it edits the Res of each node in place (row heights,
//     gaps, insets, child bounds, text sizes) and nothing else.
//   - It is deterministic: fixed iteration counts, scales quantised to 1/64,
//     children visited in ascending cell index, no map-order dependence.
//   - It never produces body text below 12pt, body above BodyMaxPt, a heading
//     below 1.25x its body peers, a broken token, or a block taller than Zone.
//   - Grids whose Grid.FitPolicy is FitNone are left as resolved; FitTypeOnly
//     grids keep their geometry. Pinned text (authored sizes) is not scaled.
//   - If no scale above 1 fits, or the fill target is not reachable and the
//     best scale is 1, it returns Accepted=false and leaves the tree as is.
//
// This is the phase-0 stub: it changes nothing and reports Scale 1,
// Accepted false and the tree's current fill.
func FitTree(root *FitNode, p FitParams) (FitResult, error) {
	return FitResult{Scale: 1, Accepted: false, Fill: currentFill(root, p)}, nil
}

// currentFill is the fraction of p.Zone's height the root's resolved cells
// span (0 for an empty tree or zone).
func currentFill(root *FitNode, p FitParams) float64 {
	if root == nil || root.Res == nil || p.Zone.CY <= 0 {
		return 0
	}
	var top, bottom int64
	first := true
	for _, c := range root.Res.Cells {
		y0, y1 := c.Bounds.Y, c.Bounds.Y+c.Bounds.CY
		if first || y0 < top {
			top = y0
		}
		if first || y1 > bottom {
			bottom = y1
		}
		first = false
	}
	if first || bottom <= top {
		return 0
	}
	return float64(bottom-top) / float64(p.Zone.CY)
}
