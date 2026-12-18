package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// archOnShortSpec is list_slide_kinds' architecture example pinned to the
// harbor-artwork template, the review's reproduction (made on a short
// template): its first tier's items render under the 12pt card-body floor
// (go-slide-creator-b7qqg.3/.4). It carries a source line since
// go-slide-creator-me53q: a one-line takeaway reserves 17pt less than it did,
// and without the source line the four tiers fit.
// Since go-slide-creator-6h1fy a tier's items are drawn as component blocks,
// which the example fits; the reproduction keeps the joined detail line by
// giving the first tier an item past the 40-character component budget and
// the second a description, so no tier has components. The widened
// harbor-artwork body frames hold the old 46-character item, so the item is
// 78 characters (the tier then renders at 11.3pt).
const archOnShortSpec = `{"meta":{"template":"harbor-artwork","title":"Architecture validation mismatch"},"slides":[{"kind":"architecture","rails":["Security & compliance","Cost governance"],"source":"Platform architecture review","takeaway":"Every tier ships independently; the rails are owned centrally.","takeaway_placement":"band","tiers":[{"items":["Web console","Mobile approvals","Partner portal for resellers, distributors, integrators and agencies worldwide"],"label":"Experience"},{"description":"Orders, pricing, fulfilment, identity","label":"Services"},{"description":"Event stream, warehouse, feature store","label":"Data"},{"description":"Kubernetes, observability, secrets","label":"Platform"}],"title":"Four tiers, two concerns that cut across them"}]}`

// wantArchPatch is the cut both surfaces must describe, tried on the spec
// before it is described: the smallest cut that clears the refused tier — the
// shortest item whose removal does (go-slide-creator-4mmvb). It deletes authored text, so it is an
// editorial cut in the message, not an offered patch (go-slide-creator-0njvv).
var wantArchPatch = []any{map[string]any{"op": "remove", "path": "/slides/0/tiers/0/items/0"}}

// wantArchAlternative: the finding never advises the kind's plain text layout
// (go-slide-creator-kkjeo); it names the cut it verified instead.
const wantArchAlternative = "editorial cut, not a repair (it deletes authored text; your decision, not applied): removing /slides/0/tiers/0/items/0"

func decodeSpecObject(t *testing.T, raw string) map[string]any {
	t.Helper()
	var spec map[string]any
	if err := json.Unmarshal([]byte(raw), &spec); err != nil {
		t.Fatal(err)
	}
	return spec
}

func patchOf(t *testing.T, call any) []any {
	t.Helper()
	b, _ := json.Marshal(call)
	var c struct {
		Tool         string `json:"tool"`
		ArgsTemplate struct {
			DeckID string `json:"deck_id"`
			Patch  []any  `json:"patch"`
		} `json:"args_template"`
	}
	if err := json.Unmarshal(b, &c); err != nil || c.Tool != "validate_deck_spec" || c.ArgsTemplate.DeckID == "" {
		t.Fatalf("next_tool_call is not a validate_deck_spec patch on a deck_id: %s", b)
	}
	return c.ArgsTemplate.Patch
}

// go-slide-creator-b7qqg.3: validate must refuse what render refuses, at the
// authored field.
func TestValidateDeckSpecRefusesUnreadableGridTextLikeRender(t *testing.T) {
	ctx := context.Background()
	mc := newTestMC(t, withDeckHandles())
	res, err := mc.handleValidateDeckSpec(ctx, makeRequest(map[string]any{"spec": decodeSpecObject(t, archOnShortSpec)}))
	if err != nil {
		t.Fatal(err)
	}
	var env deckSpecEnvelopeResponse
	structuredInto(t, res.StructuredContent, &env)
	if env.OK {
		t.Fatalf("validate approved a deck render refuses: %+v", env.Findings)
	}
	var found *diagnostics.Finding
	for i := range env.Findings {
		if env.Findings[i].Code == "INPUT.TEXT_BELOW_READABLE_MIN" {
			found = &env.Findings[i]
		}
	}
	if found == nil || found.Severity != diagnostics.SeverityError {
		t.Fatalf("want an error-severity INPUT.TEXT_BELOW_READABLE_MIN, got %+v", env.Findings)
	}
	if found.Path == nil || *found.Path != "/slides/0/tiers/0/items" {
		t.Errorf("path = %v, want the authored field /slides/0/tiers/0/items", found.Path)
	}
	if found.Evidence["measured"] == nil || found.Evidence["allowed"] == nil {
		t.Errorf("finding lacks measured/allowed evidence: %+v", found.Evidence)
	}
	if found.PatchVerified || (found.NextToolCall != nil && found.NextToolCall.Tool == "validate_deck_spec") {
		t.Errorf("a cut that deletes an item was offered as a patch: verified=%v call=%+v", found.PatchVerified, found.NextToolCall)
	}
	if !strings.Contains(found.Message, wantArchAlternative) || strings.Contains(found.Message, "layout to") {
		t.Errorf("the finding names no editorial cut (or advises a layout switch): %s", found.Message)
	}
	if found.Remediation != nil && found.Remediation.Primary.Action == diagnostics.ActionApplyPatch {
		t.Errorf("remediation = %+v, want no apply_patch for a cut that deletes text", found.Remediation)
	}
}

