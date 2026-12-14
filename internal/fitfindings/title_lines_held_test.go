package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-gpsyz: a budget advertises a second title line only where
// the box holds one, measured at the size the render keeps.
func TestTitleLinesHeldFollowsTheBoxHeight(t *testing.T) {
	strip := &types.PlaceholderInfo{FontSize: 5000, Bounds: types.BoundingBox{Width: 7312874, Height: 653005}}
	if got := TitleLinesHeld(strip); got != 1 {
		t.Errorf("0.7in strip at a 50pt template size holds %d lines, want 1", got)
	}
	tall := &types.PlaceholderInfo{FontSize: 4400, Bounds: types.BoundingBox{Width: 10515600, Height: 1325563}}
	if got := TitleLinesHeld(tall); got < 2 {
		t.Errorf("1.45in box at 44pt holds %d lines, want 2 or more", got)
	}
	if got := TitleLinesHeld(nil); got != 0 {
		t.Errorf("nil placeholder holds %d lines, want 0", got)
	}
}
