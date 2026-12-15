package generator

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// layoutArtGroup is a slide-covering GROUP of shapes: a solid near-black
// rectangle, the way a layout draws a cover picture. Neither <p:bg> nor a
// direct full-bleed child shape, so the page colour stays the template's white
// (go-slide-creator-0mosv).
const layoutArtGroup = `<p:grpSp><p:nvGrpSpPr><p:cNvPr id="90" name="Cover art"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="12192000" cy="6858000"/><a:chOff x="0" y="0"/><a:chExt cx="12192000" cy="6858000"/></a:xfrm></p:grpSpPr>` +
	`<p:sp><p:nvSpPr><p:cNvPr id="91" name="Art rectangle"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="12192000" cy="6858000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="10101A"/></a:solidFill></p:spPr></p:sp></p:grpSp>`

// writeLayoutArtTemplate copies a shipped template and adds the group to one
// layout (the layout part and relationship chain stay real).
func writeLayoutArtTemplate(t *testing.T, path string) {
	t.Helper()
	src := "../../templates/midnight-blue.pptx"
	const layoutPart = "ppt/slideLayouts/slideLayout7.xml"
	files := testutil.ReadZipPrefix(t, src, "ppt/slideLayouts/")
	layout, ok := files[layoutPart]
	if !ok || strings.Count(string(layout), "</p:spTree>") != 1 {
		t.Fatal("fixture layout missing or ambiguous")
	}
	out := strings.Replace(string(layout), "</p:spTree>", layoutArtGroup+"</p:spTree>", 1)
	testutil.RewriteZip(t, src, path, map[string][]byte{layoutPart: []byte(out)}, nil)
}

// An eyebrow the engine adds over layout artwork drawn as a group of shapes is
// judged against that artwork, not against the white page under it.
func TestEyebrowOverGroupArtIsJudgedAgainstTheArt(t *testing.T) {
	tpl := filepath.Join(t.TempDir(), "art.pptx")
	writeLayoutArtTemplate(t, tpl)
	res, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: tpl, OutputPath: filepath.Join(t.TempDir(), "out.pptx"), ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: "slideLayout7", Eyebrow: "Finance transformation office", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Target operating model"},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range res.ContrastSwaps {
		if strings.EqualFold(s.BackgroundColor, "#10101A") {
			found = true
			if s.RatioAfter < 4.5 {
				t.Errorf("eyebrow repaired to ratio %.1f against the art, want at least 4.5", s.RatioAfter)
			}
		}
	}
	if !found {
		t.Fatalf("no contrast swap was judged against the layout art (#10101A): %+v", res.ContrastSwaps)
	}
}
