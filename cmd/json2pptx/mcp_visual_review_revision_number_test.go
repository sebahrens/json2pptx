package main

import (
	"strings"
	"testing"
)

// go-slide-creator-uczkh: a revision sent as a bare number is read as text, so
// the call is rejected for the revision it names (with the one to send) rather
// than for its JSON type.
func TestSubmitVisualReview_NumericRevisionIsReadAsText(t *testing.T) {
	pptx, sha, imgs := renderReviewFixture(t)
	stubRenderCache(t, imgs)
	res := submitReview(t, map[string]any{
		"pptx_path": pptx, "pptx_revision": sha, "revision": float64(2), "approve_all": true,
	})
	text := resultText(res)
	if !res.IsError || !strings.Contains(text, "revision 2 is not the deck's current revision") {
		t.Fatalf("want a revision-mismatch rejection naming 2, got error=%v: %.500s", res.IsError, text)
	}
}
