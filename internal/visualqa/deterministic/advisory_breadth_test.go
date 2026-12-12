package deterministic

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// go-slide-creator-fabz4: info-severity advisories on most slides must not
// fail max_problem_slides_pct — a 28-slide deck read as "57% problem slides"
// on alt-text, accent and duplicate-title advice alone.
func TestAdvisoryFindingsDoNotCountTowardProblemShare(t *testing.T) {
	advisory := []string{
		patterns.ErrCodeMissingAltText, patterns.ErrCodeAccentOverload, patterns.ErrCodeDuplicateTitle,
		patterns.ErrCodeDeckMonotony, patterns.ErrCodeTableFontScaled, patterns.ErrCodeChartShapeInferred,
		patterns.ErrCodeTitleTooLong, patterns.ErrCodeSparsePlaceholder,
	}
	var findings []patterns.FitFinding
	for i, code := range advisory {
		findings = append(findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{Path: fmt.Sprintf("/slides/%d", i), Code: code},
			Action:          "review",
		})
	}
	ds := ScoreFromFindings(findings, 10)
	if ds.Summary.ProblemSlidesCount != 0 {
		t.Errorf("problem slides = %d, want 0 for advisory-only findings", ds.Summary.ProblemSlidesCount)
	}
	// A substantive review still counts.
	findings = append(findings, patterns.FitFinding{
		ValidationError: patterns.ValidationError{Path: "/slides/9", Code: patterns.ErrCodeMissingTitle},
		Action:          "review",
	})
	if ds := ScoreFromFindings(findings, 10); ds.Summary.ProblemSlidesCount != 1 {
		t.Errorf("problem slides = %d, want 1 (MISSING_TITLE still counts)", ds.Summary.ProblemSlidesCount)
	}
}

// go-slide-creator-wwmod: with sparse blocks composed by the placement policy
// (go-slide-creator-yhzxt), content left in one half of a slide is a
// composition fault, and a deck where it is widespread fails the gate's
// problem-slide share, not only its score floor.
func TestWhitespaceImbalanceCountsTowardProblemShare(t *testing.T) {
	var findings []patterns.FitFinding
	for i, code := range []string{
		patterns.ErrCodeVerticalImbalance, patterns.ErrCodeHorizontalImbalance, patterns.ErrCodeVerticalImbalance,
		patterns.ErrCodeTextWrapsNarrow, patterns.ErrCodeSiblingSizeMismatch,
	} {
		// A vertical imbalance that names an applicable edit counts; one that
		// offers none does not (TestUnfixableImbalanceDoesNotCountAgainstTheGate).
		findings = append(findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{Path: fmt.Sprintf("/slides/%d", i), Code: code, Fix: &patterns.FixSuggestion{Kind: "set_vertical_align"}},
			Action:          "review",
		})
	}
	ds := ScoreFromFindings(findings, 10)
	if ds.Summary.ProblemSlidesCount != 5 {
		t.Errorf("problem slides = %d, want 5: every composition fault counts toward the share", ds.Summary.ProblemSlidesCount)
	}
	for _, code := range []string{patterns.ErrCodeVerticalImbalance, patterns.ErrCodeHorizontalImbalance} {
		if breadthExemptCodes[code] {
			t.Errorf("%s is exempt from the problem-slide share", code)
		}
	}
}

// go-slide-creator-a527w: a VERTICAL_IMBALANCE whose only remedy is advisory
// gives the agent nothing to apply, so it neither costs 25 points nor makes
// its slide a problem slide; the same finding with an executable fix does.
func TestUnfixableImbalanceDoesNotCountAgainstTheGate(t *testing.T) {
	imbalance := func(fix *patterns.FixSuggestion) []patterns.FitFinding {
		return []patterns.FitFinding{{
			ValidationError: patterns.ValidationError{Path: "/slides/0", Code: patterns.ErrCodeVerticalImbalance, Fix: fix},
			Action:          "review",
		}}
	}
	advisory := ScoreFromFindings(imbalance(&patterns.FixSuggestion{Kind: "add_detail_or_resize"}), 1)
	if advisory.Summary.ProblemSlidesCount != 0 {
		t.Errorf("advisory-only imbalance counted as a problem slide")
	}
	fixable := ScoreFromFindings(imbalance(&patterns.FixSuggestion{Kind: "set_vertical_align"}), 1)
	if fixable.Summary.ProblemSlidesCount != 1 {
		t.Errorf("fixable imbalance must count toward the share")
	}
	if findingWeight(imbalance(&patterns.FixSuggestion{Kind: "add_detail_or_resize"})[0]) >= CompositionFaultWeight[patterns.ErrCodeVerticalImbalance] {
		t.Errorf("advisory-only imbalance still weighs the composition-fault 25")
	}
}
