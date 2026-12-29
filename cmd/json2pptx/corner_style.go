package main

import (
	"maps"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// engineGrid reports whether the engine built grid (a pattern expansion, a
// semantic compiler grid, a compose merge) rather than an author: its box
// geometry follows the template's corner style (go-slide-creator-rvb5m).
func engineGrid(grid *jsonschema.ShapeGridInput) bool {
	return grid != nil && (grid.EngineBuilt || grid.Source != "" &&
		(strings.HasPrefix(grid.Source, patternSourcePrefix) || strings.HasPrefix(grid.Source, jsonschema.CompilerSourcePrefix)))
}

// dataMarkPatterns draw bars whose ends are values on a scale: their boxes are
// never rounded.
var dataMarkPatterns = map[string]bool{
	patternSourcePrefix + "waterfall-bridge":             true,
	patternSourcePrefix + "horizontal-bar-with-callouts": true,
	patternSourcePrefix + "progress-list":                true,
}

// applyGridCorners rewrites an engine grid's boxes to the template's corners.
func applyGridCorners(grid *jsonschema.ShapeGridInput, out *ShapeGridResult, diagCtx *GridDiagramContext) {
	if diagCtx == nil || diagCtx.Corners.Rounded && dataMarkPatterns[grid.Source] {
		return
	}
	pptx.ApplyCornerStyle(out.Shapes, diagCtx.Corners.Rounded, diagCtx.Corners.RadiusEMU)
}

// cornerOverlayShapes gives an overlay's badge and callout boxes the
// template's corners: the author places them, the engine picks their geometry.
func cornerOverlayShapes(shapes [][]byte, diagCtx *GridDiagramContext) {
	if diagCtx != nil {
		pptx.ApplyCornerStyle(shapes, diagCtx.Corners.Rounded, diagCtx.Corners.RadiusEMU)
	}
}

// roundAuthoredCorners keeps an authored grid's geometry, with one reading for
// a rounded template: a roundRect that names no adj takes the template's
// radius instead of the square default.
func roundAuthoredCorners(result *shapegrid.ResolveResult, diagCtx *GridDiagramContext) {
	if diagCtx == nil || !diagCtx.Corners.Rounded {
		return
	}
	for i := range result.Cells {
		cell := &result.Cells[i]
		spec := cell.ShapeSpec
		if spec == nil || spec.Geometry != string(pptx.GeomRoundRect) {
			continue
		}
		if _, ok := spec.Adjustments["adj"]; ok {
			continue
		}
		rounded := *spec
		rounded.Adjustments = maps.Clone(spec.Adjustments)
		if rounded.Adjustments == nil {
			rounded.Adjustments = map[string]int64{}
		}
		rounded.Adjustments["adj"] = pptx.CornerAdj(diagCtx.Corners.RadiusEMU, cell.Bounds.CX, cell.Bounds.CY)
		cell.ShapeSpec = &rounded
	}
}
