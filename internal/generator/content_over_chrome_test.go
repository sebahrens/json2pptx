package generator

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

func rawBox(id int, y, cy int64) []byte {
	return []byte(fmt.Sprintf(`<p:sp xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:nvSpPr><p:cNvPr id="%d" name="Exhibit row"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="1000000" y="%d"/><a:ext cx="6000000" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="808080"/></a:solidFill></p:spPr></p:sp>`, id, y, cy))
}

// Drawn content that reaches into the footer band is reported once per slide
// (go-slide-creator-jw11a); content above it is silent.
func TestContentOverChromeFinding(t *testing.T) {
	for _, tc := range []struct {
		name   string
		y, cy  int64
		expect bool
	}{
		{"clear of the footer", 1800000, 2000000, false},
		{"crosses the footer band", 4800000, 1900000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := Generate(context.Background(), GenerationRequest{
				TemplatePath: "../../templates/midnight-blue.pptx", OutputPath: filepath.Join(t.TempDir(), "o.pptx"), ExcludeTemplateSlides: true,
				Footer: &FooterConfig{Enabled: true, LeftText: "Chrome sentinel"},
				Slides: []SlideSpec{{LayoutID: "slideLayout2", RawShapeXML: [][]byte{rawBox(900, tc.y, tc.cy)}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := hasFinding(result.FitFindings, patterns.ErrCodeContentOverChrome, ""); got != tc.expect {
				t.Fatalf("CONTENT_OVER_CHROME reported=%v, want %v (findings %+v)", got, tc.expect, result.FitFindings)
			}
		})
	}
}

// A layout rule that runs through a footer text box moves the box under the
// rule (go-slide-creator-kndc1); a box the rule does not cross is unchanged.
func TestClearFooterRules(t *testing.T) {
	rule := footerObstacle{kind: footerArtRuleKind, bottom: 6858000, box: transformXML{Offset: offsetXML{X: 446468, Y: 6483231}, Extent: extentXML{CX: 10738263}}}
	crossed := &transformXML{Offset: offsetXML{X: 457200, Y: 6300668}, Extent: extentXML{CX: 3200400, CY: 365125}}
	got := clearFooterRules(crossed, []footerObstacle{rule})
	if got.Offset.Y <= rule.box.Offset.Y || got.Offset.Y+got.Extent.CY > 6858000 {
		t.Fatalf("box %+v not under the rule at %d or off the slide", got, rule.box.Offset.Y)
	}
	above := &transformXML{Offset: offsetXML{X: 457200, Y: 6000000}, Extent: extentXML{CX: 3200400, CY: 365125}}
	if got := clearFooterRules(above, []footerObstacle{rule}); *got != *above {
		t.Fatalf("box the rule does not cross moved: %+v", got)
	}
}

// Drawn exhibit shapes are wrapped in one named group whose child space is the
// slide space, so nothing moves (go-slide-creator-x6csu).
func TestWrapExhibitGroup(t *testing.T) {
	slide := []byte(`<p:sld><p:cSld><p:spTree><p:sp><p:nvSpPr><p:cNvPr id="2" name="Title"/></p:nvSpPr></p:sp></p:spTree></p:cSld></p:sld>`)
	shapes := [][]byte{rawBox(900, 1000000, 500000), rawBox(901, 2000000, 500000), rawBox(902, 3000000, 500000)}
	got := wrapExhibitGroup(slide, shapes, false)
	if len(got) != 1 {
		t.Fatalf("want one group, got %d fragments", len(got))
	}
	x := string(got[0])
	for _, want := range []string{`<p:grpSp>`, `name="Exhibit"`, `<a:off x="1000000" y="1000000"/>`, `<a:ext cx="6000000" cy="2500000"/>`, `<a:chOff x="1000000" y="1000000"/>`} {
		if !strings.Contains(x, want) {
			t.Errorf("group lacks %s:\n%s", want, x)
		}
	}
	if len(wrapExhibitGroup(slide, shapes[:2], false)) != 2 {
		t.Error("two shapes are not an exhibit")
	}
	if len(wrapExhibitGroup(slide, shapes, true)) != 3 {
		t.Error("a slide with pictures keeps its shapes loose")
	}
}

// The cap a CONTENT_OVER_CHROME finding recommends (go-slide-creator-jw11a)
// must end the re-expanded pattern above the artwork: with the iowa-32 footer
// (logo tab and black band from 6.27M EMU down) and a content frame the
// profile misread as running 0.7M EMU into it, set_max_height_pct at the
// reported value places the pattern's bottom edge clear of the artwork; a
// frame that already ends above it gets no cap (the fix is then `review`).
func TestHeightCapPctClearsTheArtwork(t *testing.T) {
	const artTop, contentY = int64(6270000), int64(1686757)
	for _, contentCY := range []int64{4900000, 4700000, 4600000} {
		pct := heightCapPct(artTop, contentY, contentCY)
		if pct < 20 || pct >= 100 {
			t.Fatalf("CY %d: cap = %d, want a cap in [20,100)", contentCY, pct)
		}
		if bottom := contentY + contentCY*int64(pct)/100; bottom > artTop-6*12700 || bottom <= contentY {
			t.Errorf("CY %d: capped bottom %d does not clear the artwork at %d", contentCY, bottom, artTop)
		}
	}
	if pct := heightCapPct(artTop, contentY, 4256843); pct != 0 {
		t.Errorf("a frame ending at %d, above the artwork, got cap %d", contentY+4256843, pct)
	}
}

// go-slide-creator-mjyw4: artwork beside the content (a facet down the right
// edge) starts near the top of the frame; the cap that would clear it leaves a
// row or two, which is no remedy, so no max_height_pct is recommended.
func TestRecommendedHeightCapNeedsHalfTheFrame(t *testing.T) {
	const contentY, contentCY = int64(1686757), int64(4600000)
	if pct := recommendedHeightCapPct(contentY+1150000, contentY, contentCY); pct != 0 {
		t.Errorf("art starting a quarter down the frame got cap %d, want none", pct)
	}
	if pct := recommendedHeightCapPct(6270000, contentY, contentCY); pct < minUsefulHeightCapPct {
		t.Errorf("a footer logo tab below the content got cap %d, want one of at least %d", pct, minUsefulHeightCapPct)
	}
}

// A large picture the layout draws (a wordmark photo covering over a third of
// the slide) is chrome text must not sit on; a filled panel that large is the
// layout's background (go-slide-creator-quvmx).
func TestArtworkCrossingCountsLargePicturesNotPanels(t *testing.T) {
	ctx := &singlePassContext{}
	ctx.slideWidth, ctx.slideHeight = 12192000, 6858000
	box := transformXML{Offset: offsetXML{X: 2286000, Y: 675842}, Extent: extentXML{CX: 7620000, CY: 3810000}}
	text := footerObstacle{name: "Text", kind: footerArtText, box: transformXML{Offset: offsetXML{X: 838200, Y: 3000000}, Extent: extentXML{CX: 10515600, CY: 896116}}}
	if _, ok := ctx.artworkCrossing(text, footerObstacle{name: "Wordmark", kind: footerArtPictureKind, box: box}, "text"); !ok {
		t.Error("text over a picture covering 34.7% of the slide must be a crossing")
	}
	if _, ok := ctx.artworkCrossing(text, footerObstacle{name: "Panel", kind: footerArtFill, box: box}, "text"); ok {
		t.Error("a filled panel over a third of the slide is the background and must not be a crossing")
	}
}
