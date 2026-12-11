package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/types"

	// Ensure all patterns are registered via init().
	_ "github.com/sebahrens/json2pptx/internal/patterns"
)

// minimalDeck returns a PresentationInput JSON string with one slide containing
// the given content items.
func minimalDeck(content ...map[string]any) string {
	slides := []map[string]any{
		{
			"layout_id": "slideLayout2",
			"content":   content,
		},
	}
	deck := map[string]any{
		"template": "midnight-blue",
		"slides":   slides,
	}
	b, _ := json.Marshal(deck)
	return string(b)
}

func TestRepairSlide_ReduceText_Bullets(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "Test Slide",
		},
		map[string]any{
			"placeholder_id": "body",
			"type":           "bullets",
			"bullets_value":  []string{"one", "two", "three", "four", "five"},
		},
	)

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes":        []any{map[string]any{"kind": "reduce_text", "params": map[string]any{"max_items": float64(3)}}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if len(output.AppliedFixes) != 1 {
		t.Fatalf("expected 1 applied fix, got %d", len(output.AppliedFixes))
	}
	if !output.AppliedFixes[0].Applied {
		t.Fatalf("expected reduce_text to be applied, got message: %s", output.AppliedFixes[0].Message)
	}

	// Verify bullets were truncated in the patched deck.
	var patched PresentationInput
	if err := json.Unmarshal(output.PatchedDeck, &patched); err != nil {
		t.Fatalf("unmarshal patched deck: %v", err)
	}
	for _, ci := range patched.Slides[0].Content {
		if ci.BulletsValue != nil {
			if len(*ci.BulletsValue) != 3 {
				t.Errorf("expected 3 bullets after truncation, got %d", len(*ci.BulletsValue))
			}
		}
	}
}

func TestRepairSlide_ShortenTitle(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "This is a very long title that should be truncated to a shorter length",
		},
	)

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes":        []any{map[string]any{"kind": "shorten_title", "params": map[string]any{"max_length": float64(40)}}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if !output.AppliedFixes[0].Applied {
		t.Fatalf("expected shorten_title applied")
	}

	var patched PresentationInput
	if err := json.Unmarshal(output.PatchedDeck, &patched); err != nil {
		t.Fatalf("unmarshal patched deck: %v", err)
	}
	for _, ci := range patched.Slides[0].Content {
		if ci.PlaceholderID == "title" && ci.TextValue != nil {
			// Truncation now cuts at a word boundary, so the result is at most
			// the budget rather than exactly it, and never mid-word
			// (go-slide-creator-28zf).
			if len(*ci.TextValue) > 40 {
				t.Errorf("expected title within the 40-char budget, got %d: %q", len(*ci.TextValue), *ci.TextValue)
			}
			if strings.HasSuffix(*ci.TextValue, " ") || strings.Contains(*ci.TextValue, "  ") {
				t.Errorf("truncated title has ragged whitespace: %q", *ci.TextValue)
			}
			if !strings.HasPrefix("This is a very long title that should be truncated to a shorter length", *ci.TextValue) {
				t.Errorf("truncated title is not a prefix of the original: %q", *ci.TextValue)
			}
		}
	}
}

func TestRepairSlide_SwapLayout(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "Hello",
		},
	)

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes":        []any{map[string]any{"kind": "swap_layout", "params": map[string]any{"layout_id": "slideLayout3"}}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if !output.AppliedFixes[0].Applied {
		t.Fatal("expected swap_layout applied")
	}

	var patched PresentationInput
	if err := json.Unmarshal(output.PatchedDeck, &patched); err != nil {
		t.Fatalf("unmarshal patched deck: %v", err)
	}
	if patched.Slides[0].LayoutID != "slideLayout3" {
		t.Errorf("expected layout_id slideLayout3, got %s", patched.Slides[0].LayoutID)
	}
}

func TestRepairSlide_SplitAtRow(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := map[string]any{
		"template": "midnight-blue",
		"slides": []any{
			map[string]any{
				"layout_id": "slideLayout2",
				"content": []any{
					map[string]any{
						"placeholder_id": "title",
						"type":           "text",
						"text_value":     "Data Table",
					},
					map[string]any{
						"placeholder_id": "body",
						"type":           "table",
						"table_value": map[string]any{
							"headers": []string{"Col A", "Col B"},
							"rows": []any{
								[]string{"r1a", "r1b"},
								[]string{"r2a", "r2b"},
								[]string{"r3a", "r3b"},
								[]string{"r4a", "r4b"},
								[]string{"r5a", "r5b"},
								[]string{"r6a", "r6b"},
							},
						},
					},
				},
			},
		},
	}
	deckJSON, _ := json.Marshal(deck)

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(string(deckJSON)),
		"slide_index":  float64(0),
		"fixes":        []any{map[string]any{"kind": "split_at_row", "params": map[string]any{"row": float64(3)}}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if !output.AppliedFixes[0].Applied {
		t.Fatalf("expected split_at_row applied, got: %s", output.AppliedFixes[0].Message)
	}

	// Verify the deck now has 2 slides (6 rows / 3 per page = 2).
	var patched PresentationInput
	if err := json.Unmarshal(output.PatchedDeck, &patched); err != nil {
		t.Fatalf("unmarshal patched deck: %v", err)
	}
	if len(patched.Slides) != 2 {
		t.Errorf("expected 2 slides after split, got %d", len(patched.Slides))
	}
}

func TestRepairSlide_UnsupportedKind(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "Hello",
		},
	)

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes":        []any{map[string]any{"kind": "reposition_shape"}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatal("unsupported kind should not be an error, just not applied")
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if output.AppliedFixes[0].Applied {
		t.Fatal("expected reposition_shape to not be applied")
	}
	// reposition_shape is a REGISTERED advisory kind: findings emit it, so the
	// answer is its guidance, not "you made that up" (go-slide-creator-ui4c).
	if output.AppliedFixes[0].Code != "advisory_fix_kind" {
		t.Errorf("expected code 'advisory_fix_kind', got %q", output.AppliedFixes[0].Code)
	}
	if output.AppliedFixes[0].DidYouMean != "" {
		t.Errorf("registered advisory kind should not get a typo suggestion: %q", output.AppliedFixes[0].DidYouMean)
	}
	if output.AppliedFixes[0].Message == "" || output.AppliedFixes[0].Message == "kind_not_supported" {
		t.Errorf("advisory answer must carry guidance, got %q", output.AppliedFixes[0].Message)
	}
	if len(output.AppliedFixes[0].Alternatives) == 0 {
		t.Error("advisory answer must name executable alternatives")
	}
	// supported_kinds must be the full advertised vocabulary so agents can
	// recover without a separate get_capabilities round-trip.
	advertised := repairFixKinds()
	if len(output.AppliedFixes[0].SupportedKinds) != len(advertised) {
		t.Fatalf("supported_kinds length = %d, want %d (advertised vocabulary)",
			len(output.AppliedFixes[0].SupportedKinds), len(advertised))
	}
	for i, k := range advertised {
		if output.AppliedFixes[0].SupportedKinds[i] != k {
			t.Errorf("supported_kinds[%d] = %q, want %q", i, output.AppliedFixes[0].SupportedKinds[i], k)
		}
	}
	// next_tool_call points the agent at get_capabilities for the authoritative list.
	if output.AppliedFixes[0].NextToolCall == nil {
		t.Fatal("expected next_tool_call to be populated")
	}
	if output.AppliedFixes[0].NextToolCall.Tool != "get_capabilities" {
		t.Errorf("expected next_tool_call.tool == 'get_capabilities', got %q", output.AppliedFixes[0].NextToolCall.Tool)
	}
}

