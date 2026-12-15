package generator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// Cover and list text bound to a designer's layout lands in the layout's own
// placeholders and keeps its typography (go-slide-creator-unhiz).

// generateSpec renders one slide spec on the template and returns slide 1's XML.
func generateSpec(t *testing.T, tpl string, spec SlideSpec) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.pptx")
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: tpl, OutputPath: out, ExcludeTemplateSlides: true, Slides: []SlideSpec{spec},
	}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return testutil.ReadZipBytesParts(t, data)["ppt/slides/slide1.xml"]
}

// A lead paragraph over bullets that fills a designer's placeholder keeps the
// layout's own weight (the slide states no bold) and the bullets get the
// template's glyph where the layout's level draws none.
func TestBodyAndBulletsInheritLeadKeepsLayoutWeightAndBulletsGlyph(t *testing.T) {
	tpl := designerLayoutTemplate(t, tallTitleBox)
	slide := generateDesignerSlide(t, tpl,
		ContentItem{PlaceholderID: "title", Type: ContentText, Value: "Title"},
		ContentItem{PlaceholderID: "body", Type: ContentBodyAndBullets, Value: BodyAndBulletsContent{
			Body: "A lead line.", Bullets: []string{"First point", "Second point"}, InheritLead: true,
		}})
	_, paras := splitTxBody(shapeXMLOf(t, slide, "body"))
	assertNone(t, "lead paragraph", paras[:strings.Index(paras, "First point")], `b="1"`)
	if got := strings.Count(paras, "<a:buChar"); got != 2 {
		t.Errorf("bullets carry %d glyphs, want 2 (one per bullet, none on the lead):\n%s", got, paras)
	}
}

// Without InheritLead the lead stays a bold section header, as before.
func TestBodyAndBulletsLeadIsBoldByDefault(t *testing.T) {
	tpl := designerLayoutTemplate(t, tallTitleBox)
	slide := generateDesignerSlide(t, tpl,
		ContentItem{PlaceholderID: "title", Type: ContentText, Value: "Title"},
		ContentItem{PlaceholderID: "body", Type: ContentBodyAndBullets, Value: BodyAndBulletsContent{
			Body: "A lead line.", Bullets: []string{"First point"},
		}})
	_, paras := splitTxBody(shapeXMLOf(t, slide, "body"))
	if !strings.Contains(paras[:strings.Index(paras, "First point")], `b="1"`) {
		t.Errorf("default lead lost its bold:\n%s", paras)
	}
}

// A section divider's question goes into the layout's own lead placeholder (a
// body frame under the title), not a free text box, and the title keeps its
// frame.
func TestSectionLineFillsLayoutLeadPlaceholder(t *testing.T) {
	tpl := designerLayoutTemplate(t, tallTitleBox)
	slide := generateSpec(t, tpl, SlideSpec{
		LayoutID: "slideLayout2", SectionLine: "What this part answers",
		Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Section"}},
	})
	if strings.Contains(slide, "Cover Byline") {
		t.Errorf("the question was drawn as a free text box:\n%s", slide)
	}
	if !strings.Contains(shapeXMLOf(t, slide, "body"), "What this part answers") {
		t.Errorf("the question is not in the layout's body placeholder:\n%s", slide)
	}
	if !strings.Contains(shapeXMLOf(t, slide, "title"), `cy="914400"`) {
		t.Errorf("the title frame was cut for a drawn line:\n%s", shapeXMLOf(t, slide, "title"))
	}
}

// A layout with no lead placeholder keeps the drawn line.
func TestSectionLineDrawnWhenLayoutHasNoLeadPlaceholder(t *testing.T) {
	shapes := []shapeXML{
		makeShape("title", "title", nil, 0, 0, 9000000, 1000000),
		makeShapeIdx("body", 1, 8000000, 100000, 3000000, 3000000),
	}
	if got := sectionLeadSlot(shapes); got != "" {
		t.Errorf("a body frame beside the title was taken as the lead: %q", got)
	}
}

func makeShapeIdx(name string, idx int, x, y, cx, cy int64) shapeXML {
	s := makeShape(name, "body", &idx, x, y, cx, cy)
	s.TextBody = &textBodyXML{}
	return s
}

// A numeral set in a body placeholder (a 136pt section number) is not a lead.
func TestSectionLeadSlotSkipsOversizedNumerals(t *testing.T) {
	shapes := []shapeXML{
		makeShape("title", "title", nil, 0, 0, 6000000, 1000000),
		makeShapeIdx("body", 1, 0, 3000000, 6000000, 3000000),
	}
	shapes[1].TextBody.ListStyle = &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="13600"/></a:lvl1pPr>`}
	if got := sectionLeadSlot(shapes); got != "" {
		t.Errorf("a 136pt numeral was taken as the lead: %q", got)
	}
	shapes[1].TextBody.ListStyle = &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="2400"/></a:lvl1pPr>`}
	if got := sectionLeadSlot(shapes); got != "idx:1" {
		t.Errorf("a 24pt body under the title is the lead, got %q", got)
	}
}

// "subtitle" on a layout with two same-size body placeholders goes to the one
// under the title, not the date line above it, whichever the map yields first.
func TestSubtitleFallbackPrefersBodyUnderTitle(t *testing.T) {
	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		bodies := []shapeXML{
			makeShape("date", "body", ptr(11), 2000000, 400000, 7000000, 450000),
			makeShape("sub", "body", ptr(10), 2000000, 3900000, 7000000, 450000),
		}
		shapes := []shapeXML{
			makeShape("title", "title", nil, 1500000, 2300000, 9000000, 1200000),
			bodies[order[0]], bodies[order[1]],
		}
		r := newPlaceholderResolver(shapes)
		idx, ok := r.resolveBySemanticRole("subtitle")
		if !ok || shapes[idx].NonVisualProperties.ConnectionNonVisual.Name != "sub" {
			t.Errorf("order %v: subtitle resolved to %v, want the body under the title", order, idx)
		}
	}
}

func ptr(i int) *int { return &i }

// A cover's byline goes into the placeholder the layout itself prompts a date
// in, found by what the prompt says, and is not drawn as a free box.
func TestBylineFillsDatePromptPlaceholder(t *testing.T) {
	date := makeShapeIdx("body", 11, 2000000, 400000, 7000000, 450000)
	date.promptsDate = true // the layout prompts a date field here
	sub := makeShapeIdx("body_2", 10, 2000000, 3900000, 7000000, 450000)
	sub.TextBody.Paragraphs = []paragraphXML{{Runs: []runXML{{Text: "Subtitle"}}}}
	shapes := []shapeXML{makeShape("title", "title", nil, 1500000, 2300000, 9000000, 1200000), sub, date}
	if !fillBylineSlot(shapes, "Presenter · March 2026") {
		t.Fatal("the date placeholder did not take the byline")
	}
	if got := shapePlainText(&shapes[2]); got != "Presenter · March 2026" {
		t.Errorf("date placeholder holds %q", got)
	}
	if got := shapePlainText(&shapes[1]); got != "Subtitle" {
		t.Errorf("subtitle placeholder was overwritten: %q", got)
	}
}
