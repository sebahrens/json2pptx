package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// A slide the renderer added for a table's rows is a page of one exhibit: it
// is not a duplicate title and not a topic title of its own, and its short
// last page is one finding, not three (go-slide-creator-d3o31).
func TestEngineContinuationSlideIsOneExhibit(t *testing.T) {
	cont := deckinput.SlideInput{Origin: &deckinput.SlideOrigin{Generated: true, Continuation: true}}
	if !IsSplitContinuation(cont) || SlideQualifiesForDuplicateTitleCheck(cont) {
		t.Fatalf("an engine continuation slide must be exempt from the title checks")
	}
	if IsSplitContinuation(deckinput.SlideInput{}) {
		t.Fatalf("an authored slide is not a continuation")
	}

	in := []patterns.FitFinding{
		{ValidationError: patterns.ValidationError{Code: patterns.ErrCodeContinuationUnderfilled, Path: "/slides/3/content/0"}},
		{ValidationError: patterns.ValidationError{Code: patterns.ErrCodeSlideUnderused, Path: "/slides/3"}},
		{ValidationError: patterns.ValidationError{Code: patterns.ErrCodeVerticalImbalance, Path: "/slides/3/content/0"}},
		{ValidationError: patterns.ValidationError{Code: patterns.ErrCodeSlideUnderused, Path: "/slides/1"}},
	}
	out := dropEmptinessEchoesOfContinuation(in)
	if len(out) != 2 || out[0].Code != patterns.ErrCodeContinuationUnderfilled || out[1].Path != "/slides/1" {
		t.Fatalf("want the underfilled finding and the other slide's finding, got %+v", out)
	}
}
