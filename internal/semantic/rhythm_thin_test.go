package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func thinPillars(title string, bodyWords int) SlideSpec {
	return SlideSpec{Kind: KindPillars, Body: map[string]any{
		"title": title,
		"pillars": []any{
			map[string]any{"title": "One", "body": []any{strings.Repeat("word ", bodyWords)}},
			map[string]any{"title": "Two", "body": []any{"short"}},
			map[string]any{"title": "Three", "body": []any{"short"}},
		},
	}}
}

// nbnb0: adjacent thin slides that make one idea are named, as a warning that
// never blocks.
func TestThinSlidesAdjacentOneIdeaNamed(t *testing.T) {
	code := string(diagnostics.CodeSemanticRhythmThinSlides)
	spec := &DeckSpec{Slides: []SlideSpec{
		thinPillars("Purpose and values fit together", 8),
		thinPillars("Four values guide our purpose", 8),
	}}
	var got *RhythmWarning
	ws := Normalize(spec).RhythmWarnings()
	for i := range ws {
		if ws[i].Code == code {
			got = &ws[i]
		}
	}
	if got == nil {
		t.Fatalf("expected %s, got %+v", code, ws)
	}
	if len(got.Run) != 2 || got.Run[0] != "slides[0]" || got.Run[1] != "slides[1]" {
		t.Errorf("run = %v, want both slides named", got.Run)
	}
	if !strings.Contains(got.Message, "regions") {
		t.Errorf("message does not suggest a merge: %q", got.Message)
	}
	// It is advisory: promoted only by strictness, blocking nothing by default.
	for _, d := range rhythmDiagnostics(Normalize(spec), StrictnessWarn) {
		if d.Code == diagnostics.CodeSemanticRhythmThinSlides && d.Severity == diagnostics.SeverityError {
			t.Errorf("thin-slide advice must not block at the default strictness: %+v", d)
		}
	}
}

// nbnb0: a full slide, a lone thin slide, unrelated thin slides, and exhibits
// do not trigger it.
func TestThinSlidesQuietCases(t *testing.T) {
	code := string(diagnostics.CodeSemanticRhythmThinSlides)
	cases := map[string]*DeckSpec{
		"one thin slide": {Slides: []SlideSpec{thinPillars("Purpose and values", 8), thinPillars("Pipeline coverage", 60)}},
		"full slides":    {Slides: []SlideSpec{thinPillars("Purpose and values", 60), thinPillars("Purpose and values again", 60)}},
		"unrelated":      {Slides: []SlideSpec{thinPillars("Hiring plan", 8), {Kind: KindCycle, Body: map[string]any{"title": "Release loop", "phases": []any{"a", "b", "c"}}}}},
		"kpi strips":     {Slides: []SlideSpec{titledKPI("Savings by lever"), titledKPI("Savings by region")}},
	}
	for name, spec := range cases {
		if ws := Normalize(spec).RhythmWarnings(); rhythmCodes(ws)[code] {
			t.Errorf("%s: unexpected %s: %+v", name, code, ws)
		}
	}
}
