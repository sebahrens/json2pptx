package shapegrid

import (
	"os"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// FitTreeEnvVar is the internal switch of the post-layout fit pass, read for
// every slide-block grid in generation and in preflight alike. The pass is on
// by default (owner decision 2026-12-16, go-slide-creator-3871a); setting the
// variable to "0" turns it off, to compare with the per-grid mechanisms. It is
// undocumented on purpose.
const FitTreeEnvVar = "JSON2PPTX_FITTREE"

// FitTreeOn reports whether slide-block grids are fitted by FitTree.
func FitTreeOn() bool { return os.Getenv(FitTreeEnvVar) != "0" }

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
	// minus any band reserved for a takeaway below it. The root grid keeps
	// its own X and CX; its Y and CY become the zone's.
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
		FillTarget:    0.80,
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
	// Resolves is the number of whole-tree resolves the search spent (at most
	// fitMaxResolves).
	Resolves int
}
