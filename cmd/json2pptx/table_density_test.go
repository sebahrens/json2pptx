package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestTableDensityGuide_NoArgs(t *testing.T) {
	mc := newTestMC(t)

	result, err := mc.handleTableDensityGuide(context.Background(), makeRequest(nil))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %v", result.Content)
	}

	text := firstText(result)
	var resp densityGuideResponse
	if err := json.Unmarshal([]byte(text), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if len(resp.Tiers) == 0 {
		t.Error("expected density tiers, got none")
	}
	if resp.Limits.MaxRows != 10 {
		t.Errorf("expected max_rows=10, got %d", resp.Limits.MaxRows)
	}
	if resp.Limits.MaxColumns != 6 {
		t.Errorf("expected max_columns=6, got %d", resp.Limits.MaxColumns)
	}
	if resp.Limits.MinFontPt != 9 {
		t.Errorf("expected min_font_pt=9, got %d", resp.Limits.MinFontPt)
	}
	if resp.Template != "" {
		t.Errorf("expected empty template, got %q", resp.Template)
	}
	if resp.TableStyles != nil {
		t.Error("expected nil table_styles without template")
	}
}

// midnightBlueWithTableStyle returns the directory of a midnight-blue copy
// that declares one table style: no shipped template does, and a style listing
// needs a template that has something to list.
func midnightBlueWithTableStyle(t *testing.T) string {
	t.Helper()
	const id = "{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"
	return midnightBlueWithPatchedPart(t, "ppt/tableStyles.xml", `def="`+id+`"/>`,
		`def="`+id+`"><a:tblStyle styleId="`+id+`" styleName="Medium Style 2 - Accent 1"/></a:tblStyleLst>`)
}

func TestTableDensityGuide_WithTemplate(t *testing.T) {
	mc := newTestMC(t)
	mc.templatesDir = midnightBlueWithTableStyle(t)

	result, err := mc.handleTableDensityGuide(context.Background(), makeRequest(map[string]any{
		"template": "midnight-blue",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %v", result.Content)
	}

	text := firstText(result)
	var resp densityGuideResponse
	if err := json.Unmarshal([]byte(text), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp.Template != "midnight-blue" {
		t.Errorf("expected template=midnight-blue, got %q", resp.Template)
	}
	if len(resp.TableStyles) == 0 {
		t.Error("expected table_styles for midnight-blue, got none")
	}
	if len(resp.Tiers) == 0 {
		t.Error("expected density tiers even with template")
	}
}

func TestTableDensityGuide_UnknownTemplate(t *testing.T) {
	mc := newTestMC(t)

	result, err := mc.handleTableDensityGuide(context.Background(), makeRequest(map[string]any{
		"template": "nonexistent-template",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Error("expected error for unknown template")
	}
}

// TestTableDensityGuide_EmbeddedTemplate verifies that template-scoped density
// queries succeed when only embedded templates are reachable (no on-disk
// templates directory). Regression for go-slide-creator-xvm3: the handler must not
// stat templatesDir/<name>.pptx directly, or embedded-only environments
// cannot reach bundled templates that generation can use.
func TestTableDensityGuide_EmbeddedTemplate(t *testing.T) {
	withClearedTemplateEnv(t)
	mc := newTestMC(t, withTemplatesDir(filepath.Join(t.TempDir(), "no-such-dir")))

	result, err := mc.handleTableDensityGuide(context.Background(), makeRequest(map[string]any{
		"template": "midnight-blue",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %v", result.Content)
	}

	text := firstText(result)
	var resp densityGuideResponse
	if err := json.Unmarshal([]byte(text), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	if resp.Template != "midnight-blue" {
		t.Errorf("expected template=midnight-blue, got %q", resp.Template)
	}
}

func TestTableDensityGuide_StyleIDWithoutTemplate(t *testing.T) {
	mc := newTestMC(t)

	result, err := mc.handleTableDensityGuide(context.Background(), makeRequest(map[string]any{
		"style_id": "some-style",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Error("expected error when style_id is provided without template")
	}
}
