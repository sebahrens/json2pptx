package main

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
)

func TestStudioRailKindBudgetsAgreeWithNamedAndPrivateDecks(t *testing.T) {
	baseDir, relativePath := privateNestedStudioRail(t)
	var named slideKindBudgetsResponse
	for _, tc := range []struct {
		name      string
		selectors map[string]any
	}{
		{"named", map[string]any{"template": "studio-rail"}},
		{"private", map[string]any{"template_path": relativePath, "base_dir": baseDir}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			args := maps.Clone(tc.selectors)
			args["kinds"] = []any{"title", "closing", "next_steps", "kpi_snapshot"}
			args["fields"] = []any{"budgets"}
			var response slideKindBudgetsResponse
			structuredInto(t, mustCall(t, mc.handleListSlideKinds, args).StructuredContent, &response)
			if tc.name == "named" {
				named = response
			}
			budget := func(kind, field string) slideKindBudget {
				t.Helper()
				got := response.budget(t, kind, field)
				if want := named.budget(t, kind, field); got != want {
					t.Errorf("%s.%s = %+v, named template gives %+v", kind, field, got, want)
				}
				return got
			}
			horizontal, rail := budget("next_steps", "title"), budget("kpi_snapshot", "title")
			if horizontal.MaxLines != 2 || horizontal.MaxCharsPerLine < 30 || !strings.Contains(horizontal.Note, "slideLayout8") ||
				!strings.Contains(horizontal.Note, "ordinary wording") || strings.Contains(horizontal.Note, "rail") {
				t.Errorf("expected horizontal bound title guidance, got %+v", horizontal)
			}
			// A kind drawn on the rail layout states the two-line budget of the
			// template's top-title layouts: a longer headline moves off the rail
			// (go-slide-creator-f6sxh), not 16 stacked lines of 8 characters.
			if rail.MaxLines != 2 || rail.MaxCharsPerLine < 30 || !strings.Contains(rail.Note, "off the side rail") {
				t.Errorf("expected the top-title budget with the rail note, got %+v", rail)
			}
			for _, b := range []slideKindBudget{horizontal, rail} {
				if b.MaxCharsPerLine*b.MaxLines < b.MaxChars || b.MaxCharsPerLine*b.MaxLines >= b.MaxChars+b.MaxLines {
					t.Errorf("inconsistent title measurement %+v", b)
				}
			}
			closingTitle := budget("closing", "title")
			target := closingTitle.EditorialTargetChars
			if target != semantic.ClosingTitleEditorialTargetChars || closingTitle.MaxChars <= target {
				t.Fatalf("closing title needs distinct measured and editorial limits, got %+v", closingTitle)
			}
			cover, closing := budget("title", "subtitle"), budget("closing", "subtitle")
			if closing.MaxCharsPerLine < 30 || closing.MaxCharsPerLine > 55 || closing.MaxChars <= closing.MaxCharsPerLine ||
				closing.MaxLines < 2 || cover.MaxCharsPerLine <= closing.MaxCharsPerLine {
				t.Errorf("expected distinct one-line and physical subtitle capacities, cover %+v, closing %+v", cover, closing)
			}
			const copy = "The steering committee reviewed progress and agreed on a revised delivery plan."
			probe := func(n int) string {
				return strings.TrimSpace(strings.Repeat(copy+" ", n/len(copy)+1)[:n])
			}
			actionRows := []any{"Share the proposal", "Book the review"}
			slides := []any{
				map[string]any{"kind": "title", "title": "Plan", "subtitle": probe(cover.MaxCharsPerLine)},
				map[string]any{"kind": "title", "title": "Plan", "subtitle": probe(cover.MaxCharsPerLine + 15)},
				map[string]any{"kind": "kpi_snapshot", "title": exactTitle(rail.MaxChars - 8), "kpis": []any{map[string]any{"value": "118%", "label": "Retention"}, map[string]any{"value": "42", "label": "Accounts"}}},
				map[string]any{"kind": "next_steps", "title": exactTitle(horizontal.MaxCharsPerLine), "actions": actionRows},
				map[string]any{"kind": "closing", "title": exactTitle(target), "subtitle": probe(closing.MaxCharsPerLine)},
				map[string]any{"kind": "closing", "title": exactTitle(target + 1), "subtitle": probe(closing.MaxCharsPerLine + 15)},
				map[string]any{"kind": "closing", "title": exactTitle(closingTitle.MaxChars * 2)},
			}
			args = maps.Clone(tc.selectors)
			args["spec"] = titleSpecJSON(t, map[string]any{"meta": probeDeckMeta(), "slides": slides})
			got := deckSpecVerdicts(t, mc, args)
			validationKeys := envelopeKeys(t, tc.name+" validate", got.Validate.FindingEnvelope)
			renderKeys := diagnosticKeys(t, tc.name+" render", got.Render.Diagnostics)
			if !equalFindingKeys(validationKeys, renderKeys) {
				t.Errorf("validate and render findings differ: %s vs %s", formatKeys(validationKeys), formatKeys(renderKeys))
			}
			if !got.Validate.OK || !got.Render.OK || got.Render.PptxPath == "" {
				t.Fatalf("probe deck did not render: %+v", got.Validate.Findings)
			}
			wraps := map[string]bool{}
			density := map[string]bool{}
			physicalOverflow := false
			for _, f := range got.Validate.Findings {
				if f.Path == nil {
					continue
				}
				paths := f.Paths
				if len(paths) == 0 {
					paths = []string{*f.Path}
				}
				for _, path := range paths {
					switch bareCode(f.Code) {
					case "SUBTITLE_WRAPS":
						wraps[path] = true
					case "SEMANTIC_DENSITY":
						if strings.HasSuffix(path, "/title") {
							density[path] = true
						}
					case "TITLE_OVERFLOW", "title_wraps", "TITLE_TOO_LONG", "TITLE_WRAPS_DENSE", "TITLE_TRUNCATED":
						if path == "/slides/6/title" {
							physicalOverflow = true
						}
						if path == "/slides/2/title" || path == "/slides/3/title" {
							t.Errorf("title within the placement budget drew %s: %s", f.Code, f.Message)
						}
					}
				}
			}
			wantWraps := map[string]bool{"/slides/1/subtitle": true, "/slides/5/subtitle": true}
			if !maps.Equal(wraps, wantWraps) {
				t.Errorf("subtitle wraps = %v, want %v", wraps, wantWraps)
			}
			wantDensity := map[string]bool{"/slides/5/title": true, "/slides/6/title": true}
			if !maps.Equal(density, wantDensity) || !physicalOverflow {
				t.Errorf("density = %v, want %v; physical overflow past measured budget = %t; findings = %+v", density, wantDensity, physicalOverflow, got.Validate.Findings)
			}
			f := findingAt(t, got.Validate, "SEMANTIC_DENSITY", "/slides/5/title")
			if f.Remediation == nil || f.Remediation.Primary == nil || f.Remediation.Primary.Params["max_chars"] != float64(target) {
				t.Errorf("closing density remediation = %+v, want target %d", f.Remediation, target)
			}
			if f.NextToolCall == nil || !strings.Contains(fmt.Sprint(f.NextToolCall.ArgsTemplate), fmt.Sprintf("at most %d characters", target)) {
				t.Errorf("closing density next call = %+v, want a rewrite to %d", f.NextToolCall, target)
			}
		})
	}
}

