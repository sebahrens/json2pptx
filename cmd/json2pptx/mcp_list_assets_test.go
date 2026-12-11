package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func listAssetsFixture(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "photos")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"images":[
		{"name":"harbor","file":"harbor.png","tags":["city","Water"],"aspect":"16:9","description":"Harbor at dusk","focal_point":{"x":0.5,"y":0.4}},
		{"name":"alps","file":"alps.png","tags":["mountain"]}]}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JSON2PPTX_ASSETS", root)
}

func callListAssets(t *testing.T, args map[string]any) (map[string]any, bool) {
	t.Helper()
	res, err := handleListAssets(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "list_assets", Arguments: args}})
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(listAssetsText(res)), &out); err != nil {
		t.Fatalf("response is not JSON: %v: %s", err, listAssetsText(res))
	}
	return out, res.IsError
}

func listAssetsText(res *mcp.CallToolResult) string {
	for _, c := range res.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			return tc.Text
		}
	}
	return ""
}

func TestListAssetsListsPacksAndImages(t *testing.T) {
	listAssetsFixture(t)

	out, isErr := callListAssets(t, nil)
	if isErr || len(out["packs"].([]any)) != 1 || out["packs"].([]any)[0] != "photos" {
		t.Fatalf("packs listing = %v (error %v)", out, isErr)
	}

	out, isErr = callListAssets(t, map[string]any{"pack": "photos"})
	images := out["images"].([]any)
	if isErr || out["count"].(float64) != 2 || len(images) != 2 {
		t.Fatalf("pack listing = %v", out)
	}
	first := images[0].(map[string]any)
	if first["ref"] != "photos:alps" || first["name"] != "alps" {
		t.Errorf("images sorted by name, ref = pack:name; got %v", first)
	}
	if _, leaked := first["file"]; leaked {
		t.Error("the manifest file path must stay server-side")
	}

	out, _ = callListAssets(t, map[string]any{"pack": "photos", "tags": []any{"WATER", "city"}})
	images = out["images"].([]any)
	if len(images) != 1 || images[0].(map[string]any)["ref"] != "photos:harbor" {
		t.Errorf("tag filter (every tag, case-insensitive) = %v", out)
	}
	if fp := images[0].(map[string]any)["focal_point"]; fp == nil {
		t.Error("focal_point missing")
	}
}

func TestListAssetsErrorsAndEmpty(t *testing.T) {
	listAssetsFixture(t)
	out, isErr := callListAssets(t, map[string]any{"pack": "phtos"})
	if !isErr {
		t.Fatalf("unknown pack must be a tool error, got %v", out)
	}
	if text, _ := json.Marshal(out); !strings.Contains(string(text), "photos") {
		t.Errorf("the error names the installed pack: %s", text)
	}

	t.Setenv("JSON2PPTX_ASSETS", t.TempDir())
	out, isErr = callListAssets(t, nil)
	if isErr || out["hint"] == nil || len(out["packs"].([]any)) != 0 {
		t.Errorf("no packs installed: want packs [] and a hint, got %v", out)
	}
}
