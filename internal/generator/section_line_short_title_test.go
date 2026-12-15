package generator

import (
	"path/filepath"
	"strings"
	"testing"
)

// A divider whose title box is too short to share, and whose layout has no lead
// placeholder under the title, still shows the question: it is drawn in a text
// box under the title instead of being dropped with only a pipeline warning
// (go-slide-creator-az13r).
func TestSectionLineDrawnUnderAShortTitleBox(t *testing.T) {
	fx := readZipFixture(t, filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	const layout = "ppt/slideLayouts/slideLayout2.xml"
	fx.replace(layout, `<p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/>`,
		`<p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr>`+shortTitleBox+`</p:spPr><p:txBody><a:bodyPr/><a:lstStyle/>`)
	fx.replace(layout, `<p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/>`,
		`<p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="8000000" y="100000"/><a:ext cx="3000000" cy="3000000"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/>`)
	tpl := fx.write("shorttitle.pptx")
	slide := generateSpec(t, tpl, SlideSpec{
		LayoutID: "slideLayout2", SectionLine: "What this part answers",
		Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Section"}},
	})
	if !strings.Contains(slide, "What this part answers") {
		t.Errorf("the divider's question is missing from the slide:\n%s", slide)
	}
}
