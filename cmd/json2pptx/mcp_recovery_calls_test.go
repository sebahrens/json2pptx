package main

import (
	"encoding/json"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

func recoveryCall(t *testing.T, res *mcp.CallToolResult, tool string) *patterns.ToolCallSuggestion {
	t.Helper()
	var envelope diagnostics.FindingEnvelope
	if err := json.Unmarshal(structuredBytes(t, res), &envelope); err != nil {
		t.Fatal(err)
	}
	if !res.IsError || len(envelope.Findings) != 1 {
		t.Fatalf("expected one error finding, got %+v", envelope)
	}
	call := envelope.Findings[0].NextToolCall
	if call == nil || call.Tool != tool {
		t.Fatalf("next_tool_call = %+v, want %s", call, tool)
	}
	return call
}

func TestDeckReadRecoveryKeepsDeckID(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	const tool = "validate_deck_spec"
	initial := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": revisionTestSpec}))
	if initial.DeckID == "" {
		t.Fatal("validation returned no deck_id")
	}
	for _, tc := range []struct {
		input   string
		recover string
	}{
		{input: "missing-id", recover: "spec"},
		{input: "diff:600..700", recover: "history"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			res := mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": initial.DeckID, "read": tc.input})
			next := recoveryCall(t, res, tool)
			if next.ArgsTemplate["deck_id"] != initial.DeckID || next.ArgsTemplate["read"] != tc.recover {
				t.Fatalf("recovery args = %+v", next.ArgsTemplate)
			}
			recovered := mustCall(t, mc.handleValidateDeckSpec, next.ArgsTemplate)
			if recovered.IsError || deckSpecEnvelope(t, recovered).DeckID != initial.DeckID {
				t.Fatalf("recovery failed: %s", structuredBytes(t, recovered))
			}
		})
	}
}

func TestReviewRecoveryKeepsArtifactBindings(t *testing.T) {
	pptxPath, hash, imgs := renderReviewFixture(t)
	stubRenderCache(t, imgs)
	reviewSlides := make([]any, 0, len(imgs))
	for index, img := range imgs {
		reviewSlides = append(reviewSlides, map[string]any{"index": index, "verdict": "approved", "image_path": img})
	}
	for _, tc := range []struct {
		name   string
		slides any
	}{
		{name: "missing"},
		{name: "wrong type", slides: map[string]any{"path": imgs[0]}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := map[string]any{"pptx_path": pptxPath, "pptx_revision": hash, "reviewer": "manual", "slides": tc.slides}
			next := recoveryCall(t, mustCall(t, handleSubmitVisualReview, args), "submit_visual_review")
			if next.ArgsTemplate["pptx_path"] != pptxPath || next.ArgsTemplate["pptx_revision"] != hash || next.ArgsTemplate["reviewer"] != "manual" {
				t.Fatalf("recovery lost artifact bindings: %+v", next.ArgsTemplate)
			}
			if _, ok := next.ArgsTemplate["slides"].([]any); !ok {
				t.Fatalf("slides placeholder must be an array: %+v", next.ArgsTemplate)
			}
			if res := mustCall(t, handleSubmitVisualReview, next.ArgsTemplate); !res.IsError {
				t.Fatal("unfilled review template unexpectedly succeeded")
			}
			next.ArgsTemplate["slides"] = reviewSlides
			recovered := mustCall(t, handleSubmitVisualReview, next.ArgsTemplate)
			if recovered.IsError {
				t.Fatalf("recovery failed: %s", structuredBytes(t, recovered))
			}
		})
	}
}
