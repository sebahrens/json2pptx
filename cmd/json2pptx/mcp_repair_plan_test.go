package main

import (
	"context"
	"encoding/json"
	"github.com/sebahrens/json2pptx/internal/visualqa"
	"sort"
	"strings"
	"testing"

	// Ensure all patterns are registered via init().
	_ "github.com/sebahrens/json2pptx/internal/patterns"
)

func TestProposeRepairsConsumesRealValidateFindings(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := mustParseJSON(minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			// A tail keeps the title past the 28pt comfort floor, which
			// go-slide-creator-gpsyz (ae259b242) lowered from 32pt: the original
			// 134-character wording now fits on two lines and is not flagged.
			"text_value": "Revenue expansion in EMEA improved margins through focused pricing and disciplined channel execution across every region this quarter and every major market segment we serve",
		},
		map[string]any{
			"placeholder_id": "body",
			"type":           "text",
			"text_value":     "Regional margin gains came from revised pricing and a focused partner program.",
		},
	))
	validated, err := mc.handleValidate(context.Background(), makeRequest(map[string]any{"presentation": deck}))
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]json.RawMessage
	data := structuredBytes(t, validated)
	if err := json.Unmarshal(data, &wire); err != nil {
		t.Fatal(err)
	}
	var findings []any
	if len(wire["findings"]) == 0 {
		t.Fatalf("validate_input returned no findings envelope: %s", data)
	}
	if wire["findings"][0] == '[' {
		if err := json.Unmarshal(wire["findings"], &findings); err != nil {
			t.Fatal(err)
		}
	} else {
		var envelope struct {
			Findings []any `json:"findings"`
		}
		if err := json.Unmarshal(wire["findings"], &envelope); err != nil {
			t.Fatal(err)
		}
		findings = envelope.Findings
	}
	seenTitleFit := false
	for _, item := range findings {
		finding, ok := item.(map[string]any)
		if ok && finding["code"] == "INPUT.title_wraps" {
			seenTitleFit = true
		}
	}
	if !seenTitleFit {
		t.Fatalf("real validation did not emit title fit finding: %s", data)
	}
	proposed, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": deck,
		"findings":     findings,
	}))
	if err != nil || proposed.IsError {
		t.Fatalf("propose_repairs failed: err=%v, result=%s", err, textContent(proposed))
	}
	var out proposeRepairsOutput
	if err := json.Unmarshal([]byte(textContent(proposed)), &out); err != nil {
		t.Fatal(err)
	}
	for _, unmapped := range out.Unmapped {
		if unmapped.Code == "INPUT.title_wraps" {
			t.Fatalf("title fit finding from validate_input was unmapped: %+v", unmapped)
		}
	}
	if len(out.Slides) != 1 || out.Slides[0].SlideIndex != 0 {
		t.Fatalf("title fit finding was not routed to slide 0: %+v", out.Slides)
	}
	for _, directive := range out.Slides[0].Directives {
		if directive.Source.Code == "INPUT.title_wraps" {
			if directive.Kind != "shorten_title" || directive.ToolCall == nil || directive.ToolCall.Tool != "repair_slide" {
				t.Fatalf("validate title fit did not produce replayable shorten_title: %+v", directive)
			}
			if directive.Source.Path != "/slides/0/content/0" || directive.Source.Action != "shrink_or_split" || directive.Source.Severity != "warning" {
				t.Fatalf("validation provenance was lost: %+v", directive.Source)
			}
			if _, leaked := directive.Params["kind"]; leaked {
				t.Fatalf("wire-only kind leaked into repair params: %+v", directive.Params)
			}
			repaired, err := mc.handleRepairSlide(context.Background(), makeRequest(directive.ToolCall.ArgsTemplate))
			if err != nil || repaired.IsError {
				t.Fatalf("repair_slide rejected validation-derived directive: err=%v result=%s", err, textContent(repaired))
			}
			var repairOut repairSlideOutput
			if err := json.Unmarshal([]byte(textContent(repaired)), &repairOut); err != nil {
				t.Fatal(err)
			}
			if len(repairOut.AppliedFixes) != 1 || !repairOut.AppliedFixes[0].Applied {
				t.Fatalf("validation-derived fix was not applied: %+v", repairOut.AppliedFixes)
			}
			var patched PresentationInput
			if err := json.Unmarshal(repairOut.PatchedDeck, &patched); err != nil {
				t.Fatal(err)
			}
			got := patched.Slides[0].Content[0].TextValue
			if got == nil {
				t.Fatal("measured title trim produced no text")
			}
			budget, ok := directive.Params["max_chars"].(float64)
			if !ok || budget <= 50 {
				t.Fatalf("validation-derived max_chars must be a measured budget above the old 50-char fallback: %+v", directive.Params)
			}
			if len([]rune(*got)) > int(budget) || len([]rune(*got)) <= 50 || len(strings.Fields(*got)) < 8 {
				t.Fatalf("measured title trim did not honor the %d-char budget without falling back to 50: %q", int(budget), *got)
			}
			return
		}
	}
	t.Fatalf("no title fit directive among %+v", out.Slides[0].Directives)
}

