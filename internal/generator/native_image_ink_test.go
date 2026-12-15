package generator

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// writeTwoToneTestPNG writes a picture whose left half is left and right half is
// right, so a test can make a photo that is even or split.
func writeTwoToneTestPNG(t *testing.T, left, right color.RGBA) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 160, 90))
	for y := range 90 {
		for x := range 160 {
			if x < 80 {
				img.Set(x, y, left)
			} else {
				img.Set(x, y, right)
			}
		}
	}
	path := filepath.Join(t.TempDir(), "photo.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

func generateTitleOverPhoto(t *testing.T, imagePath string) *GenerationResult {
	t.Helper()
	result, _, err := generateSinglePass(context.Background(), GenerationRequest{
		TemplatePath: "../../templates/studio-rail.pptx", OutputPath: filepath.Join(t.TempDir(), "native.pptx"), ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: "slideLayout22", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Service performance"},
			{PlaceholderID: "image", Type: ContentImage, Value: ImageContent{Path: imagePath}},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// A title over a calm photo: the pixels are read and the ink is chosen against
// them, whichever way the template's own title colour leans, so no "unverified"
// finding is left (go-slide-creator-soa4b).
func TestTitleOverEvenPhotoGetsAReadableInkNotAFinding(t *testing.T) {
	swapped := false
	for _, shade := range []color.RGBA{{R: 15, G: 20, B: 35, A: 255}, {R: 245, G: 245, B: 240, A: 255}} {
		result := generateTitleOverPhoto(t, writeTwoToneTestPNG(t, shade, shade))
		for _, f := range result.FitFindings {
			if f.Code == patterns.ErrCodeTextOverImageUnverified {
				t.Fatalf("even photo %v still reported unverified: %+v", shade, f)
			}
		}
		if len(result.ContrastSwaps) > 0 {
			swapped = true
		}
	}
	if !swapped {
		t.Fatal("neither a dark nor a light photo made the title change ink: one of them must oppose the template's title colour")
	}
}

// A title over a photo that is dark on one side and light on the other: no
// single ink reads across it, so a translucent panel is added under the title
// (info, with the panel's colour and opacity) between the picture and the text
// (go-slide-creator-zpmwi).
func TestTitleOverSplitPhotoGetsAScrim(t *testing.T) {
	dark := color.RGBA{R: 5, G: 5, B: 10, A: 255}
	light := color.RGBA{R: 250, G: 250, B: 250, A: 255}
	result := generateTitleOverPhoto(t, writeTwoToneTestPNG(t, dark, light))
	found := false
	for _, f := range result.FitFindings {
		if f.Code == patterns.ErrCodeTextOverImageUnverified && f.Path == "/slides/0/content/0" {
			found = true
			if f.Severity() != "info" || f.Fix == nil || f.Fix.Params["scrim_alpha"] == nil {
				t.Fatalf("split photo finding must be an info naming the panel: severity %s fix %+v", f.Severity(), f.Fix)
			}
		}
	}
	if !found {
		t.Fatalf("title over a split photo reported nothing: %+v", result.FitFindings)
	}
}
