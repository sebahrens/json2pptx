package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// applySplitAtRow wraps the target slide in a split_slide envelope, delegating
// to the existing split_slide machinery.
// When params["path"] is set, the specific content-level table is targeted.
func applySplitAtRow(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	slide := input.Slides[slideIdx]
	targetPath := stringParam(params, "path", "")

	// Check that the slide has a table — use path to disambiguate if given.
	tableIdx := -1
	if targetPath != "" {
		for i := range slide.Content {
			if slide.Content[i].Type == "table" && contentMatchesPath(slideIdx, i, slide.Content[i].PlaceholderID, targetPath) {
				tableIdx = i
				break
			}
		}
	} else {
		tableIdx, _ = findTableContent(slide.Content)
	}
	if tableIdx < 0 {
		return appliedFix{Kind: "split_at_row", Applied: false, Message: "slide has no table content to split"}
	}

	groupSize := intParam(params, "row")
	if groupSize <= 0 {
		groupSize = intParam(params, "group_size")
	}
	if groupSize <= 0 {
		// table_rows_truncated names the page size split_at_row / visible_rows.
		groupSize = intParam(params, "split_at_row")
	}
	if groupSize <= 0 {
		groupSize = intParam(params, "visible_rows")
	}
	if groupSize <= 0 {
		return appliedFix{Kind: "split_at_row", Applied: false, Message: "row (rows per page) parameter is required and must be > 0"}
	}

	titleSuffix := stringParam(params, "title_suffix", " ({page}/{total})")
	repeatHeaders := boolParam(params, "repeat_headers", true)

	splitInput := SplitSlideInput{
		Type: "split_slide",
		Base: slide,
		Split: SplitConfig{
			By:            "table.rows",
			GroupSize:     groupSize,
			TitleSuffix:   titleSuffix,
			RepeatHeaders: repeatHeaders,
		},
	}

	expanded, err := expandSplitSlideAtTable(splitInput, tableIdx)
	if err != nil {
		return appliedFix{Kind: "split_at_row", Applied: false, Message: fmt.Sprintf("split failed: %v", err)}
	}

	// Replace the original slide with the expanded slides.
	newSlides := make([]SlideInput, 0, len(input.Slides)-1+len(expanded))
	newSlides = append(newSlides, input.Slides[:slideIdx]...)
	newSlides = append(newSlides, expanded...)
	newSlides = append(newSlides, input.Slides[slideIdx+1:]...)
	input.Slides = newSlides

	return appliedFix{
		Kind:    "split_at_row",
		Applied: true,
		Message: fmt.Sprintf("split into %d slides with %d rows each", len(expanded), groupSize),
	}
}

// applySplitPattern splits a pattern/shape_grid slide into two slides by
// dividing the grid rows so that roughly "first" cells end up on slide 1
// and "second" cells on slide 2. The second slide gets a title suffix.
func applySplitPattern(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	slide := input.Slides[slideIdx]
	grid := slide.ShapeGrid
	if (grid == nil || len(grid.Rows) == 0) && slide.Pattern != nil {
		if slide.Pattern.Name == "prose-2col" {
			return splitProseColumns(input, slideIdx, params)
		}
		if stringParam(params, "path", "") == "" {
			// Findings on a pattern slide describe the problem (12 filled
			// slots, recommended max 9), not the field to split, so every
			// auto_repair directive refused with "slide has no shape_grid"
			// and the loop stalled at zero repairs (go-slide-creator-wmfo).
			// Infer the repeated field: the values array the pattern renders
			// one cell per.
			if key := longestPatternValuesArray(slide.Pattern); key != "" {
				next := make(map[string]any, len(params)+1)
				for k, v := range params {
					next[k] = v
				}
				next["path"] = key
				params = next
			}
		}
		if stringParam(params, "path", "") != "" {
			return splitPatternValues(input, slideIdx, params)
		}
	}
	if grid == nil || len(grid.Rows) == 0 {
		return appliedFix{Kind: "split_pattern", Applied: false, Message: "slide has no shape_grid to split (pass path to split a pattern.values array)"}
	}

	firstN := intParam(params, "first")
	if firstN <= 0 {
		// Default: split evenly by total filled cells.
		total := countFilledCells(grid)
		firstN = (total + 1) / 2
	}
	titlePart2 := stringParam(params, "title_part_2", "(continued)")

	// Walk rows, accumulating cells until we reach the split point.
	splitRow := findSplitRow(grid, firstN)
	if len(grid.Rows) == 1 {
		// One row cannot divide between rows: its cells divide between the
		// slides instead (go-slide-creator-vbs4p).
		return splitSingleRowGrid(input, slideIdx, firstN, titlePart2)
	}
	if splitRow <= 0 || splitRow >= len(grid.Rows) {
		return appliedFix{Kind: "split_pattern", Applied: false, Message: "cannot determine a valid row split point"}
	}

	// Build two slides from the original.
	slide1 := cloneSlideForSplit(slide, grid.Rows[:splitRow], grid)
	slide2 := cloneSlideForSplit(slide, grid.Rows[splitRow:], grid)

	// Apply title suffix to slide 2.
	appendTitleSuffix(slide2.Content, " "+titlePart2)

	// Only first slide gets speaker notes and source.
	slide2.SpeakerNotes = ""
	slide2.Source = ""

	// Clear the pattern field on both — the grid is already expanded.
	slide1.Pattern = nil
	slide2.Pattern = nil

	// Replace original slide with the two new slides.
	newSlides := make([]SlideInput, 0, len(input.Slides)+1)
	newSlides = append(newSlides, input.Slides[:slideIdx]...)
	newSlides = append(newSlides, slide1, slide2)
	newSlides = append(newSlides, input.Slides[slideIdx+1:]...)
	input.Slides = newSlides

	cells1 := countFilledCells(slide1.ShapeGrid)
	cells2 := countFilledCells(slide2.ShapeGrid)
	return appliedFix{
		Kind:    "split_pattern",
		Applied: true,
		Message: fmt.Sprintf("split into 2 slides (%d + %d cells)", cells1, cells2),
	}
}

