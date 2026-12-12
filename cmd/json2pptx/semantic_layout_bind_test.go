package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// renderSpecOnBig compiles a one-slide DeckSpec, binds template layouts and
// renders it over the large designer-template fixture.
func renderSpecOnBig(t *testing.T, fx *bigtemplate.Fixture, slide semantic.SlideSpec) (pkg *bigPackage, res RenderResult, cr *semantic.CompileResult) {
	t.Helper()
	spec := &semantic.DeckSpec{Meta: semantic.DeckMeta{Title: "Deck"}, Slides: []semantic.SlideSpec{slide}}
	input, cr, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessOff})
	if err != nil {
		t.Fatal(err)
	}
	ro := RenderOptions{OutputDir: t.TempDir(), ResolvedTemplatePath: fx.WriteFile(t, "big.pptx"), StrictFit: "off"}
	bindSemanticKindLayouts(input, cr, ro)
	res, cleanup, err := RunPresentation(context.Background(), input, ro)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatalf("render refused the deck: %v", err)
	}
	data, err := os.ReadFile(res.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	return readBigPackage(t, data), res, cr
}

func lastSlideXML(pkg *bigPackage) string {
	var xml string
	for _, name := range pkg.names {
		if strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml") {
			xml = string(pkg.files[name])
		}
	}
	return xml
}

// A cover with a photo, a subtitle and an eyebrow: the photo layout has a slot
// for neither line's second copy, so the slide keeps its pattern route onto
// the plain Title Slide, which has no picture slot. The optional photo is not
// a blocking placeholder_not_found: the deck renders and says the photo is not
// shown (go-slide-creator-d759o).
func TestCoverPhotoOnALayoutWithoutPictureSlotDoesNotBlock(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	img := writeBigPNG(t, t.TempDir())
	pkg, res, cr := renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindTitle, Body: map[string]any{
		"title": "Automate the two weakest sites", "subtitle": "Steering committee", "eyebrow": "14 January",
		"image": map[string]any{"path": img, "alt": "The dock"},
	}})
	xml := lastSlideXML(pkg)
	for _, want := range []string{"Automate the two weakest sites", "Steering committee"} {
		if !strings.Contains(xml, want) {
			t.Errorf("slide lacks %q", want)
		}
	}
	dropped := false
	for _, f := range res.GenResult.FitFindings {
		if f.Code == patterns.ErrCodeContentDropped && strings.Contains(f.Message, "no picture placeholder") && !patterns.IsHardContentDrop(f) {
			dropped = true
		}
	}
	if !dropped {
		t.Errorf("no advisory CONTENT_DROPPED for the picture: %+v", res.GenResult.FitFindings)
	}
	var warned bool
	for _, d := range cr.Diagnostics {
		if d.Code == "SEMANTIC_LAYOUT_ROUTE" && d.Severity == "warning" && strings.Contains(d.Message, "drop subtitle") {
			warned = true
		}
	}
	if !warned {
		t.Errorf("no warning naming the field to drop: %+v", cr.Diagnostics)
	}
}

// The same cover without the eyebrow binds to the photo layout, the subtitle
// folded into the eyebrow line, and the photo is placed in the picture slot.
func TestCoverSubtitleFoldsOntoThePhotoLayout(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	img := writeBigPNG(t, t.TempDir())
	pkg, _, _ := renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindTitle, Body: map[string]any{
		"title": "Automate the two weakest sites", "subtitle": "Steering committee",
		"image": map[string]any{"path": img, "alt": "The dock"},
	}})
	xml := lastSlideXML(pkg)
	if !strings.Contains(xml, "<p:pic>") || !strings.Contains(xml, "Steering committee") {
		t.Errorf("the photo layout should carry the picture and the folded subtitle:\n%s", xml)
	}
}

func lastSlideRels(pkg *bigPackage) string {
	var rels string
	for _, name := range pkg.names {
		if strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml") {
			rels = string(pkg.files["ppt/slides/_rels/"+strings.TrimPrefix(name, "ppt/slides/")+".rels"])
		}
	}
	return rels
}