// TestRepairSlide_UnsupportedKind_MadeUp exercises the acceptance criterion
// "a request with kind='made_up' returns the full supported list" from issue
// go-slide-creator-1nsb.
func TestRepairSlide_UnsupportedKind_MadeUp(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "Hello",
		},
	)

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes":        []any{map[string]any{"kind": "made_up"}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatal("unsupported kind should not be an error, just not applied")
	}

	// Parse as raw JSON so we exercise the wire-level contract that agents see.
	var raw map[string]any
	if err := json.Unmarshal([]byte(textContent(result)), &raw); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	fixes := raw["applied_fixes"].([]any)
	if len(fixes) != 1 {
		t.Fatalf("expected 1 applied_fix entry, got %d", len(fixes))
	}
	fix := fixes[0].(map[string]any)
	if fix["applied"] != false {
		t.Errorf("expected applied=false, got %v", fix["applied"])
	}
	if fix["code"] != "kind_not_supported" {
		t.Errorf("expected code='kind_not_supported', got %v", fix["code"])
	}
	if _, ok := fix["did_you_mean"]; ok {
		t.Errorf("distant unknown kind should not get an arbitrary suggestion: %v", fix["did_you_mean"])
	}

	supported, ok := fix["supported_kinds"].([]any)
	if !ok {
		t.Fatalf("supported_kinds missing or not an array: %v", fix["supported_kinds"])
	}
	advertised := repairFixKinds()
	if len(supported) != len(advertised) {
		t.Fatalf("supported_kinds len=%d, want %d", len(supported), len(advertised))
	}
	for i, want := range advertised {
		if supported[i] != want {
			t.Errorf("supported_kinds[%d]=%v, want %q", i, supported[i], want)
		}
	}

	ntc, ok := fix["next_tool_call"].(map[string]any)
	if !ok {
		t.Fatal("next_tool_call missing or not an object")
	}
	if ntc["tool"] != "get_capabilities" {
		t.Errorf("next_tool_call.tool=%v, want 'get_capabilities'", ntc["tool"])
	}
	args, ok := ntc["args_template"].(map[string]any)
	if !ok {
		t.Errorf("next_tool_call.args_template missing or not an object: %v", ntc["args_template"])
	} else if sections, ok := args["sections"].([]any); !ok || len(sections) != 1 || sections[0] != "vocabularies" {
		t.Errorf("next_tool_call.args_template.sections = %v, want [vocabularies]", args["sections"])
	}
}

func TestRepairSlide_UnsupportedKind_SuggestsClosestRegisteredKind(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := minimalDeck(map[string]any{
		"placeholder_id": "title", "type": "text", "text_value": "Hello",
	})
	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes":        []any{map[string]any{"kind": "renumber_bullet"}},
	}))
	if err != nil || result.IsError {
		t.Fatalf("repair_slide error: %v, %+v", err, result)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(textContent(result)), &raw); err != nil {
		t.Fatal(err)
	}
	fix := raw["applied_fixes"].([]any)[0].(map[string]any)
	if fix["code"] != "kind_not_supported" || fix["did_you_mean"] != "renumber_bullets" {
		t.Errorf("unknown-kind recovery = %+v", fix)
	}
	if msg, _ := fix["message"].(string); !strings.Contains(msg, "renumber_bullets") {
		t.Errorf("message does not explain closest kind: %q", msg)
	}
}

func TestRepairSlide_InvalidSlideIndex(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "Hello",
		},
	)

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(5),
		"fixes":        []any{map[string]any{"kind": "swap_layout", "params": map[string]any{"layout_id": "x"}}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("expected error for out-of-range slide_index")
	}
}

func TestRepairSlide_MissingFixes(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "Hello",
		},
	)

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("expected error for missing fixes")
	}
}

func TestRepairSlide_MultipleFixes(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "A very long title that needs to be shortened to fit properly",
		},
		map[string]any{
			"placeholder_id": "body",
			"type":           "bullets",
			"bullets_value":  []string{"a", "b", "c", "d", "e"},
		},
	)

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes": []any{
			map[string]any{"kind": "shorten_title", "params": map[string]any{"max_length": float64(40)}},
			map[string]any{"kind": "reduce_text", "params": map[string]any{"max_items": float64(2)}},
		},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if len(output.AppliedFixes) != 2 {
		t.Fatalf("expected 2 applied fixes, got %d", len(output.AppliedFixes))
	}
	for _, f := range output.AppliedFixes {
		if !f.Applied {
			t.Errorf("expected %s to be applied", f.Kind)
		}
	}

	var patched PresentationInput
	if err := json.Unmarshal(output.PatchedDeck, &patched); err != nil {
		t.Fatalf("unmarshal patched deck: %v", err)
	}

	// Verify title truncated — within the budget and at a word boundary.
	for _, ci := range patched.Slides[0].Content {
		if ci.PlaceholderID == "title" && ci.TextValue != nil {
			if len(*ci.TextValue) > 40 {
				t.Errorf("expected title within the 40-char budget, got %d: %q", len(*ci.TextValue), *ci.TextValue)
			}
			if *ci.TextValue == "A very long title that needs to be shortened to fit properly" {
				t.Error("title was not shortened at all")
			}
		}
	}

	// Verify bullets truncated.
	for _, ci := range patched.Slides[0].Content {
		if ci.BulletsValue != nil {
			if len(*ci.BulletsValue) != 2 {
				t.Errorf("expected 2 bullets, got %d", len(*ci.BulletsValue))
			}
		}
	}
}

