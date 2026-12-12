package generator

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A template with no ppt/tableStyles.xml (LibreOffice-converted files) still
// gets a valid deck when a table is drawn: the synthesized part carries its
// own content type and presentation relationship, or the package fails OPC
// validation (OPC_MISSING_CONTENT_TYPE_OVERRIDE).
func TestGenerate_TableOnTemplateWithoutTableStylesIsValid(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	zr, err := zip.NewReader(bytes.NewReader(fx.Bytes), int64(len(fx.Bytes)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	override := regexp.MustCompile(`<Override[^>]*PartName="/ppt/tableStyles.xml"[^>]*/>`)
	rel := regexp.MustCompile(`<Relationship\b[^>]*tableStyles[^>]*/>`)
	stripped := false
	for _, f := range zr.File {
		if f.Name == "ppt/tableStyles.xml" {
			stripped = true
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		switch f.Name {
		case "[Content_Types].xml":
			data = override.ReplaceAll(data, nil)
		case "ppt/_rels/presentation.xml.rels":
			data = rel.ReplaceAll(data, nil)
		}
		w, _ := zw.Create(f.Name)
		_, _ = w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if !stripped {
		t.Skip("fixture carries no tableStyles part to strip")
	}
	tpl := filepath.Join(t.TempDir(), "no-table-styles.pptx")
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
			Content: []ContentItem{
				{PlaceholderID: "title", Type: ContentText, Value: "A table"},
				{PlaceholderID: "body", Type: ContentTable, Value: &types.TableSpec{
					Headers: []string{"Region", "Result"},
					Rows:    [][]types.TableCell{{{Content: "North", ColSpan: 1, RowSpan: 1}, {Content: "Up", ColSpan: 1, RowSpan: 1}}},
				}},
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	report, err := pptx.ValidateOutputBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	if !report.IsValid() {
		t.Errorf("output fails validation: %v", report.Blocking())
	}
	zo, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	for _, f := range zo.File {
		if f.Name == "ppt/_rels/presentation.xml.rels" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			if !strings.Contains(string(b), "tableStyles.xml") {
				t.Errorf("presentation rels do not relate the synthesized tableStyles part: %s", b)
			}
		}
	}
}
