package generator

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// designerLayoutTemplate derives a template whose "One Content" layout carries
// a designer's own typography: a bold, centred 28pt title, and a centred 24pt
// body whose first level declares no bullet (the designer adds buChar by hand,
// or uses plain prose). The master's bodyStyle defines a square bullet at
// level 1, as most masters do.
func designerLayoutTemplate(t *testing.T, titleBox string) string {
	t.Helper()
	fx := readZipFixture(t, filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	const layout = "ppt/slideLayouts/slideLayout2.xml"
	fx.replace(layout, `<p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/>`,
		`<p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr>`+titleBox+`</p:spPr><p:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr algn="ctr"><a:defRPr sz="2800" b="1"/></a:lvl1pPr></a:lstStyle>`)
	fx.replace(layout, `<p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/>`,
		`<p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr>`+designerBody+`</p:spPr><p:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr marL="0" indent="0" algn="ctr"><a:buNone/><a:defRPr sz="2400"/></a:lvl1pPr><a:lvl2pPr marL="342900" indent="-342900"><a:buChar char="&#8211;"/><a:defRPr sz="2000"/></a:lvl2pPr></a:lstStyle>`)
	return fx.write("designer.pptx")
}

const (
	tallTitleBox = `<a:xfrm><a:off x="457200" y="457200"/><a:ext cx="8229600" cy="914400"/></a:xfrm>`
	// 0.46in tall: one 28pt line (0.47in) just exceeds it, as a designer's
	// title drawn to overflow its box does.
	shortTitleBox = `<a:xfrm><a:off x="457200" y="457200"/><a:ext cx="8229600" cy="300000"/></a:xfrm>`
	designerBody  = `<a:xfrm><a:off x="457200" y="1600200"/><a:ext cx="8229600" cy="3800000"/></a:xfrm>`
)

func generateDesignerSlide(t *testing.T, tpl string, items ...ContentItem) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.pptx")
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: tpl, OutputPath: out, ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: "slideLayout2", Content: items}},
	}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return testutil.ReadZipBytesParts(t, data)["ppt/slides/slide1.xml"]
}

// shapeXMLOf returns the <p:sp> whose cNvPr carries name.
func shapeXMLOf(t *testing.T, slide, name string) string {
	t.Helper()
	for _, sp := range regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`).FindAllString(slide, -1) {
		if strings.Contains(sp, `name="`+name+`"`) {
			return sp
		}
	}
	t.Fatalf("no shape %q in slide:\n%s", name, slide)
	return ""
}

// splitTxBody returns the shape's lstStyle and its paragraphs.
func splitTxBody(sp string) (lst, paras string) {
	i := strings.Index(sp, "<a:lstStyle")
	j := strings.Index(sp, "</a:lstStyle>")
	if i < 0 || j < 0 {
		k := strings.Index(sp, "<a:p>")
		if k < 0 {
			k = 0
		}
		return "", sp[k:]
	}
	return sp[i:j], sp[j:]
}

func assertNone(t *testing.T, what, xml string, bad ...string) {
	t.Helper()
	for _, b := range bad {
		if strings.Contains(xml, b) {
			t.Errorf("%s overrides the layout with %s:\n%s", what, b, xml)
		}
	}
}

// A title filled into a designer's layout inherits the layout's weight,
// alignment and size: the slide states none of them.
func TestDesignerTitleInheritsLayoutTypography(t *testing.T) {
	tpl := designerLayoutTemplate(t, tallTitleBox)
	slide := generateDesignerSlide(t, tpl,
		ContentItem{PlaceholderID: "title", Type: ContentText, Value: "Heavy display title"})
	sp := shapeXMLOf(t, slide, "title")
	lst, paras := splitTxBody(sp)
	assertNone(t, "title lstStyle", lst, `b="0"`, `algn="l"`)
	assertNone(t, "title paragraphs", paras, `b="0"`, `algn=`, ` sz="`, `<a:buNone`)
	if !strings.Contains(paras, "Heavy display title") {
		t.Errorf("title text missing:\n%s", sp)
	}
}

