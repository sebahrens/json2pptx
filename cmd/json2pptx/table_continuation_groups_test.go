package main

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// A long table with a group header row and authored column widths keeps both
// on every page: the group row repeats with the header row and each page's
// column grid is the same (go-slide-creator-v2vu8).
func TestContinuedTableRepeatsGroupHeaderAndColumnWidths(t *testing.T) {
	var body []any
	for i := 0; i < 40; i++ {
		body = append(body, []any{fmt.Sprintf("ROW-%02d", i), "1", "2", "3"})
	}
	raw, err := json.Marshal(map[string]any{
		"template": "atlas-multimaster", "output_filename": "cont-groups.pptx",
		"slides": []any{map[string]any{
			"layout_id": "blank-title",
			"content":   []any{map[string]any{"placeholder_id": "title", "type": "text", "text_value": "A grouped ledger"}},
			"shape_grid": map[string]any{"columns": 1, "rows": []any{map[string]any{"cells": []any{
				map[string]any{"table": map[string]any{
					"headers":       []string{"Item", "North", "South", "East"},
					"header_groups": []any{map[string]any{"label": ""}, map[string]any{"label": "GROUP-SALES", "span": 3}},
					"column_widths": []float64{3, 1, 1, 1},
					"rows":          body,
				}},
			}}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var input PresentationInput
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}
	res, cleanup, err := RunPresentation(context.Background(), &input, RenderOptions{
		OutputDir: t.TempDir(), TemplatesDir: "../../templates", StrictFit: "warn", OutputValidation: "strict",
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatalf("a long grouped table must continue, not refuse: %v", err)
	}
	slides := res.GenResult.SlideCount
	if slides < 2 {
		t.Fatalf("slides = %d, want the table continued", slides)
	}
	text := slideXMLText(t, res.OutputPath)
	if got := strings.Count(text, "<a:t>GROUP-SALES</a:t>"); got != slides {
		t.Errorf("group row appears %d times over %d slides, want it on each", got, slides)
	}
	if got := strings.Count(text, "<a:t>Item</a:t>"); got != slides {
		t.Errorf("header row appears %d times over %d slides, want it on each", got, slides)
	}
	for i := 0; i < 40; i++ {
		if !strings.Contains(text, fmt.Sprintf("ROW-%02d", i)) {
			t.Errorf("row %d was lost", i)
		}
	}
	grids := regexp.MustCompile(`<a:tblGrid>.*?</a:tblGrid>`).FindAllString(text, -1)
	if len(grids) != slides {
		t.Fatalf("column grids = %d over %d slides", len(grids), slides)
	}
	for _, g := range grids[1:] {
		if g != grids[0] {
			t.Errorf("a continuation page has a different column grid:\n%s\nvs\n%s", g, grids[0])
		}
	}
}
