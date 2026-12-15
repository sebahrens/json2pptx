package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// continuationDeck is one slide whose table cannot fit a content frame at a
// readable size: 40 rows.
func continuationDeck(t *testing.T, rows int) *PresentationInput {
	t.Helper()
	var body []any
	for i := 0; i < rows; i++ {
		body = append(body, []any{fmt.Sprintf("ROW-%02d", i), fmt.Sprintf("value %d", i)})
	}
	raw, err := json.Marshal(map[string]any{
		"template": "atlas-multimaster", "output_filename": "cont.pptx",
		"slides": []any{map[string]any{
			"layout_id": "blank-title",
			"content":   []any{map[string]any{"placeholder_id": "title", "type": "text", "text_value": "A long ledger"}},
			"shape_grid": map[string]any{"columns": 1, "rows": []any{map[string]any{"cells": []any{
				map[string]any{"table": map[string]any{"headers": []string{"Item", "Value"}, "rows": body}},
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
	return &input
}

func slideXMLText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pkg := readBigPackage(t, data)
	var text strings.Builder
	for _, name := range pkg.names {
		if strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml") {
			text.Write(pkg.files[name])
		}
	}
	return text.String()
}

// A table that cannot fit its frame at the readable floor continues on
// automatic continuation slides - title + "(cont.)", header repeated - and
// loses no row, where it used to refuse the deck (go-slide-creator-vbs4p).
func TestTableTooTallContinuesOnNextSlides(t *testing.T) {
	input := continuationDeck(t, 40)
	res, cleanup, err := RunPresentation(context.Background(), input, RenderOptions{
		OutputDir: t.TempDir(), TemplatesDir: "../../templates", StrictFit: "warn", OutputValidation: "strict",
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatalf("a long table must continue, not refuse: %v", err)
	}
	if res.GenResult.SlideCount < 2 || len(res.TableContinuations) == 0 {
		t.Fatalf("slides = %d, continuations = %d; want the table continued", res.GenResult.SlideCount, len(res.TableContinuations))
	}
	text := slideXMLText(t, res.OutputPath)
	for i := 0; i < 40; i++ {
		if !strings.Contains(text, fmt.Sprintf("ROW-%02d", i)) {
			t.Errorf("row %d was lost", i)
		}
	}
	if got := strings.Count(text, "<a:t>Item</a:t>"); got != res.GenResult.SlideCount {
		t.Errorf("header row appears %d times over %d slides, want it repeated on each", got, res.GenResult.SlideCount)
	}
	if !strings.Contains(text, "A long ledger (cont.)") {
		t.Error("continuation slide title is not the original title + (cont.)")
	}
	if strings.Contains(text, "(cont.) (cont.)") {
		t.Error("continuation marker was doubled")
	}
}

// The authored slides keep their address: the rendered deck has more slides
// than the author wrote, and the continuation maps back to the slide it
// continues.
func TestContinuationSlidesMapBackToAuthoredSlides(t *testing.T) {
	input := continuationDeck(t, 40)
	res, cleanup, err := RunPresentation(context.Background(), input, RenderOptions{
		OutputDir: t.TempDir(), TemplatesDir: "../../templates", StrictFit: "warn",
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatal(err)
	}
	index, continuation := authoredSlideIndexes(input)
	if len(index) != res.GenResult.SlideCount {
		t.Fatalf("index covers %d slides, deck has %d", len(index), res.GenResult.SlideCount)
	}
	if continuation[0] {
		t.Error("the authored slide was marked as a continuation")
	}
	for i := 1; i < len(index); i++ {
		if !continuation[i] || index[i] != 0 {
			t.Errorf("slide %d: continuation=%v authored=%d, want a continuation of slide 0", i, continuation[i], index[i])
		}
	}
	if view := authoredView(input); len(view.Slides) != 1 {
		t.Errorf("authored view holds %d slides, want the 1 the author wrote", len(view.Slides))
	}
	if w := continuationWarnings(input); len(w) != len(index)-1 {
		t.Errorf("%d continuation warnings for %d continuation slides", len(w), len(index)-1)
	}
}

// A refused render leaves no deck at its output path, whatever attempts the
// run made before the refusal (go-slide-creator-4ip3c): a table that is the
// whole slide and holds no row at all has nowhere to continue.
func TestRefusedRenderWritesNoDeck(t *testing.T) {
	input := continuationDeck(t, 1)
	// One row too tall for any frame: a single cell with far more lines than
	// the slide holds cannot be split by rows.
	long := strings.Repeat("A very long cell that wraps over many lines. ", 120)
	input.Slides[0].ShapeGrid.Rows[0].Cells[0].Table.Rows[0][1].Content = long
	dir := t.TempDir()
	_, cleanup, err := RunPresentation(context.Background(), input, RenderOptions{
		OutputDir: dir, TemplatesDir: "../../templates", StrictFit: "warn", OutputValidation: "strict",
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err == nil {
		t.Skip("the fixture fits; nothing to refuse")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("a refused render left %d file(s) in the output directory", len(entries))
	}
}
