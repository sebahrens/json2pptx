package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestTemplatePageSizeIntegerSchema(t *testing.T) {
	for _, tool := range []mcp.Tool{mcpListTemplatesTool(), mcpExamineTemplateTool()} {
		t.Run(tool.Name, func(t *testing.T) {
			size, ok := tool.InputSchema.Properties["page_size"].(map[string]any)
			if !ok || size["type"] != "integer" || size["minimum"] != float64(1) || size["maximum"] != float64(200) {
				t.Errorf("page size schema = %+v, want integer 1–200", size)
			}
		})
	}
}

func TestPaginationPageSizeLegacyValues(t *testing.T) {
	for _, tc := range []struct {
		input any
		want  int
	}{
		{float64(3), 3},
		{"3", 3},
		{float64(0), 1},
		{float64(-1), 1},
		{float64(1e100), 200},
		{float64(3.5), 0},
		{"3.5", 0},
	} {
		_, got, field, _ := templatePaginationParams(makeRequest(map[string]any{"page_size": tc.input}))
		if got != tc.want || (field == "page_size") != (tc.want == 0) {
			t.Errorf("page_size %v = %d, error field %q; want %d", tc.input, got, field, tc.want)
		}
	}
}

func TestExamineTemplateLayoutPagesExactlyOnce(t *testing.T) {
	mc := newTestMC(t)
	selector := map[string]any{"template_name": "studio-rail", "fields": "full"}
	var full examineLayoutResponse
	structuredInto(t, mustCall(t, mc.handleExamineTemplate, selector).StructuredContent, &full)
	var want, got []string
	for _, l := range full.Layouts {
		want = append(want, l.ID)
	}
	args := maps.Clone(selector)
	args["page_size"] = float64(3)
	for {
		var page examineLayoutResponse
		structuredInto(t, mustCall(t, mc.handleExamineTemplate, args).StructuredContent, &page)
		if page.LayoutPage == nil || len(page.Layouts) == 0 || len(page.Layouts) > 3 {
			t.Fatalf("invalid page: %d layouts, pagination %+v", len(page.Layouts), page.LayoutPage)
		}
		for _, l := range page.Layouts {
			got = append(got, l.ID)
		}
		if len(got) > len(want) {
			t.Fatal("cursor traversal repeated a layout")
		}
		if page.LayoutPage.NextCursor == "" {
			break
		}
		args["cursor"] = page.LayoutPage.NextCursor
	}
	if !slices.Equal(got, want) {
		t.Errorf("paged layout IDs = %v, want %v", got, want)
	}
}
