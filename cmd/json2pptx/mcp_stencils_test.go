package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/stencil"
	"github.com/sebahrens/json2pptx/internal/stencil/stenciltest"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

// stencilTemplatesDir returns a templates dir holding "brand" (midnight-blue)
// with a one-stencil pack: a four-slot process strip kind "process".
func stencilTemplatesDirForTest(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src, err := os.ReadFile(filepath.Join(testutil.TemplatesDir(), "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(dir, "brand.pptx")
	if err := os.WriteFile(tpl, src, 0o600); err != nil {
		t.Fatal(err)
	}
	proc := stenciltest.ProcessStencil()
	proc.Notes = "stencil: process-strip\ndescription: Four-step process strip\nkind: process\ndroppable: steps"
	pack := stenciltest.Build([]stenciltest.Slide{proc})
	if err := os.WriteFile(stencil.PackPathFor(tpl), pack, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// catalogueStencilTemplatesDir returns a templates dir holding the shipped
// template tpl together with a stencil pack carrying the stencil id the
// `stencil` kind's catalogue example names. No shipped template has a pack
// (embedded templates cannot), so tests that render every kind's example need
// this one to render the stencil kind. It also points the stencil lookup at
// the dir until the test ends.
func catalogueStencilTemplatesDir(t *testing.T, tpl string) string {
	t.Helper()
	if _, err := os.Stat(stencil.PackPathFor(filepath.Join(testutil.TemplatesDir(), tpl+".pptx"))); err == nil {
		t.Fatalf("shipped template %s has a stencil pack; the catalogue example would no longer need the test pack", tpl)
	}
	dir := t.TempDir()
	src, err := os.ReadFile(filepath.Join(testutil.TemplatesDir(), tpl+".pptx"))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, tpl+".pptx")
	if err := os.WriteFile(dst, src, 0o600); err != nil {
		t.Fatal(err)
	}
	example, _ := semantic.KindExample(semantic.KindStencil)["stencil"].(string)
	proc := stenciltest.ProcessStencil()
	proc.Notes = "stencil: " + example + "\ndescription: Four-step process strip\nkind: process\ndroppable: steps"
	if err := os.WriteFile(stencil.PackPathFor(dst), stenciltest.Build([]stenciltest.Slide{proc}), 0o600); err != nil {
		t.Fatal(err)
	}
	noteStencilTemplatesDir(dir)
	t.Cleanup(func() { noteStencilTemplatesDir("") })
	return dir
}

func TestShowStencilListsAndDescribes(t *testing.T) {
	dir := stencilTemplatesDirForTest(t)
	mc := &mcpConfig{templatesDir: dir, outputDir: t.TempDir(), cache: template.NewMemoryCache(0)}

	list := resultText(callTool(t, mc.handleShowStencil, map[string]any{"template": "brand"}))
	for _, want := range []string{`"process-strip"`, `"kind":"process"`, `"droppable":true`} {
		if !strings.Contains(list, want) {
			t.Errorf("list lacks %s: %s", want, list)
		}
	}

	one := resultText(callTool(t, mc.handleShowStencil, map[string]any{"template": "brand", "id": "process-strip"}))
	for _, want := range []string{`"example_values"`, `"deckspec_slide"`, `"kind":"stencil"`, `"path":"steps[0].heading"`, `Step 1 heading`} {
		if !strings.Contains(one, want) {
			t.Errorf("detail lacks %s: %s", want, one)
		}
	}

	if bad := resultText(callTool(t, mc.handleShowStencil, map[string]any{"template": "brand", "id": "nope"})); !strings.Contains(bad, "unknown stencil") || !strings.Contains(bad, "process-strip") {
		t.Errorf("unknown id error = %s", bad)
	}

	none := resultText(callTool(t, mc.handleShowStencil, map[string]any{"template": "midnight-blue"}))
	if !strings.Contains(none, "no stencil pack") {
		t.Errorf("template without a pack = %s", none)
	}
}

func stencilDeckSpec(values map[string]any) map[string]any {
	return map[string]any{
		"meta": map[string]any{"title": "Delivery", "template": "brand"},
		"slides": []any{map[string]any{
			"kind": "stencil", "title": "We deliver in four steps", "stencil": "process-strip", "values": values,
		}},
	}
}

func TestDeckSpecStencilKindValidatesAndRenders(t *testing.T) {
	dir := stencilTemplatesDirForTest(t)
	mc := &mcpConfig{templatesDir: dir, outputDir: t.TempDir(), cache: template.NewMemoryCache(0)}
	noteStencilTemplatesDir(dir)
	t.Cleanup(func() { noteStencilTemplatesDir("") })
	good := map[string]any{"steps": []any{
		map[string]any{"heading": "Plan", "body": "Scope"},
		map[string]any{"heading": "Build", "body": "Iterate"},
	}}
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": stencilDeckSpec(good)}))
	for _, f := range env.Findings {
		if f.Severity == "error" {
			t.Fatalf("valid stencil slide has error finding: %+v", f)
		}
	}

	res := mustCall(t, mc.handleRenderDeckSpec, map[string]any{"spec": stencilDeckSpec(good)})
	if res.IsError {
		t.Fatalf("render_deck_spec refused a valid stencil slide: %s", resultText(res))
	}

	// A slot the stencil does not have is reported at the DeckSpec field.
	bad := map[string]any{"steps": []any{map[string]any{"heading": "Plan", "body": "Scope", "extra": "x"}}}
	env = deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": stencilDeckSpec(bad)}))
	var found bool
	for _, f := range env.Findings {
		if f.Code == "INPUT.INVALID_SLIDE" && f.Path != nil {
			found = *f.Path == "/slides/0/values"
		}
	}
	if !found {
		t.Errorf("unknown slot not reported at the stencil value path: %+v", env.Findings)
	}
}

func TestPlanDeckHintsStencilByKind(t *testing.T) {
	dir := stencilTemplatesDirForTest(t)
	hints := planStencilHints("brand", dir, "Show our delivery process in four steps", nil)
	if len(hints) != 1 || hints[0].ID != "process-strip" {
		t.Fatalf("hints = %+v", hints)
	}
	if got := planStencilHints("brand", dir, "Quarterly revenue", nil); len(got) != 0 {
		t.Errorf("unrelated brief hinted %+v", got)
	}
	if got := planStencilHints("brand", dir, "Quarterly revenue", []plannedSlideName{{3, "process-flow"}}); len(got) != 1 || len(got[0].Slides) != 1 || got[0].Slides[0] != 3 {
		t.Errorf("planned process-flow hint = %+v", got)
	}
	if got := planStencilHints("", dir, "process", nil); got != nil {
		t.Errorf("no template must give no hints, got %+v", got)
	}
}

// TestListSlideKindsStencilListsPackIDs: the DeckSpec profile does not list
// show_stencil, so list_slide_kinds kinds:["stencil"] with a template carries
// the pack's ids and example values.
func TestListSlideKindsStencilListsPackIDs(t *testing.T) {
	dir := stencilTemplatesDirForTest(t)
	mc := &mcpConfig{templatesDir: dir, outputDir: t.TempDir(), cache: template.NewMemoryCache(0)}
	got := resultText(callTool(t, mc.handleListSlideKinds, map[string]any{"kinds": []any{"stencil"}, "template": "brand"}))
	for _, want := range []string{`"stencils"`, `"id":"process-strip"`, `"example_values"`, `Step 1 heading`} {
		if !strings.Contains(got, want) {
			t.Errorf("stencil kinds detail lacks %s: %s", want, got)
		}
	}
	bare := resultText(callTool(t, mc.handleListSlideKinds, map[string]any{"kinds": []any{"stencil"}}))
	if !strings.Contains(bare, "stencils_note") || strings.Contains(bare, `"stencils":`) {
		t.Errorf("without a template the detail should only carry the note: %s", bare)
	}
}