func TestProposeRepairsConsumesValidateRefusalEnvelope(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := mustParseJSON(`{"template":"midnight-blue","slides":[{"layout_id":"section","slide_type":"section","content":[{"placeholder_id":"title","type":"text","text_value":"Market context"},{"placeholder_id":"Section Number","type":"text","text_value":"02"}]}]}`)
	validated, err := mc.handleValidate(context.Background(), makeRequest(map[string]any{"presentation": deck}))
	if err != nil || !validated.IsError {
		t.Fatalf("expected validation refusal: err=%v result=%s", err, textContent(validated))
	}
	var envelope struct {
		Findings []any `json:"findings"`
	}
	data := structuredBytes(t, validated)
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope.Findings) == 0 {
		t.Fatalf("validation refusal returned no findings: %s", data)
	}
	proposed, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": deck,
		"findings":     envelope.Findings,
	}))
	if err != nil || proposed.IsError {
		t.Fatalf("propose_repairs failed: err=%v result=%s", err, textContent(proposed))
	}
	var out proposeRepairsOutput
	if err := json.Unmarshal([]byte(textContent(proposed)), &out); err != nil {
		t.Fatal(err)
	}
	for _, unmapped := range out.Unmapped {
		if unmapped.Code == "INPUT.SECTION_NUMBER_SEQUENCE_MISMATCH" {
			t.Fatalf("section mismatch from validate_input was unmapped: %+v", unmapped)
		}
	}
	for _, slide := range out.Slides {
		for _, directive := range slide.Directives {
			if directive.Source.Code == "INPUT.SECTION_NUMBER_SEQUENCE_MISMATCH" {
				if slide.SlideIndex != 0 || directive.Kind != "provide_value" || directive.Source.Action != "refuse" {
					t.Fatalf("refusal lost target or fix: %+v", directive)
				}
				return
			}
		}
	}
	t.Fatalf("no section-number directive among %+v", out.Slides)
}

func TestProposeRepairsEnvelopeWhereSlideFallback(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := mustParseJSON(minimalDeck(map[string]any{"placeholder_id": "title", "type": "text", "text_value": "Quarterly results"}))
	result, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": deck,
		"findings": []any{map[string]any{
			"id": "input-1", "code": "INPUT.TEST", "category": "INPUT", "severity": "error",
			"message": "Provide a value", "where": map[string]any{"slide": 0},
			"remediation": map[string]any{"primary": map[string]any{
				"action": "replace_value", "params": map[string]any{"kind": "provide_value", "value": "01"},
			}},
		}},
	}))
	if err != nil || result.IsError {
		t.Fatalf("propose_repairs failed: err=%v result=%s", err, textContent(result))
	}
	var out proposeRepairsOutput
	if err := json.Unmarshal([]byte(textContent(result)), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Slides) != 1 || len(out.Slides[0].Directives) != 1 {
		t.Fatalf("where.slide did not route finding: %+v", out)
	}
	directive := out.Slides[0].Directives[0]
	if directive.Kind != "provide_value" || directive.Source.Type != "fit" || directive.Source.Severity != "error" {
		t.Fatalf("envelope finding misclassified: %+v", directive)
	}
}

