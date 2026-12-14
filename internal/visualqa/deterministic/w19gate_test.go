package deterministic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

func reviewAt(slide int, code string) patterns.FitFinding {
	return patterns.FitFinding{ValidationError: patterns.ValidationError{Path: fmt.Sprintf("/slides/%d", slide), Code: code}, Action: "review"}
}

// go-slide-creator-gpsyz: type-scale and title-shape advice never makes a
// slide a problem slide, and a short deck needs a count as well as a share.
func TestAdviceDoesNotCountAsProblemSlides(t *testing.T) {
	var fs []patterns.FitFinding
	for i := 0; i < 6; i++ {
		fs = append(fs, reviewAt(i, patterns.ErrCodeTypeHierarchyFlat), reviewAt(i, patterns.ErrCodeTitleOrphan), reviewAt(i, patterns.ErrCodeSlideUnderused))
	}
	ds := ScoreFromFindings(fs, 9)
	if ds.Summary.ProblemSlidesCount != 0 {
		t.Fatalf("problem slides = %d, want 0", ds.Summary.ProblemSlidesCount)
	}
}

func TestBodyTooLongFixNamesTheAmountOver(t *testing.T) {
	f := ScoreFinding{Code: patterns.ErrCodeBodyTooLong, Fix: &patterns.FixSuggestion{Kind: "reduce_text", Params: map[string]any{"current_words": 140, "max_words": 100}}}
	if got := LossFixText(f); !strings.Contains(got, "cut 40 words") {
		t.Errorf("LossFixText = %q, want an instance-specific remedy naming 40 words", got)
	}
	g := ScoreFinding{Code: patterns.ErrCodeBodyTooLong, Message: "pillars cells need 392pt, content area holds 311pt"}
	if got := LossFixText(g); got != g.Message {
		t.Errorf("LossFixText = %q, want the finding's own message", got)
	}
}

func TestShortDeckShareNeedsFiveProblemSlides(t *testing.T) {
	deck := func(n int) *QualityGate {
		var fs []patterns.FitFinding
		for i := 0; i < n; i++ {
			fs = append(fs, reviewAt(i, patterns.ErrCodeExhibitFloating))
		}
		ds := ScoreFromFindings(fs, 9)
		return EvaluateQualityGate(ds, fs, QualityGateCriteria{MinScore: 0, MaxProblemSlidesPct: 40})
	}
	if g := deck(4); !g.Passed {
		t.Errorf("4 of 9 slides failed the share: %v", g.Reasons)
	}
	if g := deck(5); g.Passed {
		t.Errorf("5 of 9 slides passed the share")
	}
}