// TestRepairSlide_ContractShape verifies the response shape agents depend on.
func TestRepairSlide_ContractShape(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "Hello",
		},
	)

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes":        []any{map[string]any{"kind": "reposition_shape"}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(textContent(result)), &raw); err != nil {
		t.Fatalf("response is not a JSON object: %v", err)
	}

	// Contract: patched_deck must be present.
	if _, ok := raw["patched_deck"]; !ok {
		t.Error("missing 'patched_deck' field in response")
	}

	// Contract: applied_fixes must be present and an array.
	fixesRaw, ok := raw["applied_fixes"]
	if !ok {
		t.Fatal("missing 'applied_fixes' field in response")
	}
	var fixes []map[string]any
	if err := json.Unmarshal(fixesRaw, &fixes); err != nil {
		t.Fatalf("applied_fixes is not an array: %v", err)
	}
	if len(fixes) == 0 {
		t.Fatal("applied_fixes is empty")
	}

	// Each fix must have kind and applied.
	for _, f := range fixes {
		if _, ok := f["kind"]; !ok {
			t.Error("applied_fixes[].kind missing")
		}
		if _, ok := f["applied"]; !ok {
			t.Error("applied_fixes[].applied missing")
		}
	}
}

// TestRepairSlide_FindingsEnvelopeShape verifies that repair_slide returns the
// residual post-patch fit findings as a FindingEnvelope (replacing the legacy
// new_findings array). The envelope is always present so an agent can branch on
// findings.ok deterministically.
func TestRepairSlide_FindingsEnvelopeShape(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "Hello",
		},
	)

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes":        []any{map[string]any{"kind": "shorten_title", "params": map[string]any{"max_length": float64(3)}}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	// Typed view: the envelope is always present and stamped for this surface.
	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if output.Findings.SchemaVersion != diagnostics.SchemaVersion {
		t.Errorf("findings.schema_version = %q, want %q", output.Findings.SchemaVersion, diagnostics.SchemaVersion)
	}
	if output.Findings.Tool != diagnostics.DefaultTool {
		t.Errorf("findings.tool = %q, want %q", output.Findings.Tool, diagnostics.DefaultTool)
	}
	if output.Findings.Subcommand != "repair_slide" {
		t.Errorf("findings.subcommand = %q, want repair_slide", output.Findings.Subcommand)
	}
	if output.Findings.Findings == nil {
		t.Error("findings.findings must be non-nil (may be empty)")
	}
	// Any residual finding must carry a namespaced (dotted) code.
	for _, f := range output.Findings.Findings {
		if !strings.Contains(f.Code, ".") {
			t.Errorf("residual finding code %q is not namespaced", f.Code)
		}
	}

	// Wire view: the legacy new_findings key is gone; findings is an object
	// carrying the envelope's required fields plus a correlation digest.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(textContent(result)), &raw); err != nil {
		t.Fatalf("response is not a JSON object: %v", err)
	}
	if _, ok := raw["new_findings"]; ok {
		t.Error("legacy 'new_findings' field must not be present")
	}
	envRaw, ok := raw["findings"]
	if !ok {
		t.Fatal("missing 'findings' envelope in response")
	}
	var env map[string]any
	if err := json.Unmarshal(envRaw, &env); err != nil {
		t.Fatalf("findings is not an object: %v", err)
	}
	for _, key := range []string{"schema_version", "tool", "subcommand", "ok", "summary", "findings"} {
		if _, ok := env[key]; !ok {
			t.Errorf("findings envelope missing required key %q", key)
		}
	}
	if sha, _ := env["input_sha256"].(string); len(sha) != 64 {
		t.Errorf("findings.input_sha256 = %q, want 64-hex-char digest", sha)
	}
}

// --- replace_color tests ---

func shapeGridDeck(fillColor string) string {
	deck := map[string]any{
		"template": "midnight-blue",
		"slides": []map[string]any{
			{
				"layout_id": "slideLayout5",
				"content": []map[string]any{
					{"placeholder_id": "title", "type": "text", "text_value": "Grid Slide"},
				},
				"shape_grid": map[string]any{
					"rows": []map[string]any{
						{
							"cells": []map[string]any{
								{"shape": map[string]any{"geometry": "rect", "fill": fillColor}},
								{"shape": map[string]any{"geometry": "rect", "fill": "accent2"}},
							},
						},
					},
				},
			},
		},
	}
	b, _ := json.Marshal(deck)
	return string(b)
}

func applyShapeGridRepair(t *testing.T, deck, kind string, params map[string]any) repairSlideOutput {
	t.Helper()
	result, err := newTestMC(t, withLoopSessions()).handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes": []any{map[string]any{
			"kind":   kind,
			"params": params,
		}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}
	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(output.AppliedFixes) != 1 || !output.AppliedFixes[0].Applied {
		t.Fatalf("expected %s applied, got: %+v", kind, output.AppliedFixes)
	}
	return output
}

func TestRepairSlide_ReplaceColor(t *testing.T) {
	output := applyShapeGridRepair(t, shapeGridDeck("#FFE8D4"), "replace_color", map[string]any{
		"from": "#FFE8D4", "to": "#1A1A1A",
	})

	// Verify the color was changed in the patched deck.
	var patched PresentationInput
	if err := json.Unmarshal(output.PatchedDeck, &patched); err != nil {
		t.Fatalf("unmarshal patched deck: %v", err)
	}
	fill := patched.Slides[0].ShapeGrid.Rows[0].Cells[0].Shape.Fill
	var fillStr string
	if err := json.Unmarshal(fill, &fillStr); err != nil {
		t.Fatalf("unmarshal fill: %v", err)
	}
	if fillStr != "#1A1A1A" {
		t.Errorf("expected fill to be #1A1A1A, got %q", fillStr)
	}
}

func TestRepairSlide_ReplaceColor_ContrastAutoFixedParams(t *testing.T) {
	applyShapeGridRepair(t, shapeGridDeck("#FFE8D4"), "replace_color", map[string]any{
		"original_color": "#FFE8D4", "replacement_color": "#333333",
	})
}

