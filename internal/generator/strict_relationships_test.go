package generator

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// An ISO 29500 Strict template spells every relationship type with the
// purl.oclc.org prefix. Removing the exemplar slides must drop their
// presentation.xml.rels entries too, or the package points at parts that no
// longer exist (go-slide-creator-ndfvz).
func TestGenerate_StrictRelationshipTypesDropTemplateSlides(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	zr, err := zip.NewReader(bytes.NewReader(fx.Bytes), int64(len(fx.Bytes)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	strictened := 0
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		if strings.HasSuffix(f.Name, ".rels") {
			s := strings.ReplaceAll(string(data),
				"http://schemas.openxmlformats.org/officeDocument/2006/relationships/",
				"http://purl.oclc.org/ooxml/officeDocument/relationships/")
			if s != string(data) {
				strictened++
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
	if strictened == 0 {
		t.Fatal("fixture has no relationships to convert")
	}
	tpl := filepath.Join(t.TempDir(), "strict.pptx")
	if err := os.WriteFile(tpl, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "out.pptx")
	_, err = Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            out,
		ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{
			LayoutID: fx.ByKey("one-content").ID,
			Content:  []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Strict"}},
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
	parts := map[string][]byte{}
	for _, f := range zo.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		parts[f.Name] = b
	}
	relRE := regexp.MustCompile(`<Relationship\b[^>]*>`)
	targetRE := regexp.MustCompile(`Target="([^"]+)"`)
	for _, m := range relRE.FindAll(parts["ppt/_rels/presentation.xml.rels"], -1) {
		if strings.Contains(string(m), `TargetMode="External"`) {
			continue
		}
		tm := targetRE.FindSubmatch(m)
		if tm == nil {
			continue
		}
		target := path.Clean(path.Join("ppt", string(tm[1])))
		if _, ok := parts[target]; !ok {
			t.Errorf("presentation.xml.rels points at missing part %s (%s)", target, m)
		}
	}
}
