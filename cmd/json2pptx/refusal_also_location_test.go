package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// TestRelocateAlsoRefusalsNamesTheAuthoredSlide covers go-slide-creator-7hskf:
// once --partial has dropped authored slide 0, the generator's slide 0 is
// authored slide 1, and the refusal's "also" texts must say so, as the first
// text of the refusal does.
func TestRelocateAlsoRefusalsNamesTheAuthoredSlide(t *testing.T) {
	loss := &patterns.ValidationError{Path: "/slides/0/content/2", Code: patterns.ErrCodeTextBelowReadableMin, Message: "first"}
	also := &patterns.ValidationError{Path: "/slides/1/content/4", Code: patterns.ErrCodeTextBelowReadableMin, Message: "second"}
	err := fmt.Errorf("generation refused: %w", &generator.ReadabilityRefusal{Loss: loss, Also: []*patterns.ValidationError{also}})
	input := &PresentationInput{Slides: make([]SlideInput, 3)}
	specs := []generator.SlideSpec{{LayoutID: "a"}, {LayoutID: "b"}}

	relocateAlsoRefusals(input, specs, nil, []int{1, 2}, err)

	if also.Path != "/slides/2/content/4" {
		t.Errorf("also path = %q, want the authored /slides/2/content/4", also.Path)
	}
	if !strings.HasPrefix(also.Message, "slide 3 ") || !strings.HasSuffix(also.Message, ": second") {
		t.Errorf("also message = %q, want it to name authored slide 3", also.Message)
	}
	ds := generationRefusalDiagnostics(err)
	if len(ds) != 2 {
		t.Fatalf("diagnostics = %d, want one per refused text", len(ds))
	}
	if strings.Count(ds[1].Message, "slide ") != 1 {
		t.Errorf("message %q names the slide twice", ds[1].Message)
	}
}