func TestProposeRepairsDiagnosticWithoutRepairIsNotVisualQA(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := mustParseJSON(minimalDeck(map[string]any{"placeholder_id": "title", "type": "text", "text_value": "Quarterly results"}))
	result, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": deck,
		"findings": []any{map[string]any{
			"code": "INPUT.TEST", "category": "INPUT", "severity": "info",
			"slide_index": 0, "message": "Manual review required",
		}},
	}))
	if err != nil || result.IsError {
		t.Fatalf("propose_repairs failed: err=%v result=%s", err, textContent(result))
	}
	var out proposeRepairsOutput
	if err := json.Unmarshal([]byte(textContent(result)), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Unmapped) != 1 || out.Unmapped[0].Reason != "no_fix_attached" || out.Unmapped[0].Code != "INPUT.TEST" {
		t.Fatalf("diagnostic finding was misrouted as visual QA: %+v", out)
	}
}

// TestProposeRepairs_FitFindingProducesRankedDirective verifies that a single
// fit finding with an attached fix is translated into a directive routed to
// the correct slide, with the fix kind preserved and a tool_call generated.
func TestProposeRepairs_FitFindingProducesRankedDirective(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "A reasonably long title that should be shortened by the repair tool",
		},
	)

	findings := []any{
		map[string]any{
			"path":    "/slides/0/content/title",
			"code":    "TEXT_OVERFLOW",
			"message": "title overflows allowed extent",
			"action":  "shrink_or_split",
			"fix": map[string]any{
				"kind": "shorten_title",
				"params": map[string]any{
					"max_length": float64(30),
				},
			},
		},
	}

	result, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"findings":     findings,
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var out proposeRepairsOutput
	if err := json.Unmarshal([]byte(textContent(result)), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(out.Slides) != 1 {
		t.Fatalf("expected 1 slide entry, got %d", len(out.Slides))
	}
	slide := out.Slides[0]
	if slide.SlideIndex != 0 {
		t.Errorf("expected slide_index=0, got %d", slide.SlideIndex)
	}
	if slide.FindingCount != 1 {
		t.Errorf("expected finding_count=1, got %d", slide.FindingCount)
	}
	if len(slide.Directives) != 1 {
		t.Fatalf("expected 1 directive, got %d", len(slide.Directives))
	}

	d := slide.Directives[0]
	if d.Kind != "shorten_title" {
		t.Errorf("expected kind=shorten_title, got %q", d.Kind)
	}
	if d.Rank != 0 {
		t.Errorf("expected rank=0, got %d", d.Rank)
	}
	if d.Source.Type != "fit" {
		t.Errorf("expected source.type=fit, got %q", d.Source.Type)
	}
	if d.Source.Code != "TEXT_OVERFLOW" {
		t.Errorf("expected source.code=TEXT_OVERFLOW, got %q", d.Source.Code)
	}
	if d.Source.Action != "shrink_or_split" {
		t.Errorf("expected source.action=shrink_or_split, got %q", d.Source.Action)
	}
	if d.Source.Severity != "warning" {
		t.Errorf("expected severity=warning, got %q", d.Source.Severity)
	}
	if d.ToolCall == nil || d.ToolCall.Tool != "repair_slide" {
		t.Fatalf("expected tool_call to repair_slide, got %#v", d.ToolCall)
	}

	// Verify the tool_call carries a directly-applyable fix payload.
	fixes, _ := d.ToolCall.ArgsTemplate["fixes"].([]any)
	if len(fixes) != 1 {
		t.Fatalf("expected 1 fix in tool_call.fixes, got %d", len(fixes))
	}
	fixObj, _ := fixes[0].(map[string]any)
	if fixObj["kind"] != "shorten_title" {
		t.Errorf("expected tool_call fix kind=shorten_title, got %v", fixObj["kind"])
	}

	if out.Summary.TotalFindings != 1 || out.Summary.MappedFindings != 1 || out.Summary.UnmappedFindings != 0 {
		t.Errorf("unexpected summary: %+v", out.Summary)
	}
	if slide.BatchToolCall == nil {
		t.Fatal("expected batch_tool_call to be populated")
	}
	if v, ok := slide.BatchToolCall.ArgsTemplate["slide_index"].(float64); !ok || int(v) != 0 {
		t.Errorf("expected batch slide_index=0, got %v (%T)", slide.BatchToolCall.ArgsTemplate["slide_index"], slide.BatchToolCall.ArgsTemplate["slide_index"])
	}
}

