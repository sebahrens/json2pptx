package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A combo chart in a region that is too short for its plot gets a slide of its
// own and the other region stays, where the deck used to be refused
// ("combo plot is too small", go-slide-creator-vbs4p).
func TestComboChartInShortRegionGetsASlideOfItsOwn(t *testing.T) {
	combo := map[string]any{"type": "combo_chart", "title": "Revenue and margin", "data": map[string]any{
		"categories": []string{"Q1", "Q2", "Q3", "Q4"},
		"series": []any{
			map[string]any{"name": "Revenue", "values": []float64{20, 40, 30, 45}},
			map[string]any{"name": "Margin", "type": "line", "values": []float64{10, 20, 15, 22}},
		},
		"secondary_axis": true,
	}}
	text := map[string]any{"shape": map[string]any{"geometry": "rect", "text": "Enterprise renewals closed early at higher prices"}}
	res, _ := runContinuation(t, map[string]any{
		"layout_id": "blank-title",
		"content":   []any{map[string]any{"placeholder_id": "title", "type": "text", "text_value": "Revenue and margin"}},
		"shape_grid": map[string]any{"columns": 1, "rows": []any{
			map[string]any{"height": 24, "cells": []any{map[string]any{"diagram": combo}}},
			map[string]any{"height": 76, "cells": []any{text}},
		}},
	})
	if res.GenResult.SlideCount != 2 || len(res.TableContinuations) != 1 {
		t.Fatalf("slides = %d, continuations = %d; want the chart on a slide of its own", res.GenResult.SlideCount, len(res.TableContinuations))
	}
}

func TestChartAloneRefusedWhenNothingElseShareTheSlide(t *testing.T) {
	input := &PresentationInput{Slides: []SlideInput{{ShapeGrid: &jsonschema.ShapeGridInput{
		Columns: json.RawMessage("1"),
		Rows:    []jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{{Diagram: &types.DiagramSpec{Type: "combo_chart"}}}}},
	}}}}
	if _, _, ok := canSplitChartAlone(input, 0, ""); ok {
		t.Error("a chart that is the whole slide has nowhere to go")
	}
}

func TestChartTooSmallRefusalReadsTheSlide(t *testing.T) {
	err := chartErrText("invalid slide specification: slide 3: shape_grid: diagram in grid row 2, column 1: svggen render failed: chart geometry: combo plot is too small")
	idx, _, ok := chartTooSmallRefusal(nil, err)
	if !ok || idx != 2 {
		t.Errorf("slide = %d, ok = %v, want slide index 2", idx, ok)
	}
	if _, _, ok := chartTooSmallRefusal(nil, chartErrText("slide 1: boom")); ok {
		t.Error("another error is not a chart refusal")
	}
}

type chartErrText string

func (e chartErrText) Error() string { return string(e) }

// Tied phases and parallel_tracks lengths name the phases as the array to
// divide, and the tracks follow the phases when the lengths match.
func TestPhaseRoadmapTieSplitsThePhases(t *testing.T) {
	raw := json.RawMessage(`{"phases":[1,2,3,4,5,6],"parallel_tracks":["a","b","c","d","e","f"]}`)
	pat := &PatternInput{Name: "phase-roadmap", Values: raw}
	if got := longestPatternValuesArray(pat); got != "phases" {
		t.Fatalf("tie resolved to %q, want phases", got)
	}
	var values map[string]any
	_ = json.Unmarshal(raw, &values)
	first, second, ok := splitRoadmapTracks(pat, values, "phases", 6, 3)
	if !ok || len(first) != 3 || len(second) != 3 || second[0] != "d" {
		t.Errorf("tracks split = %v | %v (%v)", first, second, ok)
	}
	if _, _, ok := splitRoadmapTracks(pat, values, "phases", 6, 0); ok {
		t.Error("a split at 0 is not a split")
	}
}

// A one-row grid whose cells span has no cell boundary: it stays refused and
// the refusal says why.
func TestOneRowGridWithoutCellBoundaryExplainsTheRefusal(t *testing.T) {
	grid := &jsonschema.ShapeGridInput{Columns: json.RawMessage("3"), Rows: []jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{
		{ColSpan: 2}, {}, {},
	}}}}
	input := &PresentationInput{Slides: []SlideInput{{ShapeGrid: grid}}}
	loss := &patterns.ValidationError{Code: patterns.ErrCodeTextBelowReadableMin, Message: "text is below the floor"}
	if continueRefusedContent(input, 0, 0, loss, &frameStepLadder{}, &RenderResult{}) {
		t.Fatal("a grid with no cell boundary must stay refused")
	}
	if !strings.Contains(loss.Message, "spanning cells") {
		t.Errorf("the refusal does not say why: %q", loss.Message)
	}
}

// Every page of a continued table keeps the grid's own type settings, so one
// table draws at one size on every page.
func TestContinuationSlideKeepsTheGridTypeSettings(t *testing.T) {
	orig := &SlideInput{ShapeGrid: &jsonschema.ShapeGridInput{TypeScale: "comfortable", BodyPt: 18, FrameStep: 2}}
	next := continuationSlide(orig, &jsonschema.TableInput{})
	g := next.ShapeGrid
	if g.TypeScale != "comfortable" || g.BodyPt != 18 || g.FrameStep != 2 {
		t.Errorf("continuation grid = %+v, want the original's type settings", g)
	}
}
