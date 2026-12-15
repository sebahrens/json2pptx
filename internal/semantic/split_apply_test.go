package semantic

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// The split the compiler can apply without losing anything is applied, and
// reported as an info finding that says how to opt out
// (go-slide-creator-gh5tj).

const splitProse = "Harbour loses a third more than the peer median, and the gap has widened every year since 2023 because of control gaps. " +
	"The shortfall comes from three places: self-assessed controls that nobody tests, incident reporting that stops at the business unit, and an owner list that no one has reconciled since the last reorganisation. " +
	"Closing the first two would recover most of the gap within a year."

func splitTable(overlay map[string]any) SlideSpec {
	body := map[string]any{
		"title":    "Peer comparison",
		"headers":  []any{"Bank", "Losses"},
		"rows":     []any{[]any{"Harbour", "11.2"}, []any{"Peer", "8.4"}},
		"takeaway": splitProse,
		"notes":    "Say the gap first.",
	}
	for k, v := range overlay {
		body[k] = v
	}
	return SlideSpec{Kind: KindTable, Body: body}
}

func splitKPIs(overlay map[string]any) SlideSpec {
	body := map[string]any{
		"title": "Q4 at a glance",
		"kpis":  []any{map[string]any{"value": "$48M", "label": "Annual revenue", "delta": "+41%"}},
		"takeaway": "Revenue grew 41% to $48M against a 30% plan, driven by enterprise bookings and the EMEA launch in Q3. " +
			"Net retention held at 118% and the pipeline for Q1 is already 2.4 times the target, so the plan for next year is a conservative one. " +
			"The one soft spot is the mid-market segment, where win rates fell for the second quarter running.",
	}
	for k, v := range overlay {
		body[k] = v
	}
	return SlideSpec{Kind: KindKPISnapshot, Body: body}
}

func appliedNotes(ds []diagnostics.Diagnostic) []diagnostics.Diagnostic {
	var out []diagnostics.Diagnostic
	for _, d := range ds {
		if d.Code == string(diagnostics.CodeSemanticSplitAvailable) && d.Details["applied"] == true {
			out = append(out, d)
		}
	}
	return out
}

func TestSplitIsAppliedAtCompile(t *testing.T) {
	for _, slide := range []SlideSpec{splitTable(nil), splitKPIs(nil)} {
		spec := &DeckSpec{Meta: DeckMeta{Title: "Deck", Template: "midnight-blue"}, Slides: []SlideSpec{slide}}
		before := reflect.ValueOf(slide.Body).Len()
		input, result, err := Compile(spec, CompileOptions{})
		if err != nil {
			t.Fatalf("%s: compile: %v", slide.Kind, err)
		}
		if got := input.Slides[0].SemanticKind; got != string(KindRegions) {
			t.Errorf("%s: compiled as %q, want the regions slide the split offers", slide.Kind, got)
		}
		if input.Slides[0].Takeaway != "" {
			t.Errorf("%s: the takeaway moved into the text region and must not repeat as a band: %q", slide.Kind, input.Slides[0].Takeaway)
		}
		notes := appliedNotes(result.Diagnostics)
		if len(notes) != 1 || notes[0].Severity != diagnostics.SeverityInfo || notes[0].Path != "slides[0]" {
			t.Fatalf("%s: applied notes = %+v, want one info at slides[0]", slide.Kind, notes)
		}
		if !strings.Contains(notes[0].Message, `takeaway_placement to "band"`) {
			t.Errorf("%s: the note does not say how to opt out: %s", slide.Kind, notes[0].Message)
		}
		if reflect.ValueOf(spec.Slides[0].Body).Len() != before || spec.Slides[0].Kind != slide.Kind {
			t.Errorf("%s: the author's spec was modified", slide.Kind)
		}
	}
	// What the author wrote besides the exhibit travels with it.
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck", Template: "midnight-blue"}, Slides: []SlideSpec{splitTable(map[string]any{"id": "peers", "source": "Board pack"})}}
	input, _, err := Compile(spec, CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(input.Slides[0].SpeakerNotes, "Say the gap first.") {
		t.Errorf("speaker notes lost: %q", input.Slides[0].SpeakerNotes)
	}
}

func TestSplitIsNotAppliedWhenItWouldLoseOrSqueeze(t *testing.T) {
	wide := splitTable(map[string]any{"headers": []any{"A", "B", "C", "D", "E"}, "rows": []any{[]any{"1", "2", "3", "4", "5"}}})
	longCell := splitTable(map[string]any{"rows": []any{[]any{"Harbour", strings.Repeat("a very long cell ", 4)}}})
	extra := splitTable(map[string]any{"highlight_rows": []any{0}})
	for name, slide := range map[string]SlideSpec{
		"a table over 4 columns":       wide,
		"a table with a long cell":     longCell,
		"a field the split would drop": extra,
		"band opt-out":                 splitTable(map[string]any{"takeaway_placement": "band"}),
		"beside asked for":             splitKPIs(map[string]any{"takeaway_placement": "beside"}),
		"a one-line takeaway":          splitKPIs(map[string]any{"takeaway": "Revenue beat plan."}),
	} {
		got := autoSplitFor(slide)
		if got != nil {
			t.Errorf("%s: the split was applied", name)
		}
	}
	// A chart_insight is already an exhibit beside a panel; a split that merges
	// two slides is a suggestion: neither is applied.
	if notes := appliedNotes(Validate(&DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{lossChart(), lossExplained()}}, StrictnessWarn)); len(notes) != 0 {
		t.Errorf("a merging split was applied: %+v", notes)
	}
}

// Validate reports the split as drawn, and Compile does not report it twice.
func TestSplitNoteIsReportedOnceAndByValidateToo(t *testing.T) {
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck", Template: "midnight-blue"}, Slides: []SlideSpec{splitTable(nil)}}
	if n := len(appliedNotes(Validate(spec, StrictnessWarn))); n != 1 {
		t.Errorf("validate reported %d applied splits, want 1", n)
	}
	_, result, err := Compile(spec, CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(appliedNotes(result.Diagnostics)); n != 1 {
		t.Errorf("compile reported %d applied splits, want 1", n)
	}
	if n := len(appliedNotes(Validate(spec, StrictnessOff))); n != 0 {
		t.Errorf("strictness off reported %d applied splits", n)
	}
}
