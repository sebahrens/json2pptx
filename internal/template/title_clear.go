package template

import "github.com/sebahrens/json2pptx/internal/types"

// A title box the template draws across its own artwork (go-slide-creator-32fzf):
// a band the box reaches past, a row of dots above the text, shapes that rise
// into its lower part. The text is set in the part of the box that is clear.

const (
	// titleMarkMaxPct is the largest share of the slide, in percent, a shape at
	// the top of a title box may cover and still be a mark the text steps under.
	titleMarkMaxPct = 1
	// titleClearPadEMU is the air kept between a title box and the art.
	titleClearPadEMU int64 = 36000
	// titleClearMinEMU is the least height a cleared box keeps: one line at the
	// 20pt floor with its insets.
	titleClearMinEMU int64 = 400000
)

// TitleClearBounds is the part of the title box b of layout that its artwork
// leaves clear, or b itself when nothing intrudes or too little would be left
// (under half the box, or under a 20pt line). Only the top and bottom edges
// move: art beside a title is handled by the horizontal clip.
func TitleClearBounds(layout *types.LayoutMetadata, b types.BoundingBox) types.BoundingBox {
	if layout == nil || b.Width <= 0 || b.Height <= 0 || layout.SlideWidth <= 0 || layout.SlideHeight <= 0 {
		return b
	}
	top, bottom := titleClearEdges(layout, b)
	if h := bottom - top; h < titleClearMinEMU || h*2 < b.Height || (top == b.Y && bottom == b.Y+b.Height) {
		return b
	}
	b.Y, b.Height = top, bottom-top
	return b
}

// titleClearEdges is the top and bottom of b pulled in past the artwork that
// intrudes on it.
func titleClearEdges(layout *types.LayoutMetadata, b types.BoundingBox) (top, bottom int64) {
	top, bottom = b.Y, b.Y+b.Height
	midLeft, midRight := b.X+b.Width/4, b.X+b.Width*3/4
	for _, d := range layout.DecorRegions {
		if d.Width <= 0 || d.Height <= 0 {
			continue
		}
		end := d.Y + d.Height
		switch {
		case d.Y <= b.Y && d.X <= b.X && d.X+d.Width >= b.X+b.Width:
			// A band behind the title that ends inside the box.
			if end > b.Y+b.Height/2 && end < b.Y+b.Height {
				bottom = min(bottom, end-titleClearPadEMU)
			}
		case d.X >= midRight || d.X+d.Width <= midLeft:
			// Beside the middle of the title: not behind its text.
		case d.Y <= b.Y+b.Height/4 && end > b.Y && end < b.Y+b.Height*2/5 &&
			d.Width*d.Height*100 < layout.SlideWidth*layout.SlideHeight*titleMarkMaxPct:
			top = max(top, end+titleClearPadEMU)
		case d.Y > b.Y+b.Height/2 && d.Y < b.Y+b.Height && end > b.Y+b.Height:
			bottom = min(bottom, d.Y)
		}
	}
	return top, bottom
}