// splitSingleRowGrid splits a one-row grid (a strip of panels or cards) across
// two slides by cells: the first firstN cells stay, the rest continue on the
// next slide with the title suffixed. Each half is a row of its own cells, so
// its columns follow the cell count. A grid whose cells span columns, or whose
// columns are not a plain count or one width per cell, has no cell boundary to
// split at and is left as it is.
func splitSingleRowGrid(input *PresentationInput, slideIdx, firstN int, titlePart2 string) appliedFix {
	refuse := func(msg string) appliedFix {
		return appliedFix{Kind: "split_pattern", Applied: false, Message: msg}
	}
	slide := input.Slides[slideIdx]
	grid := slide.ShapeGrid
	cells := grid.Rows[0].Cells
	if len(cells) < 2 {
		return refuse("a one-row grid with a single cell has nothing to move to a second slide")
	}
	for _, c := range cells {
		if c != nil && (c.ColSpan > 1 || c.RowSpan > 1) {
			return refuse("a one-row grid with spanning cells cannot be split between cells")
		}
	}
	firstN = min(max(firstN, 1), len(cells)-1)
	var widths []float64
	if len(grid.Columns) > 0 {
		var n int
		if err := json.Unmarshal(grid.Columns, &n); err != nil {
			if err := json.Unmarshal(grid.Columns, &widths); err != nil || len(widths) != len(cells) {
				return refuse("the grid's columns are neither a count nor one width per cell")
			}
		} else if n != len(cells) {
			return refuse("the grid's column count differs from its cell count")
		}
	}
	half := func(from, to int) SlideInput {
		row := grid.Rows[0]
		row.Cells = append([]*GridCellInput(nil), cells[from:to]...)
		out := cloneSlideForSplit(slide, []GridRowInput{row}, grid)
		if widths != nil {
			out.ShapeGrid.Columns, _ = json.Marshal(widths[from:to])
		} else {
			out.ShapeGrid.Columns, _ = json.Marshal(to - from)
		}
		return out
	}
	slide1, slide2 := half(0, firstN), half(firstN, len(cells))
	appendTitleSuffix(slide2.Content, " "+titlePart2)
	slide2.SpeakerNotes = ""
	slide2.Source = ""
	newSlides := make([]SlideInput, 0, len(input.Slides)+1)
	newSlides = append(newSlides, input.Slides[:slideIdx]...)
	newSlides = append(newSlides, slide1, slide2)
	newSlides = append(newSlides, input.Slides[slideIdx+1:]...)
	input.Slides = newSlides
	return appliedFix{Kind: "split_pattern", Applied: true, Message: fmt.Sprintf("split into 2 slides (%d + %d cells)", firstN, len(cells)-firstN)}
}

// longestPatternValuesArray returns the key of the array field in a pattern's
// values that carries the most items — the repeated field a pattern renders one
// cell per, and so the one a split divides. Returns "" when no field holds at
// least two items, or when two fields tie (splitting the wrong one would
// silently restructure the slide).
func longestPatternValuesArray(pattern *PatternInput) string {
	if pattern == nil || len(pattern.Values) == 0 {
		return ""
	}
	var values map[string]any
	if err := json.Unmarshal(pattern.Values, &values); err != nil {
		return ""
	}
	if pattern.Name == "raci-matrix" {
		// The activities are the rows a split divides; the roles are the
		// columns every page keeps, and halving them leaves scores that no
		// longer match the roles. A split never divides roles.
		if a, ok := values["activities"].([]any); ok && len(a) >= 2 {
			return "activities"
		}
		return ""
	}
	best, bestLen, tied := "", 1, false
	for key, raw := range values {
		arr, ok := raw.([]any)
		if !ok || len(arr) < 2 {
			continue
		}
		switch {
		case len(arr) > bestLen:
			best, bestLen, tied = key, len(arr), false
		case len(arr) == bestLen && key != best:
			tied = true
		}
	}
	if tied {
		// A roadmap's phases are the columns; its parallel tracks run
		// alongside every phase. On a tie the phases are the array to divide
		// (splitPatternValues divides the tracks at the same index).
		if pattern.Name == "phase-roadmap" {
			if a, ok := values["phases"].([]any); ok && len(a) == bestLen {
				return "phases"
			}
		}
		return ""
	}
	return best
}

