package generator

import (
	"context"
	"crypto/rand"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// bigMediaTemplate is midnight-blue plus mediaMB of incompressible media that a
// layout relates to, so it survives pruning and is copied into every deck.
func bigMediaTemplate(b *testing.B, mediaMB int) string {
	b.Helper()
	fx := readZipFixture(b, filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if mediaMB > 0 {
		blob := make([]byte, mediaMB<<20)
		if _, err := rand.Read(blob); err != nil {
			b.Fatal(err)
		}
		fx.set("ppt/media/hugephoto1.jpg", blob)
		fx.replace("ppt/slideLayouts/_rels/slideLayout1.xml.rels", "</Relationships>",
			`<Relationship Id="rId99" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/hugephoto1.jpg"/></Relationships>`)
		fx.replace("[Content_Types].xml", "</Types>", `<Default Extension="jpg" ContentType="image/jpeg"/></Types>`)
	}
	return fx.write("tpl.pptx")
}

// BenchmarkLargeTemplate measures what a template's size costs a render, a
// no-write (validate) pass and output validation (go-slide-creator-2o5sa):
// the 80 MB case should sit within ~0.1 s of the small one.
//
//	go test ./internal/generator -run '^$' -bench LargeTemplate -benchtime 3x
func BenchmarkLargeTemplate(b *testing.B) {
	for _, tc := range []struct {
		name    string
		mediaMB int
	}{{"small", 0}, {"media80MB", 80}} {
		tpl := bigMediaTemplate(b, tc.mediaMB)
		req := GenerationRequest{
			TemplatePath:          tpl,
			ExcludeTemplateSlides: true,
			Slides: []SlideSpec{{LayoutID: "slideLayout2", Content: []ContentItem{
				{PlaceholderID: "title", Type: ContentText, Value: "Bench"},
			}}},
		}
		b.Run(tc.name+"/render", func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				r := req
				r.OutputPath = filepath.Join(b.TempDir(), "out.pptx")
				if _, err := Generate(context.Background(), r); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(tc.name+"/no_write", func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				r := req
				r.NoWrite = true
				if _, err := Generate(context.Background(), r); err != nil {
					b.Fatal(err)
				}
			}
		})
		out := filepath.Join(b.TempDir(), "validate.pptx")
		r := req
		r.OutputPath = out
		if _, err := Generate(context.Background(), r); err != nil {
			b.Fatal(err)
		}
		b.Run(tc.name+"/validate_output", func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if _, err := pptx.ValidateOutputFile(out); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
