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
)

// Text over a picture whose pixels run from black to white has no single ink,
// but the template ink must still be judged against the picture's mean rather
// than left as the layout's canvas guess: the shape is returned in judged and
// the mixed-region warning is still emitted (go-slide-creator-zpmwi).
func TestNativeImageMixedRegionIsJudgedAgainstMean(t *testing.T) {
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
	excluded, judged := ctx.nativeImageContrastExclusions(slide, spec, 0, []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}})
	if !excluded[0] {
		t.Fatalf("text over the picture must be excluded from the canvas passes: %v", excluded)
	}
	if _, ok := judged[0]; !ok {
		t.Fatalf("mixed-region text must be judged against the picture mean, got judged=%v", judged)
	}
	if len(ctx.fitFindings) != 1 || ctx.fitFindings[0].Code != patterns.ErrCodeTextOverImageUnverified || ctx.fitFindings[0].Action != "shrink_or_split" {
		t.Fatalf("want the mixed-region warning, got %+v", ctx.fitFindings)
	}
}