// headerFitRefusal reports a refusal that no split can clear: a responsibility
// matrix whose role header does not fit its column. Every page keeps all the
// roles, so a page of fewer activities has the same column widths and the true
// error (the role and the length that fits) must reach the author instead of
// the split's own validation failure.
func headerFitRefusal(pattern *PatternInput, loss *patterns.ValidationError) bool {
	return pattern != nil && pattern.Name == "raci-matrix" && loss != nil && strings.Contains(loss.Path, "values.roles")
}

// withValue is a copy of values with key set to v.
func withValue(values map[string]any, key string, v any) map[string]any {
	out := make(map[string]any, len(values))
	for k, x := range values {
		out[k] = x
	}
	out[key] = v
	return out
}

// splitRoadmapTracks divides a phase-roadmap's parallel_tracks at the index
// its phases are divided at when both arrays have the same length, so each
// slide's tracks match its own phases. Tracks of any other length run across
// every phase and stay on both slides. ok is false for another pattern.
func splitRoadmapTracks(pattern *PatternInput, valuesMap map[string]any, path string, phases, firstN int) (first, second []any, ok bool) {
	if pattern == nil || pattern.Name != "phase-roadmap" || path != "phases" {
		return nil, nil, false
	}
	tracks, isArr := valuesMap["parallel_tracks"].([]any)
	if !isArr || len(tracks) != phases || firstN <= 0 || firstN >= len(tracks) {
		return nil, nil, false
	}
	return tracks[:firstN], tracks[firstN:], true
}

// splitPatternValues splits a pattern slide into two by dividing the array at
// pattern.values[path]: slide 1 keeps the first `first` items (default: half),
// slide 2 — a copy of the slide with the title suffixed — carries the rest. No
// item is dropped, so it is the fact-preserving alternative to reduce_items /
// resize_list.
func splitPatternValues(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	slide := input.Slides[slideIdx]
	path := stringParam(params, "path", "")
	var valuesMap map[string]any
	if err := json.Unmarshal(slide.Pattern.Values, &valuesMap); err != nil {
		return appliedFix{Kind: "split_pattern", Applied: false, Message: fmt.Sprintf("failed to parse pattern values: %v", err)}
	}
	arr, ok := valuesMap[path].([]any)
	if !ok {
		return appliedFix{Kind: "split_pattern", Applied: false, Message: fmt.Sprintf("field %q is not an array", path)}
	}
	if linkedByParent(arr) {
		// A tree's nodes name their parents: a cut at an index leaves nodes
		// whose parent is on the other slide, and the pattern then refuses
		// each half with "must reference an earlier parent"
		// (go-slide-creator-vdjlx).
		return appliedFix{
			Kind:    "split_pattern",
			Applied: false,
			Code:    "semantic_review_required",
			Message: fmt.Sprintf("%q is a tree (its items name their parents): splitting it at an index would separate nodes from their parents; shorten the branch labels or drop a level so the tree fits one slide, or make two trees on two slides", path),
		}
	}
	firstN := intParam(params, "first")
	if firstN <= 0 {
		firstN = (len(arr) + 1) / 2
	}
	if len(arr) < 2 || firstN >= len(arr) {
		return appliedFix{Kind: "split_pattern", Applied: false, Message: fmt.Sprintf("%q has %d items; nothing to move to a second slide", path, len(arr))}
	}
	if minN := patternArrayMinItems(slide.Pattern.Name, path); firstN < minN || len(arr)-firstN < minN {
		return appliedFix{
			Kind:    "split_pattern",
			Applied: false,
			Code:    "semantic_review_required",
			Message: fmt.Sprintf("splitting %q at %d leaves values this pattern rejects: it needs at least %d items on each slide — split at a different point, or move items to a new slide yourself", path, firstN, minN),
		}
	}
	titlePart2 := stringParam(params, "title_part_2", "(continued)")

	values1, values2 := valuesMap, valuesMap
	if t1, t2, ok := splitRoadmapTracks(slide.Pattern, valuesMap, path, len(arr), firstN); ok {
		values1, values2 = withValue(valuesMap, "parallel_tracks", t1), withValue(valuesMap, "parallel_tracks", t2)
	}
	slide1, err := patternSplitHalf(&slide, values1, path, arr[:firstN])
	if err != nil {
		return appliedFix{Kind: "split_pattern", Applied: false, Message: fmt.Sprintf("failed to marshal values: %v", err)}
	}
	slide2, err := patternSplitHalf(&slide, values2, path, arr[firstN:])
	if err != nil {
		return appliedFix{Kind: "split_pattern", Applied: false, Message: fmt.Sprintf("failed to marshal values: %v", err)}
	}
	appendTitleSuffix(slide2.Content, " "+titlePart2)
	slide2.SpeakerNotes = ""
	slide2.Source = ""

	// Refuse rather than hand back a deck that cannot generate: each half must
	// satisfy the pattern's own contract. Values that were ALREADY invalid are
	// not this fix's doing — the pattern validator reports those — so the guard
	// only applies when the original expands cleanly.
	originalValid := validatePatternHalf(&slide, slideIdx) == nil
	for i, half := range []SlideInput{slide1, slide2} {
		if !originalValid {
			break
		}
		if err := validatePatternHalf(&half, slideIdx+i); err != nil {
			return appliedFix{
				Kind:    "split_pattern",
				Applied: false,
				Code:    "semantic_review_required",
				Message: fmt.Sprintf("splitting %q at %d leaves values this pattern rejects: %v — split at a different point, or move items to a new slide yourself", path, firstN, err),
			}
		}
	}

	newSlides := make([]SlideInput, 0, len(input.Slides)+1)
	newSlides = append(newSlides, input.Slides[:slideIdx]...)
	newSlides = append(newSlides, slide1, slide2)
	newSlides = append(newSlides, input.Slides[slideIdx+1:]...)
	input.Slides = newSlides
	return appliedFix{Kind: "split_pattern", Applied: true, Message: fmt.Sprintf("split %q into 2 slides (%d + %d items)", path, firstN, len(arr)-firstN)}
}

