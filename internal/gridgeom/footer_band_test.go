package gridgeom

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A slide number parked top-left and a footer rotated into a side strip are not
// the footer line: the grid's bottom must not collapse to them
// (go-slide-creator-ktwr9: ms-madison drew a 0 EMU grid height).
func TestGridFooterTopIgnoresCornerAndSideStripPlaceholders(t *testing.T) {
	const sh int64 = 6858000
	ph := func(x, y, w, h int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{Type: types.PlaceholderOther, Bounds: types.BoundingBox{X: x, Y: y, Width: w, Height: h}}
	}
	layout := &types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{
		ph(158407, 164592, 636727, 322851),   // slide number, top-left
		ph(615958, 808056, 179176, 5885352),  // footer, a side strip
		ph(838200, 6356350, 4114800, 365125), // the real footer line
	}}
	top, ok := GridFooterTop(layout, sh)
	if !ok || top != 6356350 {
		t.Errorf("GridFooterTop = %d, %v; want the footer line 6356350", top, ok)
	}
	only := &types.LayoutMetadata{Placeholders: layout.Placeholders[:2]}
	if top, _ := GridFooterTop(only, sh); top < sh/2 {
		t.Errorf("with no footer line the bottom fell to %d, want the default bottom margin", top)
	}
}
