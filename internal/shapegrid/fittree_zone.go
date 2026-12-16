package shapegrid

import (
	"math"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// FitFrame is the zone FitTree fits the grid in: FitZone when the grid's own
// Bounds is a content-sized box inside the slide's free zone, else Bounds.
func (g *Grid) FitFrame() pptx.RectEmu {
	if hasWiderZone(g) {
		return g.FitZone
	}
	return g.Bounds
}

// hasWiderZone reports that the grid is a content-sized box in a taller zone.
// A framed or canvas-scaled grid keeps its box: its point rows are resolved in
// another frame than the fit pass's trials.
func hasWiderZone(g *Grid) bool {
	return g.FitZone.CY > g.Bounds.CY && (g.FrameScale == 0 || g.FrameScale == 1) && g.CanvasScale <= 1
}

// freezeBoxRows returns grid with every row pinned to the height it resolved to
// (res, the grid resolved in its own box), in points. A content-sized box holds
// rows as percentages of the box; resolved in a taller zone they would stretch
// (a chevron row to twice its height) instead of letting the type grow. Pinned
// rows keep their proportions at scale 1 and scale with the fit's geometry. It
// returns grid unchanged when a cell spans rows or a row cannot be read.
func freezeBoxRows(grid *Grid, res *ResolveResult) *Grid {
	heights := make([]float64, len(grid.Rows))
	for _, row := range grid.Rows {
		for _, c := range row.Cells {
			if c.RowSpan > 1 {
				return grid
			}
		}
	}
	for _, c := range res.Cells {
		if c.Layer || c.RowIdx < 0 || c.RowIdx >= len(heights) {
			continue
		}
		heights[c.RowIdx] = math.Max(heights[c.RowIdx], float64(c.CellBounds.CY)/types.EMUPerPoint)
	}
	out := *grid
	out.Rows = append([]Row(nil), grid.Rows...)
	for r := range out.Rows {
		if heights[r] <= 0 {
			return grid
		}
		row := &out.Rows[r]
		row.Height, row.AutoHeight, row.Flex = 0, false, 0
		row.Grow, row.GrowMax = 0, 0
		row.MinHeight, row.MaxHeight = math.Floor(heights[r]*100)/100, math.Ceil(heights[r]*100)/100
		row.ScaleCap = arrowRowCap(row.Cells, res, r, heights[r])
	}
	return &out
}

// arrowRowMaxAspect is the tallest a row of arrow shapes (chevrons, pentagons)
// may grow, as a share of its cells' width: the patterns draw them at least
// twice as wide as tall, and a taller arrow stops reading as one.
const arrowRowMaxAspect = 0.5

// arrowRowCap is the height, in points, a row of arrow shapes may not grow past
// (the row's own height when it is already taller than the aspect allows); 0
// for a row of anything else.
func arrowRowCap(cells []Cell, res *ResolveResult, r int, rowPt float64) float64 {
	arrows := false
	for _, c := range cells {
		if c.Shape != nil && (c.Shape.Geometry == "chevron" || c.Shape.Geometry == "homePlate") {
			arrows = true
		}
	}
	if !arrows {
		return 0
	}
	width := math.Inf(1)
	for _, c := range res.Cells {
		if c.RowIdx == r && !c.Layer && c.CellBounds.CX > 0 {
			width = math.Min(width, float64(c.CellBounds.CX)/types.EMUPerPoint)
		}
	}
	if math.IsInf(width, 1) {
		return 0
	}
	return math.Max(rowPt, width*arrowRowMaxAspect)
}

// centerBox places a content-sized box that was fitted in the slide's free zone
// at the zone's optical centre (ComposedTopOffset with no anchor), so the block
// is balanced between the title and the takeaway, not hung from the title with
// the rest of the zone empty. Any other grid stays where its alignment put it.
func (r *fitRun) centerBox(c *fitCand) {
	if !hasWiderZone(r.work.orig.Grid) {
		return
	}
	want := r.p.Zone.Y + ComposedTopOffset(c.bot-c.top, r.p.Zone.CY, 0)
	if d := want - c.top; d != 0 {
		shiftTree(c.tree, d)
		c.top += d
		c.bot += d
	}
}
