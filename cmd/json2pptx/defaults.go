package main

import (
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// applyDefaults shallow-applies deck-level defaults onto every matching block
// in the presentation. Must be called after JSON unmarshal but before struct
// validation or conversion. Swap-only semantics: an inline field always wins;
// a missing field is filled from the default.
func applyDefaults(input *PresentationInput) {
	if input == nil {
		return
	}
	applyTypeScaleDefaults(input)
	liftPatternSources(input)
	applyDeckSourceDefault(input)
	routeImageHeroFields(input)
	if effectiveDesignMode(input) == designModeFree {
		for i := range input.Slides {
			keepAuthoredTextSizes(input.Slides[i].ShapeGrid)
		}
	}
	if input.Defaults == nil {
		return
	}
	d := input.Defaults
	for i := range input.Slides {
		s := &input.Slides[i]
		// Content-level tables (e.g., type:"table" with table_value).
		for j := range s.Content {
			c := &s.Content[j]
			if c.Type == "table" && c.TableValue != nil && d.TableStyle != nil {
				applyTableStyleDefaults(c.TableValue, d.TableStyle)
			}
		}
		// Shape grid: tables embedded in cells, and shape defaults.
		if s.ShapeGrid != nil {
			applyShapeGridDefaults(s.ShapeGrid, d)
		}
	}
}

// Type scale is a deck policy, not part of the optional table/cell-style
// defaults block. Propagate it before pattern expansion so rendering, preview
// and preflight all resolve the same policy; an explicit pattern override wins.
func applyTypeScaleDefaults(input *PresentationInput) {
	if input.TypeScale == "" {
		return
	}
	for i := range input.Slides {
		slide := &input.Slides[i]
		if slide.Pattern != nil {
			slide.Pattern.DefaultTypeScale = input.TypeScale
		}
		if slide.Compose != nil {
			applyComposeTypeScale(slide.Compose, input.TypeScale)
		}
		applyGridTypeScale(slide.ShapeGrid, input.TypeScale)
	}
}

// keepAuthoredTextSizes exempts a free-mode deck's own shape grids from the
// type-scale snap: design_mode "free" is the author's statement that raw sizes
// are deliberate. Grids a pattern expands into are built later and still snap.
func keepAuthoredTextSizes(grid *jsonschema.ShapeGridInput) {
	if grid == nil {
		return
	}
	grid.KeepTextSizes = true
	for i := range grid.Rows {
		for _, cell := range grid.Rows[i].Cells {
			if cell != nil {
				keepAuthoredTextSizes(cell.Grid)
			}
		}
	}
}

func applyComposeTypeScale(compose *ComposeInput, mode string) {
	compose.TypeScale = mode
	for i := range compose.Segments {
		segment := &compose.Segments[i]
		segment.Pattern.DefaultTypeScale = mode
		if segment.Compose != nil {
			applyComposeTypeScale(segment.Compose, mode)
		}
	}
}

func applyGridTypeScale(grid *jsonschema.ShapeGridInput, mode string) {
	if grid == nil {
		return
	}
	if grid.TypeScale == "" {
		grid.TypeScale = mode
	}
	for i := range grid.Rows {
		for _, cell := range grid.Rows[i].Cells {
			if cell != nil && cell.Grid != nil {
				applyGridTypeScale(cell.Grid, grid.TypeScale)
			}
		}
	}
}

// applyTableStyleDefaults shallow-merges default table style fields onto a table.
func applyTableStyleDefaults(t *jsonschema.TableInput, def *TableStyleInput) {
	if t.Style == nil {
		// No inline style at all — adopt the full default.
		t.Style = &jsonschema.TableStyleInput{
			HeaderBackground:             def.HeaderBackground,
			Borders:                      def.Borders,
			Striped:                      def.Striped,
			UseTableStyle:                def.UseTableStyle,
			StyleID:                      def.StyleID,
			StyleIDFromDefaults:          def.StyleID != "",
			HeaderBackgroundFromDefaults: def.HeaderBackground != nil,
			HighlightColumn:              def.HighlightColumn,
			TotalsRow:                    def.TotalsRow,
			ColumnTypes:                  def.ColumnTypes,
		}
		return
	}
	// Swap-only: each zero-value field is filled from the default.
	if t.Style.HeaderBackground == nil && def.HeaderBackground != nil {
		t.Style.HeaderBackground = def.HeaderBackground
		t.Style.HeaderBackgroundFromDefaults = true
	}
	if t.Style.Borders == "" && def.Borders != "" {
		t.Style.Borders = def.Borders
	}
	if t.Style.Striped == nil && def.Striped != nil {
		t.Style.Striped = def.Striped
	}
	if !t.Style.UseTableStyle && def.UseTableStyle {
		t.Style.UseTableStyle = def.UseTableStyle
	}
	if t.Style.StyleID == "" && def.StyleID != "" {
		t.Style.StyleID = def.StyleID
		t.Style.StyleIDFromDefaults = true
	}
	if t.Style.HighlightColumn == 0 && def.HighlightColumn != 0 {
		t.Style.HighlightColumn = def.HighlightColumn
	}
	if !t.Style.TotalsRow && def.TotalsRow {
		t.Style.TotalsRow = def.TotalsRow
	}
	if len(t.Style.ColumnTypes) == 0 && len(def.ColumnTypes) > 0 {
		t.Style.ColumnTypes = def.ColumnTypes
	}
}

// applyShapeGridDefaults walks a shape grid and applies table_style and
// cell_style defaults to embedded tables and shape cells respectively.
func applyShapeGridDefaults(sg *jsonschema.ShapeGridInput, d *DefaultsInput) {
	for ri := range sg.Rows {
		for ci := range sg.Rows[ri].Cells {
			cell := sg.Rows[ri].Cells[ci]
			if cell == nil {
				continue
			}
			// Tables embedded in grid cells.
			if cell.Table != nil && d.TableStyle != nil {
				applyTableStyleDefaults(cell.Table, d.TableStyle)
			}
			// Shape defaults for grid cells.
			if cell.Shape != nil && d.CellStyle != nil {
				applyCellStyleDefaults(cell.Shape, d.CellStyle)
			}
			// A nested sub-grid is still a shape_grid: its shapes and tables
			// are grid cells too (go-slide-creator-s1uvj.14).
			if cell.Grid != nil {
				applyShapeGridDefaults(cell.Grid, d)
			}
		}
	}
}

// applyCellStyleDefaults shallow-merges default shape properties onto a cell's shape.
func applyCellStyleDefaults(shape *jsonschema.ShapeSpecInput, def *jsonschema.ShapeSpecInput) {
	if shape.Geometry == "" && def.Geometry != "" {
		shape.Geometry = def.Geometry
	}
	if len(shape.Fill) == 0 && len(def.Fill) > 0 {
		shape.Fill = def.Fill
	}
	if len(shape.Line) == 0 && len(def.Line) > 0 {
		shape.Line = def.Line
	}
	if len(shape.Text) == 0 && len(def.Text) > 0 {
		shape.Text = def.Text
	}
	if shape.Rotation == 0 && def.Rotation != 0 {
		shape.Rotation = def.Rotation
	}
	if shape.Adjustments == nil && def.Adjustments != nil {
		shape.Adjustments = def.Adjustments
	}
	if !shape.FlipH && def.FlipH {
		shape.FlipH = true
	}
	if shape.Icon == nil && def.Icon != nil {
		shape.Icon = def.Icon
	}
}

// liftPatternSources moves the values.source of chart-insights-split and
// stat-hero (at slide level or inside a compose envelope) into the slide's
// source, so every source on a generated deck renders once, in the chrome
// frame's 9pt source zone above the footer, and the pattern centres in the
// space left above it (go-slide-creator-cuszt). It runs with the other input
// normalisations so preflight, fit findings, preview and generation all see
// the same slide. Idempotent: a lifted pattern no longer carries a source.
func liftPatternSources(input *PresentationInput) {
	for i := range input.Slides {
		slide := &input.Slides[i]
		if slide.Pattern != nil {
			slide.Source = liftOnePatternSource(slide.Source, slide.Pattern)
		}
		if slide.Compose != nil {
			slide.Source = liftComposeSources(slide.Source, slide.Compose)
		}
	}
}

func liftComposeSources(source string, compose *ComposeInput) string {
	for i := range compose.Segments {
		segment := &compose.Segments[i]
		if segment.HasPattern() {
			source = liftOnePatternSource(source, &segment.Pattern)
		}
		if segment.Compose != nil {
			source = liftComposeSources(source, segment.Compose)
		}
	}
	return source
}

func liftOnePatternSource(source string, p *PatternInput) string {
	lifted, values, ok := patterns.LiftPatternSource(p.Name, p.Values)
	if !ok {
		return source
	}
	p.Values = values
	return patterns.MergeSourceNotes(source, lifted)
}