// linkedByParent reports whether the items of a values array name a parent
// item (a tree's nodes), so the array cannot be cut at an index.
func linkedByParent(items []any) bool {
	for _, raw := range items {
		if item, ok := raw.(map[string]any); ok {
			if parent, _ := item["parent"].(string); parent != "" {
				return true
			}
		}
	}
	return false
}

// patternArrayMinItems is the fewest items the pattern's schema allows in the
// array at values[path] (0 when the pattern or the field sets no minimum). A
// split must leave each slide at least that many: a venn of two circles cannot
// become two slides of one.
func patternArrayMinItems(name, path string) int {
	pat, ok := patterns.Default().Get(name)
	if !ok {
		return 0
	}
	raw, err := json.Marshal(pat.Schema())
	if err != nil {
		return 0
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if json.Unmarshal(raw, &schema) != nil {
		return 0
	}
	var values struct {
		Properties map[string]struct {
			MinItems int `json:"minItems"`
		} `json:"properties"`
	}
	if json.Unmarshal(schema.Properties["values"], &values) != nil {
		return 0
	}
	return values.Properties[path].MinItems
}

// splitProseColumns splits a prose-2col slide into two by reading order: the
// paragraphs of both columns in sequence are halved, and each half is dealt
// back into two columns (the pattern requires exactly two, so splitting the
// columns array itself is never legal). No paragraph is dropped or reordered;
// the second slide carries the title suffix (go-slide-creator-vbs4p).
func splitProseColumns(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	fail := func(msg string) appliedFix { return appliedFix{Kind: "split_pattern", Applied: false, Message: msg} }
	slide := input.Slides[slideIdx]
	var valuesMap struct {
		Columns []map[string]any `json:"columns"`
	}
	if err := json.Unmarshal(slide.Pattern.Values, &valuesMap); err != nil || len(valuesMap.Columns) != 2 {
		return fail("prose-2col values hold no two columns to split")
	}
	var paras []any
	for _, col := range valuesMap.Columns {
		p, _ := col["paragraphs"].([]any)
		paras = append(paras, p...)
	}
	if len(paras) < 4 {
		return fail(fmt.Sprintf("prose-2col has %d paragraphs; two slides of two columns need at least 4", len(paras)))
	}
	firstN := (len(paras) + 1) / 2
	half := func(items []any) (SlideInput, error) {
		cut := (len(items) + 1) / 2
		cols := make([]map[string]any, 2)
		for i, part := range [][]any{items[:cut], items[cut:]} {
			col := make(map[string]any, len(valuesMap.Columns[i]))
			for k, v := range valuesMap.Columns[i] {
				col[k] = v
			}
			col["paragraphs"] = part
			cols[i] = col
		}
		encoded, err := json.Marshal(map[string]any{"columns": cols})
		if err != nil {
			return SlideInput{}, err
		}
		out := slide
		pat := *slide.Pattern
		pat.Values = encoded
		out.Pattern = &pat
		out.Content = append([]ContentInput(nil), slide.Content...)
		return out, nil
	}
	slide1, err1 := half(paras[:firstN])
	slide2, err2 := half(paras[firstN:])
	if err1 != nil || err2 != nil {
		return fail("failed to marshal the split columns")
	}
	appendTitleSuffix(slide2.Content, " "+stringParam(params, "title_part_2", "(continued)"))
	slide2.SpeakerNotes, slide2.Source = "", ""
	for i, h := range []SlideInput{slide1, slide2} {
		if err := validatePatternHalf(&h, slideIdx+i); err != nil {
			return fail(fmt.Sprintf("splitting prose-2col leaves values the pattern rejects: %v", err))
		}
	}
	newSlides := make([]SlideInput, 0, len(input.Slides)+1)
	newSlides = append(newSlides, input.Slides[:slideIdx]...)
	newSlides = append(newSlides, slide1, slide2)
	newSlides = append(newSlides, input.Slides[slideIdx+1:]...)
	input.Slides = newSlides
	return appliedFix{Kind: "split_pattern", Applied: true, Message: fmt.Sprintf("split prose-2col into 2 slides (%d + %d paragraphs)", firstN, len(paras)-firstN)}
}

// patternSplitHalf builds one half of a split: the slide's pattern with the
// given items in place of the split field.
//
// Patterns that declare their own grid shape require it to match the item count
// exactly (card-grid: "cells must contain exactly 12 items (columns=4 x
// rows=3)"), so a split that moves items without resizing the grid produces a
// deck that fails to generate — which is how the first working auto_repair pass
// broke the render (go-slide-creator-wmfo).
func patternSplitHalf(slide *SlideInput, valuesMap map[string]any, path string, items []any) (SlideInput, error) {
	vals := make(map[string]any, len(valuesMap))
	for k, v := range valuesMap {
		vals[k] = v
	}
	vals[path] = items
	resizeGridDims(vals, len(items))
	encoded, err := json.Marshal(vals)
	if err != nil {
		return SlideInput{}, err
	}
	out := *slide
	pat := *slide.Pattern
	pat.Values = encoded
	out.Pattern = &pat
	out.ShapeGrid = nil
	out.Content = append([]ContentInput(nil), slide.Content...)
	return out, nil
}

// legalPatternSplit finds a split point both halves of which the pattern
// accepts, preferring the caller's own point.
//
// A pattern with a minimum item count cannot be split everywhere: exec-summary
// needs three points, so a four-point slide has no legal split at all. The
// refusal guard therefore advertises split_pattern{first: keep} only where it
// is legal; otherwise an agent following its own next_tool_call lands on
// "points must contain at least 3 items, got 1" (go-slide-creator-qtjl).
func legalPatternSplit(slide *SlideInput, slideIdx int, path string, preferred int) (int, bool) {
	if slide == nil || slide.Pattern == nil {
		return 0, false
	}
	var valuesMap map[string]any
	if json.Unmarshal(slide.Pattern.Values, &valuesMap) != nil {
		return 0, false
	}
	arr, ok := valuesMap[path].([]any)
	if !ok || len(arr) < 2 {
		return 0, false
	}
	// Values that are already invalid are not the split's doing.
	if validatePatternHalf(slide, slideIdx) != nil {
		return 0, false
	}
	legal := func(firstN int) bool {
		if firstN <= 0 || firstN >= len(arr) {
			return false
		}
		for i, items := range [][]any{arr[:firstN], arr[firstN:]} {
			half, err := patternSplitHalf(slide, valuesMap, path, items)
			if err != nil || validatePatternHalf(&half, slideIdx+i) != nil {
				return false
			}
		}
		return true
	}
	if legal(preferred) {
		return preferred, true
	}
	// Walk outwards from the middle: the most balanced legal split reads best.
	mid := len(arr) / 2
	for offset := 0; offset <= len(arr); offset++ {
		for _, candidate := range []int{mid - offset, mid + offset} {
			if candidate != preferred && legal(candidate) {
				return candidate, true
			}
		}
	}
	return 0, false
}

// resizeGridDims rewrites numeric "columns"/"rows" values so a pattern that
// declares its own grid shape still describes exactly n items. It only touches
// keys the values already carry.
func resizeGridDims(vals map[string]any, n int) {
	_, hasCols := numericValue(vals["columns"])
	_, hasRows := numericValue(vals["rows"])
	if !hasCols && !hasRows {
		return
	}
	cols, rows := balancedGridDims(n)
	if hasCols {
		vals["columns"] = cols
	}
	if hasRows {
		vals["rows"] = rows
	}
}

// balancedGridDims factors n into the most balanced columns x rows that is
// exactly n, preferring wider-than-tall (the shape that fills a widescreen
// slide). A prime count yields a single row.
func balancedGridDims(n int) (int, int) {
	if n <= 0 {
		return 1, 1
	}
	bestCols, bestRows, bestSpread := n, 1, n
	for rows := 1; rows*rows <= n; rows++ {
		if n%rows != 0 {
			continue
		}
		cols := n / rows
		if spread := cols - rows; spread >= 0 && spread < bestSpread {
			bestCols, bestRows, bestSpread = cols, rows, spread
		}
	}
	return bestCols, bestRows
}

// numericValue reads a JSON number that may have decoded as float64, int,
// int64, float32 or json.Number. It is the one any-to-number coercer.
func numericValue(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

// validatePatternHalf expands one half of a split to confirm the pattern accepts
// its values.
func validatePatternHalf(slide *SlideInput, slideIdx int) error {
	if slide.Pattern == nil {
		return nil
	}
	ctx := patterns.ExpandContext{
		SlideWidth:  validationDefaultSlideWidthEMU,
		SlideHeight: validationDefaultSlideHeightEMU,
		SlideIndex:  slideIdx,
	}
	_, _, err := expandPattern(slide.Pattern, ctx, patterns.Default())
	return err
}

// countFilledCells counts non-nil cells in a shape grid.
func countFilledCells(grid *ShapeGridInput) int {
	if grid == nil {
		return 0
	}
	n := 0
	for _, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell != nil {
				n++
			}
		}
	}
	return n
}