// TestProposeRepairs_VisualFindingUsesCategoryMapping verifies that a visual
// QA finding without explicit suggested_fixes falls back to the canonical
// category→fix mapping.
func TestProposeRepairs_VisualFindingUsesCategoryMapping(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "Title",
		},
	)

	findings := []any{
		map[string]any{
			"slide_index": float64(0),
			"slide_type":  "content",
			"severity":    "P1",
			"category":    "text_overflow",
			"description": "Body text wraps under footer",
		},
	}

	result, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"findings":     findings,
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var out proposeRepairsOutput
	if err := json.Unmarshal([]byte(textContent(result)), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(out.Slides) != 1 {
		t.Fatalf("expected 1 slide entry, got %d", len(out.Slides))
	}
	// text_overflow → reduce_cell_text, split_at_row, reshape_grid (3 candidates).
	if len(out.Slides[0].Directives) != 3 {
		t.Fatalf("expected 3 directives from category mapping, got %d", len(out.Slides[0].Directives))
	}

	kinds := make([]string, 0, len(out.Slides[0].Directives))
	for _, d := range out.Slides[0].Directives {
		kinds = append(kinds, d.Kind)
		if d.Source.Type != "visual" {
			t.Errorf("expected source.type=visual, got %q", d.Source.Type)
		}
		if d.Source.Category != "text_overflow" {
			t.Errorf("expected source.category=text_overflow, got %q", d.Source.Category)
		}
		if d.Source.Severity != "P1" {
			t.Errorf("expected severity=P1, got %q", d.Source.Severity)
		}
	}
	// Order from visualqa.SuggestedFixesForCategory should be preserved.
	wantPrefix := []string{"reduce_cell_text", "split_at_row", "reshape_grid"}
	for i, w := range wantPrefix {
		if kinds[i] != w {
			t.Errorf("directive %d: expected %q, got %q (full=%v)", i, w, kinds[i], kinds)
		}
	}
}

