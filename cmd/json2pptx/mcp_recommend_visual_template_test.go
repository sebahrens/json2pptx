package main

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

func privateStudioRail(t *testing.T) (root, path string) {
	t.Helper()
	root, path = t.TempDir(), "Private Brand.pptx"
	d, err := os.ReadFile("../../templates/studio-rail.pptx")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, path), d, 0o600); err != nil {
		t.Fatal(err)
	}
	return root, path
}

func TestMCPRecommendVisual_ReplayTemplateBinding(t *testing.T) {
	mc := newTestMC(t)
	root, path := privateStudioRail(t)
	for _, tc := range []struct {
		name     string
		selector map[string]any
		recipe   string
		source   string
	}{
		{"private", map[string]any{"template_path": path, "base_dir": root}, "", filepath.Join(root, path)},
		{"named", map[string]any{"template": "studio-rail"}, "studio-rail", "../../templates/studio-rail.pptx"},
		{"default", nil, "midnight-blue", "../../templates/midnight-blue.pptx"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			themes := testutil.ReadZipPrefix(t, tc.source, "ppt/theme/theme")
			visuals := []any{"bar", "labeled-rows", "kpi-3up", "compose:pull-quote+stylish-panels"}
			args := map[string]any{"intent": "show the recommendation", "candidates": visuals}
			for key, value := range tc.selector {
				args[key] = value
			}
			rec := callRecommendVisual(t, mc, args)
			if len(rec.Candidates) != len(visuals) {
				t.Fatalf("got %d candidates for %d requested", len(rec.Candidates), len(visuals))
			}
			for _, candidate := range rec.Candidates {
				t.Run(candidate.Name, func(t *testing.T) {
					call := candidate.NextToolCall
					if call == nil || call.Tool != "render_deck_spec" {
						t.Fatalf("missing render recipe: %+v", candidate)
					}
					if call.ArgsTemplate["template_path"] != tc.selector["template_path"] || call.ArgsTemplate["base_dir"] != tc.selector["base_dir"] {
						t.Fatalf("wrong recipe binding: %+v", call.ArgsTemplate)
					}
					spec := call.ArgsTemplate["spec"].(map[string]any)
					if got := previewSpecTemplate(spec); got != tc.recipe {
						t.Errorf("recipe meta.template = %q, want %q", got, tc.recipe)
					}
					rendered := renderDeckSpecCall(t, mc, call.ArgsTemplate)
					if rendered.PptxPath == "" {
						t.Fatalf("no PPTX from recipe: %+v", rendered)
					}
					if got := testutil.ReadZipPrefix(t, rendered.PptxPath, "ppt/theme/theme"); len(themes) == 0 || !maps.EqualFunc(got, themes, bytes.Equal) {
						t.Errorf("PPTX themes differ from the supplied template %s", tc.source)
					}
				})
			}
		})
	}
}

func TestMCPRecommendVisual_SlideIndexCompatibility(t *testing.T) {
	mc := newTestMC(t)
	property := mcpRecommendVisualTool().InputSchema.Properties["slide_index"].(map[string]any)
	if property["type"] != "integer" || property["minimum"] != float64(0) || property["deprecated"] != true {
		t.Fatalf("slide_index schema: %v", property)
	}
	args := map[string]any{"intent": "compare 3 vendors on 5 dimensions", "prefer_variety": true, "recent_patterns": []any{"table-highlight"}}
	baseline := callRecommendVisual(t, mc, args).ResponseFingerprint
	for _, index := range []float64{0, 12} {
		args["slide_index"] = index
		if rec := callRecommendVisual(t, mc, args); rec.ResponseFingerprint != baseline {
			t.Errorf("legacy slide_index %v changed recommendations", index)
		}
	}
	for _, invalid := range []any{float64(-1), 1.5, "1", nil} {
		args["slide_index"] = invalid
		res := mustCall(t, mc.handleRecommendVisual, args)
		if !res.IsError || !strings.Contains(firstText(res), "INVALID_PARAMETER") || !strings.Contains(firstText(res), "slide_index") {
			t.Errorf("slide_index %v: wanted INVALID_PARAMETER, got %s", invalid, firstText(res))
		}
	}
}

// callRecommendVisual invokes the recommend_visual handler with args and parses
// the typed result. It fails the test on any error or tool error.
func callRecommendVisual(t *testing.T, mc *mcpConfig, args map[string]any) patterns.RecommendVisualResult {
	t.Helper()
	result, err := mc.handleRecommendVisual(context.Background(), makeRequest(args))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %v", result.Content)
	}
	text := firstText(result)
	var rec patterns.RecommendVisualResult
	if err := json.Unmarshal([]byte(text), &rec); err != nil {
		t.Fatalf("failed to parse recommend_visual result: %v\n%s", err, text)
	}
	return rec
}