// go-slide-creator-b7qqg.4: the render refusal keeps its code, severity,
// authored path, measurement and an executable follow-up, and the follow-up
// renders.
func TestRenderDeckSpecRefusalIsSourceAddressedAndRepairable(t *testing.T) {
	ctx := context.Background()
	mc := newTestMC(t, withDeckHandles())
	res, err := mc.handleRenderDeckSpec(ctx, makeRequest(map[string]any{"spec": decodeSpecObject(t, archOnShortSpec)}))
	if err != nil {
		t.Fatal(err)
	}
	var render renderDeckSpecResponse
	structuredInto(t, res.StructuredContent, &render)
	if render.OK || !res.IsError {
		t.Fatalf("render should refuse the unreadable tier: %+v", render)
	}
	var d *semanticDiagnostic
	for i := range render.Diagnostics {
		if render.Diagnostics[i].Code == "TEXT_BELOW_READABLE_MIN" {
			d = &render.Diagnostics[i]
		}
	}
	if d == nil {
		t.Fatalf("refusal left no diagnostic, only error %q", render.Error)
	}
	if d.Severity != "error" || d.Action != "refuse" {
		t.Errorf("severity/action = %s/%s, want error/refuse", d.Severity, d.Action)
	}
	if d.SemanticPath != "slides[0].tiers[0].items" {
		t.Errorf("semantic_path = %q, want slides[0].tiers[0].items", d.SemanticPath)
	}
	if !strings.Contains(d.RawPath, "/rendered_shapes/") && !strings.Contains(d.RawPath, "/pattern/rows/") {
		t.Errorf("raw_path = %q, want the generated locator kept as evidence", d.RawPath)
	}
	measured, _ := d.Evidence["measured"].(map[string]any)
	allowed, _ := d.Evidence["allowed"].(map[string]any)
	if measured["font_pt"] != 11.28 || allowed["min_font_pt"] != 12.0 {
		t.Errorf("evidence = %+v, want measured 11.28pt (the first tier on harbor-artwork) against allowed 12pt", d.Evidence)
	}
	if d.Evidence["text"] != "Web console, Mobile approvals, Partner portal for resellers, distributors, integrators and agencies worldwide" {
		t.Errorf("evidence.text = %v", d.Evidence["text"])
	}
	if d.patchVerified || (d.NextToolCall != nil && d.NextToolCall.Tool == "validate_deck_spec") {
		t.Fatalf("a cut that deletes an item was offered as a patch: verified=%v call=%+v", d.patchVerified, d.NextToolCall)
	}
	if !strings.Contains(d.Message, wantArchAlternative) {
		t.Errorf("the refusal names no editorial cut: %s", d.Message)
	}

	// The author decides to take the cut the message describes: apply it, then
	// render the stored deck.
	patch := wantArchPatch
	vres, err := mc.handleValidateDeckSpec(ctx, makeRequest(map[string]any{"deck_id": render.DeckID, "patch": patch}))
	if err != nil {
		t.Fatal(err)
	}
	var env deckSpecEnvelopeResponse
	structuredInto(t, vres.StructuredContent, &env)
	if !env.OK {
		t.Fatalf("patched deck still fails validation: %+v", env.Findings)
	}
	rres, err := mc.handleRenderDeckSpec(ctx, makeRequest(map[string]any{"deck_id": env.DeckID}))
	if err != nil {
		t.Fatal(err)
	}
	var fixed renderDeckSpecResponse
	structuredInto(t, rres.StructuredContent, &fixed)
	if !fixed.OK {
		t.Fatalf("patched deck did not render: %s %+v", fixed.Error, fixed.Diagnostics)
	}
}