// TestProposeRepairs_ReviewOnlyCategoryUnmapped checks that visual QA
// categories with no fix mapping land in unmapped[].
func TestProposeRepairs_ReviewOnlyCategoryUnmapped(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := minimalDeck(
		map[string]any{"placeholder_id": "title", "type": "text", "text_value": "T"},
	)
	findings := []any{
		map[string]any{
			"slide_index": float64(0),
			"slide_type":  "content",
			"severity":    "P2",
			"category":    "image_quality",
			"description": "Image is blurry",
		},
	}

	result, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"findings":     findings,
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var out proposeRepairsOutput
	if err := json.Unmarshal([]byte(textContent(result)), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(out.Slides) != 0 {
		t.Errorf("expected 0 slide entries (all unmapped), got %d", len(out.Slides))
	}
	if len(out.Unmapped) != 1 {
		t.Fatalf("expected 1 unmapped entry, got %d", len(out.Unmapped))
	}
	if out.Unmapped[0].Reason != "review_only_category" {
		t.Errorf("expected reason=review_only_category, got %q", out.Unmapped[0].Reason)
	}
	if out.Unmapped[0].Category != "image_quality" {
		t.Errorf("expected category=image_quality, got %q", out.Unmapped[0].Category)
	}
	if out.Summary.UnmappedFindings != 1 || out.Summary.MappedFindings != 0 {
		t.Errorf("unexpected summary: %+v", out.Summary)
	}
}

// TestProposeRepairs_RankingPrioritizesRefuseAction verifies that findings
// with higher action rank (refuse > shrink_or_split > review) end up first.
func TestProposeRepairs_RankingPrioritizesRefuseAction(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := minimalDeck(
		map[string]any{"placeholder_id": "title", "type": "text", "text_value": "T"},
	)

	findings := []any{
		// Lowest-severity finding first to make sure ordering doesn't just
		// preserve input order.
		map[string]any{
			"path":    "/slides/0/content/title",
			"code":    "INFO_THING",
			"action":  "info",
			"message": "info",
			"fix": map[string]any{
				"kind":   "shorten_title",
				"params": map[string]any{"max_length": float64(40)},
			},
		},
		// Highest-severity should win.
		map[string]any{
			"path":    "/slides/0/content/title",
			"code":    "REFUSE_CODE",
			"action":  "refuse",
			"message": "refuse",
			"fix": map[string]any{
				"kind":   "swap_layout",
				"params": map[string]any{"layout_id": "slideLayout1"},
			},
		},
		map[string]any{
			"path":    "/slides/0/content/title",
			"code":    "WARN_CODE",
			"action":  "shrink_or_split",
			"message": "warn",
			"fix": map[string]any{
				"kind":   "reduce_text",
				"params": map[string]any{"max_length": float64(20)},
			},
		},
	}

	result, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"findings":     findings,
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var out proposeRepairsOutput
	if err := json.Unmarshal([]byte(textContent(result)), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(out.Slides) != 1 {
		t.Fatalf("expected 1 slide, got %d", len(out.Slides))
	}
	dirs := out.Slides[0].Directives
	if len(dirs) != 3 {
		t.Fatalf("expected 3 directives, got %d", len(dirs))
	}
	if dirs[0].Source.Action != "refuse" || dirs[0].Rank != 0 {
		t.Errorf("expected first directive to be the refuse-action one, got action=%q rank=%d", dirs[0].Source.Action, dirs[0].Rank)
	}
	if dirs[1].Source.Action != "shrink_or_split" {
		t.Errorf("expected second directive to be shrink_or_split, got %q", dirs[1].Source.Action)
	}
	if dirs[2].Source.Action != "info" {
		t.Errorf("expected third directive to be info, got %q", dirs[2].Source.Action)
	}
}

// TestProposeRepairs_NonRepairKindUnmapped verifies that fix.kind values not in
// the executable vocabulary leave the directive path. A REGISTERED advisory kind
// ("adopt_pattern") lands in advisory[] with guidance; only an unregistered kind
// is unmapped (go-slide-creator-ui4c).
func TestProposeRepairs_NonRepairKindUnmapped(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := minimalDeck(
		map[string]any{"placeholder_id": "title", "type": "text", "text_value": "T"},
	)
	findings := []any{
		map[string]any{
			"path":    "/slides/0/shape_grid",
			"code":    "PATTERN_RECOMMENDED",
			"action":  "review",
			"message": "consider adopting a named pattern",
			"fix": map[string]any{
				"kind":   "adopt_pattern",
				"params": map[string]any{"filled_slots": 3},
			},
		},
	}

	result, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"findings":     findings,
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var out proposeRepairsOutput
	if err := json.Unmarshal([]byte(textContent(result)), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(out.Slides) != 0 {
		t.Errorf("expected 0 slide entries (kind not executable), got %d", len(out.Slides))
	}
	if len(out.Unmapped) != 0 {
		t.Errorf("a registered advisory kind must not be reported as unmapped: %+v", out.Unmapped)
	}
	if len(out.Advisory) != 1 {
		t.Fatalf("expected 1 advisory finding, got %+v", out.Advisory)
	}
	if !strings.HasPrefix(out.Advisory[0].Reason, "advisory_fix_kind:") {
		t.Errorf("expected advisory_fix_kind prefix, got %q", out.Advisory[0].Reason)
	}
	if out.Advisory[0].Guidance == "" {
		t.Error("advisory finding carries no guidance — the agent is left with nothing")
	}
	if out.Summary.AdvisoryFindings != 1 {
		t.Errorf("summary.advisory_findings = %d, want 1", out.Summary.AdvisoryFindings)
	}
}

// TestProposeRepairs_GroupsBySlide verifies that findings spanning multiple
// slides each land in their own slide bucket.
func TestProposeRepairs_GroupsBySlide(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	// Build a 2-slide deck.
	deck := map[string]any{
		"template": "midnight-blue",
		"slides": []map[string]any{
			{"layout_id": "slideLayout2", "content": []map[string]any{
				{"placeholder_id": "title", "type": "text", "text_value": "T1"},
			}},
			{"layout_id": "slideLayout2", "content": []map[string]any{
				{"placeholder_id": "title", "type": "text", "text_value": "T2"},
			}},
		},
	}
	deckBytes, _ := json.Marshal(deck)

	findings := []any{
		map[string]any{
			"path":   "/slides/1/content/title",
			"code":   "TEXT_OVERFLOW",
			"action": "shrink_or_split",
			"fix":    map[string]any{"kind": "shorten_title", "params": map[string]any{"max_length": float64(15)}},
		},
		map[string]any{
			"path":   "/slides/0/content/title",
			"code":   "TEXT_OVERFLOW",
			"action": "shrink_or_split",
			"fix":    map[string]any{"kind": "shorten_title", "params": map[string]any{"max_length": float64(15)}},
		},
	}

	result, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(string(deckBytes)),
		"findings":     findings,
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var out proposeRepairsOutput
	if err := json.Unmarshal([]byte(textContent(result)), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(out.Slides) != 2 {
		t.Fatalf("expected 2 slide entries, got %d", len(out.Slides))
	}
	indices := make([]int, 0, len(out.Slides))
	for _, s := range out.Slides {
		indices = append(indices, s.SlideIndex)
	}
	sort.Ints(indices)
	if len(indices) < 2 || indices[0] != 0 || indices[1] != 1 {
		t.Errorf("expected slide indices [0,1], got %v", indices)
	}
	if out.Summary.SlidesAffected != 2 {
		t.Errorf("expected slides_affected=2, got %d", out.Summary.SlidesAffected)
	}
}

// TestProposeRepairs_DoesNotMutateDeck verifies that the deck JSON passed in
// is not mutated by the propose call — it's a read-only planner.
func TestProposeRepairs_DoesNotMutateDeck(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "A long title that would normally be shortened",
		},
	)
	originalDeck := deck

	findings := []any{
		map[string]any{
			"path":   "/slides/0/content/title",
			"code":   "TEXT_OVERFLOW",
			"action": "shrink_or_split",
			"fix":    map[string]any{"kind": "shorten_title", "params": map[string]any{"max_length": float64(10)}},
		},
	}

	parsed := mustParseJSON(deck)
	_, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": parsed,
		"findings":     findings,
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The input deck JSON string should be unchanged structurally — round-trip
	// via JSON and compare.
	roundTripped, _ := json.Marshal(parsed)
	var original map[string]any
	_ = json.Unmarshal([]byte(originalDeck), &original)
	originalRound, _ := json.Marshal(original)
	if string(roundTripped) != string(originalRound) {
		t.Errorf("expected deck JSON to be unchanged.\noriginal: %s\nafter:    %s", originalRound, roundTripped)
	}
}

// TestProposeRepairs_MissingFindings rejects calls without a findings array.
func TestProposeRepairs_MissingFindings(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())
	deck := minimalDeck(
		map[string]any{"placeholder_id": "title", "type": "text", "text_value": "T"},
	)
	result, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatalf("expected error result when findings missing")
	}
}

