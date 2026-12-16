package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// A table that continues draws equal pages, not a full page and a stub: 14 rows
// on a 12-row frame is 7 + 7, and a page never takes more rows than the frame
// held (go-slide-creator-d3o31).
func TestContinuationPagesAreBalanced(t *testing.T) {
	for _, c := range []struct{ total, fit, want int }{
		{14, 12, 7}, {4, 3, 2}, {30, 10, 10}, {25, 10, 9}, {5, 12, 12}, {3, 0, 0},
	} {
		got := balancedPageRows(c.total, c.fit)
		if got != c.want || got > max(c.fit, 0) {
			t.Errorf("balancedPageRows(%d, %d) = %d, want %d", c.total, c.fit, got, c.want)
		}
	}
}

// The takeaway answers the whole exhibit, so the slide that carries the rest of
// a table keeps it, in the same placement (go-slide-creator-ro8wh).
func TestContinuationSlideKeepsTheTakeaway(t *testing.T) {
	orig := &SlideInput{Headline: "Long table", Takeaway: "b. Strengthen the focus. It helps.", TakeawayPlacement: "beside"}
	next := continuationSlide(orig, &jsonschema.TableInput{})
	if next.Takeaway != orig.Takeaway || next.TakeawayPlacement != "beside" {
		t.Errorf("continuation takeaway = %q (%q), want the original's", next.Takeaway, next.TakeawayPlacement)
	}
}
