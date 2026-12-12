package main

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

// TestReviewContractShownBeforeFirstSubmit (go-slide-creator-e0qsy): an agent
// that has seen only get_started and render_deck_spec writes a first
// submit_visual_review that is accepted. The enums and the index base are read
// out of the two responses, never out of a rejection.
func TestReviewContractShownBeforeFirstSubmit(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	contract := reviewSubmitContract()
	for _, task := range []string{"brief", "revise"} {
		raw, _ := json.Marshal(mustCall(t, mc.handleGetStarted, map[string]any{"task": task}).StructuredContent)
		if !strings.Contains(string(raw), contract) {
			t.Errorf("get_started task=%s does not show the review contract", task)
		}
	}

	var render renderDeckSpecResponse
	structuredInto(t, mustCall(t, mc.handleRenderDeckSpec, map[string]any{"spec": validSemanticSpec}).StructuredContent, &render)
	if render.ReviewContract == "" {
		t.Fatalf("render_deck_spec ok=%v shows no review_contract: ready=%v next=%+v", render.OK, *render.DeterministicReady, render.NextToolCall)
	}

	// Read the enums from the shown text only.
	verdict := regexp.MustCompile(`verdict: ([a-z_|]+)`).FindStringSubmatch(render.ReviewContract)
	category := regexp.MustCompile(`category: ([a-z_|]+)\}`).FindStringSubmatch(render.ReviewContract)
	severity := regexp.MustCompile(`severity: ([A-Z0-9|]+)`).FindStringSubmatch(render.ReviewContract)
	if verdict == nil || category == nil || severity == nil || !strings.Contains(render.ReviewContract, "index: 0-based") || !strings.Contains(render.ReviewContract, "slides[index].path") {
		t.Fatalf("contract is missing an enum or the index base: %s", render.ReviewContract)
	}
	_, _, imgs := renderReviewFixture(t)
	stubRenderCache(t, imgs)
	slides := []any{}
	for i, p := range imgs {
		s := map[string]any{"index": i, "verdict": strings.Split(verdict[1], "|")[0], "image_path": p}
		if i == 0 {
			s["findings"] = []any{map[string]any{"severity": strings.Split(severity[1], "|")[2], "category": strings.Split(category[1], "|")[0]}}
		}
		slides = append(slides, s)
	}
	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{"pptx_path": render.PptxPath, "pptx_revision": render.ContentHash, "slides": slides}
	res, err := handleSubmitVisualReview(context.Background(), req)
	if err != nil || res.IsError {
		t.Fatalf("first submit built from the shown contract was rejected: %v %s", err, string(structuredBytes(t, res)))
	}
}