// TestProposeRepairs_RegisteredInCatalog ensures the new tool is wired into
// mcpToolCatalog so capabilities responses stay truthful.
func TestProposeRepairs_RegisteredInCatalog(t *testing.T) {
	for _, e := range mcpToolCatalog() {
		if e.Name == "propose_repairs" {
			return
		}
	}
	t.Fatalf("propose_repairs not present in mcpToolCatalog()")
}

// TestProposeRepairs_IconFindingsHandledAsUnmapped verifies that the
// structured per-icon findings emitted by resolveIconPaths flow through
// propose_repairs without crashing. ICON_* codes don't yet map to a
// repair_slide fix kind (the broken icon needs an agent decision: bundled
// name, alternate path, URL, or inline svg_data), so they should appear in
// the `unmapped` bucket with their slide_index, code, path, and message
// preserved so the agent can act on each one individually.
func TestProposeRepairs_IconFindingsHandledAsUnmapped(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{"placeholder_id": "title", "type": "text", "text_value": "T"},
	)

	findings := []any{
		map[string]any{
			"path":     "/slides/0/shape_grid/rows/0/cells/0/icon",
			"code":     "ICON_PATH",
			"message":  `icon path "missing.svg": no such file`,
			"severity": "error",
		},
		map[string]any{
			"path":     "/slides/0/shape_grid/rows/0/cells/1/icon",
			"code":     "ICON_AMBIGUOUS",
			"message":  "icon must have exactly one of 'name', 'path', 'url', or 'svg_data'",
			"severity": "error",
		},
		map[string]any{
			"path":     "/slides/0/shape_grid/rows/0/cells/2/icon",
			"code":     "ICON_MISSING",
			"message":  "icon must have one of 'name', 'path', 'url', or 'svg_data'",
			"severity": "error",
		},
	}

	result, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"findings":     findings,
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %s", textContent(result))
	}

	var out proposeRepairsOutput
	if err := json.Unmarshal([]byte(textContent(result)), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if out.Summary.TotalFindings != 3 {
		t.Errorf("expected 3 total findings, got %d", out.Summary.TotalFindings)
	}
	if out.Summary.UnmappedFindings != 3 {
		t.Errorf("expected 3 unmapped findings, got %d", out.Summary.UnmappedFindings)
	}
	if out.Summary.MappedFindings != 0 {
		t.Errorf("expected 0 mapped findings, got %d", out.Summary.MappedFindings)
	}
	if len(out.Unmapped) != 3 {
		t.Fatalf("expected 3 entries in unmapped, got %d", len(out.Unmapped))
	}

	for _, u := range out.Unmapped {
		if !strings.HasPrefix(u.Code, "ICON_") {
			t.Errorf("expected ICON_* code, got %q", u.Code)
		}
		if u.Path == "" {
			t.Errorf("expected non-empty path for code %s", u.Code)
		}
		if u.SlideIndex == nil || *u.SlideIndex != 0 {
			t.Errorf("expected slide_index=0 in unmapped entry for %s, got %v", u.Code, u.SlideIndex)
		}
		if u.Reason != "no_fix_attached" {
			t.Errorf("expected reason=no_fix_attached, got %q", u.Reason)
		}
	}
}