func TestRepairSlide_ReplaceColor_ContrastPredictionConverges(t *testing.T) {
	theme := []types.ThemeColor{{Name: "lt1", RGB: "#FFFFFF"}}
	for _, tc := range []struct {
		name string
		text any
	}{
		{"object", map[string]any{"content": "Heading", "color": "#FFFFFF", "size": 12}},
		{"scheme", map[string]any{"content": "Heading", "color": "lt1", "size": 12}},
		{"paragraphs", map[string]any{"paragraphs": []any{
			map[string]any{"content": "Heading", "color": "#FFFFFF", "size": 12},
			map[string]any{"content": "Already dark", "color": "#111111", "size": 12},
		}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deck := map[string]any{"template": "midnight-blue", "slides": []any{map[string]any{
				"layout_id": "slideLayout5", "shape_grid": map[string]any{"rows": []any{map[string]any{
					"cells": []any{
						map[string]any{"shape": map[string]any{"geometry": "rect", "fill": "#FFE8D4", "text": tc.text}},
						map[string]any{"shape": map[string]any{"geometry": "rect", "fill": "#000000", "text": map[string]any{"content": "Other", "color": "#FFFFFF"}}},
					},
				}}},
			}}}
			deckJSON, err := json.Marshal(deck)
			if err != nil {
				t.Fatal(err)
			}
			var original PresentationInput
			if err := json.Unmarshal(deckJSON, &original); err != nil {
				t.Fatal(err)
			}
			original.Slides[0].Pattern = &PatternInput{}
			derived := contrastPredictions(collectContrastPreflightFindingsAt(&original, nil, &types.ThemeInfo{Colors: theme}, 0, 0))
			if len(derived) != 1 || derived[0].Fix != nil {
				t.Fatalf("expanded pattern cell must not offer an uneditable shape_grid repair: %+v", derived)
			}
			original.Slides[0].Pattern = nil
			findings := contrastPredictions(collectContrastPreflightFindingsAt(&original, nil, &types.ThemeInfo{Colors: theme}, 0, 0))
			if len(findings) != 1 || findings[0].Fix == nil {
				t.Fatalf("want one executable contrast prediction, got %+v", findings)
			}
			params := findings[0].Fix.Params
			if params["target"] != "text" || params["path"] != "/slides/0/shape_grid/rows/0/cells/0/shape/text" {
				t.Fatalf("fix does not target the offending text cell: %+v", params)
			}
			output := applyShapeGridRepair(t, string(deckJSON), findings[0].Fix.Kind, params)
			var patched PresentationInput
			if err := json.Unmarshal(output.PatchedDeck, &patched); err != nil {
				t.Fatal(err)
			}
			if after := contrastPredictions(collectContrastPreflightFindingsAt(&patched, nil, &types.ThemeInfo{Colors: theme}, 0, 0)); len(after) != 0 {
				t.Errorf("contrast repair did not converge: %+v", after)
			}
			cell := patched.Slides[0].ShapeGrid.Rows[0].Cells[0].Shape
			var fill string
			if err := json.Unmarshal(cell.Fill, &fill); err != nil || fill != "#FFE8D4" {
				t.Errorf("text repair changed fill: %q, %v", fill, err)
			}
			var untouched map[string]any
			if err := json.Unmarshal(patched.Slides[0].ShapeGrid.Rows[0].Cells[1].Shape.Text, &untouched); err != nil || untouched["color"] != "#FFFFFF" {
				t.Errorf("text repair changed another cell: %+v, %v", untouched, err)
			}
			var fixed map[string]any
			if err := json.Unmarshal(cell.Text, &fixed); err != nil {
				t.Fatal(err)
			}
			if tc.name != "paragraphs" {
				if fixed["color"] != params["to"] || fixed["content"] != "Heading" {
					t.Errorf("object text not precisely repaired: %+v", fixed)
				}
			} else {
				paragraphs := fixed["paragraphs"].([]any)
				if paragraphs[0].(map[string]any)["color"] != params["to"] || paragraphs[1].(map[string]any)["color"] != "#111111" {
					t.Errorf("paragraph text repair changed the wrong color: %+v", paragraphs)
				}
			}
		})
	}
}

func TestReplaceColor_TextTargetRejectsWrongPathAndStringText(t *testing.T) {
	var input PresentationInput
	if err := json.Unmarshal([]byte(shapeGridDeck("#FFE8D4")), &input); err != nil {
		t.Fatal(err)
	}
	for _, params := range []map[string]any{
		{"from": "#FFE8D4", "to": "#000000", "target": "unknown"},
		{"from": "#FFE8D4", "to": "#000000", "target": "text", "path": "/slides/1/shape_grid/rows/0/cells/0/shape/text"},
		{"from": "#FFE8D4", "to": "#000000", "target": "text", "path": "/slides/0/shape_grid/rows/0/cells/0/shape/text"},
	} {
		if result := applyReplaceColor(&input, 0, params); result.Applied {
			t.Errorf("invalid or absent text target unexpectedly applied: %+v", result)
		}
	}
}

func TestRepairSlide_ReplaceColor_NotFound(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := shapeGridDeck("accent1")

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes": []any{map[string]any{
			"kind":   "replace_color",
			"params": map[string]any{"from": "#DEADBE", "to": "#000000"},
		}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if output.AppliedFixes[0].Applied {
		t.Error("expected replace_color NOT applied when color not found")
	}
}

// --- use_semantic_color tests ---

func TestRepairSlide_UseSemanticColor_WithPath(t *testing.T) {
	output := applyShapeGridRepair(t, shapeGridDeck("#FF0000"), "use_semantic_color", map[string]any{
		"path": "/slides/0/shape_grid/rows/0/cells/0/shape/fill", "value": "accent1",
	})

	// Verify the fill is now "accent1".
	var patched PresentationInput
	if err := json.Unmarshal(output.PatchedDeck, &patched); err != nil {
		t.Fatalf("unmarshal patched deck: %v", err)
	}
	fill := patched.Slides[0].ShapeGrid.Rows[0].Cells[0].Shape.Fill
	var fillStr string
	if err := json.Unmarshal(fill, &fillStr); err != nil {
		t.Fatalf("unmarshal fill: %v", err)
	}
	if fillStr != "accent1" {
		t.Errorf("expected fill to be accent1, got %q", fillStr)
	}
}

