package deterministic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// go-slide-creator-m8tc8: one advisory on the only slide of a deck does not
// fail the score floor; the same slide with a blocking finding still does.
func TestGateOneAdvisoryOnOneSlideDoesNotBlock(t *testing.T) {
	advisory := patterns.FitFinding{
		ValidationError: patterns.ValidationError{Path: "/slides/0", Code: patterns.ErrCodeSiblingSizeMismatch},
		Action:          "review",
	}
	ds := ScoreFromFindings([]patterns.FitFinding{advisory}, 1)
	if ds.OverallScore >= DefaultQualityGateMinScore {
		t.Fatalf("setup: score %d does not trip the floor", ds.OverallScore)
	}
	if gate := EvaluateQualityGate(ds, []patterns.FitFinding{advisory}, DefaultQualityGateCriteria()); !gate.Passed {
		t.Errorf("one advisory on a one-slide deck failed the gate: %v", gate.Reasons)
	}

	blocker := patterns.FitFinding{
		ValidationError: patterns.ValidationError{Path: "/slides/0", Code: patterns.ErrCodeFitOverflow},
		Action:          "refuse",
	}
	both := []patterns.FitFinding{advisory, blocker}
	if gate := EvaluateQualityGate(ScoreFromFindings(both, 1), both, DefaultQualityGateCriteria()); gate.Passed {
		t.Error("a blocking finding must still fail the gate")
	}
}
