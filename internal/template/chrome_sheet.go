package template

import "github.com/sebahrens/json2pptx/internal/types"

// excludeSheetTop keeps the content frame below the top edge of a page-sheet
// the layout or master draws over a coloured header: a broad, tall opaque
// shape (the white page of a boardroom theme, whose top edge curves under a
// purple title band) that starts below the title. Everything above that edge is
// the header art, and a first row placed there is hidden behind it
// (go-slide-creator-xa1a7). A shape that starts at or above the frame's top is
// a card the title sits inside, not a header edge, and moves nothing; so does a
// short band (a rule or ribbon), which is not a sheet content lives on.
func excludeSheetTop(layout *types.LayoutMetadata, top, bottom, slideWidth, slideHeight int64) int64 {
	if layout == nil || bottom <= top {
		return top
	}
	gap := slideHeight * 70 / 10000
	for _, d := range layout.DecorRegions {
		if d.Width*100 < slideWidth*80 || d.Height*100 < slideHeight*45 || d.Y*100 > slideHeight*35 || d.Y <= top {
			continue
		}
		// Full-bleed shapes are the canvas, not an edge; the sheet leaves a
		// header strip above it.
		if d.Y*1000 < slideHeight*10 {
			continue
		}
		if edge := d.Y + 2*gap; edge < bottom && bottom-edge >= (bottom-top)*6/10 {
			top = edge
		}
	}
	return top
}
