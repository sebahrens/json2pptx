package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// A responsibility matrix with a gap is a finding about the organisation:
// no accountable party, a combined R/A cell and a blank cell all compile, the
// gap is a warning and no owner is invented (go-slide-creator-dr0vw).
func TestRACIToleratesGapsAndWarnsOnMissingAccountable(t *testing.T) {
	body := map[string]any{
		"title": "Two of three risk activities have no accountable party",
		"roles": []any{"Board", "CRO", "Divisions"},
		"activities": []any{
			map[string]any{"activity": "Set appetite", "scores": []any{"A", "R", "C"}},
			map[string]any{"activity": "Monitor limits", "scores": []any{"I", "R/A", ""}},
			map[string]any{"activity": "Escalate breaches", "scores": []any{"I", "R", "C"}},
		},
	}
	spec := &DeckSpec{Meta: DeckMeta{Title: "Risk"}, Slides: []SlideSpec{{Kind: KindRACI, Body: body}}}
	ds := Validate(spec, StrictnessWarn)
	var warned bool
	for _, d := range ds {
		if d.Severity == diagnostics.SeverityError {
			t.Fatalf("unexpected error: %+v", d)
		}
		if strings.HasSuffix(d.Path, "activities[2].scores") && d.Severity == diagnostics.SeverityWarning {
			warned = true
		}
		if strings.Contains(d.Path, "activities[0]") || strings.Contains(d.Path, "activities[1]") {
			t.Fatalf("warned on a row with an accountable party: %+v", d)
		}
	}
	if !warned {
		t.Fatalf("no warning for the row without an accountable party: %+v", ds)
	}
	if _, res, err := Compile(spec, CompileOptions{}); err != nil {
		t.Fatalf("compile: %v %+v", err, res.Diagnostics)
	}
	// Two accountable parties in one row is still a spec error.
	body["activities"] = []any{
		map[string]any{"activity": "a", "scores": []any{"A", "R/A", "C"}},
		map[string]any{"activity": "b", "scores": []any{"A", "R", "C"}},
		map[string]any{"activity": "c", "scores": []any{"A", "R", "C"}},
	}
	var hard bool
	for _, d := range Validate(spec, StrictnessWarn) {
		hard = hard || d.Severity == diagnostics.SeverityError
	}
	if !hard {
		t.Fatal("two accountable parties in one row must stay an error")
	}
}
