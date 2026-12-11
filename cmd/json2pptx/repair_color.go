package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
)

// applyReplaceColor replaces occurrences of a specific color in shape_grid
// fills or authored text colors. The default target remains fill for existing
// repair directives; contrast findings explicitly target text.
// Accepts params from contrast_autofixed findings (original_color/replacement_color)
// or the canonical form (from/to).
func applyReplaceColor(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	from := stringParam(params, "from", "")
	to := stringParam(params, "to", "")

	// Also accept the names emitted by contrast_autofixed findings.
	if from == "" {
		from = stringParam(params, "original_color", "")
	}
	if to == "" {
		to = stringParam(params, "replacement_color", "")
	}
	if to == "" {
		to = stringParam(params, "predicted_replacement", "")
	}
	target := stringParam(params, "target", "fill")

	if from == "" || to == "" {
		return appliedFix{Kind: "replace_color", Applied: false, Message: "from/to (or original_color/replacement_color) parameters are required"}
	}

	slide := &input.Slides[slideIdx]
	if slide.ShapeGrid == nil {
		return appliedFix{Kind: "replace_color", Applied: false, Message: "slide has no shape_grid"}
	}

	if target != "fill" && target != "text" {
		return appliedFix{Kind: "replace_color", Applied: false, Message: "target must be fill or text"}
	}
	grid := slide.ShapeGrid
	path := stringParam(params, "path", "")
	if path != "" {
		pathSlide, row, cell, ok := slidepath.ParseGridCell(path)
		if !ok || pathSlide != slideIdx || row < 0 || row >= len(grid.Rows) || cell < 0 || cell >= len(grid.Rows[row].Cells) {
			return appliedFix{Kind: "replace_color", Applied: false, Message: fmt.Sprintf("invalid shape_grid cell path %q", path)}
		}
		selected := grid.Rows[row].Cells[cell]
		if selected == nil || selected.Shape == nil {
			return appliedFix{Kind: "replace_color", Applied: false, Message: fmt.Sprintf("no shape at %q", path)}
		}
		modified := replaceShapeColor(selected.Shape, from, to, target)
		if modified {
			return appliedFix{Kind: "replace_color", Applied: true}
		}
		return appliedFix{Kind: "replace_color", Applied: false, Message: fmt.Sprintf("color %q not found in shape_grid %s at %q", from, target, path)}
	}
	modified := replaceColorInShapeGrid(grid, from, to, target)
	if modified {
		return appliedFix{Kind: "replace_color", Applied: true}
	}
	return appliedFix{Kind: "replace_color", Applied: false, Message: fmt.Sprintf("color %q not found in shape_grid %s", from, target)}
}

// applyUseSemanticColor replaces a hex fill at a specific path with a semantic
// scheme color name (e.g. "accent1", "dk1").
func applyUseSemanticColor(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	path := stringParam(params, "path", "")
	value := stringParam(params, "value", "")

	if value == "" {
		return appliedFix{Kind: "use_semantic_color", Applied: false, Message: "value parameter is required (scheme color name, e.g. accent1)"}
	}

	slide := &input.Slides[slideIdx]
	if slide.ShapeGrid == nil {
		return appliedFix{Kind: "use_semantic_color", Applied: false, Message: "slide has no shape_grid"}
	}

	// If a path is provided, try to resolve it to a specific cell fill.
	if path != "" {
		if setFillAtPath(slide.ShapeGrid, slideIdx, path, value) {
			return appliedFix{Kind: "use_semantic_color", Applied: true}
		}
		return appliedFix{Kind: "use_semantic_color", Applied: false, Message: fmt.Sprintf("path %q not found or not a fill field", path)}
	}

	// Without a path, replace all hex fills on the slide with the semantic color.
	modified := replaceAllHexFills(slide.ShapeGrid, value)
	if modified {
		return appliedFix{Kind: "use_semantic_color", Applied: true}
	}
	return appliedFix{Kind: "use_semantic_color", Applied: false, Message: "no hex fills found in shape_grid"}
}

// replaceColorInShapeGrid walks all cells and rewrites the requested surface.
func replaceColorInShapeGrid(grid *ShapeGridInput, from, to, target string) bool {
	modified := false
	for ri := range grid.Rows {
		for ci := range grid.Rows[ri].Cells {
			cell := grid.Rows[ri].Cells[ci]
			if cell == nil || cell.Shape == nil {
				continue
			}
			if replaceShapeColor(cell.Shape, from, to, target) {
				modified = true
			}
		}
	}
	return modified
}

