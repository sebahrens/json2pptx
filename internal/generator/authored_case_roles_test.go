package generator

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

// capsAllTemplate copies a shipped template with cap="all" declared on every
// level of the master's title, body and other styles and on every layout, the
// way an all-caps house template does (go-slide-creator-rq3c7).
func capsAllTemplate(t *testing.T, name string) string {
	t.Helper()
	src := filepath.Join("..", "..", "templates", name+".pptx")
	if _, err := os.Stat(src); err != nil {
		t.Skipf("template %s unavailable: %v", name, err)
	}
	defRPr := regexp.MustCompile(`<a:defRPr\b([^>]*?)(/?)>`)
	capAttr := regexp.MustCompile(`\scap="[a-z]+"`)
	patched := 0
	replace := map[string][]byte{}
	for _, prefix := range []string{"ppt/slideMasters/slideMaster", "ppt/slideLayouts/slideLayout"} {
		for partName, data := range testutil.ReadZipPrefix(t, src, prefix) {
			if !strings.HasSuffix(partName, ".xml") {
				continue
			}
			replace[partName] = defRPr.ReplaceAllFunc(data, func(m []byte) []byte {
				patched++
				m = capAttr.ReplaceAll(m, nil)
				return defRPr.ReplaceAll(m, []byte(`<a:defRPr cap="all"$1$2>`))
			})
		}
	}
	if patched == 0 {
		t.Fatal("no defRPr to patch")
	}
	out := filepath.Join(t.TempDir(), name+"-caps.pptx")
	testutil.RewriteZip(t, src, out, replace, nil)
	return out
}

func layoutByCanonical(t *testing.T, path string, want types.CanonicalLayoutType) string {
	t.Helper()
	reader, err := template.OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	layouts, err := template.ParseLayouts(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	for i := range layouts {
		if template.EffectiveCanonicalType(&layouts[i]) == want {
			return layouts[i].ID
		}
	}
	t.Skipf("no %s layout", want)
	return ""
}

var (
	capsRunRE  = regexp.MustCompile(`<a:rPr([^>]*?)/?>`)
	capsAttrRE = regexp.MustCompile(`\bcap="([a-z]+)"`)
)

// Every text run of every role must pin cap="none" when the template
// declares caps on its master and layout styles, so nothing renders upper-cased.
func TestAllPlaceholderRolesPinAuthoredCase(t *testing.T) {
	path := capsAllTemplate(t, "midnight-blue")
	content := layoutByCanonical(t, path, types.CanonicalLayoutOneContent)
	two := layoutByCanonical(t, path, types.CanonicalLayoutTwoContent)
	section := layoutByCanonical(t, path, types.CanonicalLayoutSectionDivider)
	title := layoutByCanonical(t, path, types.CanonicalLayoutTitleSlide)
	slides := []SlideSpec{
		{LayoutID: title, Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentTitleSlideTitle, Value: "Quarterly review"},
			{PlaceholderID: "subtitle", Type: ContentTitleSlideTitle, Value: "Prepared for the board"},
		}},
		{LayoutID: section, Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentSectionTitle, Value: "Where we are"},
			{PlaceholderID: "body", Type: ContentText, Value: "Orientation for the next part"},
		}},
		{LayoutID: content, Takeaway: "Margins held", SourceNote: "Source: finance team", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Revenue grew in Q3"},
			{PlaceholderID: "body", Type: ContentBulletGroups, Value: BulletGroupsContent{Groups: []BulletGroup{{Header: "Growth drivers", Bullets: []string{"New logos landed", "Churn fell"}}}}},
		}},
		{LayoutID: content, Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Plain bullets"},
			{PlaceholderID: "body", Type: ContentBullets, Value: []string{"First point", "Second point"}},
		}},
		{LayoutID: content, Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "A table"},
			{PlaceholderID: "body", Type: ContentTable, Value: &types.TableSpec{
				Headers: []string{"Region", "Result"},
				Rows:    [][]types.TableCell{{{Content: "North", ColSpan: 1, RowSpan: 1}, {Content: "Up", ColSpan: 1, RowSpan: 1}}},
			}},
		}},
		{LayoutID: content, Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "A grid"},
		}, RawShapeXML: [][]byte{[]byte(`<p:sp><p:nvSpPr><p:cNvPr id="90" name="Grid Cell"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="914400" y="1828800"/><a:ext cx="2743200" cy="914400"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr><p:txBody><a:bodyPr/><a:p><a:r><a:rPr lang="en-US" sz="1400"/><a:t>Grid cell text</a:t></a:r></a:p></p:txBody></p:sp>`)}},
		{LayoutID: two, Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Two columns"},
			{PlaceholderID: "body", Type: ContentBodyAndBullets, Value: BodyAndBulletsContent{Body: "Lead in", Bullets: []string{"One", "Two"}}},
			{PlaceholderID: "body_2", Type: ContentText, Value: "Right column prose"},
		}},
	}
	output := filepath.Join(t.TempDir(), "caps.pptx")
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: path, OutputPath: output, ExcludeTemplateSlides: true, Slides: slides,
	}); err != nil {
		t.Fatal(err)
	}
	checked := 0
	var all []byte
	for name, data := range testutil.ReadZipPrefix(t, output, "ppt/slides/slide") {
		if !strings.HasSuffix(name, ".xml") {
			continue
		}
		all = append(all, data...)
		for _, m := range capsRunRE.FindAllSubmatch(data, -1) {
			checked++
			cm := capsAttrRE.FindSubmatch(m[1])
			if cm == nil || string(cm[1]) != "none" {
				t.Errorf("%s: run does not pin cap=none: %s", name, m[0])
			}
		}
	}
	for _, want := range []string{"North", "Grid cell text"} {
		if !strings.Contains(string(all), want) {
			t.Fatalf("%q missing from output", want)
		}
	}
	if checked < 10 {
		t.Fatalf("only %d runs inspected", checked)
	}
}

func TestPinAuthoredCaseNeutralisesListStyleCaps(t *testing.T) {
	in := `<a:lstStyle><a:lvl1pPr><a:defRPr sz="2000" cap="all" spc="300"/></a:lvl1pPr></a:lstStyle><a:r><a:rPr lang="en-US" cap="small"/><a:t>x</a:t></a:r><a:r><a:t>y</a:t></a:r>`
	got := string(pinAuthoredCase([]byte(in)))
	if strings.Contains(got, `cap="all"`) {
		t.Errorf("defRPr caps survive: %s", got)
	}
	if !strings.Contains(got, `<a:r><a:rPr cap="none"/><a:t>y</a:t>`) {
		t.Errorf("bare run not pinned: %s", got)
	}
}
