package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// findingAt returns the finding of a code at a path.
func findingAt(t *testing.T, env deckSpecEnvelopeResponse, code, path string) diagnostics.Finding {
	t.Helper()
	for _, f := range env.Findings {
		if strings.HasSuffix(f.Code, code) && f.Path != nil && *f.Path == path {
			return f
		}
	}
	t.Fatalf("no %s at %s: %+v", code, path, env.Findings)
	return diagnostics.Finding{}
}

// go-slide-creator-4mmvb: an option matrix was refused with the option's name
// quoted as the text to shorten; the cause was the detail line on the
// recommended row. The finding now names the removal that clears it, tried on
// the spec, and quotes no symptom's text as the cause.
func TestFitFindingNamesTheCutThatClearsIt(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": decodeSpecObject(t, optionMatrixTightSpec)}))
	f := findingAt(t, env, "BODY_TOO_LONG", "/slides/1")
	// On the spec's template the cheapest line whose removal clears it is the
	// second option's detail, which wraps in that template's face even in the
	// widest option column (go-slide-creator-dwha2).
	//
	// The removal deletes authored text, so it is described, never offered as a
	// patch or marked patch_verified (go-slide-creator-0njvv).
	if f.PatchVerified || f.NextToolCall != nil && f.NextToolCall.Tool == "validate_deck_spec" {
		t.Errorf("a cut that deletes a detail line was offered as a repair: verified=%v call=%+v", f.PatchVerified, f.NextToolCall)
	}
	if !strings.Contains(f.Message, "editorial cut, not a repair") || !strings.Contains(f.Message, "removing /slides/1/options/1/detail (60 characters: ") || !strings.Contains(f.Message, ") would clear this") {
		t.Errorf("the message does not name the cut and the text it deletes: %s", f.Message)
	}
	if text, quoted := f.Evidence["text"]; quoted {
		t.Errorf("the finding quotes one symptom's text as if it were the cause: %v", text)
	}
	for _, raw := range []string{"show_legend", "highlight_label"} {
		if strings.Contains(f.Message, raw) {
			t.Errorf("the advice names %s, which does not shorten an option_matrix: %s", raw, f.Message)
		}
	}
	// The render refusal says the same of the table's height. (From four
	// options each detail of a table that does not fit is a finding of its
	// own, whose patch removes them all.)
	render := renderDeckSpecCall(t, mc, map[string]any{"spec": decodeSpecObject(t, optionMatrixTightSpec)})
	seen := false
	for _, d := range render.Diagnostics {
		if d.Code == "BODY_TOO_LONG" && strings.Contains(d.Message, "needs about") {
			seen = true
			if d.patchVerified || d.NextToolCall != nil && d.NextToolCall.Tool == "validate_deck_spec" {
				t.Errorf("render: an editorial cut was offered as a repair: verified=%v call=%+v", d.patchVerified, d.NextToolCall)
			}
		}
	}
	if !seen {
		t.Errorf("render reports no BODY_TOO_LONG: %+v", render.Diagnostics)
	}

	// When the limit is the number of rows, the finding says so and gives the
	// count that fits: six two-line actions and a decision on a short content
	// area (warm-coral: midnight-blue and studio-rail continue the list on a
	// second slide instead of refusing), where no single line's removal clears
	// it. (Five one-line
	// points on the shortest area were the case here until they fitted,
	// go-slide-creator-vg73u.)
	var actions []any
	for _, a := range []string{
		"Confirm the pilot scope and the success metrics with the regional sales leads and finance",
		"Hire the four-person SMB success pod and agree the onboarding plan with the people team",
		"Report the first retention read-out to the board with the cohort view by customer segment",
		"Migrate the SMB accounts to the new health score and brief every account owner on its use",
		"Agree the escalation path for at-risk accounts with support, product and the finance team",
		"Review the pilot against its success metrics and decide whether to extend it to mid-market",
	} {
		actions = append(actions, map[string]any{"action": a, "owner": "COO", "date": "15 Oct"})
	}
	list := map[string]any{
		"meta": map[string]any{"title": "Counts", "source": "Illustrative"},
		"slides": []any{
			map[string]any{"kind": "title", "title": "Counts every kind documents", "subtitle": "October 2026"},
			map[string]any{"kind": "next_steps", "title": "Six actions start the SMB pilot in October", "actions": actions,
				"decisions": []any{"Approve the €1.2M pod budget for FY27"}},
		},
	}
	// Since the index column is sized for a two-digit index in the heading
	// face (go-slide-creator-c5bqa), warm-coral continues the six actions on a
	// second slide like midnight-blue and studio-rail, instead of refusing
	// them; a refusal must still say how many actions fit.
	listEnv := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": list, "template": "warm-coral"}))
	refused := false
	for _, f := range listEnv.Findings {
		if strings.HasSuffix(f.Code, "BODY_TOO_LONG") && f.Path != nil && *f.Path == "/slides/1" {
			refused = true
			if f.PatchVerified || !strings.Contains(f.Message, "the limit here is the number of actions: 5 fit") {
				t.Errorf("the finding does not say how many actions fit: verified=%v %s", f.PatchVerified, f.Message)
			}
		}
	}
	if !refused {
		findingAt(t, listEnv, "SLIDE_CONTINUED", "/slides/1")
	}
}

