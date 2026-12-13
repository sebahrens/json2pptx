package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func TestArtFreeContentCarvesTheLargestFreeRectangle(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	frame := ChromeRect{X: 457200, Y: 1400000, CX: 11277600, CY: 4000000}

	// A cut-out in the right-hand corner: content keeps the left part.
	corner := types.DecorRegion{X: 9400000, Y: 3000000, Width: 2600000, Height: 2800000}
	got, ok := artFreeContent(frame, []types.DecorRegion{corner}, w, h)
	if !ok || got.X != frame.X || got.X+got.CX > corner.X && got.Y+got.CY > corner.Y {
		t.Fatalf("corner art: got %+v ok=%v, want a rectangle clear of the art", got, ok)
	}
	if got.CX*got.CY < frame.CX*frame.CY*55/100 {
		t.Errorf("corner art: rectangle %+v keeps under 55%% of the frame", got)
	}

	// Art spread across the middle splits the frame into slivers: no rectangle
	// keeps 55%, the frame is kept.
	spread := []types.DecorRegion{
		{X: 3000000, Y: 1400000, Width: 1200000, Height: 4000000},
		{X: 6500000, Y: 1400000, Width: 1200000, Height: 4000000},
		{X: 9500000, Y: 1400000, Width: 1200000, Height: 4000000},
	}
	if got, ok := artFreeContent(frame, spread, w, h); ok {
		t.Errorf("art across the frame: got %+v, want no qualifying rectangle", got)
	}

	// Art off the frame leaves nothing to carve; a photograph behind the whole
	// page leaves no free rectangle.
	if got, ok := artFreeContent(frame, []types.DecorRegion{{X: 0, Y: 0, Width: 400000, Height: 400000}}, w, h); ok || got != frame {
		t.Errorf("untouched frame: got %+v ok=%v", got, ok)
	}
	if got, ok := artFreeContent(frame, []types.DecorRegion{{X: 0, Y: 0, Width: w, Height: h * 9 / 10}}, w, h); ok {
		t.Errorf("backdrop photograph: got %+v, want no free rectangle", got)
	}
}

// A busy layout's content frame takes the art-free rectangle; a plain layout's
// frame is not changed (go-slide-creator-hnp68).
func TestChromeFrameKeepsClearOfScatteredArt(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	art := []types.DecorRegion{{Source: "layout", X: 9300000, Y: 2800000, Width: 2800000, Height: 3000000}}
	mk := func(busy bool) *types.LayoutMetadata {
		l := &types.LayoutMetadata{ID: "slideLayout2", Name: "Content", Tags: []string{"content"}, DecorRegions: art}
		if busy {
			l.BusyBackground, l.ArtRegions = true, art
		}
		return l
	}
	plain := ResolveChromeFrame(mk(false), nil, w, h, false, false)
	busy := ResolveChromeFrame(mk(true), nil, w, h, false, false)
	if plain.ArtFree {
		t.Error("a plain layout is not art-free carved")
	}
	if !busy.ArtFree {
		t.Fatalf("busy layout: frame %+v not carved", busy.Content)
	}
	if busy.Content.X+busy.Content.CX > art[0].X && busy.Content.Bottom() > art[0].Y {
		t.Errorf("busy layout content %+v still covers the art %+v", busy.Content, art[0])
	}
}
