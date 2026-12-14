package template

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func canvasContentLayout(id string, edit func(l *types.LayoutMetadata)) types.LayoutMetadata {
	l := types.LayoutMetadata{
		ID: id, Name: "Content " + id, Tags: []string{"content"},
		SlideWidth: 12192000, SlideHeight: 6858000,
		Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 600000, Y: 400000, Width: 9000000, Height: 900000}},
			{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 600000, Y: 1500000, Width: 9000000, Height: 4500000}},
		},
	}
	if edit != nil {
		edit(&l)
	}
	return l
}

func canvasPhoto(l *types.LayoutMetadata) {
	l.PictureRegions = []types.DecorRegion{{Source: "master", Name: "Picture 6", Width: 12192000, Height: 6858000}}
}

// The layout a synthesized Blank + Title is cloned from lends it its artwork: a
// content layout on a full-bleed photograph is no base while a plain one exists,
// even on another slide master than the primary one.
func TestSynthesisBaseSkipsPhotoLayouts(t *testing.T) {
	photo := canvasContentLayout("slideLayout1", canvasPhoto)
	plain := canvasContentLayout("slideLayout2", func(l *types.LayoutMetadata) {
		l.MasterPath = "ppt/slideMasters/slideMaster2.xml"
		l.Placeholders[1].Bounds.Height = 3000000 // a smaller body must not lose to the photo
	})
	if got := findBestContentLayoutIndex([]types.LayoutMetadata{photo, plain}); got != 1 {
		t.Errorf("base = %d, want the plain layout (1)", got)
	}
	// The primary master keeps the base when it is as plain as any.
	primary := canvasContentLayout("slideLayout3", nil)
	if got := findBestContentLayoutIndex([]types.LayoutMetadata{primary, plain}); got != 0 {
		t.Errorf("base = %d, want the primary master's layout (0)", got)
	}
}

// A template whose title-only layouts all carry a designer's sample charts has a
// blank-title role on paper only: a clean one is derived from a plain content
// layout. With no plainer content layout nothing is gained and nothing is made.
func TestBlankTitleOutrankedBySampleChartLayouts(t *testing.T) {
	charts := types.LayoutMetadata{
		ID: "slideLayout5", Name: "Charts", Tags: []string{"title-only", "blank-title"},
		StaticGraphicFrames: 4, SlideWidth: 12192000, SlideHeight: 6858000,
		Placeholders: []types.PlaceholderInfo{{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{Y: 400000, Width: 9000000, Height: 900000}}},
	}
	plain := canvasContentLayout("slideLayout6", nil)
	twoCol := types.LayoutMetadata{ID: "slideLayout7", Tags: []string{"two-column"}}

	got := findMissingCapabilities([]types.LayoutMetadata{charts, plain, twoCol})
	if !slices.Contains(got, "blank-title") {
		t.Errorf("missing = %v, want blank-title (only sample-chart title-only layouts)", got)
	}

	busyContent := canvasContentLayout("slideLayout6", canvasPhoto)
	if got := findMissingCapabilities([]types.LayoutMetadata{charts, busyContent, twoCol}); slices.Contains(got, "blank-title") {
		t.Errorf("missing = %v: a photo content layout is no cleaner than the charts layout", got)
	}

	clean := charts
	clean.StaticGraphicFrames = 0
	if got := findMissingCapabilities([]types.LayoutMetadata{clean, plain, twoCol}); slices.Contains(got, "blank-title") {
		t.Errorf("missing = %v: a plain native title-only layout needs no synthesis", got)
	}
}

func TestSynthesizeBlankTitleWhenNativeOnesCarrySampleCharts(t *testing.T) {
	charts := types.LayoutMetadata{
		ID: "slideLayout5", Name: "Charts", Tags: []string{"title-only", "blank-title"},
		StaticGraphicFrames: 4, SlideWidth: 12192000, SlideHeight: 6858000,
		Placeholders: []types.PlaceholderInfo{{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{Y: 400000, Width: 9000000, Height: 900000}}},
	}
	analysis := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{charts, canvasContentLayout("slideLayout6", nil)}}
	SynthesizeIfNeeded(nil, analysis)
	var synthesized *types.LayoutMetadata
	for i := range analysis.Layouts {
		l := &analysis.Layouts[i]
		if l.Name == "Blank + Title" && slices.Contains(l.Tags, "blank-title") {
			synthesized = l
		}
	}
	if synthesized == nil {
		t.Fatal("no clean Blank + Title was synthesized beside the sample-chart layout")
	}
	if got := synthesized.CanvasUnfitness(); got != types.CanvasClean {
		t.Errorf("synthesized layout canvas tier = %d, want clean", got)
	}
}
