package generator

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// footerPH is a layout footer placeholder with its own list style.
func footerPH(typ, name string, idx int, style string) string {
	return `<p:sp><p:nvSpPr><p:cNvPr id="` + string(rune('0'+idx%10)) + `1" name="` + name + `"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr>` +
		`<p:nvPr><p:ph type="` + typ + `" sz="quarter" idx="` + string(rune('0'+idx%10)) + `"/></p:nvPr></p:nvSpPr>` +
		`<p:spPr><a:xfrm><a:off x="600000" y="6300000"/><a:ext cx="3000000" cy="365125"/></a:xfrm></p:spPr>` +
		`<p:txBody><a:bodyPr/><a:lstStyle>` + style + `</a:lstStyle><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>`
}

func TestFooterPlaceholderStylesReadsInkAndAlignment(t *testing.T) {
	part := []byte(footerPH("ftr", "Footer Placeholder 3", 3,
		`<a:lvl1pPr algn="r"><a:defRPr sz="1050"><a:solidFill><a:schemeClr val="bg1"/></a:solidFill></a:defRPr></a:lvl1pPr>`) +
		footerPH("sldNum", "Slide Number Placeholder 4", 4,
			`<a:lvl1pPr algn="l"><a:defRPr sz="1050"><a:solidFill><a:srgbClr val="ff8800"/></a:solidFill></a:defRPr></a:lvl1pPr>`) +
		footerPH("dt", "Date Placeholder 5", 5,
			`<a:lvl1pPr><a:defRPr sz="1050"><a:solidFill><a:schemeClr val="tx1"><a:tint val="75000"/></a:schemeClr></a:solidFill></a:defRPr></a:lvl1pPr>`))
	got := footerPlaceholderStyles(part)
	if st := got["type:ftr"]; st.ink.scheme != "bg1" || st.align != "r" {
		t.Errorf("ftr style = %+v, want bg1 / r", st)
	}
	if st := got["type:sldNum"]; st.ink.hex != "FF8800" || st.align != "l" {
		t.Errorf("sldNum style = %+v, want FF8800 / l", st)
	}
	// A colour with a tint cannot be reproduced by a chrome run: not declared.
	if st, ok := got["type:dt"]; ok {
		t.Errorf("dt carries a modified colour, style = %+v, want none", st)
	}
}

// go-slide-creator-ruub9: footer and page number take the colour and alignment
// the layout's own footer placeholders declare, not tx1 and l / r.
func TestFooterChromeFollowsLayoutFooterFormatting(t *testing.T) {
	// The accent is read against midnight-blue's layout background; pick the
	// colour that clears contrast so the verdict leaves it alone.
	var left, right string
	for _, ink := range []string{"FFFFFF", "000000"} {
		tpl := templateWithLayout(t, map[string]func(string) string{
			"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(
				footerPH("dt", "Date Placeholder 5", 5,
					`<a:lvl1pPr algn="ctr"><a:defRPr sz="1050"><a:solidFill><a:srgbClr val="`+ink+`"/></a:solidFill></a:defRPr></a:lvl1pPr>`) +
					footerPH("sldNum", "Slide Number Placeholder 4", 4,
						`<a:lvl1pPr algn="l"><a:defRPr sz="1050"><a:solidFill><a:srgbClr val="`+ink+`"/></a:solidFill></a:defRPr></a:lvl1pPr>`)),
		})
		out := filepath.Join(t.TempDir(), "out.pptx")
		if _, err := Generate(context.Background(), GenerationRequest{
			TemplatePath: tpl, OutputPath: out, ExcludeTemplateSlides: true,
			Footer: &FooterConfig{Enabled: true, LeftText: "Acme | Confidential"},
			Slides: []SlideSpec{{LayoutID: "slideLayout2", Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Results"}}}},
		}); err != nil {
			t.Fatal(err)
		}
		slide := testutil.SlideXML(t, out, 1)
		l, r := shapeNamed(slide, "Footer Left"), shapeNamed(slide, "Footer Right")
		if strings.Contains(l, `srgbClr val="`+ink+`"`) && strings.Contains(r, `srgbClr val="`+ink+`"`) {
			left, right = l, r
			break
		}
	}
	if left == "" {
		t.Fatalf("neither declared ink reached the footer shapes")
	}
	if !strings.Contains(left, `algn="ctr"`) {
		t.Errorf("footer text ignores the layout's alignment:\n%s", left)
	}
	if !strings.Contains(right, `algn="l"`) {
		t.Errorf("page number ignores the layout's alignment:\n%s", right)
	}
	if strings.Contains(left, `schemeClr val="tx1"`) || strings.Contains(right, `schemeClr val="tx1"`) {
		t.Errorf("chrome still painted in the default tx1")
	}
}

// shapeNamed returns the p:sp element of a slide that carries name.
func shapeNamed(slide, name string) string {
	for _, part := range strings.Split(slide, "<p:sp>") {
		if strings.Contains(part, `name="`+name+`"`) {
			return part
		}
	}
	return ""
}
