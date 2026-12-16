package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Same-file round trips (go-slide-creator-86moj): the purpose-built kinds must
// bind the layouts made for them, and a refusal must state what is measured.

// coverFixture is a template with a designer cover (title plus a short byline
// box, the shape of a "Title Slide" layout), a zero-placeholder art layout and
// a 50/50 picture-and-text layout whose body frame is large.
func coverFixture() *types.TemplateAnalysis {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, FontSize: 4000, Bounds: drawnBox(450000, 1300000, 5000000, 1400000)}
	byline := types.PlaceholderInfo{ID: "body", Index: 1, Type: types.PlaceholderBody, MaxChars: 9, FontSize: 2400, Bounds: drawnBox(450000, 3000000, 5000000, 400000)}
	pic := types.PlaceholderInfo{ID: "image", Index: 2, Type: types.PlaceholderImage, Bounds: drawnBox(5600000, 0, 3500000, 5143500)}
	storyBody := types.PlaceholderInfo{ID: "body", Index: 1, Type: types.PlaceholderBody, MaxChars: 161, FontSize: 2400, Bounds: drawnBox(450000, 1600000, 5000000, 3300000)}
	return &types.TemplateAnalysis{SlideWidth: drawnSlideW, SlideHeight: drawnSlideH, Layouts: []types.LayoutMetadata{
		{ID: "slideLayout2", Name: "Brand Title Slide", Placeholders: []types.PlaceholderInfo{title, byline}},
		{ID: "slideLayout3", Name: "Intro Art Light"},
		{ID: "slideLayout4", Name: "Story 50/50", Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, FontSize: 3200, Bounds: drawnBox(450000, 800000, 5000000, 700000)}, storyBody, pic}},
		{ID: "slideLayout5", Name: "Content", Placeholders: []types.PlaceholderInfo{title, drawnBody("body", 1, drawnBox(450000, 1300000, 8200000, 3300000))}},
	}}
}

// A cover on its own layout: a Title Slide layout carries a title and a short
// text box. It is no exhibit zone, so the content-zone test that refused it
// ("content zone too small") does not apply to a cover.
func TestCoverKindBindsTitleSlideLayoutWithShortBodyBox(t *testing.T) {
	a := coverFixture()
	input, result := compileOne(t, KindTitle, map[string]any{"title": "We are here to make ambition count", "layout": "Brand Title Slide"})
	if BindNamedLayouts(result, input, a) != 1 || input.Slides[0].LayoutID != "slideLayout2" {
		t.Fatalf("title not on its Title Slide layout: %q; %+v", input.Slides[0].LayoutID, result.Diagnostics)
	}
}

// The reason a layout is refused is the measured one: a layout with no
// placeholders is not "a picture placeholder the slide would cover".
func TestCoverRefusalNamesWhatTheLayoutLacks(t *testing.T) {
	a := coverFixture()
	input, result := compileOne(t, KindClosing, map[string]any{"title": "Thank you", "layout": "Intro Art Light"})
	if BindNamedLayouts(result, input, a) != 0 {
		t.Fatalf("a layout with no placeholders took the closing")
	}
	var msg string
	for _, d := range result.Diagnostics {
		if strings.Contains(d.Message, "Intro Art Light") {
			msg = d.Message
		}
	}
	if msg == "" {
		t.Fatalf("no refusal naming the layout: %+v", result.Diagnostics)
	}
	if strings.Contains(msg, "picture") {
		t.Errorf("refusal blames a picture placeholder the layout does not have: %s", msg)
	}
	if !strings.Contains(msg, "no placeholders") {
		t.Errorf("refusal does not say the layout has no placeholders: %s", msg)
	}
}

// A drawn kind may sit on a layout of artwork only when the author names it
// (go-slide-creator-5qkqm): the table is drawn in the safe area and the title
// becomes the canvas headline text box instead of being refused or dropped.
func TestDrawnKindBindsPlaceholderlessLayoutWithHeadline(t *testing.T) {
	a := coverFixture()
	input, result := compileOne(t, KindTable, map[string]any{
		"title": "Priorities by audience", "layout": "Intro Art Light",
		"headers": []any{"Audience", "Priority"},
		"rows":    []any{[]any{"Legislators", "High"}, []any{"Educators", "Medium"}},
	})
	if BindNamedLayouts(result, input, a) != 1 || input.Slides[0].LayoutID != "slideLayout3" {
		t.Fatalf("table not on the named artwork layout: %q; %+v", input.Slides[0].LayoutID, result.Diagnostics)
	}
	sl := input.Slides[0]
	if sl.Headline != "Priorities by audience" {
		t.Errorf("headline = %q, want the slide title", sl.Headline)
	}
	for _, c := range sl.Content {
		if c.PlaceholderID == "title" {
			t.Errorf("a title placeholder item stays on a layout without one: %+v", c)
		}
	}
}

// image_case: the slide's story fits the body frame of a 50/50 layout; the
// character estimate (40% of the frame's glyph capacity) must not refuse it.
func TestImageCaseBindsFiftyFiftyLayoutByMeasuredFrame(t *testing.T) {
	a := coverFixture()
	story := strings.Repeat("A sentence of the story that the designer's own copy might run to. ", 4)
	if len(story) < 240 {
		t.Fatalf("fixture story too short: %d", len(story))
	}
	input, result := compileOne(t, KindImageCase, map[string]any{
		"title": "About the University", "body": story, "layout": "Story 50/50",
		"image": map[string]any{"path": "x.png", "alt": "A photo"},
	})
	cat := KindLayoutCatalogFor(a)
	if BindKindLayoutsOn(result, input, cat, a) != 1 || input.Slides[0].LayoutID != "slideLayout4" {
		t.Fatalf("image_case not on the 50/50 layout: %q; %+v", input.Slides[0].LayoutID, result.Diagnostics)
	}
}

// A titled drawn slide binds a layout the author names that has a body but no
// title placeholder: the title becomes the headline text box (go-slide-creator-i2z5m).
func TestDrawnKindBindsBodyOnlyLayoutWithHeadline(t *testing.T) {
	a := coverFixture()
	a.Layouts = append(a.Layouts, types.LayoutMetadata{ID: "slideLayout6", Name: "Wide Body Only", Placeholders: []types.PlaceholderInfo{
		drawnBody("body", 1, drawnBox(450000, 1300000, 8200000, 3300000))}})
	input, result := compileOne(t, KindPillars, map[string]any{
		"title": "Three pillars carry the programme", "layout": "Wide Body Only",
		"pillars": []any{
			map[string]any{"title": "People", "body": []any{"Hire two leads"}},
			map[string]any{"title": "Platform", "body": []any{"One data layer"}},
			map[string]any{"title": "Places", "body": []any{"Three hubs"}},
		},
	})
	if BindNamedLayouts(result, input, a) != 1 || input.Slides[0].LayoutID != "slideLayout6" {
		t.Fatalf("pillars not on the body-only layout: %q; %+v", input.Slides[0].LayoutID, result.Diagnostics)
	}
	if got := input.Slides[0].Headline; got != "Three pillars carry the programme" {
		t.Errorf("headline = %q, want the slide title", got)
	}
	if !slideinfer.HeadlineLayout("slideLayout6", a.Layouts) || slideinfer.HeadlineLayout("slideLayout5", a.Layouts) {
		t.Error("HeadlineLayout must hold for the body-only layout and not for a titled one")
	}
}
