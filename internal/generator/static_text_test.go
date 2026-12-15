package generator

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// A designer's free text box on the layout: its own type set on the run, not
// in a list style.
const staticSampleBox = `<p:sp><p:nvSpPr><p:cNvPr id="31" name="Hub Caption"/><p:cNvSpPr txBox="1"/><p:nvPr userDrawn="1"/></p:nvSpPr>` +
	`<p:spPr><a:xfrm><a:off x="900000" y="4800000"/><a:ext cx="3600000" cy="700000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr>` +
	`<p:txBody><a:bodyPr wrap="square" anchor="ctr"/><a:lstStyle/><a:p><a:pPr algn="ctr"/><a:r><a:rPr lang="en-US" sz="2400" b="1"><a:solidFill><a:srgbClr val="AA3300"/></a:solidFill></a:rPr><a:t>SAMPLE CAPTION</a:t></a:r></a:p></p:txBody></p:sp>`

func generateStaticDeck(t *testing.T, tpl string, fill ...string) map[string]string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.pptx")
	var slides []SlideSpec
	for _, words := range fill {
		var content []ContentItem
		content = append(content, ContentItem{PlaceholderID: "title", Type: ContentText, Value: "Hub"})
		if words != "" {
			content = append(content, ContentItem{PlaceholderID: "idx:900", Type: ContentText, Value: words})
		}
		slides = append(slides, SlideSpec{LayoutID: "slideLayout2", Content: content})
	}
	if _, err := Generate(context.Background(), GenerationRequest{TemplatePath: tpl, OutputPath: out, ExcludeTemplateSlides: true, Slides: slides}); err != nil {
		t.Fatal(err)
	}
	return testutil.ReadZipPartsString(t, out)
}

// Filling a layout's static text box replaces its words: the output layout no
// longer draws the box (it is a placeholder there), and the slide carries the
// author's words in a placeholder that inherits the box's frame and type.
func TestStaticTextBoxFilledReplacesTheSampleWords(t *testing.T) {
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(staticSampleBox),
	})
	parts := generateStaticDeck(t, tpl, "Our hub in one line")
	slide := parts["ppt/slides/slide1.xml"]
	if !strings.Contains(slide, "Our hub in one line") {
		t.Fatalf("author's words missing from the slide:\n%s", slide)
	}
	if strings.Contains(slide, "SAMPLE CAPTION") {
		t.Errorf("the slide carries the sample words")
	}
	if !strings.Contains(slide, `idx="900"`) {
		t.Errorf("the slide's text is not in the promoted placeholder:\n%s", slide)
	}
	layout := parts["ppt/slideLayouts/slideLayout2.xml"]
	// The layout draws the box as a placeholder (nothing renders from it on a
	// slide), keeping its frame and the type its run set.
	sp := layout[strings.Index(layout, `name="static_text_1"`):]
	sp = sp[:strings.Index(sp, "</p:sp>")]
	for _, want := range []string{`<p:ph type="body" sz="quarter" idx="900"/>`, `y="4800000"`, `<a:defRPr`, `sz="2400"`, `b="1"`, `AA3300`, `<a:buNone/>`, `marL="0"`, `algn="ctr"`} {
		if !strings.Contains(sp, want) {
			t.Errorf("promoted layout box lacks %s:\n%s", want, sp)
		}
	}
}

// A slide that leaves the box alone keeps the words the layout drew in it.
func TestStaticTextBoxUnfilledKeepsTheLayoutWords(t *testing.T) {
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(staticSampleBox),
	})
	parts := generateStaticDeck(t, tpl, "Our hub in one line", "")
	if s2 := parts["ppt/slides/slide2.xml"]; !strings.Contains(s2, "SAMPLE CAPTION") {
		t.Errorf("a slide that does not fill the box lost the layout's words:\n%s", s2)
	}
}

// A deck that fills no static box leaves the layout part as the template has it.
func TestStaticTextBoxUntouchedWhenNoSlideFillsIt(t *testing.T) {
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(staticSampleBox),
	})
	parts := generateStaticDeck(t, tpl, "")
	if strings.Contains(parts["ppt/slideLayouts/slideLayout2.xml"], `idx="900"`) {
		t.Errorf("a box nothing fills was promoted")
	}
}