// findSplitRow returns the row index at which the cumulative filled cell count
// reaches or exceeds targetCells. Returns the index of the first row that
// belongs to slide 2.
func findSplitRow(grid *ShapeGridInput, targetCells int) int {
	cumulative := 0
	for ri, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell != nil {
				cumulative++
			}
		}
		if cumulative >= targetCells {
			return ri + 1
		}
	}
	return len(grid.Rows)
}

// cloneSlideForSplit creates a copy of the slide with the given grid rows.
func cloneSlideForSplit(src SlideInput, rows []GridRowInput, srcGrid *ShapeGridInput) SlideInput {
	newGrid := &ShapeGridInput{
		Bounds:  srcGrid.Bounds,
		Gap:     srcGrid.Gap,
		ColGap:  srcGrid.ColGap,
		RowGap:  srcGrid.RowGap,
		Columns: srcGrid.Columns,
		Rows:    make([]GridRowInput, len(rows)),
	}
	copy(newGrid.Rows, rows)

	// Copy content slice.
	content := make([]ContentInput, len(src.Content))
	copy(content, src.Content)

	return SlideInput{
		LayoutID:        src.LayoutID,
		SlideType:       src.SlideType,
		Eyebrow:         src.Eyebrow,
		Byline:          src.Byline,
		CoverAccent:     src.CoverAccent,
		SectionLine:     src.SectionLine,
		Background:      src.Background,
		Content:         content,
		ShapeGrid:       newGrid,
		SpeakerNotes:    src.SpeakerNotes,
		Source:          src.Source,
		Takeaway:        src.Takeaway,
		Transition:      src.Transition,
		TransitionSpeed: src.TransitionSpeed,
		Build:           src.Build,
		ContrastCheck:   src.ContrastCheck,
	}
}

