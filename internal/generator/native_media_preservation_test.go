package generator

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

const (
	fixtureArtworkDescription = "Decorative pale wash fading into white\n\nAI-generated content may be incorrect."
	fixtureFontRel            = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/font"
)

// mediaRichTemplate returns a copy of midnight-blue that carries what no
// shipped template does: a quiet piece of layout artwork (15% opacity, with a
// long description) on the Closing layout and an embedded font. A designer
// template authored in PowerPoint has both, and generation must hand them on.
func mediaRichTemplate(t *testing.T) (path string, fontData []byte, artwork []byte) {
	t.Helper()
	src := filepath.Join(testutil.TemplatesDir(), "midnight-blue.pptx")
	pngPath := filepath.Join(t.TempDir(), "artwork.png")
	testutil.WriteTestPNG(t, pngPath, 64, 36)
	artwork, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	fontData = bytes.Repeat([]byte("embedded-font-bytes-"), 8)

	pic := `<p:pic><p:nvPicPr><p:cNvPr id="40" name="Picture 7" descr="` + fixtureArtworkDescription + `"/><p:cNvPicPr/><p:nvPr userDrawn="1"/></p:nvPicPr>` +
		`<p:blipFill><a:blip r:embed="rId90"><a:alphaModFix amt="15000"/></a:blip><a:stretch><a:fillRect/></a:stretch></p:blipFill>` +
		`<p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="4572000" cy="2571750"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`
	layout := testutil.ReadZipEntryString(t, src, "ppt/slideLayouts/slideLayout5.xml")
	layout = strings.Replace(layout, "</p:spTree>", pic+"</p:spTree>", 1)
	layoutRels := testutil.ReadZipEntryString(t, src, "ppt/slideLayouts/_rels/slideLayout5.xml.rels")
	layoutRels = strings.Replace(layoutRels, "</Relationships>", `<Relationship Id="rId90" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/artwork.png"/></Relationships>`, 1)

	presentation := testutil.ReadZipEntryString(t, src, "ppt/presentation.xml")
	presentation = strings.Replace(presentation, `<p:defaultTextStyle>`, `<p:embeddedFontLst><p:embeddedFont><p:font typeface="Fixture Face"/><p:regular r:id="rIdFixtureFont"/></p:embeddedFont></p:embeddedFontLst><p:defaultTextStyle>`, 1)
	presentation = strings.Replace(presentation, `autoCompressPictures="0"`, `autoCompressPictures="0" embedTrueTypeFonts="1" saveSubsetFonts="0"`, 1)
	presentationRels := testutil.ReadZipEntryString(t, src, "ppt/_rels/presentation.xml.rels")
	presentationRels = strings.Replace(presentationRels, "</Relationships>", `<Relationship Id="rIdFixtureFont" Type="`+fixtureFontRel+`" Target="fonts/Fixture-Regular.fntdata"/></Relationships>`, 1)
	contentTypes := testutil.ReadZipEntryString(t, src, "[Content_Types].xml")
	for _, def := range []string{`<Default Extension="png" ContentType="image/png"/>`, `<Default Extension="fntdata" ContentType="application/x-fontdata"/>`} {
		if ext := strings.Split(def, `"`)[1]; !strings.Contains(contentTypes, `Extension="`+ext+`"`) {
			contentTypes = strings.Replace(contentTypes, "<Override", def+"<Override", 1)
		}
	}
	path = filepath.Join(t.TempDir(), "media-rich.pptx")
	testutil.RewriteZip(t, src, path, map[string][]byte{
		"ppt/slideLayouts/slideLayout5.xml":            []byte(layout),
		"ppt/slideLayouts/_rels/slideLayout5.xml.rels": []byte(layoutRels),
		"ppt/presentation.xml":                         []byte(presentation),
		"ppt/_rels/presentation.xml.rels":              []byte(presentationRels),
		"[Content_Types].xml":                          []byte(contentTypes),
		"ppt/media/artwork.png":                        artwork,
		"ppt/fonts/Fixture-Regular.fntdata":            fontData,
	}, nil)
	return path, fontData, artwork
}

// Layout artwork keeps its opacity, its description (alt text) and its image
// bytes, and the embedded fonts keep their part, relationship, content type
// and presentation entry, with or without the template's own slides.
func TestLayoutArtworkAndEmbeddedFontsSurviveGeneration(t *testing.T) {
	templatePath, fontData, artwork := mediaRichTemplate(t)
	for _, exclude := range []bool{true, false} {
		t.Run(map[bool]string{true: "exclude-template-slides", false: "keep-template-slides"}[exclude], func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "media.pptx")
			_, err := Generate(context.Background(), GenerationRequest{
				TemplatePath: templatePath, OutputPath: output, ExcludeTemplateSlides: exclude, ValidateOutput: true,
				Slides: []SlideSpec{{LayoutID: "slideLayout5", Content: []ContentItem{
					{PlaceholderID: "title", Type: ContentText, Value: "Accessibility metadata control"},
					{PlaceholderID: "subtitle", Type: ContentText, Value: "Original artwork and text geometry remain unchanged"},
				}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			layout := testutil.ReadZipEntryString(t, output, "ppt/slideLayouts/slideLayout5.xml")
			if strings.Count(layout, `descr="`+fixtureArtworkDescription+`"`) != 1 {
				t.Error("the layout artwork lost its description or gained a copy")
			}
			if strings.Count(layout, `<a:alphaModFix amt="15000"/>`) != 1 {
				t.Error("the layout artwork lost its 15% opacity")
			}
			rels := testutil.ReadZipEntryString(t, output, "ppt/slideLayouts/_rels/slideLayout5.xml.rels")
			if !strings.Contains(rels, `Id="rId90"`) || !strings.Contains(rels, "../media/artwork.png") {
				t.Errorf("the artwork relationship changed: %s", rels)
			}
			if got := testutil.ReadZipEntry(t, output, "ppt/media/artwork.png"); !bytes.Equal(got, artwork) {
				t.Error("the artwork image bytes changed")
			}
			if got := testutil.ReadZipEntry(t, output, "ppt/fonts/Fixture-Regular.fntdata"); !bytes.Equal(got, fontData) {
				t.Error("the embedded font bytes changed")
			}
			presentation := testutil.ReadZipEntryString(t, output, "ppt/presentation.xml")
			for _, want := range []string{`embedTrueTypeFonts="1"`, `saveSubsetFonts="0"`, `<p:font typeface="Fixture Face"/>`, `<p:regular r:id="rIdFixtureFont"/>`} {
				if !strings.Contains(presentation, want) {
					t.Errorf("presentation.xml lost %s", want)
				}
			}
			presentationRels := testutil.ReadZipEntryString(t, output, "ppt/_rels/presentation.xml.rels")
			if strings.Count(presentationRels, `Id="rIdFixtureFont"`) != 1 || !strings.Contains(presentationRels, fixtureFontRel) || !strings.Contains(presentationRels, "fonts/Fixture-Regular.fntdata") {
				t.Errorf("the font relationship changed: %s", presentationRels)
			}
			if types := testutil.ReadZipEntryString(t, output, "[Content_Types].xml"); strings.Count(types, `Extension="fntdata"`) != 1 {
				t.Error("the font content type is missing or duplicated")
			}
		})
	}
}
