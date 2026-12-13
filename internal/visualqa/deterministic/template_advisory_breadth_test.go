package deterministic

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// go-slide-creator-2rlkw: what the engine decided about the template
// (a synthesized layout, a template body size normalised to the density
// target) is not a defect of the slide, so it must not make the slide a
// problem slide or cost points.
func TestTemplateAdvisoriesDoNotMakeProblemSlides(t *testing.T) {
	var findings []patterns.FitFinding
	for i := 0; i < 10; i++ {
		findings = append(findings,
			patterns.FitFinding{
				ValidationError: patterns.ValidationError{Path: fmt.Sprintf("/slides/%d", i), Code: "layout_synthesized"},
				Action:          "review",
			},
			patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path: fmt.Sprintf("/slides/%d", i), Code: patterns.ErrCodeTextSizeOffTarget,
					Message: "template body size 24.0pt normalised to 18.0pt for content density",
				},
				Action: "info",
			})
	}
	ds := ScoreFromFindings(findings, 10)
	if ds.Summary.ProblemSlidesCount != 0 {
		t.Errorf("problem slides = %d, want 0", ds.Summary.ProblemSlidesCount)
	}
	if ds.OverallScore != 100 {
		t.Errorf("overall score = %d, want 100", ds.OverallScore)
	}
}