// appendTitleSuffix appends a suffix to the title content item (if present).
func appendTitleSuffix(content []ContentInput, suffix string) {
	for i := range content {
		if content[i].PlaceholderID == "title" && content[i].Type == "text" && content[i].TextValue != nil {
			newVal := *content[i].TextValue + suffix
			content[i].TextValue = &newVal
			return
		}
	}
}

// applySwapPattern replaces the slide's pattern with a new one, carrying over
// values from the params. This allows the repair loop to switch e.g. card-grid
// to kpi-3up without regenerating the entire deck.
func applySwapPattern(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	to := stringParam(params, "to", "")
	if to == "" {
		return appliedFix{Kind: "swap_pattern", Applied: false, Message: "to parameter is required (target pattern name)"}
	}

	slide := &input.Slides[slideIdx]
	if slide.Pattern == nil {
		return appliedFix{Kind: "swap_pattern", Applied: false, Message: "slide has no pattern to swap"}
	}

	// Verify target pattern exists in the registry.
	reg := patterns.Default()
	if _, ok := reg.Get(to); !ok {
		msg := fmt.Sprintf("unknown target pattern %q", to)
		if suggestion, ok := reg.Suggest(to); ok {
			msg += fmt.Sprintf("; did you mean %q?", suggestion)
		}
		return appliedFix{Kind: "swap_pattern", Applied: false, Message: msg}
	}

	// Update the pattern name.
	slide.Pattern.Name = to

	// If new values are provided, replace them.
	if rawValues, ok := params["values"]; ok {
		valuesJSON, err := json.Marshal(rawValues)
		if err != nil {
			return appliedFix{Kind: "swap_pattern", Applied: false, Message: fmt.Sprintf("failed to marshal values: %v", err)}
		}
		slide.Pattern.Values = valuesJSON
	}

	// If new overrides are provided, replace them.
	if rawOverrides, ok := params["overrides"]; ok {
		overridesJSON, err := json.Marshal(rawOverrides)
		if err != nil {
			return appliedFix{Kind: "swap_pattern", Applied: false, Message: fmt.Sprintf("failed to marshal overrides: %v", err)}
		}
		slide.Pattern.Overrides = overridesJSON
	}

	// If new cell_overrides are provided, replace them.
	if rawCellOverrides, ok := params["cell_overrides"]; ok {
		coMap, ok := rawCellOverrides.(map[string]any)
		if ok {
			cellOverrides := make(map[string]json.RawMessage, len(coMap))
			for k, v := range coMap {
				data, err := json.Marshal(v)
				if err != nil {
					continue
				}
				cellOverrides[k] = data
			}
			slide.Pattern.CellOverrides = cellOverrides
		}
	}

	// Clear any pre-expanded shape_grid — the pipeline will re-expand the pattern.
	slide.ShapeGrid = nil

	return appliedFix{Kind: "swap_pattern", Applied: true, Message: fmt.Sprintf("swapped to pattern %q", to)}
}

// applyReshapeGrid changes the grid dimensions by adjusting columns and/or
// redistributing cells into new rows. This allows fixing sparse layouts by
// changing the grid shape without changing the pattern or content.
func applyReshapeGrid(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	slide := &input.Slides[slideIdx]

	// If the slide uses a pattern, modify its values to change shape.
	if slide.Pattern != nil {
		return reshapePatternValues(slide, params)
	}

	// If the slide has a raw shape_grid, reshape it directly.
	if slide.ShapeGrid != nil {
		return reshapeRawGrid(slide, params)
	}

	return appliedFix{Kind: "reshape_grid", Applied: false, Message: "slide has no shape_grid or pattern to reshape"}
}

