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

	"github.com/sebahrens/json2pptx/internal/diagnostics"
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
	mc := newTestMC(t, withDeckHandles())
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

// go-slide-creator-07er1: table_density_guide and score_candidates open a
// customer template by template_path, and refuse it together with template.
func TestDensityAndScoreToolsAcceptTemplatePath(t *testing.T) {
	repoRoot, _ := filepath.Abs("../..")
	mc := newTestMC(t, withDeckHandles())

	dres := mustCall(t, mc.handleTableDensityGuide, map[string]any{"template_path": byoFixture, "base_dir": repoRoot})
	if dres.IsError {
		t.Fatalf("table_density_guide with template_path failed: %s", textContent(dres))
	}
	both := mustCall(t, mc.handleTableDensityGuide, map[string]any{"template": "midnight-blue", "template_path": byoFixture, "base_dir": repoRoot})
	if !both.IsError {
		t.Error("template together with template_path was not refused")
	}

	pres := map[string]any{"slides": []any{map[string]any{"layout_id": "title", "content": []any{}}}}
	sres := mustCall(t, mc.handleScoreCandidates, map[string]any{
		"presentation": pres, "slide_index": float64(0), "candidates": []any{map[string]any{"layout_id": "title", "content": []any{}}},
		"template_path": byoFixture, "base_dir": repoRoot,
	})
	if sres.IsError {
		t.Errorf("score_candidates with template_path failed: %s", textContent(sres))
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
	mc := newTestMC(t, withDeckHandles())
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
	mc := newTestMC(t, withDeckHandles())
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

// templatePathExceptions are the tools that take a template NAME but no
// top-level template_path, with the reason each is correct. A tool that reads
// a template file must not be added here: it takes template_path (+ base_dir).
var templatePathExceptions = map[string]string{
	"generate_presentation": "the deck carries presentation.template_path; template is a registered-name override",
	"validate_input":        "the deck carries presentation.template_path; template is a registered-name override",
	"score_deck":            "the deck carries presentation.template_path; template is a registered-name override",
	"auto_repair":           "the deck carries presentation.template_path; template is a registered-name override",
	"compile_deck_spec":     "compiles only: the name is a default for meta.template and no template file is read",
	"show_stencil":          "lists the stencil pack registered beside a template in the templates dir; a pack beside a local .pptx surfaces through validate_deck_spec's stencil error, which names its ids",
	"make_deck":             "skeleton demo on a registered template; a customer template goes through plan_deck / render_deck_spec",
}

// go-slide-creator-vobk1: every MCP tool that takes template also takes
// template_path (with base_dir to resolve it), or is on the justified list.
func TestEveryTemplateToolTakesTemplatePath(t *testing.T) {
	withToolProfile(t, toolProfileAll)
	s := newJSON2PPTXMCPServer(newTestMC(t), toolProfileAll)
	_, tools := listToolsOverWire(t, s)
	seen := map[string]bool{}
	for _, tool := range tools {
		props := tool.InputSchema.Properties
		_, hasTemplate := props["template"]
		_, hasPath := props["template_path"]
		_, hasBase := props["base_dir"]
		reason, excepted := templatePathExceptions[tool.Name]
		if excepted {
			seen[tool.Name] = true
			if !hasTemplate || hasPath {
				t.Errorf("%s is excepted (%s) but declares template=%v template_path=%v: drop it from the list", tool.Name, reason, hasTemplate, hasPath)
			}
			continue
		}
		if hasTemplate && !hasPath {
			t.Errorf("%s takes template but not template_path: add template_path + base_dir, or justify it in templatePathExceptions", tool.Name)
		}
		if hasPath && !hasBase {
			t.Errorf("%s takes template_path but not base_dir to resolve it", tool.Name)
		}
	}
	for name := range templatePathExceptions {
		if !seen[name] {
			t.Errorf("templatePathExceptions names %s, which is not a registered tool", name)
		}
	}
}

// go-slide-creator-vobk1: a tool without template_path says what to do with a
// local .pptx instead of suggesting the registered-name argument.
func TestUnknownTemplatePathExplainsTheAlternative(t *testing.T) {
	tool := mcpCompileDeckSpecTool()
	res := unknownArgumentsError(tool, map[string]any{"template_path": "tpl/big.pptx"})
	if res == nil {
		t.Fatal("template_path on compile_deck_spec was not rejected")
	}
	text := textContent(res)
	if strings.Contains(text, "did you mean") || strings.Contains(text, "rename_field") {
		t.Errorf("template_path must not be renamed to template: %s", text)
	}
	if !strings.Contains(text, "registered template name") {
		t.Errorf("no pointer to the registered-name argument: %s", text)
	}
}

// go-slide-creator-vobk1: `semantic render|validate|explain --template-path`
// use a local .pptx (relative to the spec's directory) when the spec pins no
// meta.template, and refuse it together with --template.
func TestSemanticCLITemplatePath(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", byoFixture))
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "brand.pptx"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	spec := filepath.Join(dir, "deck.yaml")
	body := "meta:\n  title: Bring your own template review\nslides:\n  - kind: title\n    title: Bring your own template review\n    subtitle: Native four by three layout\n"
	if err := os.WriteFile(spec, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "out.pptx")
	stdout, err := runSemanticArgs(t, "render", "--spec", spec, "--output", out, "--template-path", "brand.pptx")
	if err != nil {
		t.Fatalf("render with --template-path: %v\n%s", err, stdout)
	}
	var res semanticRenderResult
	if jerr := json.Unmarshal([]byte(stdout), &res); jerr != nil || !res.OK {
		t.Fatalf("render result: ok=%v err=%v\n%s", res.OK, jerr, stdout)
	}
	if res.Template != "brand.pptx" {
		t.Errorf("render template = %q, want brand.pptx", res.Template)
	}

	vout, err := runSemanticArgs(t, "validate", "--spec", spec, "--template-path", "brand.pptx")
	if err != nil {
		t.Fatalf("validate with --template-path: %v\n%s", err, vout)
	}
	var env diagnostics.FindingEnvelope
	if jerr := json.Unmarshal([]byte(vout), &env); jerr != nil {
		t.Fatalf("validate output: %v\n%s", jerr, vout)
	}
	if env.Template != "brand.pptx" {
		t.Errorf("validate measured on %q, want brand.pptx", env.Template)
	}

	eout, err := runSemanticArgs(t, "explain", "--spec", spec, "--template-path", "brand.pptx")
	if err != nil || !strings.Contains(eout, `"template": "brand.pptx"`) {
		t.Errorf("explain did not plan for the file: %v\n%s", err, eout)
	}

	if _, err := runSemanticArgs(t, "validate", "--spec", spec, "--template", "midnight-blue", "--template-path", "brand.pptx"); err == nil {
		t.Error("--template with --template-path was accepted")
	}
}
