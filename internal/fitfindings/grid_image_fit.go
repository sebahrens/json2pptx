package fitfindings

import ()

func FullSlideImageGrid(input *ShapeGridInput) bool {
	if input == nil || input.Bounds == nil || input.BoundsRelativeToContentArea || !imageOnlyGrid(input) {
		return false
	}
	b := input.Bounds
	return b.X == 0 && b.Y == 0 && b.Width == 100 && b.Height == 100
}
