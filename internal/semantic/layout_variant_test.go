package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// variantFixture is a designer template with a light and a dark cover twin, a
// light and a dark closing twin, and a dark layout of no cover role.
func variantFixture() *types.TemplateAnalysis {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Index: 0, FontSize: 4000, MaxChars: 60, Bounds: drawnBox(500000, 2000000, 7000000, 1500000)}
	sub := types.PlaceholderInfo{ID: "subtitle", Type: types.PlaceholderSubtitle, Index: 1, FontSize: 2000, MaxChars: 90, Bounds: drawnBox(500000, 3800000, 7000000, 700000)}
	cover := func(id, name, bg string, canon types.CanonicalLayoutType) types.LayoutMetadata {
		return types.LayoutMetadata{ID: id, Name: name, BackgroundHex: bg, CanonicalType: canon, Placeholders: []types.PlaceholderInfo{title, sub}}
	}
	return &types.TemplateAnalysis{SlideWidth: drawnSlideW, SlideHeight: drawnSlideH, Layouts: []types.LayoutMetadata{
		cover("slideLayout1", "Brand - Cover Light", "#FFFFFF", types.CanonicalLayoutTitleSlide),
		cover("slideLayout2", "Brand - Cover Dark", "#0A1020", types.CanonicalLayoutTitleSlide),
		cover("slideLayout3", "Brand - Thank You Light", "#F4F4F4", types.CanonicalLayoutClosing),
		cover("slideLayout4", "Brand - Thank You Dark", "#101828", types.CanonicalLayoutClosing),
		cover("slideLayout5", "Brand - Content Dark", "#0A1020", types.CanonicalLayoutOneContent),
	}}
}

// variant: dark on a title, section or closing slide picks the template's
// dark layout of that role, measured by the page's luminance
// (go-slide-creator-efyk9).
func TestVariantDarkSelectsTheDarkCoverAndClosing(t *testing.T) {
	a := variantFixture()
	for kind, want := range map[SlideKind]string{KindTitle: "slideLayout2", KindClosing: "slideLayout4"} {
		input, result := compileOne(t, kind, map[string]any{"title": "Welcome", "variant": "dark"})
		if BindCoverVariants(result, input, a) != 1 || input.Slides[0].LayoutID != want {
			t.Errorf("%s: layout = %q, want %s (%+v)", kind, input.Slides[0].LayoutID, want, result.Diagnostics)
		}
	}
}

// No variant, no change; a slide that names its layout keeps it.
func TestVariantAbsentOrNamedLayoutIsLeftAlone(t *testing.T) {
	a := variantFixture()
	input, result := compileOne(t, KindTitle, map[string]any{"title": "Welcome"})
	before := input.Slides[0].LayoutID
	if BindCoverVariants(result, input, a) != 0 || input.Slides[0].LayoutID != before {
		t.Errorf("a slide with no variant moved to %q", input.Slides[0].LayoutID)
	}
	input, result = compileOne(t, KindTitle, map[string]any{"title": "Welcome", "variant": "dark", "layout": "Brand - Cover Light"})
	before = input.Slides[0].LayoutID
	if BindCoverVariants(result, input, a) != 0 || input.Slides[0].LayoutID != before {
		t.Errorf("a slide that names its layout moved to %q", input.Slides[0].LayoutID)
	}
}

// A template with no dark layout of the role keeps the slide where it is and
// says so.
func TestVariantDarkWithoutADarkTwinSaysSo(t *testing.T) {
	a := variantFixture()
	a.Layouts[1].BackgroundHex = "#FFFFFF"
	input, result := compileOne(t, KindTitle, map[string]any{"title": "Welcome", "variant": "dark"})
	before := input.Slides[0].LayoutID
	if BindCoverVariants(result, input, a) != 0 || input.Slides[0].LayoutID != before {
		t.Fatalf("moved to %q with no dark cover layout", input.Slides[0].LayoutID)
	}
	var msg string
	for _, d := range result.Diagnostics {
		msg += d.Message
	}
	if !strings.Contains(msg, "no dark") {
		t.Errorf("finding = %q, want it to say the template has no dark layout for the role", msg)
	}
}

// A dark art twin with no placeholder takes the text in its static boxes.
func TestVariantDarkOnAnArtTwinFillsItsStaticBox(t *testing.T) {
	a := variantFixture()
	a.Layouts[3].Placeholders = nil
	a.Layouts[3].StaticText = []types.StaticTextBox{{Slot: "thanks", Index: 900, Role: types.StaticRoleTitle, FontSize: 8800, Text: "Thank you."}}
	input, result := compileOne(t, KindClosing, map[string]any{"title": "Thanks all", "variant": "dark"})
	if BindCoverVariants(result, input, a) != 1 || input.Slides[0].LayoutID != "slideLayout4" {
		t.Fatalf("not bound: %+v", result.Diagnostics)
	}
	if got := contentText(&input.Slides[0], "idx:900"); got != "Thanks all" {
		t.Errorf("static box = %q, want the closing title", got)
	}
}