func TestRepairSlide_UseSemanticColor_NoPath_ReplacesAllHex(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := shapeGridDeck("#FF0000")

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes": []any{map[string]any{
			"kind":   "use_semantic_color",
			"params": map[string]any{"value": "accent3"},
		}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if !output.AppliedFixes[0].Applied {
		t.Fatalf("expected use_semantic_color applied")
	}

	// The first cell (#FF0000) should be replaced, the second (accent2) should not.
	var patched PresentationInput
	if err := json.Unmarshal(output.PatchedDeck, &patched); err != nil {
		t.Fatalf("unmarshal patched deck: %v", err)
	}

	var fill0, fill1 string
	_ = json.Unmarshal(patched.Slides[0].ShapeGrid.Rows[0].Cells[0].Shape.Fill, &fill0)
	_ = json.Unmarshal(patched.Slides[0].ShapeGrid.Rows[0].Cells[1].Shape.Fill, &fill1)

	if fill0 != "accent3" {
		t.Errorf("cell[0] fill should be accent3, got %q", fill0)
	}
	if fill1 != "accent2" {
		t.Errorf("cell[1] fill should remain accent2, got %q", fill1)
	}
}

func TestRepairSlide_SplitPattern(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	// Build a deck with one slide containing a 4x3 shape_grid (12 cells).
	deck := map[string]any{
		"template": "midnight-blue",
		"slides": []any{
			map[string]any{
				"layout_id": "slideLayout2",
				"content": []any{
					map[string]any{
						"placeholder_id": "title",
						"type":           "text",
						"text_value":     "Card Grid Overview",
					},
				},
				"shape_grid": map[string]any{
					"columns": 3,
					"rows": []any{
						map[string]any{"cells": []any{
							map[string]any{"shape": map[string]any{"type": "rectangle", "text": "A"}},
							map[string]any{"shape": map[string]any{"type": "rectangle", "text": "B"}},
							map[string]any{"shape": map[string]any{"type": "rectangle", "text": "C"}},
						}},
						map[string]any{"cells": []any{
							map[string]any{"shape": map[string]any{"type": "rectangle", "text": "D"}},
							map[string]any{"shape": map[string]any{"type": "rectangle", "text": "E"}},
							map[string]any{"shape": map[string]any{"type": "rectangle", "text": "F"}},
						}},
						map[string]any{"cells": []any{
							map[string]any{"shape": map[string]any{"type": "rectangle", "text": "G"}},
							map[string]any{"shape": map[string]any{"type": "rectangle", "text": "H"}},
							map[string]any{"shape": map[string]any{"type": "rectangle", "text": "I"}},
						}},
						map[string]any{"cells": []any{
							map[string]any{"shape": map[string]any{"type": "rectangle", "text": "J"}},
							map[string]any{"shape": map[string]any{"type": "rectangle", "text": "K"}},
							map[string]any{"shape": map[string]any{"type": "rectangle", "text": "L"}},
						}},
					},
				},
			},
		},
	}
	deckJSON, _ := json.Marshal(deck)

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(string(deckJSON)),
		"slide_index":  float64(0),
		"fixes": []any{map[string]any{
			"kind": "split_pattern",
			"params": map[string]any{
				"first":        float64(6),
				"second":       float64(6),
				"title_part_2": "(continued)",
			},
		}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if !output.AppliedFixes[0].Applied {
		t.Fatalf("expected split_pattern applied, got: %s", output.AppliedFixes[0].Message)
	}

	// Verify the deck now has 2 slides.
	var patched PresentationInput
	if err := json.Unmarshal(output.PatchedDeck, &patched); err != nil {
		t.Fatalf("unmarshal patched deck: %v", err)
	}
	if len(patched.Slides) != 2 {
		t.Errorf("expected 2 slides after split, got %d", len(patched.Slides))
	}

	// Slide 1 should have 2 rows (6 cells), slide 2 should have 2 rows (6 cells).
	if patched.Slides[0].ShapeGrid == nil {
		t.Fatal("slide 1 has no shape_grid")
	}
	if patched.Slides[1].ShapeGrid == nil {
		t.Fatal("slide 2 has no shape_grid")
	}
	if len(patched.Slides[0].ShapeGrid.Rows) != 2 {
		t.Errorf("slide 1: expected 2 rows, got %d", len(patched.Slides[0].ShapeGrid.Rows))
	}
	if len(patched.Slides[1].ShapeGrid.Rows) != 2 {
		t.Errorf("slide 2: expected 2 rows, got %d", len(patched.Slides[1].ShapeGrid.Rows))
	}

	// Slide 2 title should have the "(continued)" suffix.
	slide2Title := ""
	for _, ci := range patched.Slides[1].Content {
		if ci.PlaceholderID == "title" && ci.TextValue != nil {
			slide2Title = *ci.TextValue
		}
	}
	if slide2Title != "Card Grid Overview (continued)" {
		t.Errorf("slide 2 title = %q, want %q", slide2Title, "Card Grid Overview (continued)")
	}
}

func TestRepairSlide_SplitPattern_NoGrid(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(map[string]any{
		"placeholder_id": "title",
		"type":           "text",
		"text_value":     "No Grid",
	})

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes":        []any{map[string]any{"kind": "split_pattern", "params": map[string]any{"first": float64(3)}}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if output.AppliedFixes[0].Applied {
		t.Error("expected split_pattern not applied for slide without shape_grid")
	}
}

// --- reduce_cell_text tests ---

// gridDeck builds a test deck with one slide containing a shape_grid.
func gridDeck(cellTexts ...any) string {
	cells := make([]any, len(cellTexts))
	for i, t := range cellTexts {
		cells[i] = map[string]any{
			"shape": map[string]any{
				"geometry": "rect",
				"fill":     "accent1",
				"text":     t,
			},
		}
	}
	deck := map[string]any{
		"template": "midnight-blue",
		"slides": []any{
			map[string]any{
				"layout_id": "slideLayout2",
				"content": []any{
					map[string]any{"placeholder_id": "title", "type": "text", "text_value": "Grid"},
				},
				"shape_grid": map[string]any{
					"columns": len(cellTexts),
					"rows": []any{
						map[string]any{"cells": cells},
					},
				},
			},
		},
	}
	b, _ := json.Marshal(deck)
	return string(b)
}