// A body that fits is not re-sized, re-aligned or re-bulleted: prose keeps the
// layout's centring and 24pt.
func TestDesignerBodyTextInheritsLayoutTypography(t *testing.T) {
	tpl := designerLayoutTemplate(t, tallTitleBox)
	slide := generateDesignerSlide(t, tpl,
		ContentItem{PlaceholderID: "title", Type: ContentText, Value: "Title"},
		ContentItem{PlaceholderID: "body", Type: ContentText, Value: "A short centred line of prose."})
	lst, paras := splitTxBody(shapeXMLOf(t, slide, "body"))
	assertNone(t, "body lstStyle", lst, `b="0"`, `sz="1800"`, `algn="l"`)
	assertNone(t, "body paragraphs", paras, `b="0"`, `algn=`, ` sz="`)
}

// A bullets slot on a layout whose first level defines no bullet still gets
// bullets (the author asked for a list) with a glyph the template defines, and
// keeps the layout's alignment and size.
func TestDesignerBulletsUseTemplateGlyphAndInheritTypography(t *testing.T) {
	tpl := designerLayoutTemplate(t, tallTitleBox)
	slide := generateDesignerSlide(t, tpl,
		ContentItem{PlaceholderID: "title", Type: ContentText, Value: "Title"},
		ContentItem{PlaceholderID: "body", Type: ContentBullets, Value: []string{"First point", "Second point"}})
	lst, paras := splitTxBody(shapeXMLOf(t, slide, "body"))
	if !strings.Contains(paras, "<a:buChar") {
		t.Errorf("a bullets slot lost its bullet:\n%s", paras)
	}
	assertNone(t, "bullets paragraphs", paras, `char="•"`, `algn="l"`, ` sz="`, `b="0"`)
	assertNone(t, "bullets lstStyle", lst, `sz="1800"`, `b="0"`)
}

// A one-line title that fits the box's width is not shrunk because the
// designer drew a short (0.46in) box: the layout's size stays.
func TestDesignerShortTitleBoxDoesNotShrinkFittingTitle(t *testing.T) {
	tpl := designerLayoutTemplate(t, shortTitleBox)
	slide := generateDesignerSlide(t, tpl,
		ContentItem{PlaceholderID: "title", Type: ContentText, Value: "About the University"})
	sp := shapeXMLOf(t, slide, "title")
	_, paras := splitTxBody(sp)
	assertNone(t, "title paragraphs", paras, ` sz="`)
	assertNone(t, "title", sp, `fontScale=`)
}

// Authored emphasis is still written: <b> spans carry b="1".
func TestDesignerAuthoredBoldStillWritten(t *testing.T) {
	tpl := designerLayoutTemplate(t, tallTitleBox)
	slide := generateDesignerSlide(t, tpl,
		ContentItem{PlaceholderID: "title", Type: ContentText, Value: "Title"},
		ContentItem{PlaceholderID: "body", Type: ContentText, Value: "plain <b>strong</b> plain"})
	if !strings.Contains(shapeXMLOf(t, slide, "body"), `b="1"`) {
		t.Errorf("authored bold lost:\n%s", slide)
	}
}

// A content title that sets on one line at the layout's 32pt keeps that size
// in a 0.46in box: the designer drew the box short, and shrinking the single
// line cannot give it fewer lines (go-slide-creator-it378).
func TestContentTitleOnOneLineKeepsLayoutSizeInShortBox(t *testing.T) {
	shape := &shapeXML{
		NonVisualProperties: nonVisualPropertiesXML{NvPr: nvPrXML{Placeholder: &placeholderXML{Type: "title"}}},
		ShapeProperties:     shapePropertiesXML{Transform: &transformXML{Extent: extentXML{CX: 5583406, CY: 421114}}},
		TextBody: &textBodyXML{BodyProperties: &bodyPropertiesXML{},
			ListStyle:  &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="3200" b="1"/></a:lvl1pPr>`},
			Paragraphs: []paragraphXML{{Runs: []runXML{{Text: "About the University"}}}}},
	}
	applySmartAutofitWithOptions(shape, withTitleRole(), withContentTitleWrap(&contentTitleCfg{roomEMU: 0, record: func(contentTitleRecord) {}}), withThemeFont("Arial"))
	for _, p := range shape.TextBody.Paragraphs {
		for _, r := range p.Runs {
			if r.RunProperties != nil && r.RunProperties.FontSize != "" {
				t.Errorf("title shrunk to %s in a short box", r.RunProperties.FontSize)
			}
		}
	}
	if !strings.Contains(shape.TextBody.BodyProperties.Inner, "noAutofit") {
		t.Errorf("size not pinned: %s", shape.TextBody.BodyProperties.Inner)
	}
}
