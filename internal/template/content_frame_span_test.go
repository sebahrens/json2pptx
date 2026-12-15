package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

const (
	spanSlideW int64 = 12192000
	spanSlideH int64 = 6858000
	spanInch   int64 = 914400
)

func spanPH(id string, typ types.PlaceholderType, x, y, w, h int64) types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: id, Type: typ, Bounds: types.BoundingBox{X: x, Y: y, Width: w, Height: h}}
}

// designerLayouts is the shape of a designer template with a logo beside every
// title: the plain text layout's title starts at 3.3in while its body starts at
// 0.46in, and the photo variants carry half-width bodies.
func designerLayouts() []types.LayoutMetadata {
	text := types.LayoutMetadata{
		ID: "slideLayout27", Name: "Text only", CanonicalType: types.CanonicalLayoutOneContent,
		Placeholders: []types.PlaceholderInfo{
			spanPH("title", types.PlaceholderTitle, 3*spanInch+274320, 549000, 8*spanInch, 800000),
			spanPH("body", types.PlaceholderBody, 417000, 1800000, 10935000, 4300000),
		},
	}
	photo := types.LayoutMetadata{
		ID: "slideLayout2", Name: "Half photo", CanonicalType: types.CanonicalLayoutOneContent,
		Placeholders: []types.PlaceholderInfo{
			spanPH("title", types.PlaceholderTitle, 417000, 1647000, 5583000, 579000),
			spanPH("image", types.PlaceholderImage, 6192000, 0, 6000000, 6858000),
			spanPH("body", types.PlaceholderBody, 417000, 2226000, 5583000, 4000000),
		},
	}
	titleOnly := types.LayoutMetadata{
		ID: "slideLayout40", Name: "Blank + Title",
		Placeholders: []types.PlaceholderInfo{
			spanPH("title", types.PlaceholderTitle, 3019084, 501650, 8334715, 806645),
		},
	}
	return []types.LayoutMetadata{text, photo, titleOnly}
}

func TestAnnotateBodySpanTakesTheWidestPlainTextBody(t *testing.T) {
	layouts := designerLayouts()
	AnnotateBodySpan(layouts)
	for _, l := range layouts {
		if l.BodySpanLeft != 417000 || l.BodySpanRight != 417000+10935000 {
			t.Fatalf("%s: body span = [%d,%d], want the plain text layout's body", l.ID, l.BodySpanLeft, l.BodySpanRight)
		}
	}
}

func TestWidenTitleSpanReachesBodyColumnOnlyWhenTitleIsIndented(t *testing.T) {
	layouts := designerLayouts()
	AnnotateBodySpan(layouts)
	titleOnly := &layouts[2]
	// Title at 3.3in mirrors to 10.0in: the half-width band of nlm6u.
	left, right := WidenTitleSpan(titleOnly, 3019084, spanSlideW-3019084)
	if left != 417000 || right != 417000+10935000 {
		t.Errorf("indented title span = [%d,%d], want the body column [417000,%d]", left, right, 417000+10935000)
	}
	// A title that already starts at the body margin keeps its own span.
	left, right = WidenTitleSpan(titleOnly, 457200, 11734800)
	if left != 457200 || right != 11734800 {
		t.Errorf("aligned title span = [%d,%d], want it unchanged", left, right)
	}
	// Without an annotated span nothing moves (hand-built layouts, tests).
	bare := types.LayoutMetadata{}
	if l, r := WidenTitleSpan(&bare, 3019084, 9000000); l != 3019084 || r != 9000000 {
		t.Errorf("unannotated layout widened to [%d,%d]", l, r)
	}
}

func TestFooterTopCountsFilledArtworkInTheBottomFifth(t *testing.T) {
	l := &types.LayoutMetadata{
		DecorRegions: []types.DecorRegion{
			{Source: "master", Name: "Footer band", X: 0, Y: 6200000, Width: spanSlideW, Height: 658000},
			{Source: "master", Name: "Background", X: 0, Y: 0, Width: spanSlideW, Height: spanSlideH},
			{Source: "master", Name: "Hairline", X: 0, Y: 6000000, Width: spanSlideW, Height: 9000},
		},
	}
	top, ok := FooterTop(l, spanSlideH)
	if !ok || top != 6200000 {
		t.Fatalf("FooterTop = %d, %v; want the footer band's top 6200000", top, ok)
	}
	// A footer placeholder above the band still wins.
	l.FooterRegions = []types.ChromeRegion{{Y: 6000000, Height: 300000}}
	if top, _ := FooterTop(l, spanSlideH); top != 6000000 {
		t.Errorf("FooterTop with a higher footer placeholder = %d, want 6000000", top)
	}
}

func TestChromeFrameKeepsBandsClearOfDefaultFooterChrome(t *testing.T) {
	l := &types.LayoutMetadata{
		ID: "slideLayout2",
		Placeholders: []types.PlaceholderInfo{
			spanPH("title", types.PlaceholderTitle, 457200, 705204, 8238319, 418645),
		},
	}
	w, h := int64(9144000), int64(6858000)
	frame := ResolveChromeFrameForTakeaway(l, nil, w, h, "A takeaway", true)
	if frame.Source.Y+frame.Source.CY > h-198000-defaultFooterTextClearEMU+1 {
		t.Errorf("source band bottom %d runs into the default footer chrome (top %d)", frame.Source.Y+frame.Source.CY, h-198000-defaultFooterTextClearEMU)
	}
	if frame.Takeaway.Y+frame.Takeaway.CY > frame.Source.Y {
		t.Errorf("takeaway band %+v overlaps the source band %+v", frame.Takeaway, frame.Source)
	}
}

// A footer rule drawn above the date / footer / number row is the footer's top
// edge: content ends above the rule, not on the placeholders under it.
func TestFooterTopCountsAFooterRuleAbovePlaceholders(t *testing.T) {
	l := &types.LayoutMetadata{
		FooterRegions: []types.ChromeRegion{{Y: 6356350, Height: 365125, Width: 1371600}},
		RuleRegions: []types.DecorRegion{
			{Source: "master", Name: "rule", X: 838200, Y: 6266656, Width: spanSlideW - 2*838200, Height: 12700},
			{Source: "master", Name: "short rule", X: 838200, Y: 6100000, Width: 1000000, Height: 12700},
			{Source: "master", Name: "column rule", X: 838200, Y: 3000000, Width: spanSlideW - 2*838200, Height: 12700},
		},
	}
	if top, ok := FooterTop(l, spanSlideH); !ok || top != 6266656 {
		t.Fatalf("FooterTop = %d, %v; want the footer rule's Y 6266656 (short and mid-page rules ignored)", top, ok)
	}
}

// With no footer slot anywhere the default footer chrome is 5.5 mm from the
// bottom edge whatever the slide height; a 10 x 5.63in slide used to measure
// the margin as a share of its height and end content on the page number.
func TestDefaultFooterTopIsAbsoluteInTheSlideHeight(t *testing.T) {
	const small, tall = int64(5143500), int64(6858000)
	if got, want := DefaultFooterTop(small), small-198000-defaultFooterTextClearEMU; got != want {
		t.Errorf("DefaultFooterTop(10in deck) = %d, want %d", got, want)
	}
	if DefaultFooterTop(tall)-DefaultFooterTop(small) != tall-small {
		t.Errorf("the footer margin must not scale with the slide height")
	}
}
