package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A synthesised band template (go-slide-creator-32fzf): the title box reaches
// past the band, dots sit behind its upper edge, shapes rise into its foot.
func TestTitleClearBounds(t *testing.T) {
	title := types.BoundingBox{X: 500000, Y: 270000, Width: 9000000, Height: 990000}
	region := func(x, y, w, h int64) types.DecorRegion {
		return types.DecorRegion{X: x, Y: y, Width: w, Height: h}
	}
	cases := []struct {
		name            string
		art             []types.DecorRegion
		wantY, wantEndY int64
	}{
		{"no art", nil, 270000, 1260000},
		{"band ending inside the box", []types.DecorRegion{region(0, 0, 10080000, 1080000)}, 270000, 1044000},
		{"dots behind the top", []types.DecorRegion{region(4700000, 215000, 80000, 80000)}, 331000, 1260000},
		{"shapes rising into the foot", []types.DecorRegion{region(2000000, 850000, 1500000, 1500000)}, 270000, 850000},
		{"a panel the box sits on", []types.DecorRegion{region(0, 0, 10080000, 3000000)}, 270000, 1260000},
		{"art beside the middle", []types.DecorRegion{region(9200000, 850000, 1500000, 1500000)}, 270000, 1260000},
		{"art that would leave a stub", []types.DecorRegion{region(0, 0, 10080000, 700000)}, 270000, 1260000},
	}
	for _, c := range cases {
		l := &types.LayoutMetadata{SlideWidth: 10080000, SlideHeight: 5670000, DecorRegions: c.art}
		got := TitleClearBounds(l, title)
		if got.Y != c.wantY || got.Y+got.Height != c.wantEndY {
			t.Errorf("%s: box %d..%d, want %d..%d", c.name, got.Y, got.Y+got.Height, c.wantY, c.wantEndY)
		}
	}
}
