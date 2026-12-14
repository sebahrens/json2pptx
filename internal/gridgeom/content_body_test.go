package gridgeom

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A one-line sub-header placeholder ahead of the main text box is not the
// content zone: the zone is the larger body (go-slide-creator-jrfnd). Two
// equal columns keep the first.
func TestContentZoneSkipsASubheaderStrip(t *testing.T) {
	box := func(x, y, w, h int64) types.BoundingBox { return types.BoundingBox{X: x, Y: y, Width: w, Height: h} }
	body := func(id string, b types.BoundingBox) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: types.PlaceholderBody, Bounds: b}
	}
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Bounds: box(450000, 300000, 8200000, 900000)}
	strip := types.LayoutMetadata{ID: "slideLayout5", Placeholders: []types.PlaceholderInfo{
		title, body("sub", box(450000, 1300000, 3000000, 350000)), body("body", box(450000, 1750000, 8200000, 2850000)),
	}}
	z := ContentZoneFromLayout(&strip, 9144000, 5143500)
	if z == nil || z.RightEdge-z.LeftMargin != 8200000 {
		t.Errorf("zone %+v is the sub-header strip's width, not the main body's", z)
	}

	cols := types.LayoutMetadata{ID: "slideLayout3", Placeholders: []types.PlaceholderInfo{
		title, body("body", box(450000, 1300000, 4000000, 3300000)), body("body_2", box(4650000, 1300000, 4000000, 3300000)),
	}}
	z = ContentZoneFromLayout(&cols, 9144000, 5143500)
	if z == nil || z.LeftMargin != 450000 || z.RightEdge-z.LeftMargin != 4000000 {
		t.Errorf("two equal columns: zone = %+v, want the first column", z)
	}
}
