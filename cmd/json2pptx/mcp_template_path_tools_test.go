package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

const byoFixture = "tests/quality/fixtures/portability/templates/portability-4x3.pptx"

func byoSpec(slide map[string]any) map[string]any {
	return map[string]any{
		"meta":   map[string]any{"title": "Bring your own template review"},
		"slides": []any{slide},
	}
}

// go-slide-creator-vobk1: every DeckSpec tool that takes template also takes
// template_path, so a customer template can be validated, explained, planned
// and budgeted before the render.
func TestDeckSpecToolsAcceptTemplatePath(t *testing.T) {
	repoRoot, _ := filepath.Abs("../..")
	mc := handleTestConfig(t)
	title := map[string]any{"kind": "title", "title": "Bring your own template review", "subtitle": "Native four by three layout"}

	vres := mustCall(t, mc.handleValidateDeckSpec, map[string]any{
		"spec":          byoSpec(title),
		"template_path": byoFixture, "base_dir": repoRoot,
	})
	env := deckSpecEnvelope(t, vres)
	if env.Template != "portability-4x3.pptx" {
		t.Errorf("validate measured on %q, want the file", env.Template)
	}
	if env.TemplateSource != "template_path argument" {
		t.Errorf("template_source = %q", env.TemplateSource)
	}
	for _, w := range env.Warnings {
		if strings.Contains(w, "none was given") {
			t.Errorf("validate claims no template was given: %s", w)
		}
	}

	eres := mustCall(t, mc.handleExplainDeckSpec, map[string]any{
		"spec":          byoSpec(title),
		"template_path": byoFixture, "base_dir": repoRoot,
	})
	if eres.IsError {
		t.Fatalf("explain with template_path failed: %s", textContent(eres))
	}
	var explained explainDeckSpecResponse
	structuredInto(t, eres.StructuredContent, &explained)
	if explained.Template != "portability-4x3.pptx" {
		t.Errorf("explain template = %q, want the file", explained.Template)
	}

	kres := mustCall(t, mc.handleListSlideKinds, map[string]any{
		"kinds": []any{"title"}, "fields": []any{"budgets"},
		"template_path": byoFixture, "base_dir": repoRoot,
	})
	if kres.IsError || !strings.Contains(textContent(kres), "portability-4x3") {
		t.Errorf("list_slide_kinds budgets not measured on the file: %s", textContent(kres))
	}

	pres := mustCall(t, mc.handlePlanDeck, map[string]any{
		"brief": "Pitch our Series B to investors", "template_path": byoFixture, "base_dir": repoRoot,
	})
	if pres.IsError {
		t.Errorf("plan_deck with template_path failed: %s", textContent(pres))
	}
	rres := mustCall(t, mc.handleRecommendVisual, map[string]any{
		"intent": "show revenue growth over four quarters", "template_path": byoFixture, "base_dir": repoRoot,
	})
	if rres.IsError {
		t.Errorf("recommend_visual with template_path failed: %s", textContent(rres))
	}
}

// go-slide-creator-vobk1: a tool taking template takes template_path.
func TestTemplateToolsDeclareTemplatePath(t *testing.T) {
	for name, tool := range map[string]mcp.Tool{
		"validate_deck_spec": mcpValidateDeckSpecTool(),
		"explain_deck_spec":  mcpExplainDeckSpecTool(),
		"list_slide_kinds":   mcpListSlideKindsTool(),
		"plan_deck":          mcpPlanDeckTool(),
		"recommend_visual":   mcpRecommendVisualTool(),
	} {
		b, err := json.Marshal(tool.InputSchema.Properties)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `"template_path"`) {
			t.Errorf("%s declares no template_path", name)
		}
	}
}

// go-slide-creator-k2v61: a render that fails to compile still stores the
// guarded template_path, so the validate that follows measures on the file.
func TestRenderCompileFailureKeepsTemplatePath(t *testing.T) {
	repoRoot, _ := filepath.Abs("../..")
	mc := handleTestConfig(t)
	bad := map[string]any{"kind": "title", "title": "Bring your own template review", "no_such_field": "x"}
	first := renderDeckSpecCall(t, mc, map[string]any{
		"spec": byoSpec(bad), "template_path": byoFixture, "base_dir": repoRoot,
	})
	if first.Success || first.DeckID == "" {
		t.Fatalf("expected a failed render with a deck_id: %+v", first)
	}
	for _, w := range first.Warnings {
		if strings.Contains(w, "none was given") {
			t.Errorf("failed render still says no template was given: %s", w)
		}
	}
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": first.DeckID}))
	if env.TemplateSource != "deck_id" || env.Template != "portability-4x3.pptx" {
		t.Errorf("validate by deck_id: template_source %q template %q", env.TemplateSource, env.Template)
	}
}

// rebuildTemplate rewrites the pptx at path with different theme bytes.
func rebuildTemplate(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, _ := f.Open()
		body, _ := io.ReadAll(rc)
		_ = rc.Close()
		if f.Name == "ppt/theme/theme1.xml" {
			body = append(body, []byte("<!-- rebuilt -->")...)
		}
		w, _ := zw.Create(f.Name)
		_, _ = w.Write(body)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// go-slide-creator-g6jmm: a template file rebuilt at the same path restyles
// every slide, so changed_slides lists them.
func TestChangedSlidesAfterBoundTemplateRebuilt(t *testing.T) {
	repoRoot, _ := filepath.Abs("../..")
	src, err := os.ReadFile(filepath.Join(repoRoot, byoFixture))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tpl.pptx"), src, 0o600); err != nil {
		t.Fatal(err)
	}
	mc := handleTestConfig(t)
	title := map[string]any{"kind": "title", "title": "Bring your own template review", "subtitle": "Native"}
	first := renderDeckSpecCall(t, mc, map[string]any{
		"spec": byoSpec(title), "template_path": "tpl.pptx", "base_dir": dir, "output_filename": "a.pptx",
	})
	if !first.Success {
		t.Fatalf("render failed: %s %+v", first.Error, first.Diagnostics)
	}
	rebuildTemplate(t, filepath.Join(dir, "tpl.pptx"))
	second := renderDeckSpecCall(t, mc, map[string]any{"deck_id": first.DeckID, "output_filename": "b.pptx"})
	if !second.Success {
		t.Fatalf("re-render failed: %s", second.Error)
	}
	if len(second.ChangedSlides) != 1 || second.ChangedSlides[0] != 0 {
		t.Errorf("changed_slides = %v after the template was rebuilt, want [0]", second.ChangedSlides)
	}
}
