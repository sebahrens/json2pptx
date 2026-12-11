package generator

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

// TestGenerate_UnfilledPicturePlaceholderDropped covers go-slide-creator-rlzgv:
// an unfilled picture slot ships no prompt text and no empty frame, and a
// finding names it.
func TestGenerate_UnfilledPicturePlaceholderDropped(t *testing.T) {
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(picPlaceholderLayoutShape),
	})
	out := filepath.Join(t.TempDir(), "out.pptx")
	res, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            out,
		ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: "slideLayout2", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Team"},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	slide := testutil.SlideXML(t, out, 1)
	if strings.Contains(slide, "Click icon to add picture") || strings.Contains(slide, `type="pic"`) {
		t.Errorf("unfilled picture placeholder left on the slide:\n%s", slide)
	}
	if !hasFinding(res.FitFindings, patterns.ErrCodePlaceholderUnfilled, "/slides/0") {
		t.Errorf("no PLACEHOLDER_UNFILLED finding: %+v", res.FitFindings)
	}
}

// TestGenerate_OptionalPictureSlotDroppedSilently covers
// go-slide-creator-8lrlz: a slide whose kind never asked for a picture drops
// the layout's empty picture slot like any other, without the note no edit
// could clear.
func TestGenerate_OptionalPictureSlotDroppedSilently(t *testing.T) {
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(picPlaceholderLayoutShape),
	})
	out := filepath.Join(t.TempDir(), "out.pptx")
	res, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            out,
		ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: "slideLayout2", OptionalPictureSlots: true, Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Thank you"},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	slide := testutil.SlideXML(t, out, 1)
	if strings.Contains(slide, "Click icon to add picture") || strings.Contains(slide, `type="pic"`) {
		t.Errorf("unfilled picture placeholder left on the slide:\n%s", slide)
	}
	if hasFinding(res.FitFindings, patterns.ErrCodePlaceholderUnfilled, "/slides/0") {
		t.Errorf("an optional picture slot was reported: %+v", res.FitFindings)
	}
}
