package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

func runContinuation(t *testing.T, slide map[string]any) (RenderResult, string) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"template": "atlas-multimaster", "output_filename": "cont.pptx", "slides": []any{slide}})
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
		t.Fatalf("the slide must continue, not refuse: %v", err)
	}
	return res, slideXMLText(t, res.OutputPath)
}

// A table whose only row is a stack of lines taller than any frame has no row
// to hand to the next slide, so its lines are dealt over continuation slides:
// every line is kept, in order, where the deck used to be refused
// ("1 of 1 rows hidden", go-slide-creator-vbs4p).
func TestTallSingleRowContinuesByLines(t *testing.T) {
	cell := func(tag string) string {
		var lines []string
		for i := 0; i < 70; i++ {
			lines = append(lines, fmt.Sprintf("• %s-%02d a recommendation worded at some length", tag, i))
		}
		return strings.Join(lines, "\n")
	}
	res, text := runContinuation(t, map[string]any{
		"layout_id": "blank-title",
		"content":   []any{map[string]any{"placeholder_id": "title", "type": "text", "text_value": "Road map"}},
		"shape_grid": map[string]any{"columns": 1, "rows": []any{map[string]any{"cells": []any{
			map[string]any{"table": map[string]any{"headers": []string{"Quick", "Strategic"}, "rows": [][]any{{cell("Q"), cell("S")}}}},
		}}}},
	})
	if res.GenResult.SlideCount < 2 || len(res.TableContinuations) == 0 {
		t.Fatalf("slides = %d, continuations = %d; want the row continued", res.GenResult.SlideCount, len(res.TableContinuations))
	}
	last := -1
	for i := 0; i < 70; i++ {
		for _, tag := range []string{"Q", "S"} {
			if !strings.Contains(text, fmt.Sprintf("%s-%02d", tag, i)) {
				t.Errorf("line %s-%02d was lost", tag, i)
			}
		}
		if at := strings.Index(text, fmt.Sprintf("Q-%02d", i)); at < last {
			t.Errorf("line Q-%02d moved before its predecessor", i)
		} else {
			last = at
		}
	}
}

// A pattern whose text needs more height than its frame allocates at the
// written readable size refuses at expansion; prose-2col continues on a second
// slide with its paragraphs in reading order, none dropped (go-slide-creator-vbs4p).
func TestProseColumnsTooLongContinueOnNextSlide(t *testing.T) {
	para := func(tag string) string {
		return tag + " " + strings.Repeat("a long running sentence about the market and its drivers, ", 11)
	}
	cols := []any{
		map[string]any{"paragraphs": []string{para("P1"), para("P2"), para("P3"), para("P4")}},
		map[string]any{"paragraphs": []string{para("P5"), para("P6"), para("P7"), para("P8")}},
	}
	res, text := runContinuation(t, map[string]any{
		"layout_id": "blank-title",
		"content":   []any{map[string]any{"placeholder_id": "title", "type": "text", "text_value": "Deal activity"}},
		"pattern":   map[string]any{"name": "prose-2col", "values": map[string]any{"columns": cols}},
	})
	if res.GenResult.SlideCount != 2 {
		t.Fatalf("slides = %d, want the prose continued on a second slide", res.GenResult.SlideCount)
	}
	for _, tag := range []string{"P1", "P2", "P3", "P4", "P5", "P6", "P7", "P8"} {
		if !strings.Contains(text, tag+" a long running") {
			t.Errorf("paragraph %s was lost", tag)
		}
	}
	if !strings.Contains(text, "Deal activity (cont.)") {
		t.Error("the second slide does not carry the title suffix")
	}
}

func TestSplitRowLinesKeepsEveryLineInOrder(t *testing.T) {
	row := splitRowFixture("a\nb\nc\nd\ne", "x\ny")
	top, bottom := splitRowLines(row)
	if got := top[0].Content + "|" + bottom[0].Content; got != "a\nb\nc|d\ne" {
		t.Errorf("cell 0 split = %q", got)
	}
	if got := top[1].Content + "|" + bottom[1].Content; got != "x|y" {
		t.Errorf("cell 1 split = %q", got)
	}
	if splittableRow(splitRowFixture("one", "two")) {
		t.Error("a row of single lines is not splittable")
	}
}

func splitRowFixture(contents ...string) []jsonschema.TableCellInput {
	row := make([]jsonschema.TableCellInput, len(contents))
	for i, c := range contents {
		row[i] = jsonschema.TableCellInput{Content: c, ColSpan: 1, RowSpan: 1}
	}
	return row
}
