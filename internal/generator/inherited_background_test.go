package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

const (
	whiteMasterBg  = `<p:sldMaster><p:cSld><p:bg><p:bgPr><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></p:bgPr></p:bg></p:cSld><p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2"/></p:sldMaster>`
	bgRefMasterBg  = `<p:sldMaster><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg></p:cSld><p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2"/></p:sldMaster>`
	darkMasterClr  = `<p:sldMaster><p:cSld><p:bg><p:bgPr><a:solidFill><a:schemeClr val="bg1"/></a:solidFill></p:bgPr></p:bg></p:cSld><p:clrMap bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2"/></p:sldMaster>`
	layoutBgRefTx1 = `<p:sldLayout><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="tx1"/></p:bgRef></p:bg></p:cSld></p:sldLayout>`
	layoutGradient = `<p:sldLayout><p:cSld><p:bg><p:bgPr><a:gradFill><a:gsLst><a:gs pos="0"><a:srgbClr val="101010"/></a:gs></a:gsLst></a:gradFill></p:bgPr></p:bg></p:cSld></p:sldLayout>`
	layoutNoBg     = `<p:sldLayout><p:cSld/><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`
	layoutOvrDark  = `<p:sldLayout><p:cSld/><p:clrMapOvr><a:overrideClrMapping bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2"/></p:clrMapOvr></p:sldLayout>`
)

// go-slide-creator-6td35 / xuqbu: the canvas text is judged against must be
// the one the renderer shows.
func TestInheritedTemplateBackgroundResolvesWhatRenders(t *testing.T) {
	theme := modernLikeTheme()
	for _, tc := range []struct {
		name, layout, master string
		wantHex              string
		wantUnknown          bool
	}{
		{"dark bgRef layout over white master", layoutBgRefTx1, whiteMasterBg, "#000000", false},
		{"gradient layout never inherits the master", layoutGradient, whiteMasterBg, "", true},
		{"master bgRef is resolved", layoutNoBg, bgRefMasterBg, "#FFFFFF", false},
		{"clrMapOvr darkens the master background", layoutOvrDark, bgRefMasterBg, "#000000", false},
		{"dark master clrMap", layoutNoBg, darkMasterClr, "#000000", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hex, unknown := inheritedTemplateBackground([]byte(tc.layout), []byte(tc.master), theme, 0, 0)
			if hex != tc.wantHex || unknown != tc.wantUnknown {
				t.Errorf("got (%q, %v), want (%q, %v)", hex, unknown, tc.wantHex, tc.wantUnknown)
			}
			if got := inheritedTemplateBackgroundHex([]byte(tc.layout), []byte(tc.master), theme, 0, 0); got != tc.wantHex {
				t.Errorf("inheritedTemplateBackgroundHex = %q, want %q", got, tc.wantHex)
			}
		})
	}
}

func TestGridBackgroundStaysUnknownOverNonSolidLayout(t *testing.T) {
	theme := modernLikeTheme()
	if got := effectiveGridSlideBackgroundHex(nil, []byte(layoutGradient), []byte(whiteMasterBg), theme, 0, 0); got != "" {
		t.Errorf("grid background over a gradient layout = %q, want indeterminate", got)
	}
	if got := effectiveGridSlideBackgroundHex(nil, []byte(layoutBgRefTx1), []byte(whiteMasterBg), theme, 0, 0); got != "#000000" {
		t.Errorf("grid background over a dark bgRef layout = %q, want #000000", got)
	}
}

// A dark master's own clrMap makes inherited tx1 text light: no swap, where the
// hard-coded tx1 -> dk1 mapping used to paint black on black.
func TestDarkMasterClrMapKeepsInheritedTextLight(t *testing.T) {
	theme := modernLikeTheme()
	layout, master := []byte(layoutNoBg), []byte(masterWithTx1Body+darkMasterClr)
	bg, _ := inheritedTemplateBackground(layout, master, theme, 0, 0)
	if bg != "#000000" {
		t.Fatalf("background = %q, want #000000", bg)
	}
	clrMap := template.EffectiveColorMap(layout, master)
	slide := bodySlide("Light text on a dark master")
	if swaps := enforceInheritedTextContrastExcept(slide, layout, master, bg, theme, 0, clrMap, nil, nil); len(swaps) != 0 {
		t.Errorf("light inherited text on dark master was swapped: %+v", swaps)
	}
	slide = bodySlide("Black text")
	swaps := enforceInheritedTextContrastExcept(slide, layout, master, bg, theme, 0, nil, nil, nil)
	if len(swaps) != 1 {
		t.Fatalf("control: unmapped tx1 -> dk1 must read as black on black and be swapped, got %+v", swaps)
	}
}