// TestProposeRepairs_ToolCallRoundTripsToRepairSlide verifies the contract bug
// fix: emitted directive tool_calls and per-slide batch_tool_calls must carry
// a `presentation` arg so an agent can submit them verbatim to repair_slide.
// Without this, repair_slide rejects every emitted call with
// MISSING_PARAMETER "presentation is required".
func TestProposeRepairs_ToolCallRoundTripsToRepairSlide(t *testing.T) {
	mc := newTestMC(t, withLoopSessions())

	deck := minimalDeck(
		map[string]any{
			"placeholder_id": "title",
			"type":           "text",
			"text_value":     "A reasonably long title that should be shortened by the repair tool",
		},
	)

	findings := []any{
		map[string]any{
			"path":    "/slides/0/content/title",
			"code":    "TEXT_OVERFLOW",
			"message": "title overflows allowed extent",
			"action":  "shrink_or_split",
			"fix": map[string]any{
				"kind": "shorten_title",
				// A budget that keeps most of the headline: shorten_title
				// refuses a cut that would leave a fragment, so a round-trip
				// fixture must ask for a sane trim (go-slide-creator-28zf).
				"params": map[string]any{"max_length": float64(55)},
			},
		},
	}

	result, err := mc.handleProposeRepairs(context.Background(), makeRequest(map[string]any{
		"presentation": mustParseJSON(deck),
		"findings":     findings,
	}))
	if err != nil {
		t.Fatalf("propose_repairs unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("propose_repairs tool error: %s", textContent(result))
	}

	var out proposeRepairsOutput
	if err := json.Unmarshal([]byte(textContent(result)), &out); err != nil {
		t.Fatalf("unmarshal proposeRepairs: %v", err)
	}
	if len(out.Slides) != 1 || len(out.Slides[0].Directives) == 0 {
		t.Fatalf("expected at least one directive, got %+v", out.Slides)
	}

	directive := out.Slides[0].Directives[0]
	if directive.ToolCall == nil {
		t.Fatal("expected directive.ToolCall to be populated")
	}

	// Assert the per-directive tool_call carries presentation, slide_index, fixes.
	directiveArgs := directive.ToolCall.ArgsTemplate
	if _, ok := directiveArgs["presentation"].(map[string]any); !ok {
		t.Fatalf("directive.ToolCall.ArgsTemplate missing presentation object; got keys=%v", argKeys(directiveArgs))
	}
	if _, ok := directiveArgs["slide_index"]; !ok {
		t.Errorf("directive.ToolCall.ArgsTemplate missing slide_index")
	}
	if _, ok := directiveArgs["fixes"].([]any); !ok {
		t.Errorf("directive.ToolCall.ArgsTemplate missing fixes array")
	}

	// Round-trip: feed the directive's tool_call args directly into
	// handleRepairSlide and confirm it succeeds (no MISSING_PARAMETER).
	repairResult, err := mc.handleRepairSlide(context.Background(), makeRequest(directiveArgs))
	if err != nil {
		t.Fatalf("repair_slide round-trip unexpected error: %v", err)
	}
	if repairResult.IsError {
		t.Fatalf("repair_slide rejected propose_repairs tool_call: %s", textContent(repairResult))
	}
	var repairOut repairSlideOutput
	if err := json.Unmarshal([]byte(textContent(repairResult)), &repairOut); err != nil {
		t.Fatalf("unmarshal repair_slide: %v", err)
	}
	if len(repairOut.AppliedFixes) == 0 || !repairOut.AppliedFixes[0].Applied {
		t.Errorf("expected shorten_title to be applied by repair_slide, got %+v", repairOut.AppliedFixes)
	}

	// Assert the batch_tool_call also carries presentation, then round-trip it.
	batch := out.Slides[0].BatchToolCall
	if batch == nil {
		t.Fatal("expected batch_tool_call to be populated")
	}
	if _, ok := batch.ArgsTemplate["presentation"].(map[string]any); !ok {
		t.Fatalf("batch_tool_call.ArgsTemplate missing presentation object; got keys=%v", argKeys(batch.ArgsTemplate))
	}
	batchResult, err := mc.handleRepairSlide(context.Background(), makeRequest(batch.ArgsTemplate))
	if err != nil {
		t.Fatalf("repair_slide batch round-trip unexpected error: %v", err)
	}
	if batchResult.IsError {
		t.Fatalf("repair_slide rejected batch_tool_call: %s", textContent(batchResult))
	}
}

func argKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestProposeRepairsBindsRevisionTargetAndDeduplicates(t *testing.T) {
	deck := PresentationInput{Template: "midnight-blue", Slides: []SlideInput{{LayoutID: "content", Content: []ContentInput{{PlaceholderID: "title", Type: "text", TextValue: strPtr("A title that is too long")}}}}}
	idx := 0
	f := proposeRepairsFinding{SlideIndex: &idx, Severity: "P1", Category: "visual_hierarchy", Description: "title hierarchy", SuggestedFixes: []visualqa.SuggestedFix{{Kind: "swap_layout", Params: map[string]any{"layout_id": "title-and-content"}}}}
	out := proposeRepairs(&deck, []proposeRepairsFinding{f, f})
	if len(out.Slides) != 1 || len(out.Slides[0].Directives) != 1 {
		t.Fatalf("expected one deduplicated directive: %+v", out)
	}
	d := out.Slides[0].Directives[0]
	if d.Preconditions.Revision == "" || d.Target.Path != "/slides/0" {
		t.Fatalf("missing bound target/precondition: %+v", d)
	}
	if got := d.ToolCall.ArgsTemplate["expected_revision"]; got != d.Preconditions.Revision {
		t.Fatalf("tool call revision = %v", got)
	}
}
