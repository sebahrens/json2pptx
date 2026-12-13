package generator

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// strictenPackage rewrites a Transitional package as ISO 29500 Strict: every
// XML and .rels part gets the purl.oclc.org namespaces and relationship types,
// and the presentation part is marked conformance="strict".
func strictenPackage(t *testing.T, transitional []byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(transitional), int64(len(transitional)))
	if err != nil {
		t.Fatal(err)
	}
	repl := strings.NewReplacer(
		"http://schemas.openxmlformats.org/officeDocument/2006/relationships", "http://purl.oclc.org/ooxml/officeDocument/relationships",
		"http://schemas.openxmlformats.org/officeDocument/2006/extended-properties", "http://purl.oclc.org/ooxml/officeDocument/extendedProperties",
		"http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes", "http://purl.oclc.org/ooxml/officeDocument/docPropsVTypes",
		"http://schemas.openxmlformats.org/presentationml/2006/", "http://purl.oclc.org/ooxml/presentationml/",
		"http://schemas.openxmlformats.org/drawingml/2006/", "http://purl.oclc.org/ooxml/drawingml/",
	)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	changed := 0
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			s := repl.Replace(string(data))
			if f.Name == "ppt/presentation.xml" {
				s = strings.Replace(s, "<p:presentation ", `<p:presentation conformance="strict" `, 1)
			}
			if s != string(data) {
				changed++
			}
			data = []byte(s)
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if changed < 10 {
		t.Fatalf("only %d parts converted to Strict", changed)
	}
	return buf.Bytes()
}

// A deck generated on an ISO 29500 Strict template is wholly Transitional: no
// part of the written package names a purl.oclc.org namespace or relationship
// type, the presentation is no longer marked conformance="strict", and the
// content still lands in the layout's placeholders (go-slide-creator-mmwxx).
func TestGenerate_StrictTemplateWritesWhollyTransitionalPackage(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	strict := strictenPackage(t, fx.Bytes)
	tpl := filepath.Join(t.TempDir(), "strict.pptx")
	if err := os.WriteFile(tpl, strict, 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out.pptx")
	_, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            out,
		ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{
			LayoutID: fx.ByKey("one-content").ID,
			Content:  []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Strict title"}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	zo, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zo.Close() }()
	var slideHasTitle bool
	for _, f := range zo.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		if !strings.HasSuffix(f.Name, ".xml") && !strings.HasSuffix(f.Name, ".rels") {
			continue
		}
		if bytes.Contains(b, []byte("purl.oclc.org")) {
			t.Errorf("%s still names a Strict namespace or relationship type", f.Name)
		}
		if f.Name == "ppt/presentation.xml" && bytes.Contains(b, []byte(`conformance="strict"`)) {
			t.Error("ppt/presentation.xml still declares conformance=\"strict\"")
		}
		if f.Name == "ppt/slides/slide1.xml" && bytes.Contains(b, []byte("Strict title")) {
			slideHasTitle = true
		}
	}
	if !slideHasTitle {
		t.Error("slide 1 lost its title content on a Strict template")
	}
}
