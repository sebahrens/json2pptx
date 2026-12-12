package patterns

import (
	"math"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// contentStretchMax caps how far a content-sized box or row may grow past
// its natural (measured) height: at most 1.6x (go-slide-creator-wntyw). A box
// stretched further reads as an empty panel; the leftover zone height stays
// as margin around the middle-anchored block instead.
const contentStretchMax = 1.6

// elasticCappedRows gives a content-sized list of UNFILLED rows (statement /
// metric / label rows separated by rules) enough vertical rhythm to read as
// the slide's main content, as grid elasticity: the eligible rows of a fully point-capped list get grow weight 1 and a grow_max
// of contentStretchMax x their natural height, and the grid shares the zone's
// slack among them up to minFraction of its bounds (grow_fill). The resolver
// measures the real bounds, so the expander no longer precomputes heights.
// Dividers and callouts keep their authored heights. Lists with an uncapped
// (flex, auto or fixed-height) row stay as authored.
func elasticCappedRows(grid *jsonschema.ShapeGridInput, minFraction float64, eligible func(int) bool) {
	if len(grid.Rows) == 0 {
		return
	}
	for _, row := range grid.Rows {
		if row.MaxHeight <= 0 || row.AutoHeight || row.Height > 0 {
			return
		}
	}
	grid.GrowFill = minFraction
	for i := range grid.Rows {
		if eligible(i) {
			grid.Rows[i].Grow = 1
			grid.Rows[i].GrowMax = math.Round(grid.Rows[i].MaxHeight*contentStretchMax*10) / 10
		}
	}
}
