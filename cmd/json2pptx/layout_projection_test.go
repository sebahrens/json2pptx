package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/examine"
	"github.com/sebahrens/json2pptx/internal/layoutpreview"
)

// syntheticLayoutReport is a 90-layout report with a few placeholders each.
func syntheticLayoutReport() *examine.Report {
	r := &examine.Report{Template: "big"}
	for i := 0; i < 90; i++ {
		l := examine.LayoutReport{
			Index: i, ID: fmt.Sprintf("slideLayout%d", i+1), Name: fmt.Sprintf("Purpose built layout %d", i+1),
			Tags: []string{"content"}, CanonicalType: "One Content",
		}
		for p := 0; p < 2; p++ {
			l.Placeholders = append(l.Placeholders, examine.PlaceholderReport{
				ID: fmt.Sprintf("body_%d", p), Type: "body", Index: p, MaxChars: 400, FontPt: 18,
				Bounds: examine.BoundsReport{XEMU: 1234567, YEMU: 1234567, WEMU: 1234567, HEMU: 1234567, XIn: 1.5, YIn: 1.5, WIn: 1.5, HIn: 1.5},
			})
		}
		r.Layouts = append(r.Layouts, l)
	}
	return r
}

// TestExamineLayoutIndexIsSmall pins the iefpx acceptance: the index of a
// 90-layout template stays under 15 KB, and one layout is fetchable alone.
func TestExamineLayoutIndexIsSmall(t *testing.T) {
	r := syntheticLayoutReport()
	full, _ := json.Marshal(r)
	idx, _ := json.Marshal(projectExamineLayouts(r, layoutSelector{}, true, false, 0, 0))
	if len(idx) > 15*1024 {
		t.Errorf("index is %d bytes, want <= 15 KB (full %d)", len(idx), len(full))
	}
	one := projectExamineLayouts(r, layoutSelector{keys: map[string]bool{"slidelayout7": true}}, false, false, 0, 0)
	if len(one.Layouts) != 1 || one.Layouts[0].ID != "slideLayout7" || len(one.Layouts[0].Placeholders) != 2 {
		t.Fatalf("single-layout fetch = %+v", one.Layouts)
	}
	paged := projectExamineLayouts(r, layoutSelector{}, true, true, 0, 40)
	if len(paged.LayoutIndex) != 40 || paged.LayoutPage.NextCursor != "40" || paged.LayoutPage.Total != 90 {
		t.Errorf("page = %d rows, %+v", len(paged.LayoutIndex), paged.LayoutPage)
	}
}

// TestMCPExamineTemplateLayoutProjection drives the tool on a bundled template.
func TestMCPExamineTemplateLayoutProjection(t *testing.T) {
	mc := testMCPConfig(t)
	call := func(args map[string]any) map[string]any {
		t.Helper()
		res, err := mc.handleExamineTemplate(context.Background(), makeRequest(args))
		if err != nil || res.IsError {
			t.Fatalf("call %v: %v %v", args, err, res.Content)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(res.Content[0].(mcp.TextContent).Text), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	idx := call(map[string]any{"template_name": "midnight-blue", "fields": "index"})
	rows, _ := idx["layout_index"].([]any)
	if len(rows) == 0 {
		t.Fatalf("no layout_index rows: %v", idx)
	}
	if l, _ := idx["layouts"].([]any); len(l) != 0 {
		t.Errorf("index mode must leave layouts empty, got %d", len(l))
	}
	first := rows[0].(map[string]any)["id"].(string)
	one := call(map[string]any{"template_name": "midnight-blue", "layouts": []any{first}})
	if l, _ := one["layouts"].([]any); len(l) != 1 {
		t.Errorf("layouts filter returned %d layouts, want 1", len(l))
	}
	res, _ := mc.handleExamineTemplate(context.Background(), makeRequest(map[string]any{"template_name": "midnight-blue", "fields": "bogus"}))
	if !res.IsError {
		t.Error("invalid fields must be an error")
	}
}

// TestPreviewStatusReportsFailures pins go-slide-creator-pr6ab: list_templates
// says how many previews exist, which layouts failed and why, instead of
// silently carrying none.
func TestPreviewStatusReportsFailures(t *testing.T) {
	res := &layoutpreview.Result{Paths: map[string]string{"a": "/x/a.png"}, Failed: []layoutpreview.Failure{{LayoutID: "b", Reason: "refused"}}}
	if s := previewStatus(res, nil); s.Generated != 1 || len(s.Failed) != 1 || s.Failed[0].LayoutID != "b" || s.Error != "" {
		t.Errorf("partial status = %+v", s)
	}
	if s := previewStatus(nil, errors.New("boom")); s.Error != "boom" || s.Generated != 0 {
		t.Errorf("error status = %+v", s)
	}
	if s := previewStatus(nil, nil); s.Error == "" {
		t.Errorf("unavailable renderers must say so, got %+v", s)
	}
}

// TestMCPListTemplatesLayoutProjection covers list_templates fields:"index"
// and the layouts selector.
func TestMCPListTemplatesLayoutProjection(t *testing.T) {
	mc := testMCPConfig(t)
	call := func(args map[string]any) map[string]any {
		t.Helper()
		res, err := mc.handleListTemplates(context.Background(), makeRequest(args))
		if err != nil || res.IsError {
			t.Fatalf("call %v: %v %v", args, err, res.Content)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(res.Content[0].(mcp.TextContent).Text), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	tmpl := func(out map[string]any) map[string]any { return out["templates"].([]any)[0].(map[string]any) }
	idx := tmpl(call(map[string]any{"template": "midnight-blue", "fields": "index"}))
	rows, _ := idx["layout_index"].([]any)
	if len(rows) == 0 || idx["layout_summaries"] != nil || idx["layouts"] != nil {
		t.Fatalf("index projection wrong: %d rows, summaries=%v layouts=%v", len(rows), idx["layout_summaries"], idx["layouts"])
	}
	id := rows[0].(map[string]any)["id"].(string)
	one := tmpl(call(map[string]any{"template": "midnight-blue", "layouts": []any{id}, "read_only": true}))
	if l, _ := one["layouts"].([]any); len(l) != 1 || one["layout_summaries"] != nil {
		t.Errorf("layouts selector: layouts=%v summaries=%v", one["layouts"], one["layout_summaries"])
	}
}