// reshapePatternValues updates rows/columns fields in the pattern's values JSON.
func reshapePatternValues(slide *SlideInput, params map[string]any) appliedFix {
	// Parse current values as a generic map.
	var valuesMap map[string]any
	if err := json.Unmarshal(slide.Pattern.Values, &valuesMap); err != nil {
		return appliedFix{Kind: "reshape_grid", Applied: false, Message: fmt.Sprintf("failed to parse pattern values: %v", err)}
	}

	modified := false

	// Update rows if specified.
	if rows := intParam(params, "rows"); rows > 0 {
		valuesMap["rows"] = rows
		modified = true
	}

	// Update columns if specified — accept int or []int.
	if rawCols, ok := params["columns"]; ok {
		valuesMap["columns"] = rawCols
		modified = true
	}

	if !modified {
		return appliedFix{Kind: "reshape_grid", Applied: false, Message: "rows or columns parameter is required"}
	}

	newValues, err := json.Marshal(valuesMap)
	if err != nil {
		return appliedFix{Kind: "reshape_grid", Applied: false, Message: fmt.Sprintf("failed to marshal updated values: %v", err)}
	}
	slide.Pattern.Values = newValues

	// Clear pre-expanded grid so the pipeline re-expands with new dimensions.
	slide.ShapeGrid = nil

	return appliedFix{Kind: "reshape_grid", Applied: true}
}

// reshapeRawGrid redistributes cells in an existing shape_grid into new row/column layout.
func reshapeRawGrid(slide *SlideInput, params map[string]any) appliedFix {
	grid := slide.ShapeGrid
	newCols := intParam(params, "columns")
	newRows := intParam(params, "rows")

	if newCols <= 0 && newRows <= 0 {
		return appliedFix{Kind: "reshape_grid", Applied: false, Message: "rows or columns parameter is required"}
	}

	// Collect all non-nil cells from the existing grid.
	var cells []*jsonschema.GridCellInput
	for _, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell != nil {
				cells = append(cells, cell)
			}
		}
	}

	if len(cells) == 0 {
		return appliedFix{Kind: "reshape_grid", Applied: false, Message: "grid has no cells to redistribute"}
	}

	// Determine target layout.
	if newCols <= 0 {
		newCols = len(cells) // single row
		if newRows > 0 {
			newCols = (len(cells) + newRows - 1) / newRows
		}
	}
	if newRows <= 0 {
		newRows = (len(cells) + newCols - 1) / newCols
	}

	// Redistribute cells into new rows.
	newGridRows := make([]jsonschema.GridRowInput, 0, newRows)
	cellIdx := 0
	for r := 0; r < newRows && cellIdx < len(cells); r++ {
		rowCells := make([]*jsonschema.GridCellInput, newCols)
		for c := 0; c < newCols && cellIdx < len(cells); c++ {
			rowCells[c] = cells[cellIdx]
			cellIdx++
		}
		newGridRows = append(newGridRows, jsonschema.GridRowInput{Cells: rowCells})
	}

	grid.Rows = newGridRows

	// Update the columns field to reflect new column count.
	colJSON, _ := json.Marshal(newCols)
	grid.Columns = colJSON

	return appliedFix{Kind: "reshape_grid", Applied: true, Message: fmt.Sprintf("reshaped to %d columns × %d rows", newCols, len(newGridRows))}
}

// applySetPatternStyle changes the "style" field in a pattern's overrides.
// This allows switching e.g. timeline-horizontal from "dots" to "chevron"
// without regenerating the slide content.
func applySetPatternStyle(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	style := stringParam(params, "style", "")
	if style == "" {
		return appliedFix{Kind: "set_pattern_style", Applied: false, Message: "style parameter is required"}
	}

	slide := &input.Slides[slideIdx]
	if slide.Pattern == nil {
		return appliedFix{Kind: "set_pattern_style", Applied: false, Message: "slide has no pattern"}
	}

	// Parse existing overrides (may be nil/empty).
	var overridesMap map[string]any
	if len(slide.Pattern.Overrides) > 0 {
		if err := json.Unmarshal(slide.Pattern.Overrides, &overridesMap); err != nil {
			overridesMap = make(map[string]any)
		}
	} else {
		overridesMap = make(map[string]any)
	}

	overridesMap["style"] = style
	newOverrides, err := json.Marshal(overridesMap)
	if err != nil {
		return appliedFix{Kind: "set_pattern_style", Applied: false, Message: fmt.Sprintf("failed to marshal overrides: %v", err)}
	}
	slide.Pattern.Overrides = newOverrides

	// Clear pre-expanded grid so the pipeline re-expands with new style.
	slide.ShapeGrid = nil

	return appliedFix{Kind: "set_pattern_style", Applied: true, Message: fmt.Sprintf("set style to %q", style)}
}

