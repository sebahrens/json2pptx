package generator

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// largeTemplateFixture derives a "designer template" from midnight-blue: a
// section list and custom show over the sample slides, an outline-view slide
// list, a thumbnail, reviewer authors, sample-slide media, document metadata
// carrying the template's identity, and a slide file numbered 40 (gap).
func largeTemplateFixture(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "templates", "midnight-blue.pptx")
	zr, err := zip.OpenReader(src)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()

	files := map[string][]byte{}
	var order []string
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = b
		order = append(order, f.Name)
	}
	edit := func(name string, fn func(string) string) {
		t.Helper()
		b, ok := files[name]
		if !ok {
			t.Fatalf("fixture source lacks %s", name)
		}
		files[name] = []byte(fn(string(b)))
	}
	add := func(name string, data string) {
		if _, ok := files[name]; !ok {
			order = append(order, name)
		}
		files[name] = []byte(data)
	}
	rep := func(s, old, new string) string {
		if !strings.Contains(s, old) {
			t.Fatalf("fixture anchor %q not found", old)
		}
		return strings.Replace(s, old, new, 1)
	}

	// Slide 40 (numbering gap), related from presentation.xml.
	files["ppt/slides/slide40.xml"] = files["ppt/slides/slide1.xml"]
	files["ppt/slides/_rels/slide40.xml.rels"] = files["ppt/slides/_rels/slide1.xml.rels"]
	order = append(order, "ppt/slides/slide40.xml", "ppt/slides/_rels/slide40.xml.rels")
	edit("ppt/_rels/presentation.xml.rels", func(s string) string {
		return rep(s, "</Relationships>",
			`<Relationship Id="rId40" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide40.xml"/>`+
				`<Relationship Id="rId41" Type="http://schemas.microsoft.com/office/2018/10/relationships/authors" Target="authors.xml"/></Relationships>`)
	})
	add("ppt/authors.xml", `<authorLst xmlns="http://schemas.microsoft.com/office/powerpoint/2018/8/main"><author id="{AAAAAAAA-0000-0000-0000-000000000000}" name="Reviewer Rita"/></authorLst>`)

	// Sections and a custom show over the sample slides.
	edit("ppt/presentation.xml", func(s string) string {
		s = rep(s, `<p:sldId id="259" r:id="rId5"/>`, `<p:sldId id="259" r:id="rId5"/><p:sldId id="300" r:id="rId40"/>`)
		s = rep(s, `<p:notesSz cx="6858000" cy="9144000"/>`,
			`<p:notesSz cx="6858000" cy="9144000"/><p:custShowLst><p:custShow name="Demo" id="0"><p:sldLst><p:sld r:id="rId3"/></p:sldLst></p:custShow></p:custShowLst>`)
		sec := `<p:extLst><p:ext uri="{521415D9-36F7-43E2-AB2F-B90AF26B5E84}"><p14:sectionLst xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main">` +
			`<p14:section name="Template Section" id="{11111111-1111-1111-1111-111111111111}"><p14:sldIdLst>` +
			`<p14:sldId id="256"/><p14:sldId id="257"/><p14:sldId id="258"/><p14:sldId id="259"/>` +
			`</p14:sldIdLst></p14:section></p14:sectionLst></p:ext></p:extLst>`
		return rep(s, "</p:presentation>", sec+"</p:presentation>")
	})

	// Outline view with a collapsed sample slide.
	edit("ppt/viewProps.xml", func(s string) string {
		return rep(s, "</p:viewPr>", `<p:outlineViewPr><p:sldLst><p:sld r:id="rId1" collapse="1"/></p:sldLst></p:outlineViewPr></p:viewPr>`)
	})
	add("ppt/_rels/viewProps.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide3.xml"/></Relationships>`)

	// Sample-slide media.
	edit("ppt/slides/_rels/slide2.xml.rels", func(s string) string {
		return rep(s, "</Relationships>", `<Relationship Id="rId90" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/sampleimage.png"/></Relationships>`)
	})
	add("ppt/media/sampleimage.png", "\x89PNG-sample")

	// Thumbnail and document metadata.
	add("docProps/thumbnail.jpeg", "JPEGTEMPLATECOVER")
	edit("_rels/.rels", func(s string) string {
		return rep(s, "</Relationships>", `<Relationship Id="rId9" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/thumbnail" Target="docProps/thumbnail.jpeg"/></Relationships>`)
	})
	add("docProps/core.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
		`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">`+
		`<dc:title>Agency Template</dc:title><dc:creator>Template Author</dc:creator><cp:lastModifiedBy>Template Author</cp:lastModifiedBy></cp:coreProperties>`)
	edit("docProps/app.xml", func(s string) string {
		return rep(s, "</Properties>", `<HeadingPairs><vt:vector size="2" baseType="variant"><vt:variant><vt:lpstr>Slide Titles</vt:lpstr></vt:variant><vt:variant><vt:i4>1</vt:i4></vt:variant></vt:vector></HeadingPairs>`+
			`<TitlesOfParts><vt:vector size="1" baseType="lpstr"><vt:lpstr>Secret Sample Title</vt:lpstr></vt:vector></TitlesOfParts></Properties>`)
	})

	edit("[Content_Types].xml", func(s string) string {
		return rep(s, "</Types>",
			`<Default Extension="png" ContentType="image/png"/><Default Extension="jpeg" ContentType="image/jpeg"/>`+
				`<Override PartName="/ppt/slides/slide40.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`+
				`<Override PartName="/ppt/authors.xml" ContentType="application/vnd.ms-powerpoint.authors+xml"/></Types>`)
	})

	out := filepath.Join(t.TempDir(), "large-template.pptx")
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, name := range order {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return out
}

