package fitfindings

import (
	"fmt"
	"math"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pipeline"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/textcapacity"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// GenerateFitReport walks all tables and shape-grid text cells in the
// presentation, measuring text against available cell dimensions. It returns
// findings for cells that overflow, in canonical
// (severity_desc, slide_index_asc, code_asc) order.
//
// layouts/slideWidth/slideHeight supply the resolved template geometry used to
// place shape_grid cells. They are threaded into WalkShapeGrid so the report
// resolves grids through the SAME layout and rhythm geometry generation uses.
// With neither template layouts nor a deck grid, it falls back to the legacy
// generic bounds.
func GenerateFitReport(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) []fitFinding {
	var findings []fitFinding
	rhythm := resolvedValidRhythmGrid(input, layouts, slideWidth, slideHeight)

	// Pattern slides carry no ShapeGrid until generation, so every text-capacity
	// check below used to skip the surface agents are told to author through
	// (go-slide-creator-adur). Expand once, measure the same cells generation
	// renders, and report them under /slides/N/pattern.
	input, fromPattern := ExpandPatternsForFit(input, slideWidth, slideHeight, nil, layouts...)

	for si, slide := range input.Slides {
		// Walk content-level tables.
		for ci, content := range slide.Content {
			if content.Type != "table" {
				continue
			}
			table := resolveTableFromContent(&content)
			if table == nil {
				continue
			}
			findings = append(findings,
				MeasureTable(table, slidepath.ContentIndex(si, ci), contentTablePath(&content, si, ci), tablePlaceholderBounds(content.PlaceholderID, findLayoutForSlide(&slide, layouts)))...)
		}

		// Walk shape_grid cells using the same layout-aware geometry as
		// generation so strict_fit / fit-report bounds match render.
		if slide.ShapeGrid != nil {
			cells := WalkShapeGrid(slide, si, layouts, slideWidth, slideHeight, rhythm)
			if fromPattern[si] {
				patternName := ""
				if slide.Pattern != nil {
					patternName = slide.Pattern.Name
				}
				for i := range cells {
					cells[i].Path = rerootPatternPath(cells[i].Path, fromPattern)
					cells[i].Fix = PatternCellFix(cells[i].Fix, patternName)
				}
			}
			findings = append(findings, cells...)
		}
	}

	sortLocalFitFindingsCanonical(findings)
	return findings
}

// MeasureTable measures all cells in a table and returns findings for overflow.
//
// bounds is the table's resolved frame (a grid cell or the body placeholder)
// when known. With it, each cell is wrapped at the renderer's content-aware
// column width and judged against the most lines it could get while every
// other row keeps its minimum height — table rows grow with their content, so
// an equal "row share" of the frame refused cells that render cleanly (the
// sovereign-ai risk table: "needs 4 lines, allows 3" on a table that fits,
// go-slide-creator-fabz4). Whole-table overflow is predicted separately from
// the renderer's own row plan (table_rows_truncated). Without bounds the
// legacy slide-proportion estimate applies.
//
// pathPrefix addresses the table as a whole (the content block, or a grid
// cell's table); tablePath is the JSON Pointer of the table object itself,
// under which its headers and rows resolve.
func MeasureTable(table *jsonschema.TableInput, pathPrefix, tablePath string, bounds types.BoundingBox) []fitFinding {
	if len(table.Headers) == 0 {
		return nil
	}

	numCols := len(table.Headers)
	numRows := len(table.Rows) + 1 // +1 for header

	// Compute effective font size using the same logic as generator/table.go.
	tableStyle := table.ToTableSpec().Style
	fontSize := generator.TableColumnScaledFontSize(tableStyle, generator.TableBaseFontSize(tableStyle), numCols)
	fontPt := float64(fontSize) / 100.0

	// Estimate cell width from default slide width and equal column split.
	slideWidthEMU := int64(shapegrid.DefaultSlideWidthEMU)
	// Typical table occupies ~90% of slide width (body placeholder).
	tableWidthEMU := int64(float64(slideWidthEMU) * 0.9)
	colWidthEMU := tableWidthEMU / int64(numCols)

	// Row height budget: rows grow with their content, so a cell may wrap as
	// long as the table still fits its body area. Budget each row an equal
	// share of a typical body placeholder (~60% of the slide height), never
	// less than the generator's minimum row height. (With glyph widths now
	// measured at the real point size, the old fixed one-line-per-row budget
	// flagged ordinary two-line cells as overflow.)
	const minRowHeightEMU int64 = 370840
	const defaultLineSpacing = tokens.LineHeight
	defaultRowHeightEMU := int64(float64(shapegrid.DefaultSlideHeightEMU) * 0.6 / float64(numRows))
	if defaultRowHeightEMU < minRowHeightEMU {
		defaultRowHeightEMU = minRowHeightEMU
	}
	var colWidths []int64
	if bounds.Width > 0 && bounds.Height > 0 {
		spec := table.ToTableSpec()
		colWidths = types.ResolveTableColumnWidths(spec.ColumnWidths, len(spec.Headers), bounds.Width)
		if colWidths == nil {
			colWidths = generator.TableColumnWidths(spec.Headers, spec.Rows, bounds.Width, fontSize)
		}
		// The most one row can take while the other rows stay at minimum height.
		defaultRowHeightEMU = max(bounds.Height-int64(numRows-1)*minRowHeightEMU, minRowHeightEMU)
	}
	colWidth := func(ci int) int64 {
		if ci < len(colWidths) && colWidths[ci] > 0 {
			return colWidths[ci]
		}
		return colWidthEMU
	}
	lineHeightPt := fontPt * defaultLineSpacing
	maxLines := int(float64(defaultRowHeightEMU) / (lineHeightPt * types.EMUPerPoint))
	if maxLines < 1 {
		maxLines = 1
	}

	var findings []fitFinding

	// Measure header cells.
	for hi, header := range table.Headers {
		m, err := textfit.MeasureRun(header, "Calibri", fontPt, colWidth(hi), maxLines)
		if err != nil {
			continue
		}
		if !m.Fits {
			findings = append(findings, fitFinding{
				Code:             patterns.ErrCodeFitOverflow,
				Path:             slidepath.TableHeader(tablePath, hi),
				Message:          fmt.Sprintf("header %q needs %d lines @ %.0fpt; cell allows %d", header, m.Lines, fontPt, maxLines),
				Fix:              &patterns.FixSuggestion{Kind: "reduce_text"},
				BindingDimension: "height",
				RequiredPt:       float64(m.RequiredEMU) / types.EMUPerPoint,
				AllocatedPt:      float64(defaultRowHeightEMU) / types.EMUPerPoint,
				WrapLines:        m.Lines,
				Action:           "refuse",
			})
		}
	}

	// Measure data cells.
	for ri, row := range table.Rows {
		for ci, cell := range row {
			if cell.Content == "" {
				continue
			}
			m, err := textfit.MeasureRun(cell.Content, "Calibri", fontPt, colWidth(ci), maxLines)
			if err != nil {
				continue
			}
			if !m.Fits {
				findings = append(findings, fitFinding{
					Code:             patterns.ErrCodeFitOverflow,
					Path:             slidepath.TableCell(tablePath, ri, ci),
					Message:          fmt.Sprintf("text needs %d lines @ %.0fpt; cell allows %d", m.Lines, fontPt, maxLines),
					Fix:              &patterns.FixSuggestion{Kind: "split_at_row", Params: map[string]any{"row": ri + numRows/2}},
					BindingDimension: "height",
					RequiredPt:       float64(m.RequiredEMU) / types.EMUPerPoint,
					AllocatedPt:      float64(defaultRowHeightEMU) / types.EMUPerPoint,
					WrapLines:        m.Lines,
					Action:           "refuse",
				})
			}
		}
	}

	// Density check: rows*cols vs TDR ceiling.
	totalCells := numRows * numCols
	tdrCeiling := tdrCeilingForFont(fontPt)
	if totalCells > tdrCeiling {
		findings = append(findings, fitFinding{
			Code:    patterns.ErrCodeDensityExceeded,
			Path:    pathPrefix,
			Message: fmt.Sprintf("table has %d cells (%d rows × %d cols) at %.0fpt; TDR ceiling is %d", totalCells, numRows, numCols, fontPt, tdrCeiling),
			Fix:     &patterns.FixSuggestion{Kind: "split_at_row", Params: map[string]any{"row": numRows / 2}},
			Action:  "refuse",
		})
	}

	// Schema-level density check (rows ≤ 7, cols ≤ 6 with multiline counting).
	// The action comes from what the CODE declares, not from this call site:
	// the same facts are also emitted by the validator, and hardcoding "review"
	// here put one table's density in a single response as both a warning and an
	// info (go-slide-creator-7xyy).
	for _, ve := range pipeline.DetectTableDensity(table, pathPrefix, bounds.Width) {
		findings = append(findings, fitFinding{
			Code:    ve.Code,
			Path:    ve.Path,
			Message: ve.Message,
			Fix:     ve.Fix,
			Action:  declaredFindingAction(ve.Code),
		})
	}

	return findings
}

// tdrCeilingForFont returns the maximum number of table cells that can fit
// on a standard 16:9 slide at the given font size. This is a heuristic
// based on typical slide dimensions and row heights.
func tdrCeilingForFont(fontPt float64) int {
	switch {
	case fontPt >= 18:
		return 60 // ~10 rows × 6 cols
	case fontPt >= 14:
		return 80
	case fontPt >= 12:
		return 100
	default:
		return 120 // 10pt floor
	}
}

// WalkShapeGrid resolves a shape grid against the SAME layout-aware geometry
// generation uses (patternExpansionGeometry → resolveGridBounds, via
// resolveGridForStructural) and runs textcapacity.ForResolvedGrid over the
// result, emitting fit findings for overflowing cells and row max_height
// violations. Resolving with the template's content-zone / virtual-layout
// bounds (rather than generic defaults) is what keeps strict_fit and
// fit-report cell measurements in lockstep with the rendered PPTX, including
// when a deck rhythm grid overrides the template zone
// (go-slide-creator-ur3z, go-slide-creator-vrckb). Without layouts or a deck
// grid, geometry reduces to the legacy "explicit bounds or DefaultBounds" behavior.
func WalkShapeGrid(slide SlideInput, slideIdx int, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, rhythm *resolvedGrid) []fitFinding {
	grid := slide.ShapeGrid
	if grid == nil {
		return nil
	}
	if slideWidth <= 0 {
		slideWidth = shapegrid.DefaultSlideWidthEMU
	}
	if slideHeight <= 0 {
		slideHeight = shapegrid.DefaultSlideHeightEMU
	}

	// Resolve the grid to authoritative cell bounds using generation's geometry.
	geom, _ := patternExpansionGeometry(slide, layouts, slideWidth, slideHeight, rhythm)
	result := resolveGridForStructural(grid, geom.OverrideBounds, geom.Zone, slideWidth, slideHeight)
	if result == nil {
		return nil
	}

	acc := &gridFitAccum{slideIdx: slideIdx, slideWidth: slideWidth, slideHeight: slideHeight}
	acc.walk(grid, result, slidepath.ShapeGrid(slideIdx), 0)
	// Text-capacity occupancy is meaningful for an author-sized raw grid. A
	// named pattern's cells are sized and padded by its expander; terse text in
	// a framework cell is often complete content, not a missing argument.
	// Pattern slides get the resolved-ink SLIDE_UNDERUSED/SPARSE_FILL checks
	// instead, while their overflow and readability checks above remain.
	if slide.Pattern == nil && slide.Compose == nil {
		if f := AggregateUnderfilledFinding(slideIdx, acc.underfilled, acc.measuredTextCells, acc.filledChars, acc.totalCapacity); f != nil {
			acc.findings = append(acc.findings, *f)
		}
	}
	return acc.findings
}

type gridFitAccum struct {
	slideIdx                   int
	slideWidth, slideHeight    int64
	findings                   []fitFinding
	underfilled                []UnderfilledCell
	measuredTextCells          int
	filledChars, totalCapacity int
}

func (a *gridFitAccum) walk(grid *ShapeGridInput, result *shapegrid.ResolveResult, base string, depth int) {
	for _, ro := range result.RowOverflows {
		a.findings = append(a.findings, fitFinding{
			Code:    patterns.ErrCodeFitOverflow,
			Path:    fmt.Sprintf("%s/rows/%d", base, ro.RowIndex),
			Message: fmt.Sprintf("row content ~%.0fpt exceeds max_height %.0fpt", ro.ContentPt, ro.MaxHeightPt),
			// A row is not a text target: the executable repairs are per-cell
			// (the cell findings below carry reduce_cell_text with each cell's
			// budget) or a reshape. reduce_text here named no reachable content
			// and applied nothing (go-slide-creator-9zof).
			Fix: &patterns.FixSuggestion{Kind: "increase_row_height", Params: map[string]any{
				"row":           ro.RowIndex,
				"content_pt":    math.Round(ro.ContentPt),
				"max_height_pt": math.Round(ro.MaxHeightPt),
			}},
			BindingDimension: "height",
			RequiredPt:       ro.ContentPt,
			AllocatedPt:      ro.MaxHeightPt,
			// Advisory, not blocking: this is a row-level estimate, and the
			// authoritative per-cell checks below already refuse text that is
			// clipped after autofit. Every row overflow across the bundled and
			// gallery decks is a 4-8% overshoot — blocking a deck because a row
			// wants 27pt in a 25pt slot is the kind of refusal
			// go-slide-creator-lmpu was about (surfaced once pattern slides
			// started being measured at all, go-slide-creator-adur).
			Action: "review",
		})
	}
	densities := textcapacity.ForResolvedGrid(result)
	for i, rc := range result.Cells {
		if rc.RowIdx < 0 || rc.RowIdx >= len(grid.Rows) {
			continue
		}
		cell := gridCellAtResolved(grid, rc.RowIdx, rc.ColIdx)
		pathPrefix := resolvedCellPath(base, rc)
		if cell != nil && cell.Table != nil && !rc.Layer {
			a.findings = append(a.findings, MeasureTable(cell.Table, slidepath.Join(pathPrefix, "table"), slidepath.Join(pathPrefix, "table"), types.BoundingBox{
				X: rc.CellBounds.X, Y: rc.CellBounds.Y, Width: rc.CellBounds.CX, Height: rc.CellBounds.CY,
			})...)
		}
		if i < len(densities) && (densities[i].MaxChars > 0 || densities[i].ActualChars > 0) {
			cellFindings, counted, under := cellDensityFindings(densities[i], pathPrefix)
			a.findings = append(a.findings, cellFindings...)
			if counted {
				a.measuredTextCells++
				a.filledChars += densities[i].ActualChars
				a.totalCapacity += densities[i].MaxChars
			}
			if under != nil {
				a.underfilled = append(a.underfilled, *under)
			}
		}
		if rc.Kind == shapegrid.CellKindSubGrid && cell != nil && cell.Grid != nil && depth < maxGeomNestingDepth {
			bounds := pptx.RectEmu{X: rc.Bounds.X + subGridInsetEMU, Y: rc.Bounds.Y + subGridInsetEMU, CX: rc.Bounds.CX - 2*subGridInsetEMU, CY: rc.Bounds.CY - 2*subGridInsetEMU}
			if bounds.CX <= 0 || bounds.CY <= 0 {
				bounds = rc.Bounds
			}
			if sub := resolveGridForStructural(cell.Grid, &bounds, nil, a.slideWidth, a.slideHeight, result.SubGridPeers); sub != nil {
				a.walk(cell.Grid, sub, slidepath.Join(pathPrefix, "grid"), depth+1)
			}
		}
	}
}

// cellDensityFindings classifies one cell's text density. It returns any
// immediate findings (overflow), whether the cell counts toward the slide's
// measured text capacity, and — when the cell is underfilled — the cell held
// back for the per-slide aggregate.
//
// Only overflow is reported per cell. Underfill is aggregated, because one
// finding per cell let a slide of cards accumulate 20+ review-weight findings
// (go-slide-creator-xpz8).
func cellDensityFindings(d textcapacity.Density, pathPrefix string) (findings []fitFinding, counted bool, under *UnderfilledCell) {
	if d.ActualChars == 0 || UnderfillExemptRole(d.FontPt, d.ActualChars) {
		// An empty cell has no density to judge, and a metric or label's
		// character count says nothing about whether it is "full".
		return nil, false, nil
	}
	counted = true

	textPath := slidepath.Join(pathPrefix, "shape/text")
	overflow := func(severity, action string) fitFinding {
		return fitFinding{
			Code:     patterns.ErrCodeFitOverflow,
			Path:     textPath,
			Severity: severity,
			Message: fmt.Sprintf("text needs %.0fpt of height in a cell that offers %.0fpt (%d%% at %.0fpt); even the renderer's smallest autofit shrink leaves it clipped",
				d.RequiredHeightPt, d.AvailableHeightPt, d.DensityPct, d.FontPt),
			// reduce_cell_text, not reduce_text: this text lives in a grid cell,
			// and reduce_text only edits content items — so the suggested fix
			// applied 0 of 60 times on a shape_grid deck
			// (go-slide-creator-9zof).
			Fix: &patterns.FixSuggestion{Kind: "reduce_cell_text", Params: map[string]any{
				"cell_path": pathPrefix,
				"max_chars": d.MaxChars,
			}},
			BindingDimension: "height",
			RequiredPt:       d.RequiredHeightPt,
			AllocatedPt:      d.AvailableHeightPt,
			Action:           action,
		}
	}

	switch {
	case !d.Fits:
		// Genuine overflow: the wrapped block does not fit even at the smallest
		// shrink <a:normAutofit/> applies, so text IS clipped on the rendered
		// slide.
		//
		// A height ratio over 110% used to be reported as overflow on its own,
		// which refused the project's own showcase decks: a cell PowerPoint
		// autofits from 12pt to 8.6pt renders every word, and the real defect
		// there is the 8.6pt — reported by TEXT_BELOW_READABLE_MIN, at review
		// severity, where it belongs (go-slide-creator-lmpu).
		findings = append(findings, overflow("error", "refuse"))
	case d.DensityPct < textcapacity.UnderfilledPct:
		under = &UnderfilledCell{
			path:       textPath,
			chars:      d.ActualChars,
			maxChars:   d.MaxChars,
			densityPct: d.DensityPct,
		}
	}
	return findings, counted, under
}

// UnderfilledCell is one cell held back for the per-slide cell_underfilled
// aggregate.
type UnderfilledCell struct {
	path       string
	chars      int
	maxChars   int
	densityPct int
}

// underfillSlideFillPct is the slide-level fill below which a shape grid is
// genuinely mostly empty and worth acting on. Counting sparse CELLS was the
// wrong measure: a card grid whose bodies are one deliberate sentence each has
// every cell "sparse" while the slide reads fine. Measuring the slide's total
// characters against its total capacity distinguishes a deliberately airy
// layout from one that has barely any content in it
// (go-slide-creator-xpz8).
const underfillSlideFillPct = 30

// underfillSparseSlideMinCells is the smallest number of underfilled cells that
// can make a slide "mostly empty". Below this a slide is too small for the
// measure to mean anything.
const underfillSparseSlideMinCells = 3

// UnderfillExemptRole reports whether a cell's text role makes the
// character-count capacity model meaningless. A KPI value ("$12.4M") and a
// label or chip caption ("Revenue", a chevron step name) are CORRECT when
// short — reporting them as underfilled is noise, and it was the dominant
// source of it (go-slide-creator-xpz8).
func UnderfillExemptRole(fontPt float64, chars int) bool {
	return fontPt >= 24 || chars <= 40
}

// AggregateUnderfilledFinding folds a slide's underfilled cells into a single
// finding. It is advisory (action "info") unless the grid as a whole carries
// barely any content, in which case the slide really is mostly empty.
func AggregateUnderfilledFinding(slideIdx int, cells []UnderfilledCell, measuredTextCells, filledChars, totalCapacity int) *fitFinding {
	if len(cells) == 0 {
		return nil
	}

	paths := make([]any, 0, len(cells))
	minDensity := 100
	for _, c := range cells {
		paths = append(paths, map[string]any{
			"path":        c.path,
			"chars":       c.chars,
			"density_pct": c.densityPct,
		})
		if c.densityPct < minDensity {
			minDensity = c.densityPct
		}
	}

	slideFillPct := 0
	if totalCapacity > 0 {
		slideFillPct = filledChars * 100 / totalCapacity
	}
	mostlyEmpty := len(cells) >= underfillSparseSlideMinCells &&
		totalCapacity > 0 &&
		slideFillPct < underfillSlideFillPct

	action, severity := "info", "info"
	message := fmt.Sprintf(
		"%d of %d text cells fill under %d%% of their box height (slide fill %d%%, sparsest cell %d%%) — the grid may be larger than the content needs",
		len(cells), measuredTextCells, textcapacity.UnderfilledPct, slideFillPct, minDensity)
	if mostlyEmpty {
		action, severity = "review", "warning"
		message = fmt.Sprintf(
			"the shape grid carries only %d%% of its text capacity across %d cells (sparsest %d%%) — the slide is mostly empty; add detail or use a smaller grid",
			slideFillPct, measuredTextCells, minDensity)
	}

	return &fitFinding{
		Code:     patterns.ErrCodeCellUnderfilled,
		Path:     slidepath.ShapeGrid(slideIdx),
		Severity: severity,
		Message:  message,
		Fix: &patterns.FixSuggestion{
			Kind: "add_detail_or_resize",
			Params: map[string]any{
				"cells":               paths,
				"underfilled_cells":   len(cells),
				"measured_text_cells": measuredTextCells,
				"min_density_pct":     minDensity,
				"slide_fill_pct":      slideFillPct,
				"slide_mostly_empty":  mostlyEmpty,
			},
		},
		Action: action,
	}
}
