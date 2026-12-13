package types

// sideArtworkMinOverlapEMU is the overlap (0.25 inch on each axis) from which
// side artwork counts as intruding into a placeholder.
const sideArtworkMinOverlapEMU int64 = 228600

// SideArtworkOverlaps reports whether decor is narrow side artwork that crosses
// a left or right edge of bounds by a quarter inch or more on both axes.
func SideArtworkOverlaps(bounds BoundingBox, decor DecorRegion, slideWidth int64) bool {
	if bounds.Width <= 0 || bounds.Height <= 0 || decor.Width <= 0 || decor.Height <= 0 || slideWidth <= 0 || decor.Width*5 >= slideWidth*2 {
		return false
	}
	xEnd := bounds.X + bounds.Width
	if artEnd := decor.X + decor.Width; artEnd < xEnd {
		xEnd = artEnd
	}
	xStart := bounds.X
	if decor.X > xStart {
		xStart = decor.X
	}
	yEnd := bounds.Y + bounds.Height
	if artEnd := decor.Y + decor.Height; artEnd < yEnd {
		yEnd = artEnd
	}
	yStart := bounds.Y
	if decor.Y > yStart {
		yStart = decor.Y
	}
	xOverlap, yOverlap := xEnd-xStart, yEnd-yStart
	return xOverlap >= sideArtworkMinOverlapEMU && yOverlap >= sideArtworkMinOverlapEMU &&
		((decor.X <= bounds.X && decor.X+decor.Width > bounds.X) || (decor.X < bounds.X+bounds.Width && decor.X+decor.Width >= bounds.X+bounds.Width))
}
