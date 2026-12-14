package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// TestRecommendVisualPairedSplitRecipes (go-slide-creator-lfvmz): an intent that
// pairs evidence with its explanation ranks the regions kind first, with the
// arrangement that suits the pair and a recipe that validates.
func TestRecommendVisualPairedSplitRecipes(t *testing.T) {
	mc := newTestMC(t)
	cases := []struct {
		intent      string
		arrangement string
		image       bool
	}{
		{"revenue trend chart with the headline number and what it means", "main_left", false},
		{"table of segment margins with a takeaway callout", "columns", false},
		{"photo of the site with text that explains it", "columns", true},
		{"the loss chart beside commentary on its drivers", "columns", false},
	}
	for _, tc := range cases {
		t.Run(tc.intent, func(t *testing.T) {
			rec := recommendVisualFor(t, mc, map[string]any{"intent": tc.intent, "template": "midnight-blue"})
			top := rec.Candidates[0]
			if top.Category != patterns.VisualCategoryKind || top.Name != patterns.RegionsKindName {
				t.Fatalf("top = %s %q, want the regions kind: %+v", top.Category, top.Name, rec.Candidates)
			}
			if top.Composition == nil {
				t.Fatal("the regions candidate carries no composition")
			}
			if arrangement, _, ok := patterns.RegionsArrangement(top.Composition); !ok || arrangement != tc.arrangement {
				t.Errorf("arrangement = %q (ok=%v), want %q", arrangement, ok, tc.arrangement)
			}
			if tc.image {
				// A picture is the author's own: the recipe names a path the
				// author replaces, so it validates once a real file is there.
				assertImageRegionRecipeValidates(t, mc, top)
				return
			}
			assertRecipeValidates(t, mc, top)
		})
	}
}

func assertImageRegionRecipeValidates(t *testing.T, mc *mcpConfig, c patterns.VisualCandidate) {
	t.Helper()
	filled, _ := fillPlaceholders(recipeArgs(t, c))
	path := filepath.Join(t.TempDir(), "photo.png")
	if err := os.WriteFile(path, distinctPNG(t), 0o600); err != nil {
		t.Fatal(err)
	}
	set := false
	var walk func(v any)
	walk = func(v any) {
		switch node := v.(type) {
		case map[string]any:
			if img, ok := node["image"].(map[string]any); ok && node["kind"] == "image" {
				img["path"] = path
				set = true
			}
			for _, child := range node {
				walk(child)
			}
		case []any:
			for _, child := range node {
				walk(child)
			}
		}
	}
	walk(filled)
	if !set {
		t.Fatal("the recipe holds no image region with an image {path}")
	}
	res, err := mc.handleValidateDeckSpec(context.Background(), makeRequest(filled.(map[string]any)))
	if err != nil {
		t.Fatal(err)
	}
	var env deckSpecEnvelopeResponse
	structuredInto(t, res.StructuredContent, &env)
	if res.IsError || !env.OK {
		t.Errorf("the image recipe with a real picture does not validate: %s", resultText(res))
	}
}