// TestMCPRecommendVisual_NoTemplate_NoSupport confirms that without template
// context, candidates carry no template_support (backward compatible).
func TestMCPRecommendVisual_NoTemplate_NoSupport(t *testing.T) {
	mc := newTestMC(t)
	rec := callRecommendVisual(t, mc, map[string]any{
		"intent": "show our Q3 revenue trend",
	})
	if len(rec.Candidates) == 0 {
		t.Fatal("expected candidates")
	}
	for _, c := range rec.Candidates {
		if c.TemplateSupport != nil {
			t.Errorf("candidate %q: template_support should be nil without template context", c.Name)
		}
		if c.Example != nil {
			t.Errorf("candidate %q: example should be nil without template context", c.Name)
		}
	}
}

// TestMCPRecommendVisual_WithTemplate_AnnotatesSupport confirms that passing a
// bundled template annotates every candidate with a valid template_support.
func TestMCPRecommendVisual_WithTemplate_AnnotatesSupport(t *testing.T) {
	mc := newTestMC(t)
	rec := callRecommendVisual(t, mc, map[string]any{
		"intent":   "show our Q3 revenue trend",
		"template": "midnight-blue",
	})
	if len(rec.Candidates) == 0 {
		t.Fatal("expected candidates")
	}
	valid := map[string]bool{
		patterns.TemplateSupportSupported:   true,
		patterns.TemplateSupportRisky:       true,
		patterns.TemplateSupportUnsupported: true,
	}
	for _, c := range rec.Candidates {
		if c.TemplateSupport == nil {
			t.Errorf("candidate %q: template_support not set with template context", c.Name)
			continue
		}
		if !valid[c.TemplateSupport.Status] {
			t.Errorf("candidate %q: invalid status %q", c.Name, c.TemplateSupport.Status)
		}
		if len(c.TemplateSupport.Reasons) == 0 {
			t.Errorf("candidate %q: template_support has no reasons", c.Name)
		}
		if c.Example == nil || c.Example.TemplateHash == "" {
			t.Errorf("candidate %q: missing template-specific example metadata", c.Name)
		}
	}
}

// TestMCPRecommendVisual_WithTemplate_TopIsNotUnsupported confirms that
// support-aware demotion keeps the top recommendation feasible for the template
// (it is not "unsupported" when any supported/risky candidate exists).
func TestMCPRecommendVisual_WithTemplate_TopIsNotUnsupported(t *testing.T) {
	mc := newTestMC(t)
	rec := callRecommendVisual(t, mc, map[string]any{
		"intent":   "show our Q3 revenue trend",
		"template": "midnight-blue",
	})
	if len(rec.Candidates) == 0 {
		t.Fatal("expected candidates")
	}

	hasFeasible := false
	for _, c := range rec.Candidates {
		if c.TemplateSupport != nil && c.TemplateSupport.Status != patterns.TemplateSupportUnsupported {
			hasFeasible = true
			break
		}
	}
	if hasFeasible {
		top := rec.Candidates[0]
		if top.TemplateSupport != nil && top.TemplateSupport.Status == patterns.TemplateSupportUnsupported {
			t.Errorf("top candidate %q is unsupported while a feasible candidate exists — demotion failed", top.Name)
		}
	}
}

// TestMCPRecommendVisual_UnknownTemplate errors with TEMPLATE_NOT_FOUND.
func TestMCPRecommendVisual_UnknownTemplate(t *testing.T) {
	mc := newTestMC(t)
	result, err := mc.handleRecommendVisual(context.Background(), makeRequest(map[string]any{
		"intent":   "show a chart",
		"template": "no-such-template-xyz",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatalf("expected IsError=true for unknown template, got success: %v", result.Content)
	}
}

// TestMCPRecommendVisual_CandidatesMode_WithTemplate confirms candidates mode
// still returns every supplied name, each annotated with template_support.
func TestMCPRecommendVisual_CandidatesMode_WithTemplate(t *testing.T) {
	mc := newTestMC(t)
	rec := callRecommendVisual(t, mc, map[string]any{
		"intent":     "compare top KPIs",
		"template":   "midnight-blue",
		"candidates": []any{"kpi-3up", "bar", "two-column"},
	})
	if len(rec.Candidates) != 3 {
		t.Fatalf("candidates mode should return all 3 supplied names, got %d: %+v", len(rec.Candidates), rec.Candidates)
	}
	for _, c := range rec.Candidates {
		if c.TemplateSupport == nil {
			t.Errorf("candidate %q: template_support not set in candidates mode", c.Name)
		}
	}
}