func TestReduceCellText_SimpleString(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := gridDeck("Hello World, this is a long text string")

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes": []any{map[string]any{
			"kind": "reduce_cell_text",
			"params": map[string]any{
				"cell_path": "/slides/0/shape_grid/rows/0/cells/0",
				"max_chars": float64(10),
			},
		}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("tool error: %s", textContent(result))
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !output.AppliedFixes[0].Applied {
		t.Fatalf("expected applied, got: %s", output.AppliedFixes[0].Message)
	}

	// Check the patched cell text.
	var patched PresentationInput
	if err := json.Unmarshal(output.PatchedDeck, &patched); err != nil {
		t.Fatalf("unmarshal patched: %v", err)
	}
	cell := patched.Slides[0].ShapeGrid.Rows[0].Cells[0]
	var text string
	if err := json.Unmarshal(cell.Shape.Text, &text); err != nil {
		t.Fatalf("unmarshal text: %v", err)
	}
	runes := []rune(text)
	if len(runes) > 10 {
		t.Errorf("expected at most 10 runes, got %d: %q", len(runes), text)
	}
	if runes[len(runes)-1] != '…' {
		t.Errorf("expected ellipsis at end, got %q", text)
	}
}

func TestReduceCellText_ObjectForm(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := gridDeck(map[string]any{
		"content": "This text is quite long and needs truncation",
		"bold":    true,
		"size":    float64(14),
	})

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes": []any{map[string]any{
			"kind": "reduce_cell_text",
			"params": map[string]any{
				"cell_path": "/slides/0/shape_grid/rows/0/cells/0",
				"max_chars": float64(15),
			},
		}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !output.AppliedFixes[0].Applied {
		t.Fatalf("expected applied")
	}

	var patched PresentationInput
	if err := json.Unmarshal(output.PatchedDeck, &patched); err != nil {
		t.Fatalf("unmarshal patched: %v", err)
	}
	cell := patched.Slides[0].ShapeGrid.Rows[0].Cells[0]
	var obj map[string]any
	if err := json.Unmarshal(cell.Shape.Text, &obj); err != nil {
		t.Fatalf("unmarshal text obj: %v", err)
	}
	content := obj["content"].(string)
	if len([]rune(content)) > 15 {
		t.Errorf("expected at most 15 runes, got %d: %q", len([]rune(content)), content)
	}
	// Bold should be preserved.
	if obj["bold"] != true {
		t.Error("expected bold to be preserved")
	}
}

func TestReduceCellText_MarkdownEmphasisBroken(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		maxChars int
		wantNo   string // substring that should NOT appear in result
	}{
		{
			name:     "broken bold",
			input:    "Start **bold text** end",
			maxChars: 12,
			wantNo:   "**",
		},
		{
			name:     "broken italic",
			input:    "Start *italic text* end",
			maxChars: 10,
			wantNo:   "*",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := truncateWithEllipsis(tt.input, tt.maxChars)
			runes := []rune(result)
			if len(runes) > tt.maxChars {
				t.Errorf("length %d exceeds max_chars %d: %q", len(runes), tt.maxChars, result)
			}
			// The result should not have orphaned emphasis markers.
			if tt.wantNo != "" {
				count := strings.Count(result, tt.wantNo)
				if tt.wantNo == "*" {
					// Don't count * that are part of **.
					count = strings.Count(strings.ReplaceAll(result, "**", ""), "*")
				}
				if count%2 != 0 {
					t.Errorf("orphaned %q marker in result: %q", tt.wantNo, result)
				}
			}
			if runes[len(runes)-1] != '…' {
				t.Errorf("expected ellipsis at end: %q", result)
			}
		})
	}
}

func TestReduceCellText_AlreadyWithinBudget(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := gridDeck("Short")

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes": []any{map[string]any{
			"kind": "reduce_cell_text",
			"params": map[string]any{
				"cell_path": "/slides/0/shape_grid/rows/0/cells/0",
				"max_chars": float64(100),
			},
		}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if output.AppliedFixes[0].Applied {
		t.Error("expected not applied when text already within budget")
	}
}

func TestReduceCellText_MissingParams(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := gridDeck("Hello")

	tests := []struct {
		name   string
		params map[string]any
	}{
		{"no cell_path", map[string]any{"max_chars": float64(5)}},
		{"no max_chars", map[string]any{"cell_path": "/slides/0/shape_grid/rows/0/cells/0"}},
		{"max_chars too small", map[string]any{"cell_path": "/slides/0/shape_grid/rows/0/cells/0", "max_chars": float64(1)}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
				"presentation": mustParseJSON(deck),
				"slide_index":  float64(0),
				"fixes":        []any{map[string]any{"kind": "reduce_cell_text", "params": tt.params}},
			}))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			var output repairSlideOutput
			if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if output.AppliedFixes[0].Applied {
				t.Error("expected not applied with missing/invalid params")
			}
		})
	}
}

func TestReduceCellText_NoShapeGrid(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := minimalDeck(map[string]any{
		"placeholder_id": "title",
		"type":           "text",
		"text_value":     "No Grid",
	})

	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"slide_index":  float64(0),
		"fixes": []any{map[string]any{
			"kind": "reduce_cell_text",
			"params": map[string]any{
				"cell_path": "/slides/0/shape_grid/rows/0/cells/0",
				"max_chars": float64(5),
			},
		}},
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var output repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(result)), &output); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if output.AppliedFixes[0].Applied {
		t.Error("expected not applied for slide without shape_grid")
	}
}

func TestReduceCellTextPreservesNegatedClaim(t *testing.T) {
	var input PresentationInput
	if err := json.Unmarshal([]byte(gridDeck("Growth did not fall below 12% in FY26")), &input); err != nil {
		t.Fatal(err)
	}
	result := applyRepairFix(&input, 0, repairFixInput{Kind: "reduce_cell_text", Params: map[string]any{
		"cell_path": "/slides/0/shape_grid/rows/0/cells/0", "max_chars": float64(14),
	}})
	if result.Applied || result.Code != "semantic_review_required" {
		t.Fatalf("expected protected no-op, got %+v", result)
	}
	b, _ := json.Marshal(input)
	if !strings.Contains(string(b), "did not fall below 12%") {
		t.Fatalf("semantic fact was changed: %s", b)
	}
}

