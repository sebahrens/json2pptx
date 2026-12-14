package gridgeom

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A logo the layout draws in the zone's bottom-right corner narrows the zone
// before an exhibit is drawn, so it is not covered (go-slide-creator-qoirm).
func TestReserveGridCornerArt(t *testing.T) {
	const sw, sh int64 = 12192000, 6858000
	zone := func() *shapegrid.ContentZone {
		return &shapegrid.ContentZone{TitleBottom: 1400000, FooterTop: 6300000, LeftMargin: 600000, RightEdge: 11600000, SlideWidth: sw, SlideHeight: sh}
	}
	tests := []struct {
		name       string
		art        types.DecorRegion
		wantRight  int64 // 0: unchanged
		wantFooter int64 // 0: unchanged
	}{
		{"logo in the bottom-right corner", types.DecorRegion{X: 10800000, Y: 5400000, Width: 900000, Height: 900000}, 10800000 - 114300, 0},
		{"logo in the bottom-left corner of a wide strip", types.DecorRegion{X: 600000, Y: 5900000, Width: 8000000, Height: 400000}, 0, 5900000 - 114300},
		{"logo above the zone", types.DecorRegion{X: 10800000, Y: 200000, Width: 900000, Height: 900000}, 0, 0},
		{"backdrop picture", types.DecorRegion{X: 0, Y: 0, Width: sw, Height: sh}, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			layout := types.LayoutMetadata{ID: "slideLayout9", PictureRegions: []types.DecorRegion{tt.art}}
			g := GridGeometry{LayoutID: "slideLayout9", Zone: zone()}
			got := reserveGridCornerArt(g, deckinput.SlideInput{LayoutID: "slideLayout9"}, []types.LayoutMetadata{layout})
			wantRight, wantFooter := tt.wantRight, tt.wantFooter
			if wantRight == 0 {
				wantRight = 11600000
			}
			if wantFooter == 0 {
				wantFooter = 6300000
			}
			if got.Zone.RightEdge != wantRight || got.Zone.FooterTop != wantFooter {
				t.Errorf("zone right/footer = %d/%d, want %d/%d", got.Zone.RightEdge, got.Zone.FooterTop, wantRight, wantFooter)
			}
		})
	}
}
