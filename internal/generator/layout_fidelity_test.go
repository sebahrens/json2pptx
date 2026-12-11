package generator

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// templateWithLayout copies midnight-blue and rewrites one layout part (and
// optionally the slide master and a layout's rels) so tests can build
// synthetic layouts. edit receives the part body and returns the new one.
func templateWithLayout(t *testing.T, edits map[string]func(string) string) string {
	t.Helper()
	src := filepath.Join("..", "..", "templates", "midnight-blue.pptx")
	zr, err := zip.OpenReader(src)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	out := filepath.Join(t.TempDir(), "synthetic.pptx")
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	seen := map[string]bool{}
	for _, zf := range zr.File {
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		if fn, ok := edits[zf.Name]; ok {
			seen[zf.Name] = true
			nb := fn(string(b))
			if nb == string(b) {
				t.Fatalf("edit of %s changed nothing", zf.Name)
			}
			b = []byte(nb)
		}
		w, _ := zw.Create(zf.Name)
		_, _ = w.Write(b)
	}
	for name := range edits {
		if !seen[name] {
			t.Fatalf("template has no part %s", name)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	return out
}

// generateSynthetic generates one slide on layoutID and returns the parts.
func generateSynthetic(t *testing.T, tpl, layoutID string, content []ContentItem) map[string]string {
	t.Helper()
	outPath := filepath.Join(t.TempDir(), "out.pptx")
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            outPath,
		Slides:                []SlideSpec{{LayoutID: layoutID, Content: content}},
		AllowedImagePaths:     []string{os.TempDir()},
		ExcludeTemplateSlides: true,
	}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	zr, err := zip.OpenReader(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	parts := map[string]string{}
	for _, zf := range zr.File {
		rc, _ := zf.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		parts[zf.Name] = string(b)
	}
	return parts
}

func insertBeforeSpTreeEnd(add string) func(string) string {
	return func(s string) string { return strings.Replace(s, "</p:spTree>", add+"</p:spTree>", 1) }
}

// TestGenerate_LayoutDecorationNotCopiedToSlide covers go-slide-creator-8tu44.
func TestGenerate_LayoutDecorationNotCopiedToSlide(t *testing.T) {
	deco := `<p:sp><p:nvSpPr><p:cNvPr id="20" name="Accent Label"/><p:cNvSpPr/><p:nvPr userDrawn="1"/></p:nvSpPr>` +
		`<p:spPr><a:xfrm rot="600000"><a:off x="100000" y="100000"/><a:ext cx="2000000" cy="400000"/></a:xfrm><a:prstGeom prst="roundRect"><a:avLst/></a:prstGeom>` +
		`<a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr>` +
		`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US"><a:solidFill><a:schemeClr val="bg1"/></a:solidFill></a:rPr><a:t>STATIC LABEL</a:t></a:r></a:p></p:txBody></p:sp>`
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(deco),
	})
	parts := generateSynthetic(t, tpl, "slideLayout2", []ContentItem{
		{PlaceholderID: "title", Type: ContentText, Value: "Hello"},
	})
	slide := parts["ppt/slides/slide1.xml"]
	if strings.Contains(slide, "STATIC LABEL") || strings.Contains(slide, "Accent Label") {
		t.Errorf("layout decoration was copied onto the slide:\n%s", slide)
	}
	if !strings.Contains(parts["ppt/slideLayouts/slideLayout2.xml"], "STATIC LABEL") {
		t.Error("layout must still carry its decoration")
	}
}
