package generator

import (
	"archive/zip"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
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
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var slide string
	for _, f := range zr.File {
		if f.Name == "ppt/slides/slide1.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			slide = string(b)
		}
	}
	if strings.Contains(slide, "Click icon to add picture") || strings.Contains(slide, `type="pic"`) {
		t.Errorf("unfilled picture placeholder left on the slide:\n%s", slide)
	}
	if !hasFinding(res.FitFindings, patterns.ErrCodePlaceholderUnfilled, "/slides/0") {
		t.Errorf("no PLACEHOLDER_UNFILLED finding: %+v", res.FitFindings)
	}
}
