package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A title box that runs to the slide edge (a 4:3 corporate layout whose title
// starts at 0.5in and is 9.5in wide) must not make drawn content run off the
// right edge: the content column mirrors the left margin (go-slide-creator-7hg4o).
func TestTitleColumnRightMirrorsMarginWhenTitleHugsEdge(t *testing.T) {
	const sw = 9144000
	if got := TitleColumnRight(457200, sw, sw); got != sw-457200 {
		t.Fatalf("hugging title: right = %d, want %d", got, sw-457200)
	}
	// A title that leaves a real margin keeps the old rule: the further right wins.
	if got := TitleColumnRight(457200, sw-300000, sw); got != sw-300000 {
		t.Fatalf("wider-than-mirror title: right = %d, want %d", got, sw-300000)
	}
	if got := TitleColumnRight(457200, 6000000, sw); got != sw-457200 {
		t.Fatalf("narrow title: right = %d, want mirror %d", got, sw-457200)
	}
	// A full-bleed title with no left margin stays full width.
	if got := TitleColumnRight(0, sw, sw); got != sw {
		t.Fatalf("full-bleed title: right = %d, want %d", got, sw)
	}
}

func TestTitleColumnSpanKeepsRightMargin(t *testing.T) {
	layout := &types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{
		{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 457200, Y: 304800, Width: 8686800, Height: 1447800}},
	}}
	l, r, ok := titleColumnSpan(layout, 9144000, 6858000)
	if !ok || l != 457200 || r != 9144000-457200 {
		t.Fatalf("span = %d..%d ok=%v, want 457200..%d", l, r, ok, 9144000-457200)
	}
}
