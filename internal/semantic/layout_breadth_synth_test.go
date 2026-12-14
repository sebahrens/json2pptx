package semantic

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

func namedBreadthLayouts(result *CompileResult) []string {
	var names []string
	for _, d := range breadthFindings(result) {
		slides, _ := d.Details["slides"].([]any)
		for _, s := range slides {
			m, _ := s.(map[string]any)
			names = append(names, fmt.Sprint(m["layout"]))
		}
	}
	return names
}

// go-slide-creator-wn006: the finding names only the template's own layouts. A
// layout the engine drew because the file lacked it (Blank + Title) is not one
// the finding counts, and following it dropped the slide's content.
func TestLayoutBreadthNeverProposesASynthesisedLayout(t *testing.T) {
	a := drawnFixture()
	synth := titleOnlyLayout("slideLayout20", "Blank + Title")
	synth.Synthesized = true
	a.Layouts = append(a.Layouts[:len(a.Layouts)-1], synth, titleOnlyLayout("slideLayout10", "Title Only"))
	onLightGround(a)
	input, result := breadthDeck(t, 8)
	slidesOn(input, "slideLayout10")
	NoteNarrowLayoutBreadth(result, input, a)
	if len(breadthFindings(result)) != 1 {
		t.Fatalf("want the finding on a template with native title-only layouts, got %+v", result.Diagnostics)
	}
	for _, name := range namedBreadthLayouts(result) {
		if name == "Blank + Title" {
			t.Errorf("proposed the synthesised layout: %v", namedBreadthLayouts(result))
		}
	}

	// Only a synthesised title-only layout on offer: nothing to name, so the
	// finding is not raised.
	only := implicitFixture()
	only.Layouts = append(only.Layouts, synth)
	input, result = breadthDeck(t, 8)
	NoteNarrowLayoutBreadth(result, input, only)
	if got := breadthFindings(result); len(got) != 0 {
		t.Errorf("a synthesised layout was the only proposal and the finding fired: %+v", got)
	}
}

// A slide whose text sits in placeholders or slots is never sent to a layout
// with a title and nothing else.
func TestLayoutBreadthKeepsBodySlidesOffTitleOnlyLayouts(t *testing.T) {
	a := implicitFixture()
	a.Layouts = append(a.Layouts,
		implicitLayout1("slideLayout10", "Title Only"),
		implicitLayout1("slideLayout11", "Title Only Brand"),
	)
	input, result := breadthDeck(t, 8)
	for i := range input.Slides {
		input.Slides[i].Pattern = nil
		input.Slides[i].Content = []deckinput.ContentInput{
			{PlaceholderID: "title", Type: "text"},
			{PlaceholderID: "body", Type: "text"},
		}
	}
	NoteNarrowLayoutBreadth(result, input, a)
	for _, name := range namedBreadthLayouts(result) {
		if name == "Title Only" || name == "Title Only Brand" {
			t.Errorf("a slide with body content was sent to title-only layout %q", name)
		}
	}
}
