package gridgeom

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A thin stripe on the page edge lies inside the chrome frame's margin, so it
// narrows no frame; a zone that reaches the page edge still moves onto the
// frame's edge, the one the takeaway and source use (go-slide-creator-shunc).
func TestZoneOverEdgeStripeStartsOnTheChromeFrame(t *testing.T) {
	const slideW, slideH = int64(9144000), int64(6858000)
	layouts := []types.LayoutMetadata{{
		ID: "side", Name: "Title Only",
		Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 8610600, Y: 0, Width: 533400, Height: slideH}},
		},
		DecorRegions: []types.DecorRegion{{X: 0, Y: 0, Width: 76200, Height: slideH}, {X: 8610600, Y: 0, Width: 533400, Height: slideH}},
	}, {
		ID: "body", Name: "Title and Content", Tags: []string{"content"}, CanonicalType: types.CanonicalLayoutOneContent,
		Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 304800, Y: 200000, Width: 8077200, Height: 800000}},
			{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 304800, Y: 1200000, Width: 8077200, Height: 4800000}},
		},
	}}
	zone := func(left int64) *shapegrid.ContentZone {
		return &shapegrid.ContentZone{TitleBottom: 198882, FooterTop: 6000000, LeftMargin: left, RightEdge: 8562594, SlideWidth: slideW, SlideHeight: slideH}
	}
	slide := deckinput.SlideInput{LayoutID: "side"}

	got := reserveGridSideDecor(GridGeometry{Zone: zone(0), LayoutID: "side"}, slide, layouts, slideW, slideH).Zone
	if got.LeftMargin < 76200 || !got.SideDecor {
		t.Errorf("zone left = %d (side decor %v), want it past the 76200 stripe", got.LeftMargin, got.SideDecor)
	}

	clear := reserveGridSideDecor(GridGeometry{Zone: zone(457200), LayoutID: "side"}, slide, layouts, slideW, slideH).Zone
	if clear.LeftMargin != 457200 || clear.RightEdge != 8562594 || clear.SideDecor {
		t.Errorf("a zone already clear of the stripe moved: %+v", *clear)
	}
}