func replaceShapeColor(shape *ShapeSpecInput, from, to, target string) bool {
	if target == "text" {
		return replaceShapeTextColor(shape, from, to)
	}
	return replaceFillColor(shape, normalizeColor(from), to)
}

// replaceShapeTextColor preserves every text field except matching authored
// color values. Both single-object and individually styled paragraph forms
// are supported; string shorthand has no authored color to replace.
func replaceShapeTextColor(shape *ShapeSpecInput, from, to string) bool {
	if len(shape.Text) == 0 {
		return false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(shape.Text, &obj); err != nil || obj == nil {
		return false
	}
	changed := false
	var paragraphs []map[string]json.RawMessage
	if err := json.Unmarshal(obj["paragraphs"], &paragraphs); err == nil && len(paragraphs) > 0 {
		for _, paragraph := range paragraphs {
			if replaceRawColor(paragraph, "color", from, to) {
				changed = true
			}
		}
		if changed {
			obj["paragraphs"], _ = json.Marshal(paragraphs)
		}
	} else {
		changed = replaceRawColor(obj, "color", from, to)
	}
	if changed {
		shape.Text, _ = json.Marshal(obj)
	}
	return changed
}

func replaceRawColor(obj map[string]json.RawMessage, key, from, to string) bool {
	var current string
	if err := json.Unmarshal(obj[key], &current); err != nil || normalizeColor(current) != normalizeColor(from) {
		return false
	}
	obj[key], _ = json.Marshal(to)
	return true
}

// replaceFillColor replaces a fill color on a shape spec if it matches fromNorm.
func replaceFillColor(shape *ShapeSpecInput, fromNorm, to string) bool {
	if len(shape.Fill) == 0 {
		return false
	}

	// Try string form.
	var s string
	if err := json.Unmarshal(shape.Fill, &s); err == nil {
		if normalizeColor(s) == fromNorm {
			newFill, _ := json.Marshal(to)
			shape.Fill = newFill
			return true
		}
		return false
	}

	// Try object form.
	var obj ShapeFillInput
	if err := json.Unmarshal(shape.Fill, &obj); err == nil {
		if normalizeColor(obj.Color) == fromNorm {
			obj.Color = to
			newFill, _ := json.Marshal(obj)
			shape.Fill = newFill
			return true
		}
	}
	return false
}

// setFillAtPath sets the fill color at a specific path like
// "/slides/N/shape_grid/rows/R/cells/C/shape/fill".
func setFillAtPath(grid *ShapeGridInput, slideIdx int, path, value string) bool {
	pathSlideIdx, rowIdx, cellIdx, ok := slidepath.ParseGridCell(path)
	if !ok {
		return false
	}
	// Verify the slide index matches.
	if pathSlideIdx != slideIdx {
		return false
	}
	if rowIdx < 0 || rowIdx >= len(grid.Rows) {
		return false
	}
	if cellIdx < 0 || cellIdx >= len(grid.Rows[rowIdx].Cells) {
		return false
	}
	cell := grid.Rows[rowIdx].Cells[cellIdx]
	if cell == nil || cell.Shape == nil {
		return false
	}
	newFill, _ := json.Marshal(value)
	cell.Shape.Fill = newFill
	return true
}

// replaceAllHexFills replaces all hex fill colors in a shape grid with a semantic color.
func replaceAllHexFills(grid *ShapeGridInput, semanticColor string) bool {
	modified := false
	for ri := range grid.Rows {
		for ci := range grid.Rows[ri].Cells {
			cell := grid.Rows[ri].Cells[ci]
			if cell == nil || cell.Shape == nil || len(cell.Shape.Fill) == 0 {
				continue
			}
			// Check string form.
			var s string
			if err := json.Unmarshal(cell.Shape.Fill, &s); err == nil {
				if types.IsHexColor(s) {
					newFill, _ := json.Marshal(semanticColor)
					cell.Shape.Fill = newFill
					modified = true
				}
				continue
			}
			// Check object form.
			var obj ShapeFillInput
			if err := json.Unmarshal(cell.Shape.Fill, &obj); err == nil {
				if types.IsHexColor(obj.Color) {
					obj.Color = semanticColor
					newFill, _ := json.Marshal(obj)
					cell.Shape.Fill = newFill
					modified = true
				}
			}
		}
	}
	return modified
}

// normalizeColor normalizes a color string for comparison by lowercasing and
// stripping leading "#".
func normalizeColor(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	c = strings.TrimPrefix(c, "#")
	return c
}
