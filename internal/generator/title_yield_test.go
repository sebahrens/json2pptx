package generator

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// A designer draws the title box for one line and the body right under it
// (an 8pt gap): a longer title runs on into the body's free height.
const (
	oneLineTitleBox = `<a:xfrm><a:off x="457200" y="457200"/><a:ext cx="8229600" cy="540000"/></a:xfrm>`
	stackedBodyBox  = `<a:xfrm><a:off x="457200" y="1040000"/><a:ext cx="8229600" cy="3800000"/></a:xfrm>`
	longDesignTitle = "The Advanced Research Centre brings research, teaching and industry partners together"
)

func stackedTitleTemplate(t *testing.T) string {
	t.Helper()
	fx := readZipFixture(t, filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	const layout = "ppt/slideLayouts/slideLayout2.xml"
	fx.replace(layout, `<p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/>`,
		`<p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr>`+oneLineTitleBox+`</p:spPr><p:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr><a:defRPr sz="2800" b="1"/></a:lvl1pPr></a:lstStyle>`)
	fx.replace(layout, `<p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/>`,
		`<p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr>`+stackedBodyBox+`</p:spPr><p:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr marL="0" indent="0"><a:buNone/><a:defRPr sz="2400"/></a:lvl1pPr></a:lstStyle>`)
	return fx.write("stacked.pptx")
}

func generateStackedSlides(t *testing.T, titles ...string) []string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.pptx")
	var slides []SlideSpec
	for _, title := range titles {
		slides = append(slides, SlideSpec{LayoutID: "slideLayout2", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: title},
			{PlaceholderID: "body", Type: ContentText, Value: "Body prose under the title."},
		}})
	}
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: stackedTitleTemplate(t), OutputPath: out, ExcludeTemplateSlides: true, Slides: slides,
	}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	parts := testutil.ReadZipBytesParts(t, data)
	var xmls []string
	for i := range titles {
		xmls = append(xmls, parts["ppt/slides/slide"+strconv.Itoa(i+1)+".xml"])
	}
	return xmls
}

var xfrmYCYRe = regexp.MustCompile(`<a:off x="\d+" y="(\d+)"[^>]*>\s*(?:</a:off>)?<a:ext cx="\d+" cy="(\d+)"`)

func shapeY(t *testing.T, sp string) (y, cy int64) {
	t.Helper()
	m := xfrmYCYRe.FindStringSubmatch(sp)
	if m == nil {
		t.Fatalf("no xfrm in %s", sp)
	}
	y, _ = strconv.ParseInt(m[1], 10, 64)
	cy, _ = strconv.ParseInt(m[2], 10, 64)
	return y, cy
}

// A title too long for its one-line box wraps at the layout's size and the
// frame grows into the body's free height, which moves down: the title is not
// shrunk (go-slide-creator-m92x9).
func TestLongTitleInOneLineBoxGrowsAndPushesBodyDown(t *testing.T) {
	slide := generateStackedSlides(t, longDesignTitle)[0]
	title := shapeXMLOf(t, slide, "title")
	body := shapeXMLOf(t, slide, "body")
	_, paras := splitTxBody(title)
	assertNone(t, "title paragraphs", paras, ` sz="`)
	ty, tcy := shapeY(t, title)
	by, _ := shapeY(t, body)
	if tcy <= 540000 {
		t.Errorf("title frame not grown: cy=%d", tcy)
	}
	if ty+tcy > by {
		t.Errorf("title frame (bottom %d) overlaps the body (top %d)", ty+tcy, by)
	}
	if by <= 1040000 {
		t.Errorf("body not pushed down: y=%d", by)
	}
}

// One long title no longer drags every other title in the deck down with it.
func TestShortTitleKeepsLayoutSizeNextToLongTitle(t *testing.T) {
	slides := generateStackedSlides(t, longDesignTitle, "Student experience")
	_, paras := splitTxBody(shapeXMLOf(t, slides[1], "title"))
	if strings.Contains(paras, ` sz="`) {
		t.Errorf("short title was shrunk to share the long title's size:\n%s", paras)
	}
}
