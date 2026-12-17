package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

func privateNestedStudioRail(t *testing.T) (baseDir, privatePath string) {
	t.Helper()
	baseDir = t.TempDir()
	privatePath = filepath.Join("templates", "private.pptx")
	if err := os.Mkdir(filepath.Join(baseDir, "templates"), 0o700); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(testutil.TemplatePath("studio-rail"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baseDir, privatePath), src, 0o600); err != nil {
		t.Fatal(err)
	}
	return baseDir, privatePath
}

func TestListSlideKindsBriefWithoutKindsIsPaged(t *testing.T) {
	baseDir, privatePath := privateNestedStudioRail(t)
	for _, tc := range []struct {
		name      string
		selectors map[string]any
	}{
		{"shipped", nil},
		{"named", map[string]any{"template": "studio-rail"}},
		{"private", map[string]any{"template_path": privatePath, "base_dir": baseDir}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mc := newTestMC(t)
			directArgs := map[string]any{"fields": []any{"budgets"}}
			maps.Copy(directArgs, tc.selectors)
			var direct slideKindBudgetsResponse
			structuredInto(t, mustCall(t, mc.handleListSlideKinds, directArgs).StructuredContent, &direct)
			byKind := make(map[string][]slideKindBudget, len(direct.SlideKinds))
			for _, k := range direct.SlideKinds {
				byKind[k.Kind] = k.Budgets
			}
			args := map[string]any{"fields": []any{"brief"}}
			maps.Copy(args, tc.selectors)
			all := semantic.AllSlideKinds()
			visited := 0
			for {
				res := mustCall(t, mc.handleListSlideKinds, args)
				var page struct {
					slideKindBudgetsResponse
					KindsRemaining []string `json:"kinds_remaining"`
					NextToolCall   *struct {
						Tool         string         `json:"tool"`
						ArgsTemplate map[string]any `json:"args_template"`
					} `json:"next_tool_call"`
				}
				structuredInto(t, res.StructuredContent, &page)
				raw, err := json.Marshal(res.StructuredContent)
				if err != nil {
					t.Fatal(err)
				}
				if tc.name == "shipped" && len(raw) > 20*1024 {
					t.Errorf("generic page is %d bytes, want at most 20 KiB", len(raw))
				}
				if strings.Contains(string(raw), filepath.Join(baseDir, privatePath)) {
					t.Fatal("continuation disclosed a resolved private path")
				}
				if len(page.SlideKinds) != min(slideKindDetailPageSize, len(all)-visited) {
					t.Fatalf("page after %d kinds has %d rows", visited, len(page.SlideKinds))
				}
				for _, kind := range page.SlideKinds {
					if kind.Kind != string(all[visited]) || kind.Brief == nil {
						t.Fatalf("row %d = %s, want %s with brief", visited, kind.Kind, all[visited])
					}
					if !slices.Equal(kind.Budgets, byKind[kind.Kind]) {
						t.Errorf("%s: paged budgets = %+v, direct = %+v", kind.Kind, kind.Budgets, byKind[kind.Kind])
					}
					visited++
				}
				if len(page.KindsRemaining) != len(all)-visited {
					t.Fatalf("after %d kinds, remaining = %v", visited, page.KindsRemaining)
				}
				if visited == len(all) {
					if page.NextToolCall != nil {
						t.Fatal("final page has a continuation")
					}
					break
				}
				if page.NextToolCall == nil || page.NextToolCall.Tool != "list_slide_kinds" || page.NextToolCall.ArgsTemplate["cursor"] == nil {
					t.Fatalf("missing continuation: %+v", page.NextToolCall)
				}
				args = page.NextToolCall.ArgsTemplate
				for key, want := range tc.selectors {
					if args[key] != want {
						t.Errorf("continuation %s = %v, want %v", key, args[key], want)
					}
				}
			}
		})
	}
}

func TestListSlideKindsExplicitSubsetDoesNotPage(t *testing.T) {
	res := mustCall(t, newTestMC(t).handleListSlideKinds, map[string]any{
		"fields": []any{"brief"}, "kinds": []any{"closing", "title"}, "template": "studio-rail",
	})
	var page struct {
		SlideKinds   []slideKindListEntry `json:"slide_kinds"`
		NextToolCall json.RawMessage      `json:"next_tool_call"`
	}
	structuredInto(t, res.StructuredContent, &page)
	if len(page.SlideKinds) != 2 || len(page.NextToolCall) != 0 {
		t.Fatalf("explicit subset returned %d kinds and continuation %s", len(page.SlideKinds), page.NextToolCall)
	}
}
