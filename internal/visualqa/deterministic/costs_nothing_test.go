package deterministic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

func fitFinding(code, fixKind string) patterns.FitFinding {
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{Code: code, Fix: &patterns.FixSuggestion{Kind: fixKind}},
		Action:          "review",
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
		{fitFinding(patterns.ErrCodeSlideUnderused, "add_detail_or_resize"), 0},
		{fitFinding(patterns.ErrCodeSparseFill, "add_detail_or_resize"), 0},
		{fitFinding("layout_synthesized", "review_layout"), 0},
		{fitFinding(patterns.ErrCodeSlideUnderused, "set_vertical_align"), SeverityWeight["review"]},
		{fitFinding(patterns.ErrCodeBodyTooLong, "reduce_text"), substantiveReviewWeight[patterns.ErrCodeBodyTooLong]},
	}
	for _, c := range cases {
		if got := findingWeight(c.f); got != c.want {
			t.Errorf("%s fix=%s: weight %d, want %d", c.f.Code, c.f.Fix.Kind, got, c.want)
		}
	}
}