func TestRepairSlideRejectsStaleRevision(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	result, err := mc.handleRepairSlide(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(minimalDeck(map[string]any{"placeholder_id": "title", "type": "text", "text_value": "Original title"})),
		"slide_index":  float64(0), "expected_revision": "sha256:stale",
		"fixes": []any{map[string]any{"kind": "shorten_title", "params": map[string]any{"max_length": float64(8)}}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || !strings.Contains(textContent(result), "STALE_REVISION") {
		t.Fatalf("expected stale revision error, got %s", textContent(result))
	}
}

// --- Tests for new structured fix kinds ---

func patternSlideInput(patternName string, values map[string]any) PresentationInput {
	valuesJSON, _ := json.Marshal(values)
	return PresentationInput{
		Template: "midnight-blue",
		Slides: []SlideInput{
			{
				LayoutID: "slideLayout2",
				Pattern:  &PatternInput{Name: patternName, Values: valuesJSON},
			},
		},
	}
}

func TestRepairProvideValue(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{
		"columns": 2,
		"rows":    1,
	})

	result := applyRepairFix(&input, 0, repairFixInput{
		Kind:   "provide_value",
		Params: map[string]any{"path": "title", "value": "My Title"},
	})
	if !result.Applied {
		t.Fatalf("expected applied, got: %s", result.Message)
	}

	var vals map[string]any
	_ = json.Unmarshal(input.Slides[0].Pattern.Values, &vals)
	if vals["title"] != "My Title" {
		t.Errorf("title = %v, want 'My Title'", vals["title"])
	}
}

func TestRepairProvideValue_MissingParams(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{"columns": 2})

	result := applyRepairFix(&input, 0, repairFixInput{Kind: "provide_value", Params: map[string]any{"path": "x"}})
	if result.Applied {
		t.Error("expected not applied when value is missing")
	}
}

func TestRepairReplaceValue(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{
		"columns": 10,
		"rows":    1,
	})

	result := applyRepairFix(&input, 0, repairFixInput{
		Kind:   "replace_value",
		Params: map[string]any{"path": "columns", "value": float64(3)},
	})
	if !result.Applied {
		t.Fatalf("expected applied, got: %s", result.Message)
	}

	var vals map[string]any
	_ = json.Unmarshal(input.Slides[0].Pattern.Values, &vals)
	if vals["columns"] != float64(3) {
		t.Errorf("columns = %v, want 3", vals["columns"])
	}
}

func TestRepairReplaceValue_NotFound(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{"columns": 2})

	result := applyRepairFix(&input, 0, repairFixInput{
		Kind:   "replace_value",
		Params: map[string]any{"path": "nonexistent", "value": 1},
	})
	if result.Applied {
		t.Error("expected not applied for nonexistent field")
	}
}

func TestRepairReduceItems(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{
		"cells": []any{"a", "b", "c", "d", "e"},
	})

	result := applyRepairFix(&input, 0, repairFixInput{
		Kind:   "reduce_items",
		Params: map[string]any{"path": "cells", "max_items": float64(3)},
	})
	if !result.Applied {
		t.Fatalf("expected applied, got: %s", result.Message)
	}

	var vals map[string]any
	_ = json.Unmarshal(input.Slides[0].Pattern.Values, &vals)
	arr := vals["cells"].([]any)
	if len(arr) != 3 {
		t.Errorf("cells len = %d, want 3", len(arr))
	}
}

func TestRepairReduceItems_AlreadyWithin(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{
		"cells": []any{"a", "b"},
	})

	result := applyRepairFix(&input, 0, repairFixInput{
		Kind:   "reduce_items",
		Params: map[string]any{"path": "cells", "max_items": float64(5)},
	})
	if result.Applied {
		t.Error("expected not applied when already within limit")
	}
}

func TestRepairAddItems(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{
		"cells": []any{"a"},
	})

	result := applyRepairFix(&input, 0, repairFixInput{
		Kind:   "add_items",
		Params: map[string]any{"path": "cells", "items": []any{"b", "c"}},
	})
	if !result.Applied {
		t.Fatalf("expected applied, got: %s", result.Message)
	}

	var vals map[string]any
	_ = json.Unmarshal(input.Slides[0].Pattern.Values, &vals)
	arr := vals["cells"].([]any)
	if len(arr) != 3 {
		t.Errorf("cells len = %d, want 3", len(arr))
	}
}

func TestRepairResizeList_Truncate(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{
		"cells": []any{"a", "b", "c", "d"},
	})

	result := applyRepairFix(&input, 0, repairFixInput{
		Kind:   "resize_list",
		Params: map[string]any{"path": "cells", "count": float64(2)},
	})
	if !result.Applied {
		t.Fatalf("expected applied, got: %s", result.Message)
	}

	var vals map[string]any
	_ = json.Unmarshal(input.Slides[0].Pattern.Values, &vals)
	arr := vals["cells"].([]any)
	if len(arr) != 2 {
		t.Errorf("cells len = %d, want 2", len(arr))
	}
}

func TestRepairResizeList_TooFew(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{
		"cells": []any{"a"},
	})

	result := applyRepairFix(&input, 0, repairFixInput{
		Kind:   "resize_list",
		Params: map[string]any{"path": "cells", "count": float64(3)},
	})
	if result.Applied {
		t.Error("expected not applied when list is shorter than target")
	}
	if !strings.Contains(result.Message, "add_items") {
		t.Errorf("message should suggest add_items, got: %s", result.Message)
	}
}

func TestRepairRemoveKey(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{
		"columns": 2,
		"bogus":   "value",
	})

	result := applyRepairFix(&input, 0, repairFixInput{
		Kind:   "remove_key",
		Params: map[string]any{"key": "bogus"},
	})
	if !result.Applied {
		t.Fatalf("expected applied, got: %s", result.Message)
	}

	var vals map[string]json.RawMessage
	_ = json.Unmarshal(input.Slides[0].Pattern.Values, &vals)
	if _, exists := vals["bogus"]; exists {
		t.Error("key 'bogus' still present after remove_key")
	}
}

func TestRepairRemoveKey_NotFound(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{"columns": 2})

	result := applyRepairFix(&input, 0, repairFixInput{
		Kind:   "remove_key",
		Params: map[string]any{"key": "nonexistent"},
	})
	if result.Applied {
		t.Error("expected not applied for nonexistent key")
	}
}

func TestRepairRemoveField(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{
		"columns":   2,
		"extra_key": "should_be_removed",
	})

	result := applyRepairFix(&input, 0, repairFixInput{
		Kind:   "remove_field",
		Params: map[string]any{"path": "extra_key"},
	})
	if !result.Applied {
		t.Fatalf("expected applied, got: %s", result.Message)
	}

	var vals map[string]json.RawMessage
	_ = json.Unmarshal(input.Slides[0].Pattern.Values, &vals)
	if _, exists := vals["extra_key"]; exists {
		t.Error("field 'extra_key' still present after remove_field")
	}
}

