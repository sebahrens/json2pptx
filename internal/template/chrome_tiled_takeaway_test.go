package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A band of tiles across the lower half of the page splits it: the takeaway
// and source sit above the band, with the exhibit (go-slide-creator-qcxei).
func TestChromeFrameKeepsTakeawayAboveATiledBand(t *testing.T) {
	const w, h = int64(9144000), int64(6858000)
	lm := &types.LayoutMetadata{}
	const tile = int64(600000)
	for i := range int64(13) {
		lm.DecorRegions = append(lm.DecorRegions, types.DecorRegion{X: i * tile, Y: 5000000, Width: tile, Height: tile})
	}
	if _, bottom := ClearTiledBands(lm, 0, h*9/10, w, h); bottom >= 5000000 {
		t.Fatalf("fixture is not read as a tiled band (bottom %d)", bottom)
	}
	frame := ResolveChromeFrameLines(lm, nil, w, h, 1, true)
	if !frame.Fits || frame.Takeaway.Bottom() > 5000000 || frame.Source.Bottom() > 5000000 {
		t.Errorf("takeaway %+v / source %+v not above the band", frame.Takeaway, frame.Source)
	}
}
