package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// A strip of panels in ONE row, too full to read at the floor, splits between
// cells onto a continuation slide: with a single row there is no row boundary
// to split at (go-slide-creator-vbs4p).
func TestOneRowGridSplitsBetweenCells(t *testing.T) {
	long := strings.Repeat("Operational resilience requires clear ownership of controls and escalation paths across every business line. ", 14)
	var cells []any
	for i := 1; i <= 4; i++ {
		cells = append(cells, map[string]any{"shape": map[string]any{"geometry": "rect", "text": fmt.Sprintf("PANEL-%d. %s", i, long), "fill": map[string]any{"color": "accent1"}}})
	}
	raw, err := json.Marshal(map[string]any{
		"template": "atlas-multimaster", "output_filename": "strip.pptx",
		"slides": []any{map[string]any{
			"layout_id": "blank-title",
			"content":   []any{map[string]any{"placeholder_id": "title", "type": "text", "text_value": "Panels in one row"}},
			"shape_grid": map[string]any{"columns": 4, "rows": []any{
				map[string]any{"cells": cells},
			}},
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
		t.Fatalf("a one-row strip below the floor must split between cells, not refuse: %v", err)
	}
	if res.GenResult.SlideCount != 2 {
		t.Fatalf("slides = %d, want the strip split onto 2", res.GenResult.SlideCount)
	}
	text := slideXMLText(t, res.OutputPath)
	for i := 1; i <= 4; i++ {
		if !strings.Contains(text, fmt.Sprintf("PANEL-%d.", i)) {
			t.Errorf("panel %d was lost", i)
		}
	}
	if !strings.Contains(text, "Panels in one row (cont.)") {
		t.Error("the continuation slide's title is not the original + (cont.)")
	}
}

// Drawn text that would render below the readable floor splits across two
// slides, title + "(cont.)", before it is made smaller, and the split slide
// keeps the address of the one the author wrote (go-slide-creator-vbs4p).
func TestTextBelowFloorGridSplitsOnContinuation(t *testing.T) {
	long := strings.Repeat("Operational resilience requires clear ownership of controls and escalation paths across every business line. ", 6)
	card := func(i int) map[string]any {
		return map[string]any{"shape": map[string]any{"geometry": "rect", "text": fmt.Sprintf("CARD-%d. %s", i, long), "fill": map[string]any{"color": "accent1"}}}
	}
	raw, err := json.Marshal(map[string]any{
		"template": "atlas-multimaster", "output_filename": "split.pptx",
		"slides": []any{map[string]any{
			"layout_id": "blank-title",
			"content":   []any{map[string]any{"placeholder_id": "title", "type": "text", "text_value": "Controls across the business"}},
			"shape_grid": map[string]any{"columns": 3, "rows": []any{
				map[string]any{"cells": []any{card(1), card(2), card(3)}},
				map[string]any{"cells": []any{card(4), card(5), card(6)}},
			}},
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
		t.Fatalf("text below the floor must split, not refuse: %v", err)
	}
	if res.GenResult.SlideCount != 2 || len(res.TableContinuations) != 1 {
		t.Fatalf("slides = %d, continuations = %d; want the grid split onto 2 slides", res.GenResult.SlideCount, len(res.TableContinuations))
	}
	text := slideXMLText(t, res.OutputPath)
	for i := 1; i <= 6; i++ {
		if !strings.Contains(text, fmt.Sprintf("CARD-%d.", i)) {
			t.Errorf("card %d was lost", i)
		}
	}
	if !strings.Contains(text, "Controls across the business (cont.)") {
		t.Error("the continuation slide's title is not the original + (cont.)")
	}
	if _, continuation := authoredSlideIndexes(&input); !continuation[1] {
		t.Error("the second slide is not marked as a continuation of the authored one")
	}
}
