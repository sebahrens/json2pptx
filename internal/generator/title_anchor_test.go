package generator

import (
	"archive/zip"
	"context"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A template that inherits a centre anchor for its title box gets a top anchor
// on content slides, so a one-line title starts where a two-line title does
// (go-slide-creator-k67ez).
func TestContentTitleIsAnchoredTop(t *testing.T) {
	out := filepath.Join(t.TempDir(), "o.pptx")
	_, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: "../../templates/midnight-blue.pptx", OutputPath: out, ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: "slideLayout2", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Short title"},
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
	for _, f := range zr.File {
		if f.Name != "ppt/slides/slide1.xml" {
			continue
		}
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		sp := ""
		for _, part := range strings.Split(string(data), "<p:sp>") {
			if strings.Contains(part, `type="title"`) {
				sp = part
			}
		}
		if m := regexp.MustCompile(`<a:bodyPr[^>]*\banchor="t"`).FindString(sp); m == "" {
			t.Fatalf("title bodyPr lacks anchor=t:\n%s", sp)
		}
		return
	}
	t.Fatal("slide1.xml not found")
}
