package deterministic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

func fitFinding(code, action, fixKind string) patterns.FitFinding {
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{Code: code, Fix: &patterns.FixSuggestion{Kind: fixKind}},
		Action:          action,
	}
}

// An advisory about empty space and an infos about the engine's own choice
// must not lower the score: the author can only fix them by inventing content
// or not at all (go-slide-creator-rvdsy).
func TestFindingWeight_AirinessAdvisoryAndEngineChoiceCostNothing(t *testing.T) {
	cases := []struct {
		f    patterns.FitFinding
		want int
	}{
		{fitFinding(patterns.ErrCodeSlideUnderused, "review", "add_detail_or_resize"), 0},
		{fitFinding(patterns.ErrCodeSparseFill, "review", "add_detail_or_resize"), 0},
		{fitFinding("layout_synthesized", "review", "review_layout"), 0},
		{fitFinding(patterns.ErrCodeSlideUnderused, "review", "set_vertical_align"), SeverityWeight["review"]},
		{fitFinding(patterns.ErrCodeBodyTooLong, "review", "reduce_text"), substantiveReviewWeight[patterns.ErrCodeBodyTooLong]},
	}
	for _, c := range cases {
		if got := findingWeight(c.f); got != c.want {
			t.Errorf("%s fix=%s: weight %d, want %d", c.f.Code, c.f.Fix.Kind, got, c.want)
		}
	}
}
