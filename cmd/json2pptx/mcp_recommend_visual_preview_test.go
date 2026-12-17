package main

import (
	"os"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

func TestMCPRecommendVisual_PrivatePreviewMatchesNamedTemplate(t *testing.T) {
	if testing.Short() {
		t.Skip("render integration skipped in -short mode")
	}
	testutil.RequireRenderTools(t)
	mc := newTestMC(t)
	root, path := privateStudioRail(t)
	private := map[string]any{
		"intent": "show revenue by quarter", "candidates": []any{"bar"},
		"template_path": path, "base_dir": root,
	}
	rec := callRecommendVisual(t, mc, private)
	call := rec.PreviewCall
	if call == nil || call.Tool != "recommend_visual" || call.ArgsTemplate["template_path"] != path || call.ArgsTemplate["base_dir"] != root {
		t.Fatalf("deferred preview lost its template binding: %+v", call)
	}
	image := func(args map[string]any, template string) (png, hash string) {
		t.Helper()
		res := mustCall(t, mc.handleRecommendVisual, args)
		previews, images := previewsOf(t, res), imageBlocks(res)
		if res.IsError || len(previews) != 1 || len(images) != 1 || previews[0].Error != "" || previews[0].Template != template {
			t.Fatalf("preview of %s: %s", template, firstText(res))
		}
		return images[0].Data, previews[0].ContentHash
	}
	deferredPNG, deferredHash := image(call.ArgsTemplate, path)
	private["preview"] = true
	inlinePNG, inlineHash := image(private, path)
	controls := map[string]any{"intent": private["intent"], "candidates": private["candidates"], "preview": true, "template": "studio-rail"}
	namedPNG, namedHash := image(controls, "studio-rail")
	delete(controls, "template")
	defaultPNG, defaultHash := image(controls, "midnight-blue")
	if namedHash == "" || namedPNG == "" || deferredHash != namedHash || inlineHash != namedHash || deferredPNG != namedPNG || inlinePNG != namedPNG {
		t.Errorf("private previews differ from Studio Rail: %q, %q, want %q", deferredHash, inlineHash, namedHash)
	}
	if defaultHash == namedHash || defaultPNG == namedPNG {
		t.Errorf("Studio Rail preview matches the default: %q vs %q", namedHash, defaultHash)
	}
}

// TestMCPRecommendVisual_TemplatePreviewRefs verifies recommend_visual with a
// bundled template returns shipped layout-preview references instead of
// metadata only (go-slide-creator-aruv): every candidate carries the layout
// it renders on plus that layout's thumbnail, and placeholder candidates use
// the thumbnail as their preview (metadata_only=false).
func TestMCPRecommendVisual_TemplatePreviewRefs(t *testing.T) {
	mc := newTestMC(t)
	rec := callRecommendVisual(t, mc, map[string]any{
		"intent":     "section divider between chapters",
		"template":   "midnight-blue",
		"candidates": []any{"section", "content", "kpi-3up", "bar_chart"},
	})
	if len(rec.Candidates) == 0 {
		t.Fatal("expected candidates")
	}
	sawPlaceholder := false
	for _, c := range rec.Candidates {
		ex := c.Example
		if ex == nil {
			t.Fatalf("candidate %q: missing example", c.Name)
		}
		if ex.LayoutID == "" || ex.LayoutPreviewPNGPath == "" {
			t.Errorf("candidate %q (%s): missing layout preview ref: %+v", c.Name, c.Category, ex)
			continue
		}
		if !strings.HasSuffix(ex.LayoutPreviewPNGPath, ex.LayoutID+".png") {
			t.Errorf("candidate %q: preview %q does not match layout %q", c.Name, ex.LayoutPreviewPNGPath, ex.LayoutID)
		}
		if _, err := os.Stat(ex.LayoutPreviewPNGPath); err != nil {
			t.Errorf("candidate %q: preview file missing: %v", c.Name, err)
		}
		if c.Category == patterns.VisualCategoryPlaceholder {
			sawPlaceholder = true
			if ex.MetadataOnly || ex.PreviewPNGPath != ex.LayoutPreviewPNGPath || ex.Renderer != "template-preview" {
				t.Errorf("placeholder candidate %q should use its layout thumbnail as preview: %+v", c.Name, ex)
			}
		}
		if c.Name == "section" && ex.LayoutID != "slideLayout4" {
			t.Errorf("section candidate layout = %q, want the Section Divider (slideLayout4)", ex.LayoutID)
		}
	}
	if !sawPlaceholder {
		t.Error("expected at least one placeholder candidate")
	}
}
