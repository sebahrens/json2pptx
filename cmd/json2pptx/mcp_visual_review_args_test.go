package main

import (
	"context"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/visualqa"
)

func submitReview(t *testing.T, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = "submit_visual_review"
	req.Params.Arguments = args
	res, err := handleSubmitVisualReview(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func recordReviewFixtureDelivery(t *testing.T, sha string, imgs []string) {
	t.Helper()
	hashes := make(map[int]string, len(imgs))
	for i, img := range imgs {
		hashes[i] = visualqa.PixelHash(mustRead(t, img))
	}
	updateThumbnailReviewState(thumbnailReviewKey{hash: sha}, hashes, nil)
}

// The obvious shapes first-time agents sent (g1 calls 3-11, r8 calls 36-38)
// are accepted and reach the complete status.
func TestSubmitVisualReview_ObviousShapesAreAccepted(t *testing.T) {
	pptx, sha, imgs := renderReviewFixture(t)
	stubRenderCache(t, imgs)
	recordReviewFixtureDelivery(t, sha, imgs)
	hash := func(i int) string {
		return visualqa.PixelHash(mustRead(t, imgs[i]))
	}
	cases := map[string]map[string]any{
		"g1 image_sha256 only, order gives index": {
			"pptx_path": pptx, "pptx_revision": sha, "reviewer": "host",
			"slides": []any{map[string]any{"image_sha256": hash(0)}, map[string]any{"image_sha256": hash(1)}},
		},
		"g1 image_path only, file name gives index": {
			"pptx_path": pptx, "pptx_revision": sha,
			"slides": []any{map[string]any{"image_path": imgs[1]}, map[string]any{"image_path": imgs[0]}},
		},
		"image paths as bare strings": {
			"pptx_path": pptx, "slides": []any{imgs[0], imgs[1]},
		},
		"r8 verdicts + slide_index + approve + free-text reviewer": {
			"pptx_path": pptx, "pptx_revision": sha, "reviewer": "json2pptx agent (Haiku 5.5)",
			"verdicts": []any{map[string]any{"slide_index": 0, "verdict": "approve"}, map[string]any{"slide_index": 1, "verdict": "approve"}},
		},
		"approve_all": {
			"pptx_path": pptx, "approve_all": true,
		},
		"slides sent as a JSON string": {
			"pptx_path": pptx, "approve_all": true, "slides": "[]",
		},
	}
	for name, args := range cases {
		res := submitReview(t, args)
		if res.IsError {
			t.Errorf("%s: rejected: %.600s", name, resultText(res))
			continue
		}
		if !strings.Contains(resultText(res), visualReviewCompleteStatus) {
			t.Errorf("%s: not complete: %.600s", name, resultText(res))
		}
	}
}

func TestSubmitVisualReview_FindingsOnOneSlideDefaultItToChangesRequested(t *testing.T) {
	pptx, sha, imgs := renderReviewFixture(t)
	stubRenderCache(t, imgs)
	recordReviewFixtureDelivery(t, sha, imgs)
	res := submitReview(t, map[string]any{
		"pptx_path": pptx, "approve_all": true,
		"slides": []any{map[string]any{"index": 1, "findings": []any{map[string]any{"severity": "P1", "category": "text_overflow"}}}},
	})
	text := resultText(res)
	if res.IsError || !strings.Contains(text, `"verdict":"changes_requested"`) {
		t.Fatalf("a P1 finding must make the slide changes_requested: %.600s", text)
	}
}

// A finding with no description is stored, and the response says which one to
// complete rather than accepting it without a word (BENCH friction).
func TestSubmitVisualReview_EmptyFindingTextIsReported(t *testing.T) {
	pptx, sha, imgs := renderReviewFixture(t)
	stubRenderCache(t, imgs)
	recordReviewFixtureDelivery(t, sha, imgs)
	res := submitReview(t, map[string]any{
		"pptx_path": pptx, "approve_all": true,
		"slides": []any{map[string]any{"index": 1, "findings": []any{
			map[string]any{"severity": "P1", "category": "text_overflow", "description": "title runs off the slide"},
			map[string]any{"severity": "P2", "category": "contrast", "description": "  "},
		}}},
	})
	text := resultText(res)
	if res.IsError || !strings.Contains(text, "slides[0].findings[1] has no description") {
		t.Fatalf("an empty finding text must be reported in notes: %.900s", text)
	}
	if strings.Contains(text, "slides[0].findings[0] has no description") {
		t.Fatalf("a described finding must not be reported: %.900s", text)
	}
}

// A rejection echoes the call corrected from what was sent.
func TestSubmitVisualReview_RejectionEchoesCorrectedCall(t *testing.T) {
	pptx, sha, imgs := renderReviewFixture(t)
	stubRenderCache(t, imgs)
	res := submitReview(t, map[string]any{
		"pptx_path": pptx, "pptx_revision": sha,
		"slides": []any{map[string]any{"verdict": "approve", "image_sha256": "deadbeef"}, map[string]any{"verdict": "approved", "image_sha256": "cafe"}},
	})
	text := resultText(res)
	if !res.IsError {
		t.Fatalf("a hash that matches no render must be rejected: %.400s", text)
	}
	for _, want := range []string{`"next_tool_call"`, `"index":1`, `"verdict":"approved"`, sha} {
		if !strings.Contains(text, want) {
			t.Errorf("corrected call lacks %s in %.900s", want, text)
		}
	}
}

func TestSubmitVisualReview_DeckIDAndBaseDirAreReadAsAPath(t *testing.T) {
	mc := newTestMC(t, withoutCache())
	mc.deckHandles = newDeckHandleStore()
	id := mc.deckHandles.Save(&deckHandle{})
	h, _ := mc.deckHandles.Load(id)
	h.RenderedPptx = "/tmp/o/deck.pptx"
	out, notes := reviewDeckIDToPath(mc, map[string]any{"deck_id": id, "base_dir": "/tmp/o"})
	if out["pptx_path"] != "/tmp/o/deck.pptx" || out["deck_id"] != nil || out["base_dir"] != nil || len(notes) == 0 {
		t.Fatalf("out=%v notes=%v", out, notes)
	}
}