func generateFromFixture(t *testing.T, tpl string, slideCount int) (map[string]string, []byte) {
	t.Helper()
	slides := make([]SlideSpec, slideCount)
	for i := range slides {
		layout := "slideLayout2"
		if i == 0 {
			layout = "slideLayout1"
		}
		slides[i] = SlideSpec{
			LayoutID: layout,
			Content: []ContentItem{
				{PlaceholderID: "title", Type: ContentText, Value: fmt.Sprintf("Deck Title %d", i+1)},
			},
		}
	}
	outPath := filepath.Join(t.TempDir(), "out.pptx")
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            outPath,
		Slides:                slides,
		ExcludeTemplateSlides: true,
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
		if _, dup := parts[f.Name]; dup {
			t.Errorf("duplicate zip entry %s", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		parts[f.Name] = string(b)
	}
	if v, err := pptx.NewValidator(data); err != nil {
		t.Fatal(err)
	} else if err := v.Validate(); err != nil {
		t.Errorf("output fails structural validation: %v", err)
	}
	return parts, data
}

// TestGenerate_LargeTemplateParts covers go-slide-creator-dixwa, j1v66, w8gv6,
// p9arh and xp8kv: a template with sections, a custom show, outline slides,
// sample media, reviewer parts and a numbering gap generates a clean deck.
func TestGenerate_LargeTemplateParts(t *testing.T) {
	tpl := largeTemplateFixture(t)
	for _, count := range []int{2, 42} {
		t.Run(fmt.Sprintf("%d slides", count), func(t *testing.T) {
			parts, _ := generateFromFixture(t, tpl, count)

			pres := parts["ppt/presentation.xml"]
			for _, bad := range []string{"sectionLst", "custShow", "Template Section"} {
				if strings.Contains(pres, bad) {
					t.Errorf("presentation.xml still contains %q", bad)
				}
			}
			if strings.Contains(parts["ppt/viewProps.xml"], "sldLst") {
				t.Error("viewProps.xml still lists template slides")
			}
			for name, body := range parts {
				if strings.HasSuffix(name, ".rels") && strings.Contains(body, "relationships/slide\"") &&
					!strings.HasSuffix(name, "presentation.xml.rels") {
					t.Errorf("%s keeps a slide relationship", name)
				}
			}
			for _, gone := range []string{"docProps/thumbnail.jpeg", "ppt/authors.xml", "ppt/media/sampleimage.png"} {
				if _, ok := parts[gone]; ok {
					t.Errorf("%s survived", gone)
				}
			}
			if strings.Contains(parts["_rels/.rels"], "thumbnail") {
				t.Error("root rels still reference the thumbnail")
			}
			if strings.Contains(parts["[Content_Types].xml"], "authors.xml") ||
				strings.Contains(parts["[Content_Types].xml"], "sampleimage") {
				t.Error("content types still name dropped parts")
			}
			if strings.Contains(parts["docProps/core.xml"], "Template Author") ||
				strings.Contains(parts["docProps/core.xml"], "Agency Template") {
				t.Errorf("core.xml leaks the template identity: %s", parts["docProps/core.xml"])
			}
			if !strings.Contains(parts["docProps/core.xml"], "Deck Title 1") {
				t.Errorf("core.xml should carry the deck title: %s", parts["docProps/core.xml"])
			}
			if strings.Contains(parts["docProps/app.xml"], "Secret Sample Title") {
				t.Error("app.xml leaks the template's slide titles")
			}
			slideParts := 0
			for name := range parts {
				if strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml") {
					slideParts++
				}
			}
			if slideParts != count {
				t.Errorf("slide parts = %d, want %d", slideParts, count)
			}
		})
	}
}