// go-slide-creator-b7qqg.3 acceptance: validate and render agree on the
// readable floors for every kind's example on every shipped template. Since
// go-slide-creator-3rn3s they agree on every finding: validate reports the
// render's own diagnostics, so the two sets are compared whole.
func TestDeckSpecReadabilityVerdictParityAllKindsAllTemplates(t *testing.T) {
	if testing.Short() {
		t.Skip("renders every kind on every template")
	}
	mc := newTestMC(t, withDeckHandles())
	for _, tpl := range shippedTemplateNames(t) {
		for _, k := range semantic.AllSlideKinds() {
			spec := map[string]any{
				"meta":   map[string]any{"template": tpl, "title": "Parity"},
				"slides": []any{illustrativeKindExample(t, k)},
			}
			label := tpl + "/" + string(k)
			v := deckSpecVerdicts(t, mc, map[string]any{"spec": spec})
			assertFindingParity(t, label, v)
			if v.RenderEnvelope != nil {
				t.Errorf("%s: render answered with an error envelope: %+v", label, v.RenderEnvelope.Findings)
				continue
			}
			for _, d := range v.Render.Diagnostics {
				if !d.Blocking {
					continue
				}
				// A blocking finding says where it is and what to do: a patch, or
				// the edit and its budget.
				if d.SemanticPath == "" || (d.NextToolCall == nil && d.RecommendedEdit == nil) {
					t.Errorf("%s: blocking diagnostic not source-addressed: %+v", label, d)
				}
			}
		}
	}
}

// regionsTimelineOnShortSpec is the first regions kind example with its
// right-hand stack at 75/25, which leaves the dated timeline under its heading
// too short on midnight-blue even trimmed: generation writes the
// milestone labels shrunk and refuses. (The example's own 40/60 stack reads
// since the dots timeline trims its rows, go-slide-creator-wj8uz.)
const regionsTimelineOnShortSpec = `{"meta":{"template":"midnight-blue","title":"Parity"},"slides":[{"kind":"regions","title":"Revenue growth funds the launch at a 32% gross margin","arrangement":"main_left","regions":[{"kind":"chart","size_pct":65,"heading":"Quarterly revenue","unit":"€m","chart":{"type":"line_chart","data":{"categories":["Q1","Q2","Q3","Q4"],"series":[{"name":"Revenue","values":[12,14,17,21]}]}}},{"kind":"stat","size_pct":75,"value":"32%","label":"Gross margin, Q4"},{"kind":"timeline","size_pct":25,"heading":"Launch plan","milestones":[{"label":"Design","date":"Oct"},{"label":"Pilot","date":"Nov"},{"label":"Rollout","date":"Dec"}]}],"source":"Finance ledger, FY26","takeaway":"Revenue nearly doubled in a year; the margin pays for the rollout."}]}`

// go-slide-creator-fn2ka: text written by a pattern nested in a grid cell (a
// regions slide's timeline) is measured by validate too. The readability check
// skipped nested patterns, so validate approved a slide render refused.
func TestDeckSpecNestedPatternReadabilityParity(t *testing.T) {
	ctx := context.Background()
	mc := newTestMC(t, withDeckHandles())
	spec := decodeSpecObject(t, regionsTimelineOnShortSpec)

	vres, err := mc.handleValidateDeckSpec(ctx, makeRequest(map[string]any{"spec": spec}))
	if err != nil {
		t.Fatal(err)
	}
	var env deckSpecEnvelopeResponse
	structuredInto(t, vres.StructuredContent, &env)
	var refusal *diagnostics.Finding
	for i := range env.Findings {
		if env.Findings[i].Code == "INPUT.TEXT_BELOW_READABLE_MIN" && env.Findings[i].Severity == diagnostics.SeverityError {
			refusal = &env.Findings[i]
			break
		}
	}
	if env.OK || refusal == nil {
		t.Fatalf("validate must refuse the unreadable nested timeline: %+v", env.Findings)
	}
	at := append([]string{}, refusal.Paths...)
	if refusal.Path != nil {
		at = append(at, *refusal.Path)
	}
	if !slices.ContainsFunc(at, func(p string) bool { return p == "/slides/0/regions/2" || strings.HasPrefix(p, "/slides/0/regions/2/") }) {
		t.Errorf("refusal address %v, want the timeline region /slides/0/regions/2 or a field of it", at)
	}

	rres, err := mc.handleRenderDeckSpec(ctx, makeRequest(map[string]any{"spec": spec}))
	if err != nil {
		t.Fatal(err)
	}
	var render renderDeckSpecResponse
	structuredInto(t, rres.StructuredContent, &render)
	if render.OK {
		t.Fatal("render must refuse the slide validate refused")
	}
}
