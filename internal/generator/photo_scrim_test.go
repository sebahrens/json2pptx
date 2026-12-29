package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The panel under a title on a hero photo never overlaps the band the picture
// already carries, so no strip is dimmed twice (go-slide-creator-wco0r).
func TestPhotoScrimPanelUnder(t *testing.T) {
	picture := types.BoundingBox{Width: 12000000, Height: 6000000}
	title := types.BoundingBox{X: 800000, Y: 300000, Width: 10000000, Height: 1000000}
	bottom := PhotoScrim{Picture: picture, Band: types.BoundingBox{Y: 3300000, Width: 12000000, Height: 2700000}}
	got, ok := bottom.panelUnder(title)
	if !ok || got.Y != 0 || got.Width != picture.Width || got.Height != title.Y+title.Height+photoScrimPad {
		t.Errorf("bottom band: panel = %+v ok=%v, want the page top through the title", got, ok)
	}
	top := PhotoScrim{Picture: picture, Band: types.BoundingBox{Width: 12000000, Height: 2700000}}
	if got, ok := top.panelUnder(title); ok {
		t.Errorf("title inside the top band needs no panel, got %+v", got)
	}
	left := PhotoScrim{Picture: picture, Band: types.BoundingBox{Width: 6000000, Height: 6000000}}
	got, ok = left.panelUnder(title)
	if !ok || got.X != 6000000 || got.Width != 6000000 {
		t.Errorf("left band: panel = %+v ok=%v, want it to start at the band's edge", got, ok)
	}
}
