package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A footer rotated a quarter turn into a side strip reads as the tall narrow
// box it is, and a strip is not a footer band under the content
// (go-slide-creator-ktwr9: ms-madison parks date and footer in a left strip).
func TestRotatedFooterIsASideStripNotAFooterBand(t *testing.T) {
	const h = 6858000
	stored := types.BoundingBox{X: -2237130, Y: 3661144, Width: 5885352, Height: 179176}
	got := quarterTurnBounds(stored, 16200000) // 270 degrees
	if got.Width != 179176 || got.Height != 5885352 {
		t.Fatalf("270 degree turn = %+v, want width/height swapped", got)
	}
	if cx, cy := got.X+got.Width/2, got.Y+got.Height/2; cx != stored.X+stored.Width/2 || cy != stored.Y+stored.Height/2 {
		t.Errorf("rotation moved the centre: %+v", got)
	}
	if upright := quarterTurnBounds(stored, 0); upright != stored {
		t.Errorf("unrotated box changed: %+v", upright)
	}
	if flipped := quarterTurnBounds(stored, 10800000); flipped != stored {
		t.Errorf("a half turn keeps the extent: %+v", flipped)
	}
	layout := &types.LayoutMetadata{FooterRegions: []types.ChromeRegion{
		{Type: "dt", X: 429859, Y: 4030680, Width: 182880, Height: 2662729},
	}}
	if top, ok := FooterTop(layout, h); ok {
		t.Errorf("a vertical strip gave footer top %d, want none", top)
	}
	band := &types.LayoutMetadata{FooterRegions: []types.ChromeRegion{{Type: "ftr", X: 838200, Y: 6356350, Width: 4114800, Height: 365125}}}
	if top, ok := FooterTop(band, h); !ok || top != 6356350 {
		t.Errorf("a real footer band = %d, %v", top, ok)
	}
}

// Artwork that would leave the column under a third of the slide is a
// backdrop the sibling layouts draw on, not a side to keep clear
// (go-slide-creator-ktwr9: a picture over 77% of the slide on Title Only).
func TestSideArtNeverLeavesASlimFrame(t *testing.T) {
	const w, h = 12192000, 6858000
	pic := types.DecorRegion{X: 2831794, Y: 2105202, Width: 9360205, Height: 4752798}
	layout := titleOnlyArtLayoutAt(2611808, pic)
	layout.Placeholders[0].Bounds.Width = 7958331
	f := ResolveChromeFrame(layout, edgeArtLayout(), w, h, false, false)
	if f.Content.CX < w*35/100 {
		t.Errorf("content column %d EMU wide, want at least 35%% of the slide", f.Content.CX)
	}
}
