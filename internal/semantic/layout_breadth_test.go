package semantic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/types"
)

func breadthDeck(t *testing.T, n int) (*deckinput.PresentationInput, *CompileResult) {
	t.Helper()
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}}
	for i := 0; i < n; i++ {
		spec.Slides = append(spec.Slides, SlideSpec{Kind: KindProcess, Body: map[string]any{
			"title": fmt.Sprintf("Stage %d moves the request along", i+1),
			"steps": []any{map[string]any{"label": "Request"}, map[string]any{"label": "Approve"}, map[string]any{"label": "Hire"}},
		}})
	}
	input, result, err := Compile(spec, CompileOptions{Strict: StrictnessOff, DefaultTemplate: "midnight-blue"})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return input, result
}

func breadthFindings(result *CompileResult) []diagnostics.Diagnostic {
	return findingsWithCode(result.Diagnostics, diagnostics.CodeSemanticLayoutBreadthNarrow)
}

// TestLayoutBreadthNamesUnusedLayoutsForANarrowDeck covers
// go-slide-creator-nkp17: a deck on one layout while the template offers
// several unused content layouts gets an info finding naming up to three
// slides, the layout each would take and the field to set.
func TestLayoutBreadthNamesUnusedLayoutsForANarrowDeck(t *testing.T) {
	a := implicitFixture()
	a.Layouts = append(a.Layouts,
		implicitLayout1("slideLayout10", "Title Only"),
		implicitLayout1("slideLayout11", "Title Only Brand"),
	)
	input, result := breadthDeck(t, 8)
	NoteNarrowLayoutBreadth(result, input, a)
	got := breadthFindings(result)
	if len(got) != 1 {
		t.Fatalf("want one %s, got %+v", diagnostics.CodeSemanticLayoutBreadthNarrow, result.Diagnostics)
	}
	d := got[0]
	if d.Severity != diagnostics.SeverityInfo {
		t.Errorf("severity = %v, want info", d.Severity)
	}
	if d.Details["field"] != "layout" {
		t.Errorf("details.field = %v, want layout", d.Details["field"])
	}
	slides, _ := d.Details["slides"].([]any)
	if len(slides) == 0 || len(slides) > 3 {
		t.Fatalf("details.slides = %v, want 1 to 3 named slides", d.Details["slides"])
	}
	first, _ := slides[0].(map[string]any)
	if first["path"] != "/slides/0" || first["layout"] == "" || first["field"] != "/slides/0/layout" {
		t.Errorf("first named slide = %v", first)
	}
}

// A deck that already uses three layouts, a short deck and a template with
// few unused layouts are left alone.
func TestLayoutBreadthStaysQuietWhenThereIsNothingToSay(t *testing.T) {
	a := implicitFixture()
	a.Layouts = append(a.Layouts, implicitLayout1("slideLayout10", "Title Only"))

	input, result := breadthDeck(t, 8)
	for i := range input.Slides {
		input.Slides[i].LayoutID = []string{"slideLayout2", "slideLayout3", "slideLayout4"}[i%3]
	}
	NoteNarrowLayoutBreadth(result, input, a)
	if got := breadthFindings(result); len(got) != 0 {
		t.Errorf("a deck on three layouts drew %+v", got)
	}

	input, result = breadthDeck(t, 4)
	NoteNarrowLayoutBreadth(result, input, a)
	if got := breadthFindings(result); len(got) != 0 {
		t.Errorf("a four-slide deck drew %+v", got)
	}

	few := &types.TemplateAnalysis{Layouts: a.Layouts[:2]}
	input, result = breadthDeck(t, 8)
	NoteNarrowLayoutBreadth(result, input, few)
	if got := breadthFindings(result); len(got) != 0 {
		t.Errorf("a template with %d unused content layouts drew %+v", len(few.Layouts), got)
	}
}

// A layout on a picture or gradient page is not offered (go-slide-creator-1mvzr):
// its contrast cannot be checked, and a deck that moved onto it was told to go
// where the template has artwork. The finding also says the named slide could
// use the layout, not that it sits there.
func TestLayoutBreadthDoesNotOfferPictureBackgroundLayouts(t *testing.T) {
	a := implicitFixture()
	plain := implicitLayout1("slideLayout10", "Title Only")
	photo := implicitLayout1("slideLayout11", "Title Only Photo")
	photo.BackgroundUnknown = true
	busy := implicitLayout1("slideLayout12", "Title Only Busy")
	busy.BusyBackground = true
	a.Layouts = append(a.Layouts, plain, implicitLayout1("slideLayout13", "Title Only Two"), implicitLayout1("slideLayout14", "Title Only Three"), photo, busy)
	input, result := breadthDeck(t, 8)
	NoteNarrowLayoutBreadth(result, input, a)
	if len(breadthFindings(result)) != 1 {
		t.Fatalf("want the finding on the plain layouts, got %+v", result.Diagnostics)
	}
	for _, d := range breadthFindings(result) {
		for _, bad := range []string{"Photo", "Busy"} {
			if strings.Contains(d.Message, bad) {
				t.Errorf("finding offers the %s layout: %s", bad, d.Message)
			}
		}
		if !strings.Contains(d.Message, "could use") {
			t.Errorf("finding reads as a placement, not a proposal: %s", d.Message)
		}
	}
}
