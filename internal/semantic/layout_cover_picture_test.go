package semantic

import (
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/types"
)

// coverPictureFixture is a template whose plain cover and closing have no
// picture slot and whose picture cover ("Cover Picture", no canonical role,
// as designers name them) and picture closing do.
func coverPictureFixture() *types.TemplateAnalysis {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Index: 0, FontSize: 4000, MaxChars: 60, Bounds: drawnBox(500000, 2000000, 5000000, 1500000)}
	sub := types.PlaceholderInfo{ID: "subtitle", Type: types.PlaceholderSubtitle, Index: 1, FontSize: 2000, MaxChars: 90, Bounds: drawnBox(500000, 3800000, 5000000, 700000)}
	pic := types.PlaceholderInfo{ID: "image", Type: types.PlaceholderImage, Index: 2, Bounds: drawnBox(6000000, 0, 3000000, 5000000)}
	mk := func(id, name string, canon types.CanonicalLayoutType, tags []string, ph ...types.PlaceholderInfo) types.LayoutMetadata {
		return types.LayoutMetadata{ID: id, Name: name, CanonicalType: canon, Tags: tags, BackgroundHex: "#FFFFFF", Placeholders: ph}
	}
	return &types.TemplateAnalysis{SlideWidth: drawnSlideW, SlideHeight: drawnSlideH, Layouts: []types.LayoutMetadata{
		mk("slideLayout1", "Title Slide", types.CanonicalLayoutTitleSlide, []string{"title-slide"}, title, sub),
		mk("slideLayout2", "Cover Picture", "", []string{"image-right"}, pic, title, sub),
		mk("slideLayout3", "Closing", types.CanonicalLayoutClosing, []string{"title-slide", "closing"}, title, sub),
		mk("slideLayout4", "Closing Picture", types.CanonicalLayoutClosing, []string{"closing"}, pic, title, sub),
	}}
}

func coverBody(extra map[string]any) map[string]any {
	b := map[string]any{"title": "Welcome", "subtitle": "A year of growth", "image": map[string]any{"path": "photo.png", "alt": "people"}}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

// A title or closing slide with a picture that sits on a layout with no
// picture slot moves to the template's cover (closing) picture layout.
func TestCoverPictureMovesToALayoutThatHoldsIt(t *testing.T) {
	a := coverPictureFixture()
	for kind, want := range map[SlideKind]string{KindTitle: "slideLayout2", KindClosing: "slideLayout4"} {
		input, result := compileOne(t, kind, coverBody(nil))
		if BindCoverPictures(result, input, a) != 1 || input.Slides[0].LayoutID != want {
			t.Errorf("%s: layout = %q, want %s (%+v)", kind, input.Slides[0].LayoutID, want, result.Diagnostics)
		}
	}
}

// A slide with no picture, a named layout, or a layout that already holds the
// picture is left alone.
func TestCoverPictureLeavesOtherSlidesAlone(t *testing.T) {
	a := coverPictureFixture()
	input, result := compileOne(t, KindTitle, map[string]any{"title": "Welcome"})
	if BindCoverPictures(result, input, a) != 0 {
		t.Errorf("a slide with no picture moved to %q", input.Slides[0].LayoutID)
	}
	input, result = compileOne(t, KindTitle, coverBody(map[string]any{"layout": "Title Slide"}))
	before := input.Slides[0].LayoutID
	if BindCoverPictures(result, input, a) != 0 || input.Slides[0].LayoutID != before {
		t.Errorf("a slide that names its layout moved to %q", input.Slides[0].LayoutID)
	}
	input, result = compileOne(t, KindTitle, coverBody(nil))
	input.Slides[0].LayoutID = "slideLayout2"
	if BindCoverPictures(result, input, a) != 0 {
		t.Errorf("a slide already on a picture layout moved to %q", input.Slides[0].LayoutID)
	}
}

// A template with no cover layout that holds a picture keeps the slide where
// it is: the render then says the picture is not shown.
func TestCoverPictureWithoutAPictureLayoutStays(t *testing.T) {
	a := coverPictureFixture()
	a.Layouts = a.Layouts[:1]
	a.Layouts = append(a.Layouts, coverPictureFixture().Layouts[2])
	input, result := compileOne(t, KindTitle, coverBody(nil))
	before := input.Slides[0].LayoutID
	if BindCoverPictures(result, input, a) != 0 || input.Slides[0].LayoutID != before {
		t.Errorf("slide moved to %q on a template with no picture cover", input.Slides[0].LayoutID)
	}
}

// image_case on a picture layout with one text box keeps its hierarchy: the
// picture and its caption in the picture placeholder, kicker, heading and body
// drawn in the text box's frame over the result figures
// (go-slide-creator-qcxei). Where the frame is not known (slide size 0) the
// metrics fold into the text and the slide says so (go-slide-creator-04z57).
func TestImageCaseOnAPictureLayoutKeepsItsStructure(t *testing.T) {
	body := map[string]any{
		"title": "About the University", "body": "The pilot covered twelve stores.", "layout": "Story 50/50",
		"eyebrow": "Case study", "heading": "Two clearers moved", "caption": "The cutover room",
		"metrics": []any{map[string]any{"value": "67%", "label": "Point one"}, map[string]any{"value": "51%", "label": "Point two"}},
		"image":   map[string]any{"path": "x.png", "alt": "A photo"},
	}
	merged := func(result *CompileResult) bool {
		return slices.ContainsFunc(result.Diagnostics, func(d diagnostics.Diagnostic) bool {
			return d.Severity == diagnostics.SeverityWarning && strings.HasSuffix(d.Path, ".metrics") && strings.Contains(d.Message, "plain text lines")
		})
	}
	a := coverFixture()
	input, result := compileOne(t, KindImageCase, body)
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 {
		t.Fatalf("image_case not bound: %+v", result.Diagnostics)
	}
	slide := input.Slides[0]
	var caption string
	for _, c := range slide.Content {
		if c.ImageValue != nil {
			caption = c.ImageValue.Caption
		}
	}
	if len(slide.Content) != 2 || caption != "The cutover room" {
		t.Errorf("want title and captioned picture, got %d items, caption %q", len(slide.Content), caption)
	}
	if g := slide.ShapeGrid; g == nil || g.Bounds == nil || len(g.Rows) != 2 || len(g.Rows[1].Cells) != 2 {
		t.Fatalf("want a text column over two figures, got %+v", slide.ShapeGrid)
	}
	if merged(result) {
		t.Error("figures drawn large must not be reported as merged")
	}

	a.SlideWidth = 0
	input, result = compileOne(t, KindImageCase, body)
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 || !merged(result) {
		t.Errorf("no warning that the metrics were merged into text: %+v", result.Diagnostics)
	}
}

// A named layout with a picture slot takes the title slide and its picture
// (the cover family admits an image block, not only text).
func TestNamedCoverLayoutWithPictureIsBound(t *testing.T) {
	a := coverPictureFixture()
	input, result := compileOne(t, KindTitle, coverBody(map[string]any{"layout": "Cover Picture"}))
	if BindNamedLayouts(result, input, a) != 1 || input.Slides[0].LayoutID != "slideLayout2" {
		t.Errorf("named cover picture layout not bound: %q (%+v)", input.Slides[0].LayoutID, result.Diagnostics)
	}
}
