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

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// generateFromTemplateFixture generates a one-slide deck and returns its parts.
func generateFromTemplateFixture(t *testing.T, tpl string, excludeSlides bool) (map[string]string, []byte) {
	t.Helper()
	outPath := filepath.Join(t.TempDir(), "out.pptx")
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            outPath,
		ExcludeTemplateSlides: excludeSlides,
		Slides: []SlideSpec{{LayoutID: "slideLayout2", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "From a template"},
		}}},
	}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		parts[f.Name] = string(b)
	}
	return parts, data
}

// TestGenerate_TemplateMainContentTypeBecomesPresentation covers
// go-slide-creator-eku0k: a .potx / .potm main part is written as
// presentation.main+xml, and a macro project does not travel with it.
func TestGenerate_TemplateMainContentTypeBecomesPresentation(t *testing.T) {
	const presentationMain = "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"
	for _, tc := range []struct {
		name, from string
		macro      bool
	}{
		{"potx", pptx.ContentTypeTemplateMain, false},
		{"potm", pptx.ContentTypeTemplateMainMacro, true},
	} {
		for _, exclude := range []bool{true, false} {
			t.Run(tc.name, func(t *testing.T) {
				fx := readZipFixture(t, filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
				fx.replace("[Content_Types].xml", presentationMain, tc.from)
				if tc.macro {
					fx.set("ppt/vbaProject.bin", []byte("VBA-BINARY"))
					fx.set("ppt/_rels/vbaProject.bin.rels", []byte(`<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.microsoft.com/office/2006/relationships/vbaProjectSignature" Target="vbaProjectSignature.bin"/></Relationships>`))
					fx.set("ppt/vbaProjectSignature.bin", []byte("SIGNATURE"))
					fx.replace("ppt/_rels/presentation.xml.rels", "</Relationships>",
						`<Relationship Id="rId77" Type="http://schemas.microsoft.com/office/2006/relationships/vbaProject" Target="vbaProject.bin"/></Relationships>`)
					fx.replace("[Content_Types].xml", "</Types>", `<Default Extension="bin" ContentType="application/vnd.ms-office.vbaProject"/></Types>`)
				}
				parts, data := generateFromTemplateFixture(t, fx.write("tpl.pptx"), exclude)

				ct := parts["[Content_Types].xml"]
				if !strings.Contains(ct, `PartName="/ppt/presentation.xml" ContentType="`+presentationMain+`"`) &&
					!strings.Contains(ct, `ContentType="`+presentationMain+`" PartName="/ppt/presentation.xml"`) {
					t.Errorf("main part not declared as a presentation:\n%s", ct)
				}
				if strings.Contains(ct, "template.main+xml") || strings.Contains(ct, "template.macroEnabled") {
					t.Errorf("a template content type survived:\n%s", ct)
				}
				if tc.macro {
					for _, name := range []string{"ppt/vbaProject.bin", "ppt/_rels/vbaProject.bin.rels", "ppt/vbaProjectSignature.bin"} {
						if _, ok := parts[name]; ok {
							t.Errorf("%s travelled into the deck", name)
						}
					}
					if strings.Contains(parts["ppt/_rels/presentation.xml.rels"], "vbaProject") {
						t.Errorf("presentation rels still relate the macro project")
					}
				}
				report, err := pptx.ValidateOutputBytes(data)
				if err != nil {
					t.Fatal(err)
				}
				if !report.IsValid() {
					t.Errorf("output fails validation: %v", report.Blocking())
				}
			})
		}
	}
}
