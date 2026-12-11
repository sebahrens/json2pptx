package generator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// templateWithLayout copies midnight-blue and rewrites one layout part (and
// optionally the slide master and a layout's rels) so tests can build
// synthetic layouts. edit receives the part body and returns the new one.
func templateWithLayout(t *testing.T, edits map[string]func(string) string) string {
	t.Helper()
	src := filepath.Join("..", "..", "templates", "midnight-blue.pptx")
	out := filepath.Join(t.TempDir(), "synthetic.pptx")
	replace := map[string][]byte{}
	for name, fn := range edits {
		b := testutil.ReadZipEntry(t, src, name)
		nb := fn(string(b))
		if nb == string(b) {
			t.Fatalf("edit of %s changed nothing", name)
		}
		replace[name] = []byte(nb)
	}
	testutil.RewriteZip(t, src, out, replace, nil)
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
	return testutil.ReadZipPartsString(t, outPath)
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
