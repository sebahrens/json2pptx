package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A subtitle the engine widens to its title's width stays in the designer's
// territory; one widened past the title, or moved, is judged.
func TestWidenedSubtitleUnderItsTitleIsLayoutFramed(t *testing.T) {
	layout := &types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{
		{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 1000000, Y: 1500000, Width: 10330857, Height: 1800000}},
		{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 1000000, Y: 3450000, Width: 4800000, Height: 1200000}},
	}}
	box := func(x, y, cx, cy int64) footerObstacle {
		var o footerObstacle
		o.box.Offset.X, o.box.Offset.Y, o.box.Extent.CX, o.box.Extent.CY = x, y, cx, cy
		return o
	}
	if got := withoutLayoutFramedPlaceholders([]footerObstacle{box(1000000, 3450000, 10330857, 1200000)}, layout); len(got) != 0 {
		t.Fatalf("subtitle widened to the title's width is judged: %+v", got)
	}
	if got := withoutLayoutFramedPlaceholders([]footerObstacle{box(1000000, 3450000, 11500000, 1200000)}, layout); len(got) != 1 {
		t.Fatal("subtitle widened past the title is not judged")
	}
	if got := withoutLayoutFramedPlaceholders([]footerObstacle{box(1000000, 5200000, 4800000, 1200000)}, layout); len(got) != 1 {
		t.Fatal("moved subtitle is not judged")
	}
}