// go-slide-creator-vg73u: five options with a detail each were refused on
// a short template with the instruction to shorten "RECOMMENDED", a badge the
// layout writes. The finding says whose text it is and what controls it.
func TestRefusalNamesTextTheLayoutWrote(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	options := []any{}
	for i := 1; i <= 5; i++ {
		options = append(options, map[string]any{"label": fmt.Sprintf("Option %d", i), "detail": "Short detail.", "recommended": i == 2})
	}
	spec := map[string]any{"meta": map[string]any{"title": "Probe"}, "slides": []any{map[string]any{
		"kind": "decision", "title": "We recommend option two for the programme", "options": options, "recommendation": "Take option two.",
	}}}
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec, "template": "harbor-artwork"}))
	// Inherited shrink now names its authored cause instead of the affected
	// badge. The integration finding must offer that verified repair.
	causal := false
	for _, f := range env.Findings {
		if strings.Contains(f.Message, "shorten the text") {
			t.Errorf("the finding asks to shorten text without saying whose: %s", f.Message)
		}
		if !f.PatchVerified && strings.Contains(f.Message, "editorial cut") && strings.Contains(f.Message, "/options/0/detail") {
			causal = true
		}
	}
	if !env.OK && !causal {
		t.Errorf("no finding names the authored cause as an editorial cut: %+v", env.Findings)
	}
	// Preserve the original wording contract independently of which paragraph
	// happens to shrink most on this template version.
	d := semanticDiagnostic{Message: "text renders at 10.8pt, below the 12pt minimum", Evidence: map[string]any{"text": "RECOMMENDED"}}
	ir := &semantic.DeckIR{Slides: []semantic.SlideIR{{Body: map[string]any{"options": options}}}}
	got := readabilitySentence(d, ir, 0)
	if !strings.Contains(got, `"RECOMMENDED", a label the layout writes, not copy from the spec (it marks the option with recommended: true)`) {
		t.Errorf("layout label ownership lost: %s", got)
	}
}

// A collapsed finding's remediation carries every item's budget, in the order
// of paths, not the first item's alone (go-slide-creator-micna).
func TestCollapsedFindingCarriesEveryItemsBudget(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	draft := twelveFlawDraft(t)
	slides := draft["slides"].([]any)
	spec := map[string]any{
		"meta":   map[string]any{"title": "Cloud cost programme", "source": "Billing exports"},
		"slides": []any{slides[0], slides[8]},
	}
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec, "template": "midnight-blue"}))
	steps := findingAt(t, env, diagnostics.CodeSemanticPatternDegraded, "/slides/1/steps/0/description")
	if steps.Remediation == nil || steps.Remediation.Primary.Action != diagnostics.ActionShortenText {
		t.Fatalf("remediation = %+v, want shorten_text", steps.Remediation)
	}
	budgets, _ := steps.Remediation.Primary.Params["max_chars"].([]any)
	if len(budgets) != len(steps.Paths) || len(budgets) != 8 {
		t.Fatalf("max_chars = %v for %d paths, want one budget per step", steps.Remediation.Primary.Params["max_chars"], len(steps.Paths))
	}
	// Every step needs its own words, so no patch is offered: a rewrite is an
	// <instruction>, not a value (go-slide-creator-smnyh). The budgets stay.
	if steps.NextToolCall != nil {
		t.Fatalf("a placeholder patch was offered: %+v", steps.NextToolCall)
	}
	// Beside the budget, only the pattern it belongs to (params.from).
	for key := range steps.Remediation.Primary.Params {
		if key != "max_chars" && key != "from" {
			t.Errorf("the remediation carries more than the budget and its pattern: %v", steps.Remediation.Primary.Params)
		}
	}
	for _, f := range env.Findings {
		if f.Remediation == nil || f.Remediation.Primary == nil {
			continue
		}
		for key := range f.Remediation.Primary.Params {
			if !remedyParamNames[key] {
				t.Errorf("%s: remediation param %q is not a budget or a choice", f.Code, key)
			}
		}
	}
}

