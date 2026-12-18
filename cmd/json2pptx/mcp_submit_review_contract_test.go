package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/render"
)

// The review contract is learned from the thumbnail response, not by failing
// (go-slide-creator-4u59p): a ready-to-fill template with every allowed value,
// a review_ref that needs no pptx_path, and a rejected unknown nested key.
func TestSubmitVisualReviewContract(t *testing.T) {
	path, sha, _ := renderReviewFixture(t)
	_, deck := thumbnailFixture(t, path, 2)
	stubRenderCacheHashes(t, map[int][]string{0: {deck.Slides[0].ContentHash}, 1: {deck.Slides[1].ContentHash}})
	ctx := thumbnailSessionContext(t, "")
	res := deckThumbnailsMCPResult(ctx, makeRequest(map[string]any{"pptx_path": path}), &render.DeckResult{SlideCount: 2, Slides: deck.Slides})
	if res.IsError {
		t.Fatal(textContent(res))
	}
	meta := res.StructuredContent.(renderedDeckThumbnailsResponse)
	tpl := meta.ReviewTemplate
	if tpl == nil {
		t.Fatal("complete delivery carries no review_template")
	}
	for _, want := range []string{"layout_balance", "contrast"} {
		if !slices.Contains(tpl.Categories, want) {
			t.Errorf("review_template categories lack %q: %v", want, tpl.Categories)
		}
	}
	if !slices.Contains(tpl.Verdicts, "changes_requested") || !slices.Contains(tpl.Severities, "P1") {
		t.Errorf("review_template lacks verdicts or severities: %+v", tpl)
	}
	ref, _ := meta.NextToolCall.ArgsTemplate["review_ref"].(string)
	if ref == "" {
		t.Fatalf("no review_ref in %+v", meta.NextToolCall)
	}

	// Unknown nested keys are rejected with did_you_mean, not dropped.
	rejected, err := handleSubmitVisualReview(ctx, makeRequest(map[string]any{
		"pptx_path": path, "pptx_revision": sha, "review_ref": ref,
		"slides": []any{map[string]any{"index": 0, "verdict": "changes_requested",
			"findings": []any{map[string]any{"severity": "P2", "category": "contrast", "note": "grey on grey"}}}},
	}))
	if err != nil || !rejected.IsError {
		t.Fatalf("finding with note was accepted: %v %s", err, textContent(rejected))
	}
	if f := findingForPath(t, rejected, "slides[0].findings[0].note"); f == nil || !strings.Contains(f.Message, `did you mean "description"`) {
		t.Fatalf("no did_you_mean description: %s", textContent(rejected))
	}
	rejected, _ = handleSubmitVisualReview(ctx, makeRequest(map[string]any{
		"pptx_path": path, "pptx_revision": sha, "review_ref": ref,
		"slides": []any{map[string]any{"index": 1, "status": "approved"}},
	}))
	if f := findingForPath(t, rejected, "slides[0].status"); f == nil || !strings.Contains(f.Message, `did you mean "verdict"`) {
		t.Fatalf("no did_you_mean verdict: %s", textContent(rejected))
	}
	rejected, _ = handleSubmitVisualReview(ctx, makeRequest(map[string]any{
		"pptx_path": path, "pptx_revision": sha,
		"slides": []any{map[string]any{"index": 0, "verdict": "changes_requested", "image_sha256": deck.Slides[0].ContentHash,
			"findings": []any{map[string]any{"severity": "P2", "category": "layout"}}}},
	}))
	if f := findingForPath(t, rejected, "slides[0].findings[0].category"); f == nil || !strings.Contains(f.Message, `did you mean "layout_balance"`) {
		t.Fatalf("no did_you_mean category: %s", textContent(rejected))
	}

	// review_ref and approve_all alone are a complete call.
	approved, err := handleSubmitVisualReview(ctx, makeRequest(map[string]any{"review_ref": ref, "approve_all": true}))
	if err != nil || approved.IsError {
		t.Fatalf("review_ref without pptx_path: %v %s", err, textContent(approved))
	}
}
