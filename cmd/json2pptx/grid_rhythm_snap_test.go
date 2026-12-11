package main

import "github.com/sebahrens/json2pptx/internal/pptx"

// Test-only: generation does not snap bounds to the grid; these helpers
// back the snap tests in grid_rhythm_test.go.

// snapBoundsToGrid adjusts shape grid bounds to align with the resolved grid.
// It returns the snapped bounds and a list of adjustments made.
func snapBoundsToGrid(bounds pptx.RectEmu, rg *resolvedGrid) (pptx.RectEmu, []gridAdjustment) {
	var adjustments []gridAdjustment
	snapped := bounds

	// Snap top edge to content top.
	if snapped.Y != rg.ContentTopY {
		adj := gridAdjustment{
			Field:    "content_top",
			Original: snapped.Y,
			Snapped:  rg.ContentTopY,
		}
		delta := rg.ContentTopY - snapped.Y
		snapped.Y = rg.ContentTopY
		snapped.CY -= delta
		if snapped.CY < 0 {
			snapped.CY = 0
		}
		adjustments = append(adjustments, adj)
	}

	// Snap bottom edge to content bottom.
	bottom := snapped.Y + snapped.CY
	if bottom != rg.ContentBottomY {
		adj := gridAdjustment{
			Field:    "content_bottom",
			Original: bottom,
			Snapped:  rg.ContentBottomY,
		}
		snapped.CY = rg.ContentBottomY - snapped.Y
		if snapped.CY < 0 {
			snapped.CY = 0
		}
		adjustments = append(adjustments, adj)
	}

	// Snap left margin.
	if snapped.X != rg.LeftMarginX {
		adj := gridAdjustment{
			Field:    "left_margin",
			Original: snapped.X,
			Snapped:  rg.LeftMarginX,
		}
		delta := rg.LeftMarginX - snapped.X
		snapped.X = rg.LeftMarginX
		snapped.CX -= delta
		if snapped.CX < 0 {
			snapped.CX = 0
		}
		adjustments = append(adjustments, adj)
	}

	// Snap right edge.
	right := snapped.X + snapped.CX
	if right != rg.RightEdgeX {
		adj := gridAdjustment{
			Field:    "right_edge",
			Original: right,
			Snapped:  rg.RightEdgeX,
		}
		snapped.CX = rg.RightEdgeX - snapped.X
		if snapped.CX < 0 {
			snapped.CX = 0
		}
		adjustments = append(adjustments, adj)
	}

	return snapped, adjustments
}

// gridAdjustment records a single snap adjustment for diagnostic purposes.
type gridAdjustment struct {
	Field    string // which edge was adjusted
	Original int64  // original EMU value
	Snapped  int64  // snapped EMU value
}
