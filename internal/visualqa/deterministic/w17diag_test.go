package deterministic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// Engine notes (a synthesized layout, a remapped placeholder, an autofixed
// contrast, a grid alignment note) and the bounding-artwork flag of a busy
// layout are information: they never lower the score or fail the gate. A
// measured crossing of drawn content over artwork still costs its 25 points.
func TestInfosAndBoundingBoxFlagsCostNothing(t *testing.T) {
	var findings []patterns.FitFinding
	for _, code := range []string{"layout_synthesized", "placeholder_remapped", "contrast_autofixed", "contrast_predicted", "grid_violation"} {
		for _, action := range []string{"info", "review"} {
			findings = append(findings, patterns.FitFinding{
				ValidationError: patterns.ValidationError{Path: "/slides/0", Code: code},
				Action:          action,
			})
		}
	}
	findings = append(findings, patterns.ContentOverBusyBackground("/slides", 1, "Photo"), patterns.ContentOnScrim("/slides", 1, "Photo"))
	ds := ScoreFromFindings(findings, 3)
	if ds.OverallScore != 100 {
		t.Fatalf("score %d with only informational findings, want 100", ds.OverallScore)
	}
	for _, f := range findings {
		if w := findingWeight(f); w != 0 {
			t.Errorf("%s (%s) costs %d, want 0", f.Code, f.Action, w)
		}
	}
	if gate := EvaluateQualityGate(ds, findings, DefaultQualityGateCriteria()); !gate.Passed {
		t.Errorf("gate failed on informational findings: %v", gate.Reasons)
	}

	crossing := patterns.ContentOverChrome("/slides/0", 1, `shape "Foundation row"`, `artwork "Logo tab"`, 0.7, 88)
	if w := findingWeight(crossing); w != CompositionFaultWeight[patterns.ErrCodeContentOverChrome] {
		t.Errorf("measured crossing costs %d, want %d", w, CompositionFaultWeight[patterns.ErrCodeContentOverChrome])
	}
}

// A score below the floor names its three costliest findings, each with the
// fix, and the remedy is never cut.
func TestScoreReasonNamesCostliestFindingsWithTheirFix(t *testing.T) {
	var findings []patterns.FitFinding
	for i := 0; i < 4; i++ {
		f := patterns.ContentOverChrome("/slides/"+string(rune('0'+i)), i+1, `shape "Row"`, `artwork "Logo tab"`, 0.7, 88)
		findings = append(findings, f)
	}
	ds := ScoreFromFindings(findings, 4)
	gate := EvaluateQualityGate(ds, findings, DefaultQualityGateCriteria())
	if gate.Passed || len(gate.Reasons) == 0 {
		t.Fatalf("gate passed: score %d", ds.OverallScore)
	}
	reason := gate.Reasons[0]
	for _, want := range []string{"lost on:", "CONTENT_OVER_CHROME -25", "cap the pattern at max_height_pct 88"} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason %q lacks %q", reason, want)
		}
	}
	if strings.Contains(reason, "…") {
		t.Errorf("reason cut with an ellipsis: %q", reason)
	}
	if got := strings.Count(reason, "CONTENT_OVER_CHROME -25"); got != 3 {
		t.Errorf("reason names %d findings, want the 3 costliest: %q", got, reason)
	}
}