// applySetImageWidthPct widens the picture column of an image-text-split
// slide: the executable half of EXHIBIT_TOO_SMALL (go-slide-creator-v3rqf).
func applySetImageWidthPct(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	const kind = "set_image_width_pct"
	pct, ok := numericValue(params["pct"])
	if !ok || pct < 30 || pct > 60 {
		return appliedFix{Kind: kind, Applied: false, Message: "pct must be a number from 30 to 60"}
	}
	slide := &input.Slides[slideIdx]
	if slide.Pattern == nil || slide.Pattern.Name != "image-text-split" {
		return appliedFix{Kind: kind, Applied: false, Message: "slide is not an image-text-split pattern; resize the picture cell of a raw grid through its columns instead"}
	}
	overrides := map[string]any{}
	if len(slide.Pattern.Overrides) > 0 {
		if err := json.Unmarshal(slide.Pattern.Overrides, &overrides); err != nil {
			overrides = map[string]any{}
		}
	}
	prev, _ := numericValue(overrides["image_width_pct"])
	overrides["image_width_pct"] = pct
	raw, err := json.Marshal(overrides)
	if err != nil {
		return appliedFix{Kind: kind, Applied: false, Message: fmt.Sprintf("failed to marshal overrides: %v", err)}
	}
	slide.Pattern.Overrides = raw
	slide.ShapeGrid = nil
	if prev > 0 {
		return appliedFix{Kind: kind, Applied: true, Message: fmt.Sprintf("image_width_pct %g -> %g", prev, pct)}
	}
	return appliedFix{Kind: kind, Applied: true, Message: fmt.Sprintf("image_width_pct set to %g", pct)}
}

// applySetVerticalAlign places a pattern block in its content area: the
// executable half of VERTICAL_IMBALANCE (go-slide-creator-rijnv).
func applySetVerticalAlign(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	const kind = "set_vertical_align"
	align := stringParam(params, "align", "center")
	switch align {
	case "center", "top", "bottom", "stretch":
	default:
		return appliedFix{Kind: kind, Applied: false, Message: fmt.Sprintf("align must be center, top, bottom or stretch, got %q", align)}
	}
	slide := &input.Slides[slideIdx]
	if slide.Pattern == nil {
		// A text body in a placeholder: SPARSE_PLACEHOLDER / VERTICAL_IMBALANCE
		// name the content item (params.content, or params.placeholder_id).
		if item := repairContentItem(slide, params); item != nil && align != "stretch" {
			prev := item.VerticalAlign
			item.VerticalAlign = align
			return appliedFix{Kind: kind, Applied: true, Message: fmt.Sprintf("content %q vertical_align %q -> %q", item.PlaceholderID, prev, align)}
		}
		return appliedFix{Kind: kind, Applied: false, Message: "slide has no pattern; set vertical_align on the raw shape_grid, or name a text content item (params.content or params.placeholder_id)"}
	}
	prev := slide.Pattern.VerticalAlign
	slide.Pattern.VerticalAlign = align
	// Drop the pre-expanded grid so the pipeline re-expands with the new placement.
	slide.ShapeGrid = nil
	return appliedFix{Kind: kind, Applied: true, Message: fmt.Sprintf("vertical_align %q -> %q", prev, align)}
}

// applySetMaxHeightPct caps a pattern slide's height budget so its boxes shrink
// to their content instead of stretching to fill the slide. It is the mechanical
// half of the underfill / overtall-lane findings, whose own remediation steps
// already say "set max_height_pct to ~35"; this is the executable directive
// that advice names (go-slide-creator-ui4c).
func applySetMaxHeightPct(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	const kind = "set_max_height_pct"
	pct, ok := numericValue(params["max_height_pct"])
	if !ok {
		return appliedFix{Kind: kind, Applied: false, Message: "max_height_pct parameter is required (number, 10-100)"}
	}
	if pct <= 0 || pct > 100 {
		return appliedFix{Kind: kind, Applied: false, Message: fmt.Sprintf("max_height_pct must be in (0, 100], got %g", pct)}
	}
	slide := &input.Slides[slideIdx]
	if slide.Pattern == nil {
		return appliedFix{Kind: kind, Applied: false, Message: "slide has no pattern; cap a raw shape_grid with explicit bounds or row heights instead"}
	}
	prev := slide.Pattern.MaxHeightPct
	slide.Pattern.MaxHeightPct = pct
	// Drop the pre-expanded grid so the pipeline re-expands inside the new cap.
	slide.ShapeGrid = nil
	if prev > 0 {
		return appliedFix{Kind: kind, Applied: true, Message: fmt.Sprintf("max_height_pct %g -> %g", prev, pct)}
	}
	return appliedFix{Kind: kind, Applied: true, Message: fmt.Sprintf("capped pattern height at %g%% of the content area", pct)}
}

// repairContentItem is the text content item a fix names by params.content
// (index) or params.placeholder_id; nil when it names none.
func repairContentItem(slide *SlideInput, params map[string]any) *ContentInput {
	if idx, ok := numericValue(params["content"]); ok && int(idx) >= 0 && int(idx) < len(slide.Content) {
		return &slide.Content[int(idx)]
	}
	if id := stringParam(params, "placeholder_id", ""); id != "" {
		for i := range slide.Content {
			if slide.Content[i].PlaceholderID == id {
				return &slide.Content[i]
			}
		}
	}
	return nil
}
