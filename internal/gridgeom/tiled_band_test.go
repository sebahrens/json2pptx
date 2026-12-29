package gridgeom

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func TestContentZoneClearsTiledBand(t *testing.T) {
	const w, h = int64(12192000), int64(9144000)
	layout := &types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{
		{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 600000, Y: 300000, Width: 10992000, Height: 1000000}},
		{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 600000, Y: 1500000, Width: 10992000, Height: 6500000}},
	}}
	for i := range 18 {
		layout.DecorRegions = append(layout.DecorRegions, types.DecorRegion{Source: "master", X: int64(i) * 702000, Y: 5900000, Width: 702000, Height: 702000})
	}
	z := ContentZoneFromLayout(layout, w, h)
	if z.FooterTop > 5900000 {
		t.Errorf("zone ends at %d, inside the band from 5900000", z.FooterTop)
	}
	if z.LeftMargin != 600000 || z.RightEdge != 11592000 {
		t.Errorf("zone spans %d..%d, want the body column", z.LeftMargin, z.RightEdge)
	}
}