func TestNextStepsKindBudgetMatchesDecisionLedValidation(t *testing.T) {
	mc := newTestMC(t)
	budgets := listSlideKindBudgets(t, map[string]any{"kinds": []any{"next_steps"}, "fields": []any{"budgets"}})
	actions, decisions := budgets.budget(t, "next_steps", "actions"), budgets.budget(t, "next_steps", "decisions")
	if actions.MinItems != 0 || !strings.Contains(actions.Note, "2–6 when actions lead") || !strings.Contains(actions.Note, "0–6") ||
		!strings.Contains(decisions.Note, "1–5 when decisions lead") {
		t.Fatalf("expected conditional minima, got actions %+v, decisions %+v", actions, decisions)
	}
	cases := []struct {
		name               string
		actions, decisions []any
		lead               string
		degrades           bool
	}{
		{name: "single decision", decisions: []any{"Approve the plan"}},
		{name: "decision and action", actions: []any{"Share the approved operating plan with each regional delivery lead"}, decisions: []any{"Approve the plan"}},
		{name: "lone action", actions: []any{"Share the approved operating plan with each regional delivery lead"}, degrades: true},
		{name: "explicit actions", actions: []any{"Share the approved operating plan with each regional delivery lead"}, decisions: []any{"Approve the plan"}, lead: "actions", degrades: true},
		{name: "explicit decisions", actions: []any{"Share the plan", "Book the review"}, decisions: []any{"Approve the plan"}, lead: "decisions"},
	}
	slides := []any{map[string]any{"kind": "title", "title": "Plan"}}
	want := map[string]bool{}
	for i, tc := range cases {
		slide := map[string]any{"kind": "next_steps", "title": "Agree the plan"}
		if tc.actions != nil {
			slide["actions"] = tc.actions
		}
		if tc.decisions != nil {
			slide["decisions"] = tc.decisions
		}
		if tc.lead != "" {
			slide["lead"] = tc.lead
		}
		slides = append(slides, slide)
		if tc.degrades {
			want[fmt.Sprintf("/slides/%d/actions", i+1)] = true
		}
	}
	spec := titleSpecJSON(t, map[string]any{"meta": probeDeckMeta(), "slides": slides})
	validated := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec, "template": "midnight-blue"}))
	got := map[string]bool{}
	for _, f := range validated.Findings {
		if bareCode(f.Code) == "SEMANTIC_PATTERN_DEGRADED" && f.Path != nil {
			got[*f.Path] = true
			for _, path := range f.Paths {
				got[path] = true
			}
		}
	}
	if !validated.OK || !maps.Equal(got, want) {
		t.Errorf("validation OK = %t, fallbacks = %v, want %v: %+v", validated.OK, got, want, validated.Findings)
	}
}

func probeDeckMeta() map[string]any {
	return map[string]any{"title": "Plan", "waivers": []any{
		map[string]any{"code": "NO_EXECUTIVE_SUMMARY", "reason": "The deck only exercises placement and cardinality boundaries."},
	}}
}
