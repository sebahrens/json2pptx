package main

import (
	"errors"
	"slices"
	"testing"
)

// A refusal names its slide in words ("slide 10 (layout ...") or in a located
// path ("/slides/9/..."); both read as the 0-based index, once each.
func TestRefusedSlidesReadsTheSlideAFailureNames(t *testing.T) {
	err := errors.New(`slide 10 (layout "Content Corner Top Left", pattern "numbered-step-strip") at /slides/9/rendered_shapes/205: refused; slide 4: also`)
	if got, want := refusedSlides(err), []int{9, 3}; !slices.Equal(got, want) {
		t.Errorf("refusedSlides = %v, want %v", got, want)
	}
	if got := refusedSlides(errors.New("template not found")); len(got) != 0 {
		t.Errorf("refusedSlides of an error naming no slide = %v, want none", got)
	}
}