// compile_deck_spec answered ok:true beside a blocking diagnostic for
// placeholder copy the product itself emitted (go-slide-creator-327g6): a
// spec that compiles and is not a deck.
func TestCompileDeckSpecIsNotOKBesideABlockingDiagnostic(t *testing.T) {
	spec := map[string]any{"meta": map[string]any{"title": "Draft", "template": "midnight-blue"}, "slides": []any{
		map[string]any{"kind": "title", "title": "Q3 __FILL__ results", "subtitle": "Board, October 2026"},
	}}
	res := mustCall(t, handleCompileDeckSpec, map[string]any{"spec": spec, "include_compiled_json": true})
	var out compileDeckSpecResponse
	structuredInto(t, res.StructuredContent, &out)
	if out.OK || !strings.Contains(out.Error, "exemplar_content") || len(out.CompiledJSON) != 0 {
		t.Errorf("ok=%v error=%q compiled_json=%d bytes, want a refusal that names the placeholder copy", out.OK, out.Error, len(out.CompiledJSON))
	}
	blocking := false
	for _, d := range out.Diagnostics {
		blocking = blocking || d.Blocking
	}
	if !blocking {
		t.Errorf("no blocking diagnostic: %+v", out.Diagnostics)
	}

	clean := mustCall(t, handleCompileDeckSpec, map[string]any{"spec": validSemanticSpec})
	var ok compileDeckSpecResponse
	structuredInto(t, clean.StructuredContent, &ok)
	if !ok.OK || ok.Error != "" {
		t.Errorf("a clean spec no longer compiles ok: %+v", ok)
	}
}

// go-slide-creator-0njvv: an over-full options slide whose shortest detail is
// a condition ("Only if funding is approved") keeps that condition and every
// option after every executable patch: the cheapest removal clears the slide
// but deletes a qualification, so it is described as an editorial cut, never
// offered as a patch or marked patch_verified.
func TestExecutablePatchesKeepQualificationsAndOptions(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	spec := decodeSpecObject(t, optionMatrixTightSpec)
	const condition = "Only if funding is approved; long builds and very high capex"
	options := spec["slides"].([]any)[1].(map[string]any)["options"].([]any)
	options[1].(map[string]any)["detail"] = condition
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}))
	for _, f := range env.Findings {
		if f.NextToolCall == nil || f.NextToolCall.Tool != "validate_deck_spec" {
			if f.PatchVerified {
				t.Errorf("%s: patch_verified without a patch", f.Code)
			}
			continue
		}
		for _, op := range patchOf(t, f.NextToolCall) {
			m, _ := op.(map[string]any)
			path, _ := m["path"].(string)
			if m["op"] == "remove" && (strings.Contains(path, "/options/") || strings.HasSuffix(path, "/detail")) && !strings.Contains(f.Message, "CONTENT_DROPPED") && strings.HasPrefix(f.Code, "INPUT.") && strings.HasSuffix(f.Code, "BODY_TOO_LONG") {
				t.Errorf("%s offers the removal of authored option text %s as a patch: %s", f.Code, path, f.Message)
			}
		}
	}
	f := findingAt(t, env, "BODY_TOO_LONG", "/slides/1")
	if f.PatchVerified || !strings.Contains(f.Message, "editorial cut, not a repair") {
		t.Errorf("the cut that deletes a condition is not editorial: verified=%v %s", f.PatchVerified, f.Message)
	}
}
