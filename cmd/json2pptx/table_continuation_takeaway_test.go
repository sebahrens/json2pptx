package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// The takeaway answers the whole exhibit, so the slide that carries the rest of
// a table keeps it, in the same placement (go-slide-creator-ro8wh).
func TestContinuationSlideKeepsTheTakeaway(t *testing.T) {
	orig := &SlideInput{Headline: "Long table", Takeaway: "b. Strengthen the focus. It helps.", TakeawayPlacement: "beside"}
	next := continuationSlide(orig, &jsonschema.TableInput{})
	if next.Takeaway != orig.Takeaway || next.TakeawayPlacement != "beside" {
		t.Errorf("continuation takeaway = %q (%q), want the original's", next.Takeaway, next.TakeawayPlacement)
	}
}
