package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// A next_steps slide that degraded to a bullet list still states the next
// steps: the closer is not "without next steps" (go-slide-creator-0cnjg).
func TestClosingWithoutNextStepsCountsADegradedNextStepsSlide(t *testing.T) {
	titled := func(title string) deckinput.SlideInput {
		return deckinput.SlideInput{SlideType: "content", Content: []deckinput.ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title}}}
	}
	count := func(kind string) int {
		steps := titled("What we need from you")
		steps.SemanticKind = kind
		in := &deckinput.PresentationInput{Slides: []deckinput.SlideInput{titled("Cover"), steps, titled("Thank you")}}
		n := 0
		for _, f := range CollectStorylineFindings(in) {
			if f.Code == patterns.ErrCodeClosingWithoutNextSteps {
				n++
			}
		}
		return n
	}
	if got := count("analysis"); got != 1 {
		t.Fatalf("control: a closer with no next steps must be flagged, got %d", got)
	}
	if got := count("next_steps"); got != 0 {
		t.Errorf("a degraded next_steps slide still counts as next steps, got %d findings", got)
	}
}
