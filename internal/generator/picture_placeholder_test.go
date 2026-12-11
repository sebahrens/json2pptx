package generator

import (
	"strings"
	"testing"
)

const picPlaceholderLayoutShape = `<p:sp><p:nvSpPr><p:cNvPr id="13" name="Picture Placeholder 12"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr>` +
	`<p:nvPr><p:ph type="pic" sz="quarter" idx="13"/></p:nvPr></p:nvSpPr>` +
	`<p:spPr><a:xfrm rot="600000"><a:off x="6000000" y="1800000"/><a:ext cx="3000000" cy="3000000"/></a:xfrm>` +
	`<a:prstGeom prst="ellipse"><a:avLst/></a:prstGeom>` +
	`<a:ln w="76200"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:ln></p:spPr>` +
	`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US"/><a:t>Click icon to add picture</a:t></a:r></a:p></p:txBody></p:sp>`

// TestGenerate_PicturePlaceholderKeepsFrame covers go-slide-creator-c6vy8: a
// picture filling a type="pic" placeholder keeps its idx, rotation, mask and
// outline.
func TestGenerate_PicturePlaceholderKeepsFrame(t *testing.T) {
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(picPlaceholderLayoutShape),
	})
	img := writeTestPNG(t, t.TempDir(), "photo.png", 400, 300)
	parts := generateSynthetic(t, tpl, "slideLayout2", []ContentItem{
		{PlaceholderID: "title", Type: ContentText, Value: "Team"},
		{PlaceholderID: "idx:13", Type: ContentImage, Value: ImageContent{Path: img, Alt: "Portrait"}},
	})
	slide := parts["ppt/slides/slide1.xml"]
	i := strings.Index(slide, "<p:pic")
	if i < 0 {
		t.Fatalf("no picture on the slide:\n%s", slide)
	}
	pic := slide[i : i+strings.Index(slide[i:], "</p:pic>")]
	for _, want := range []string{`type="pic"`, `idx="13"`, `rot="600000"`, `prst="ellipse"`, `<a:ln w="76200">`, `srcRect`} {
		if !strings.Contains(pic, want) {
			t.Errorf("picture lacks %s:\n%s", want, pic)
		}
	}
	if strings.Count(slide, `idx="13"`) != 1 {
		t.Errorf("placeholder idx 13 should appear exactly once:\n%s", slide)
	}
}
