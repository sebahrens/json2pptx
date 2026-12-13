package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A picture written "placeholder:photo" fills a layout_page picture slot with
// an embedded stand-in at the box aspect and the deck is flagged
// PLACEHOLDER_IMAGE (go-slide-creator-gic39).
func TestLayoutPagePlaceholderPictureIsDrawnAndFlagged(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	pkg, res, _ := renderSpecOnBig(t, fx, layoutPageSlide("Picture Left", map[string]any{
		"image": map[string]any{"path": "placeholder:photo"},
		"body":  "Dock doors are open by Q3.",
	}))
	if xml := lastSlideXML(pkg); !strings.Contains(xml, "<p:pic>") {
		t.Fatalf("no picture drawn for the placeholder: %.500s", xml)
	}
	var flagged bool
	for _, f := range res.GenResult.FitFindings {
		switch f.Code {
		case patterns.ErrCodePlaceholderImage:
			flagged = f.Action == "refuse" && strings.HasPrefix(f.Path, "/slides/0/content/")
		case patterns.ErrCodeImageHeavyCrop, patterns.ErrCodeImageAssetUnavailable:
			t.Errorf("a placeholder must not raise %s: %+v", f.Code, f)
		}
	}
	if !flagged {
		t.Errorf("want a refuse-class PLACEHOLDER_IMAGE under /slides/0/content/: %+v", res.GenResult.FitFindings)
	}
}

// image_case with a placeholder picture is not the draft frame: it carries a
// picture, so SEMANTIC_IMAGE_MISSING is gone and PLACEHOLDER_IMAGE says why the
// deck still is not final.
func TestImageCasePlaceholderPictureReplacesTheDraftFrame(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	_, res, cr := renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindImageCase, Body: map[string]any{
		"title": "The dock reopened", "body": "Dock doors are open by Q3.", "image": "placeholder:screenshot",
	}})
	for _, d := range cr.Diagnostics {
		if d.Code == string(diagnostics.CodeSemanticImageMissing) || d.Code == string(diagnostics.CodeSemanticWeakContent) {
			t.Errorf("a placeholder picture raised %s: %s", d.Code, d.Message)
		}
	}
	var flagged bool
	for _, f := range res.GenResult.FitFindings {
		if f.Code == patterns.ErrCodePlaceholderImage {
			flagged = true
		}
	}
	if !flagged {
		t.Errorf("want PLACEHOLDER_IMAGE: %+v", res.GenResult.FitFindings)
	}
}

func TestCheckPlaceholderImageRefusesAMalformedName(t *testing.T) {
	if d := applyImageAsset(strPtr("placeholder:photo"), nil, t.TempDir(), 0, "/slides/0/image"); len(d) != 0 {
		t.Errorf("placeholder:photo raised %+v", d)
	}
	for _, bad := range []string{"placeholder:Not A Name", "placeholder:"} {
		v := bad
		d := applyImageAsset(&v, nil, t.TempDir(), 0, "/slides/0/image")
		if len(d) != 1 || d[0].Code != diagnostics.CodeImagePath || d[0].Path != "/slides/0/image" {
			t.Errorf("%q: want one IMAGE_PATH at /slides/0/image, got %+v", bad, d)
		}
	}
}

// A picture placeholder reports the box aspect and the pixel size an image
// needs to fill it, in examine_template and in the layout_page slot listing.
func TestPicturePlaceholdersReportAspectAndPixelSize(t *testing.T) {
	phs := []types.PlaceholderInfo{
		{ID: "image", Type: types.PlaceholderImage, Bounds: types.BoundingBox{Width: 9144000, Height: 5143500}},
		{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{Width: 9144000, Height: 5143500}},
	}
	lm := &types.LayoutMetadata{Name: "Hero", Placeholders: phs}
	slots := layoutPageSlots(lm)
	if got, want := slots.takes["image"], "picture 1.78:1, 1500x844 px, r1c1"; got != want {
		t.Errorf("picture slot = %q, want %q", got, want)
	}
	if strings.Contains(slots.takes["body"], "px") {
		t.Errorf("a text slot must not carry a pixel size: %q", slots.takes["body"])
	}
}
