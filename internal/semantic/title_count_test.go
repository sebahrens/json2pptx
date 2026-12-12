package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func titleCountFindings(slide SlideSpec, strict Strictness) []diagnostics.Diagnostic {
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{slide}}
	var out []diagnostics.Diagnostic
	for _, d := range Validate(spec, strict) {
		if d.Code == string(diagnostics.CodeSemanticTitleCount) {
			out = append(out, d)
		}
	}
	return out
}

func items(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = map[string]any{"label": "item", "text": "item"}
	}
	return out
}

func TestTitleCountMismatchIsReported(t *testing.T) {
	for _, tc := range []struct {
		name, title string
		field       string
		n, have     int
	}{
		{"word", "Three decisions over three actions", "decisions", 3, 1},
		{"numeral", "5 decisions need a yes today", "decisions", 5, 1},
		{"modifier between", "Three open decisions for the board", "decisions", 3, 1},
		{"compound key", "Two parallel tracks run together", "parallel_tracks", 2, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"title": tc.title, "actions": items(3), "decisions": items(1), "parallel_tracks": items(3)}
			for _, strict := range []Strictness{StrictnessWarn, StrictnessStrict} {
				ds := titleCountFindings(SlideSpec{Kind: KindNextSteps, Body: body}, strict)
				if len(ds) != 1 {
					t.Fatalf("strict=%v: want one finding, got %+v", strict, ds)
				}
				d := ds[0]
				if d.Severity != diagnostics.SeverityInfo || d.Details["field"] != tc.field || d.Details["title_count"] != tc.n || d.Details["items"] != tc.have {
					t.Errorf("strict=%v: %+v", strict, d)
				}
				if d.Path == "" {
					t.Error("finding carries no path")
				}
			}
		})
	}
}

func TestTitleCountAgreesOrNamesNothing(t *testing.T) {
	for _, tc := range []struct{ name, title string }{
		{"matching count", "Three actions start the pilot this month"},
		{"matching numeral", "3 actions start the pilot this month"},
		{"subset with of", "Three of the actions are late"},
		{"top n", "The top two actions decide the pilot"},
		{"ordinal name", "Phase 2 actions start in March"},
		{"percentage", "40% of actions slipped"},
		{"currency", "EUR 3 actions are funded"},
		{"no list named", "Three reasons the pilot works"},
		{"no count", "Actions start the pilot this month"},
		{"year", "In 2026 the actions start"},
		{"one is an idiom", "One common action ties the pilot together"},
		{"count ends its clause", "Two sponsors, actions follow"},
		{"count beyond the stem window", "Three plans will be reviewed before the first of the actions starts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slide := SlideSpec{Kind: KindNextSteps, Body: map[string]any{"title": tc.title, "actions": items(3)}}
			if ds := titleCountFindings(slide, StrictnessStrict); len(ds) != 0 {
				t.Errorf("%q: %+v", tc.title, ds)
			}
		})
	}
	// A list the slide does not carry, or an empty one, cannot contradict.
	for _, body := range []map[string]any{
		{"title": "Three decisions"},
		{"title": "Three decisions", "decisions": []any{}},
	} {
		if ds := titleCountFindings(SlideSpec{Kind: KindNextSteps, Body: body}, StrictnessStrict); len(ds) != 0 {
			t.Errorf("%v: %+v", body, ds)
		}
	}
}

func TestTitleCountIsOffWhenAdvisoriesAre(t *testing.T) {
	slide := SlideSpec{Kind: KindNextSteps, Body: map[string]any{"title": "Three decisions", "decisions": items(1), "actions": items(2)}}
	if ds := titleCountFindings(slide, StrictnessOff); len(ds) != 0 {
		t.Errorf("reported with advisories off: %+v", ds)
	}
}
