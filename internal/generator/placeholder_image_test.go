package generator

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

func TestValidPlaceholderImage(t *testing.T) {
	for v, want := range map[string]bool{
		"placeholder:photo":      true,
		"placeholder:team-shot2": true,
		"placeholder:":           false,
		"placeholder:Photo":      false,
		"placeholder:a b":        false,
		"photo":                  false,
	} {
		if got := ValidPlaceholderImage(v); got != want {
			t.Errorf("ValidPlaceholderImage(%q) = %v, want %v", v, got, want)
		}
	}
}

// The stand-in is drawn at the frame's own aspect (so cover never crops it),
// at most 1280 px on the long side, in the theme's lt2 field.
func TestPlaceholderImagePNGMatchesFrameAspectAndTheme(t *testing.T) {
	theme := []types.ThemeColor{{Name: "lt2", RGB: "#FFEEDD"}, {Name: "dk2", RGB: "#102030"}}
	for _, tc := range []struct{ w, h int64 }{{6080760, 6902450}, {9144000, 3000000}, {914400, 914400}} {
		data, err := placeholderImagePNG(types.BoundingBox{Width: tc.w, Height: tc.h}, theme)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		b := img.Bounds()
		if long := max(b.Dx(), b.Dy()); long > placeholderMaxPx {
			t.Errorf("%dx%d EMU: long side %d px exceeds %d", tc.w, tc.h, long, placeholderMaxPx)
		}
		got, want := float64(b.Dx())/float64(b.Dy()), float64(tc.w)/float64(tc.h)
		if got < want*0.98 || got > want*1.02 {
			t.Errorf("%dx%d EMU: PNG aspect %.3f, want %.3f", tc.w, tc.h, got, want)
		}
		// A corner-free point away from the diagonals carries the theme's lt2.
		if r, g, bl, _ := img.At(b.Dx()/10, b.Dy()/2).RGBA(); r>>8 != 0xFF || g>>8 != 0xEE || bl>>8 != 0xDD {
			t.Errorf("%dx%d EMU: field colour %x %x %x, want lt2 FFEEDD", tc.w, tc.h, r>>8, g>>8, bl>>8)
		}
	}
	if _, err := placeholderImagePNG(types.BoundingBox{}, theme); err == nil {
		t.Error("an empty frame must be refused")
	}
}

// A placeholder picture lands in a real picture placeholder as an embedded
// raster, uncropped (no IMAGE_HEAVY_CROP), with its own alt text, and the deck
// is flagged with the refuse-class PLACEHOLDER_IMAGE at the authored field.
func TestPlaceholderImageFillsPicturePlaceholderAndIsFlagged(t *testing.T) {
	result, slide := generateImageDeck(t, "studio-rail", nil, []SlideSpec{{LayoutID: "slideLayout18", Content: []ContentItem{
		{PlaceholderID: "title", Type: ContentText, Value: "A title"},
		{PlaceholderID: "image", Type: ContentImage, Value: ImageContent{Path: "placeholder:photo"}},
	}}})
	if !bytes.Contains(slide, []byte("<p:pic>")) {
		t.Fatalf("no picture rendered; warnings: %v", result.Warnings)
	}
	if !bytes.Contains(slide, []byte("Placeholder photo (replace before shipping)")) {
		t.Error("placeholder picture carries no alt text")
	}
	if v, h := srcRectTotals(slide); v+h > 500 {
		t.Errorf("placeholder cropped by t+b=%d l+r=%d, want ~0 (drawn at the box aspect)", v, h)
	}
	if !hasFinding(result.FitFindings, patterns.ErrCodePlaceholderImage, "/slides/0/content/1/image_value") {
		t.Errorf("want PLACEHOLDER_IMAGE at /slides/0/content/1/image_value: %+v", result.FitFindings)
	}
	for _, code := range []string{patterns.ErrCodeImageHeavyCrop, patterns.ErrCodeImageAssetUnavailable, patterns.ErrCodeMissingAltText} {
		if hasFinding(result.FitFindings, code, "") {
			t.Errorf("unexpected %s: %+v", code, result.FitFindings)
		}
	}
	for _, w := range result.Warnings {
		if bytes.Contains([]byte(w), []byte("alt text")) {
			t.Errorf("alt-text warning for a placeholder picture: %s", w)
		}
	}
}

func TestPlaceholderImageMalformedValueIsRefused(t *testing.T) {
	result, _ := generateImageDeck(t, "studio-rail", nil, []SlideSpec{{LayoutID: "slideLayout18", Content: []ContentItem{
		{PlaceholderID: "image", Type: ContentImage, Value: ImageContent{Path: "placeholder:Not A Name"}},
	}}})
	if !hasFinding(result.FitFindings, patterns.ErrCodeImageAssetUnavailable, "") {
		t.Errorf("a malformed placeholder value must raise IMAGE_ASSET_UNAVAILABLE: %+v", result.FitFindings)
	}
	if hasFinding(result.FitFindings, patterns.ErrCodePlaceholderImage, "") {
		t.Error("a malformed value must not draw a stand-in")
	}
}
