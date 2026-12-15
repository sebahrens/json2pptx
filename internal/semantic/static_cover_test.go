package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A title or closing slide that names a layout with no placeholders (a cover
// or "Thank you" art layout) writes into the layout's own text boxes: the
// title-like box gets the title and the next box the subtitle
// (go-slide-creator-tt9qx). Nothing is drawn over the artwork.
func TestTitleOnAZeroPlaceholderArtLayoutFillsItsStaticBoxes(t *testing.T) {
	a := artLayoutFixture()
	input, result := compileOne(t, KindTitle, map[string]any{"title": "Welcome aboard", "subtitle": "Built together", "layout": "Hub art"})
	if BindNamedLayouts(result, input, a) != 1 || input.Slides[0].LayoutID != "slideLayout7" {
		t.Fatalf("the art layout was refused: %+v", result.Diagnostics)
	}
	if got := contentText(&input.Slides[0], "idx:900"); got != "Welcome aboard" {
		t.Errorf("title-like box = %q, want the title", got)
	}
	if got := contentText(&input.Slides[0], "idx:901"); got != "Built together" {
		t.Errorf("next box = %q, want the subtitle", got)
	}
	for _, c := range input.Slides[0].Content {
		if c.PlaceholderID == "title" || c.PlaceholderID == "subtitle" {
			t.Errorf("content still addressed to the absent placeholder %q", c.PlaceholderID)
		}
	}
}

func TestClosingOnAZeroPlaceholderArtLayoutFillsTheTitleLikeBox(t *testing.T) {
	a := artLayoutFixture()
	input, result := compileOne(t, KindClosing, map[string]any{"title": "Thank you", "layout": "Hub art"})
	if BindNamedLayouts(result, input, a) != 1 {
		t.Fatalf("closing refused: %+v", result.Diagnostics)
	}
	if got := contentText(&input.Slides[0], "idx:900"); got != "Thank you" {
		t.Errorf("title-like box = %q, want Thank you", got)
	}
}

// A layout whose static text is all small labels has no box for a headline:
// the refusal says so.
func TestTitleOnALayoutWithoutATitleLikeBoxIsRefusedTruthfully(t *testing.T) {
	a := artLayoutFixture()
	a.Layouts[0].StaticText = a.Layouts[0].StaticText[1:]
	input, result := compileOne(t, KindTitle, map[string]any{"title": "Welcome aboard", "layout": "Hub art"})
	if BindNamedLayouts(result, input, a) != 0 {
		t.Fatalf("a layout with no headline box took a title")
	}
	var msg string
	for _, d := range result.Diagnostics {
		msg += d.Message
	}
	if !strings.Contains(msg, "no placeholders") {
		t.Errorf("reason = %q, want the truthful no-placeholder reason", msg)
	}
	_ = types.StaticRoleTitle
}
