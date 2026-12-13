package generator

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// mixedRegionExclusions runs the contrast exclusions for a body placeholder
// over a picture that is black on one half and white on the other, with the
// given theme.
func mixedRegionExclusions(t *testing.T, theme []types.ThemeColor) (*singlePassContext, map[int]bool, map[int]svggen.Color) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			c := color.RGBA{A: 255}
			if x >= 20 {
				c = color.RGBA{R: 255, G: 255, B: 255, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	path := filepath.Join(t.TempDir(), "half.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	slide := bodySlide("Visible")
	shape := &slide.CommonSlideData.ShapeTree.Shapes[0]
	shape.ShapeProperties.Transform = &transformXML{Extent: extentXML{CX: 400, CY: 200}}
	picture := shapeXML{
		NonVisualProperties: nonVisualPropertiesXML{ConnectionNonVisual: connectionNonVisualXML{Name: "Picture"}},
		ShapeProperties:     shapePropertiesXML{Transform: &transformXML{Extent: extentXML{CX: 400, CY: 200}}},
	}
	slide.CommonSlideData.ShapeTree.Shapes = append(slide.CommonSlideData.ShapeTree.Shapes, picture)
	ctx := newSinglePassContext("", nil, nil, false, nil)
	spec := SlideSpec{LayoutID: "slideLayout1", Content: []ContentItem{
		{PlaceholderID: "body", Type: ContentText, Value: "Visible"},
		{PlaceholderID: "Picture", Type: ContentImage, Value: ImageContent{Path: path, Fit: "cover"}},
	}}
	excluded, judged := ctx.nativeImageContrastExclusions(slide, spec, 0, theme)
	return ctx, excluded, judged
}

// Text over a picture whose pixels run from black to white has no single ink.
// A translucent panel of the theme's dark colour is added under it (info), and
// the text is judged against the picture seen through that panel
// (go-slide-creator-zpmwi).
func TestNativeImageMixedRegionGetsAScrim(t *testing.T) {
	ctx, excluded, judged := mixedRegionExclusions(t, []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}})
	if !excluded[0] {
		t.Fatalf("text over the picture must be excluded from the canvas passes: %v", excluded)
	}
	if _, ok := judged[0]; !ok {
		t.Fatalf("mixed-region text must be judged against the picture mean, got judged=%v", judged)
	}
	if len(ctx.fitFindings) != 1 || ctx.fitFindings[0].Code != patterns.ErrCodeTextOverImageUnverified || ctx.fitFindings[0].Action != "info" {
		t.Fatalf("want one info finding naming the scrim, got %+v", ctx.fitFindings)
	}
	if got := ctx.textScrims[1]; len(got) != 1 || got[0].hex != "#000000" || got[0].alpha <= 0 {
		t.Fatalf("want one dark panel planned for slide 1, got %+v", ctx.textScrims)
	}
	// Seen through the panel the white half is grey, so the mean sits below the
	// picture's own mid grey.
	if l := judged[0].Luminance(); l >= 0.2 {
		t.Errorf("judged luminance %.2f: the text must be judged against the scrimmed picture, which is darker than the raw mean", l)
	}
}

// With a theme whose only dark and light colours are mid greys, no panel makes
// one ink read across black and white: the warning stays, judged against the
// mean (go-slide-creator-zpmwi).
func TestNativeImageMixedRegionKeepsWarningWhenNoPanelHelps(t *testing.T) {
	ctx, excluded, judged := mixedRegionExclusions(t, []types.ThemeColor{{Name: "dk1", RGB: "#707070"}, {Name: "lt1", RGB: "#909090"}})
	if !excluded[0] {
		t.Fatalf("text over the picture must be excluded from the canvas passes: %v", excluded)
	}
	if _, ok := judged[0]; !ok {
		t.Fatalf("mixed-region text must be judged against the picture mean, got judged=%v", judged)
	}
	if len(ctx.fitFindings) != 1 || ctx.fitFindings[0].Action != "shrink_or_split" || len(ctx.textScrims) != 0 {
		t.Fatalf("want the warning and no panel, got findings %+v scrims %+v", ctx.fitFindings, ctx.textScrims)
	}
}