func TestRepairRemoveField_NotFound(t *testing.T) {
	input := patternSlideInput("card-grid", map[string]any{"columns": 2})

	result := applyRepairFix(&input, 0, repairFixInput{
		Kind:   "remove_field",
		Params: map[string]any{"path": "nonexistent"},
	})
	if result.Applied {
		t.Error("expected not applied for nonexistent field")
	}
}

// textContent extracts the text from the first MCP content block.
func textContent(result *mcp.CallToolResult) string {
	for _, c := range result.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			return tc.Text
		}
	}
	return ""
}

// go-slide-creator-28zf: shorten_title byte-sliced at max_length, producing
// "Workstream 1: Our comprehensive enterprise-wide di" — a mid-word fragment —
// and the deck's SCORE WENT UP for having meaningless titles. Truncation now
// cuts at a word boundary, never mid-rune, and refuses outright when the cut
// would leave a fragment.
func TestShortenTitleAtWordBoundary(t *testing.T) {
	tests := []struct {
		name      string
		title     string
		maxWords  int
		maxLength int
		want      string
		wantTrim  bool
	}{
		{
			name:      "cuts at a word boundary, never mid-word",
			title:     "Workstream 1: Our comprehensive enterprise-wide digital modernisation effort",
			maxLength: 50,
			want:      "Workstream 1: Our comprehensive enterprise-wide",
			wantTrim:  true,
		},
		{
			name:     "word budget",
			title:    "One two three four five six seven eight",
			maxWords: 4,
			want:     "One two three four",
			wantTrim: true,
		},
		{
			name:      "never ends on a function word",
			title:     "Margin did not improve in FY24 despite the pricing reset",
			maxLength: 45,
			want:      "Margin did not improve in FY24",
			wantTrim:  true,
		},
		{
			name:      "drops a dangling colon",
			title:     "Programme: comprehensive enterprise rollout",
			maxLength: 11,
			want:      "Programme",
			wantTrim:  true,
		},
		{
			name:      "already within budget is untouched",
			title:     "Short and sharp",
			maxLength: 50,
			want:      "Short and sharp",
			wantTrim:  false,
		},
		{
			name:      "multi-byte text is never cut mid-rune",
			title:     "Programme für die nächste Generation von Plattformen",
			maxLength: 30,
			want:      "Programme für die nächste",
			wantTrim:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, trimmed := shortenTitleAtWordBoundary(tt.title, tt.maxWords, tt.maxLength)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if trimmed != tt.wantTrim {
				t.Errorf("trimmed = %v, want %v", trimmed, tt.wantTrim)
			}
			if !utf8.ValidString(got) {
				t.Errorf("result is not valid UTF-8: %q", got)
			}
		})
	}
}

// A cut that would leave a fragment must be refused, not applied.
func TestApplyShortenTitle_RefusesFragments(t *testing.T) {
	deckWith := func(title string) *PresentationInput {
		return &PresentationInput{Slides: []SlideInput{{
			Content: []ContentInput{{PlaceholderID: "title", Type: "text", TextValue: strPtr(title)}},
		}}}
	}

	t.Run("missing measured budget refuses rather than retrying a no-op", func(t *testing.T) {
		title := "Q2 FY26 Business Review"
		in := deckWith(title)
		f := applyShortenTitle(in, 0, nil)
		if f.Applied || f.Code != "missing_title_budget" {
			t.Fatalf("missing budget must be an explicit non-applied result: %+v", f)
		}
		if got := *in.Slides[0].Content[0].TextValue; got != title {
			t.Errorf("missing-budget repair changed title to %q", got)
		}
	})

	t.Run("the reported title is refused, not mangled", func(t *testing.T) {
		// Applying HEADLINE_TOO_LONG's directive verbatim rewrote this to
		// "Digital Transformation Programme: A Comprehensive" and the deck's
		// score went UP. Here the year is a protected fact, so the fix refuses;
		// either way the title must come back untouched.
		title := "Digital Transformation Programme: A Comprehensive Enterprise-Wide Initiative For 2026"
		in := deckWith(title)
		f := applyShortenTitle(in, 0, map[string]any{"max_length": 50})

		if f.Applied {
			t.Error("this cut must be refused")
		}
		if f.Code != "semantic_review_required" {
			t.Errorf("code = %q, want semantic_review_required", f.Code)
		}
		if got := *in.Slides[0].Content[0].TextValue; got != title {
			t.Errorf("a refused fix must not modify the title; got %q", got)
		}
	})

	t.Run("losing half the words is refused as a fragment", func(t *testing.T) {
		// No protected facts here, so the fragment guard is what must fire.
		title := "Our comprehensive enterprise wide modernisation effort across every business unit"
		in := deckWith(title)
		f := applyShortenTitle(in, 0, map[string]any{"max_words": 4})

		if f.Applied {
			t.Error("losing half the headline must be refused")
		}
		if f.Code != "semantic_review_required" {
			t.Errorf("code = %q, want semantic_review_required", f.Code)
		}
		if !strings.Contains(f.Message, "rewrite") {
			t.Errorf("message should point at rewriting, got: %s", f.Message)
		}
		if got := *in.Slides[0].Content[0].TextValue; got != title {
			t.Errorf("a refused fix must not modify the title; got %q", got)
		}
	})

	t.Run("fewer than three words remaining is refused", func(t *testing.T) {
		in := deckWith("Alpha beta gamma delta")
		f := applyShortenTitle(in, 0, map[string]any{"max_words": 2})
		if f.Applied {
			t.Error("leaving fewer than three words must be refused")
		}
	})

	t.Run("a mild trim is applied", func(t *testing.T) {
		in := deckWith("Workstream 1: Our comprehensive enterprise-wide digital modernisation effort")
		f := applyShortenTitle(in, 0, map[string]any{"max_length": 50})
		if !f.Applied {
			t.Fatalf("a mild trim should be applied, got %+v", f)
		}
		if got := *in.Slides[0].Content[0].TextValue; got != "Workstream 1: Our comprehensive enterprise-wide" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("max_words from the finding is honoured", func(t *testing.T) {
		// HEADLINE_TOO_LONG describes the problem in words; repair_slide's own
		// description documents max_length. Both must work.
		in := deckWith("One two three four five six seven eight nine ten eleven twelve")
		f := applyShortenTitle(in, 0, map[string]any{"max_words": 9})
		if !f.Applied {
			t.Fatalf("max_words should be honoured, got %+v", f)
		}
		if got := len(strings.Fields(*in.Slides[0].Content[0].TextValue)); got != 9 {
			t.Errorf("kept %d words, want 9", got)
		}
	})
}
