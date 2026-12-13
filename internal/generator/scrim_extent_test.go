package generator

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

var scrimTheme = []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}}

// stripePicture writes a 100 x 50 picture whose left blackPct columns are black
// and the rest white.
func stripePicture(t *testing.T, blackPct int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 100, 50))
	for y := range 50 {
		for x := range 100 {
			c := color.RGBA{R: 255, G: 255, B: 255, A: 255}
			if x < blackPct {
				c = color.RGBA{A: 255}
			}
			img.Set(x, y, c)
		}
	}
	path := filepath.Join(t.TempDir(), "stripes.png")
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
	return path
}

// judgeBodyOverPicture runs the picture contrast judgement for one body text
// frame of the given colour fill (an a:solidFill fragment, "" for none) over a
// picture placed at pic, and then the contrast pass on it.
func judgeBodyOverPicture(t *testing.T, picture string, text, pic types.BoundingBox, runFill string) (*singlePassContext, *slideXML, map[int]bool, map[int]svggen.Color) {
	t.Helper()
	slide := bodySlide("Visible")
	shape := &slide.CommonSlideData.ShapeTree.Shapes[0]
	shape.ShapeProperties.Transform = &transformXML{Offset: offsetXML{X: text.X, Y: text.Y}, Extent: extentXML{CX: text.Width, CY: text.Height}}
	shape.TextBody.Paragraphs[0].Runs[0].RunProperties.Inner = runFill
	slide.CommonSlideData.ShapeTree.Shapes = append(slide.CommonSlideData.ShapeTree.Shapes, shapeXML{
		NonVisualProperties: nonVisualPropertiesXML{ConnectionNonVisual: connectionNonVisualXML{Name: "Picture"}},
		ShapeProperties:     shapePropertiesXML{Transform: &transformXML{Offset: offsetXML{X: pic.X, Y: pic.Y}, Extent: extentXML{CX: pic.Width, CY: pic.Height}}},
	})
	ctx := newSinglePassContext("", nil, nil, false, nil)
	spec := SlideSpec{LayoutID: "slideLayout1", Content: []ContentItem{
		{PlaceholderID: "body", Type: ContentText, Value: "Visible"},
		{PlaceholderID: "Picture", Type: ContentImage, Value: ImageContent{Path: picture, Fit: "cover"}},
	}}
	excluded, judged := ctx.nativeImageContrastExclusions(slide, spec, 0, scrimTheme)
	return ctx, slide, excluded, judged
}

// Text mostly on the page, with only a corner of its frame over the picture,
// keeps its page-colour judgement and gets no panel over the page
// (go-slide-creator-f6zsy).
func TestPictureCornerLeavesPageTextOnThePage(t *testing.T) {
	picture := stripePicture(t, 50)
	text := types.BoundingBox{X: 0, Y: 0, Width: 4000, Height: 2000}
	pic := types.BoundingBox{X: 3000, Y: 0, Width: 4000, Height: 2000} // 25% of the frame
	ctx, _, excluded, judged := judgeBodyOverPicture(t, picture, text, pic, "")
	if len(ctx.textScrims) != 0 {
		t.Errorf("no panel belongs over the page: %+v", ctx.textScrims)
	}
	if excluded[0] || len(judged) != 0 {
		t.Errorf("text mostly on the page must keep its page judgement: excluded=%v judged=%v", excluded, judged)
	}
	for _, f := range ctx.fitFindings {
		if f.Action == "info" {
			t.Errorf("an unverified overlap must not be downgraded to info: %+v", f)
		}
	}
}

// Mostly over the picture: the panel covers the part of the frame on the
// picture, no more.
func TestScrimCoversOnlyThePartOverThePicture(t *testing.T) {
	picture := stripePicture(t, 50)
	text := types.BoundingBox{X: 0, Y: 0, Width: 4000, Height: 2000}
	pic := types.BoundingBox{X: 200, Y: 0, Width: 6000, Height: 2000} // 95% of the frame
	ctx, _, _, _ := judgeBodyOverPicture(t, picture, text, pic, "")
	panels := ctx.textScrims[1]
	if len(panels) != 1 {
		t.Fatalf("want one panel, got %+v", ctx.textScrims)
	}
	if got := panels[0].bounds; got.X != 200 || got.Width != 3800 {
		t.Errorf("panel %+v must span x=200..4000, the part of the frame on the picture", got)
	}
}

// The ink the planner validated is the ink written: black ink that passes
// against the picture's mean but not across its dark stripe is replaced
// (go-slide-creator-0bjr3).
func TestScrimmedTextWritesTheValidatedInk(t *testing.T) {
	picture := stripePicture(t, 15)
	text := types.BoundingBox{X: 0, Y: 0, Width: 4000, Height: 2000}
	black := `<a:solidFill><a:srgbClr val="000000"/></a:solidFill>`
	ctx, slide, _, judged := judgeBodyOverPicture(t, picture, text, text, black)
	panels := ctx.textScrims[1]
	if len(panels) != 1 {
		t.Fatalf("a mostly white picture with a black stripe needs a panel, got %+v (findings %+v)", ctx.textScrims, ctx.fitFindings)
	}
	regions := ctx.pictureInk[1]
	if regions[0] == nil {
		t.Fatalf("the scrimmed text must carry the region its ink is verified against")
	}
	enforceTextContrastOverPictures(slide, judged, regions, scrimTheme, 0, nil, nil)
	fill := slideRunFills(slide)[0]
	if strings.Contains(strings.ToUpper(fill), `"000000"`) {
		t.Fatalf("black ink kept under a dark panel over a black stripe: %s", fill)
	}
	hex := fill[strings.Index(fill, `val="`)+5:]
	ink := svggen.MustParseColor("#" + hex[:6])
	if !regions[0].reads(ink) {
		t.Errorf("written ink %s does not read across the scrimmed region %+v", ink.Hex(), regions[0].imageRegion)
	}
}

// Adjacent panels of one colour are one panel, not two with a seam.
func TestAdjacentScrimsMerge(t *testing.T) {
	ctx := newSinglePassContext("", nil, nil, false, nil)
	ctx.addTextScrim(1, textScrim{bounds: types.BoundingBox{X: 1000, Y: 1000, Width: 5000, Height: 800}, hex: "#000000", alpha: 0.45})
	ctx.addTextScrim(1, textScrim{bounds: types.BoundingBox{X: 1000, Y: 1900, Width: 5000, Height: 900}, hex: "#000000", alpha: 0.6})
	got := ctx.textScrims[1]
	if len(got) != 1 {
		t.Fatalf("two stacked panels 100 EMU apart must merge, got %+v", got)
	}
	if b := got[0].bounds; b.Y != 1000 || b.Height != 1800 || got[0].alpha != 0.6 {
		t.Errorf("merged panel %+v, want y=1000 h=1800 at the stronger alpha", got[0])
	}
	ctx.addTextScrim(1, textScrim{bounds: types.BoundingBox{X: 1000, Y: 3_000_000, Width: 5000, Height: 800}, hex: "#000000", alpha: 0.45})
	if len(ctx.textScrims[1]) != 2 {
		t.Errorf("a distant panel stays separate: %+v", ctx.textScrims[1])
	}
}
