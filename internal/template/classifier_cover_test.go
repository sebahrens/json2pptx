package template

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func coverFixture(name, slType string, bodies int) *types.LayoutMetadata {
	phs := []types.PlaceholderInfo{{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 400000, Y: 500000, Width: 8000000, Height: 900000}}}
	for i := 0; i < bodies; i++ {
		phs = append(phs, types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, MaxChars: 200, Bounds: types.BoundingBox{X: 400000, Y: 2000000, Width: 8000000, Height: 900000}})
	}
	return &types.LayoutMetadata{Name: name, SlideLayoutType: slType, Placeholders: phs}
}

// A cover whose subtitle is a body placeholder is still tagged title-slide
// (go-slide-creator-uwqwp); dividers, closers and content layouts are not.
func TestCoverWithBodySubtitleIsTitleSlide(t *testing.T) {
	cases := []struct {
		name   string
		slType string
		bodies int
		want   bool
	}{
		{"Purple - Title Slide", "", 1, true},
		{"Titelfolie", "", 2, true},
		{"Main Cover", "", 1, true},
		{"Untyped cover", "title", 1, true},
		{"Section Title Slide", "", 1, false},
		{"Closing Title Slide", "", 1, false},
		{"Text", "", 1, false},
		{"Title Slide", "titleOnly", 0, false},
		{"Title Slide crowded", "", 5, false},
	}
	for _, tc := range cases {
		l := coverFixture(tc.name, tc.slType, tc.bodies)
		ClassifyLayout(l)
		if got := slices.Contains(l.Tags, "title-slide"); got != tc.want {
			t.Errorf("%q (type %q, %d bodies): title-slide = %v, want %v (tags %v)", tc.name, tc.slType, tc.bodies, got, tc.want, l.Tags)
		}
	}
}
