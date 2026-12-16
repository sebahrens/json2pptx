// This file holds the preflight predictors for table render-time fit findings.
//
// These detectors mirror the scaling and truncation logic in GenerateTableXML
// without rendering. Given the table content (headers + rows) and the
// allocated bounds, they predict whether GenerateTableXML would emit
// table_font_scaled, table_rows_truncated, or column_width_deficit findings.

package generator

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// TablePreflightInput describes a table whose render-time fit behaviour
// should be predicted at validate/preview time.
type TablePreflightInput struct {
	ColumnWidths    []float64
	MinimumFontSize int
	// Path is the JSON pointer to the table, e.g. "/slides/0/content/1".
	Path string
	// Headers is the list of column header strings.
	Headers []string
	// Rows is the data rows (each row is a slice of cells).
	Rows [][]types.TableCell
	// HeaderGroups is the group header row above Headers (spec.HeaderGroups).
	HeaderGroups []types.TableCell
	// Bounds is the allocated bounding box for the table in EMU. When
	// Bounds.Width is 0, only column-count scaling is predicted (row-count
	// truncation requires a height to compute capacity from).
	Bounds types.BoundingBox
	// DefaultSize is the configured font size in hundredths of a point
	// (e.g. 1800 = 18pt). When 0, the renderer's base size for Style is
	// used (TableBaseFontSize: 12pt regardless of style selection).
	DefaultSize int
	// Style is the authored (unresolved) table style. It selects the base
	// font size and header geometry the renderer will use.
	Style types.TableStyle
	// Font is the family the renderer measures cell text in: the placeholder's
	// font, else the theme body font (slot_router.go). Empty measures in the
	// engine default, as a table with no theme does (go-slide-creator-jb5nd).
	Font string
}

// DetectTablePreflight predicts whether GenerateTableXML would emit
// table_font_scaled / table_rows_truncated / column_width_deficit findings
// for the given table. Returns all applicable findings (zero, one, two, or
// three).
//
// The prediction logic mirrors GenerateTableXML in internal/generator/table.go:
//   - Column-count font scaling (numCols > 4 → table_font_scaled with reason="columns")
//   - Row-count font scaling (numRows > maxVisibleRows → table_font_scaled with reason="rows")
//   - Row truncation when rows still exceed capacity at the minimum floor
//     (table_rows_truncated)
//   - Content-aware column width deficit at the (possibly scaled) font size
//     (column_width_deficit)
func DetectTablePreflight(input TablePreflightInput) []patterns.FitFinding {
	if len(input.Headers) == 0 {
		return nil
	}

	numCols := len(input.Headers)
	numRows := len(input.Rows) + 1 // +1 for header
	if len(input.HeaderGroups) > 0 {
		numRows++
	}

	fontSize := input.DefaultSize
	if fontSize <= 0 {
		fontSize = TableBaseFontSize(input.Style)
	}
	originalFontSize := fontSize
	compactTypography := fontSize <= engineDefaultRowFontSize

	var findings []patterns.FitFinding

	// Column-count scaling (columnScaledFontSize): wider than 4 columns shrinks toward 18pt*4/numCols, floor at MinTableFontSize.
	scaled := columnScaledFontSize(fontSize, numCols, compactTypography)
	scaled = max(scaled, input.MinimumFontSize)
	if scaled > fontSize {
		// Enlarged to the column budget: not a density problem, so no
		// table_font_scaled (go-slide-creator-gprh9).
		fontSize = scaled
	} else if scaled != fontSize {
		fontSize = scaled
		findings = append(findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path: input.Path,
				Code: patterns.ErrCodeTableFontScaled,
				Message: fmt.Sprintf(
					"predicted: table font will scale from %.0fpt to %.0fpt for %d columns",
					float64(originalFontSize)/100, float64(fontSize)/100, numCols,
				),
				Fix: &patterns.FixSuggestion{
					Kind:   "review",
					Params: map[string]any{"reason": "columns", "columns": numCols},
				},
			},
			Action: "review",
		})
	}

	// Row-count scaling: maxVisibleRows derived from bounds height.
	if input.Bounds.Height > 0 {
		// The compact pitch, as GenerateTableXML counts capacity.
		scaledRowHeight := compactRowHeight(fontSize)
		if scaledRowHeight < 1 {
			scaledRowHeight = 1
		}
		maxVisibleRows := int(input.Bounds.Height / scaledRowHeight)
		if numRows > maxVisibleRows && maxVisibleRows > 0 {
			preFontSize := fontSize
			rowScale := float64(maxVisibleRows) / float64(numRows)
			scaled := int(float64(fontSize) * rowScale)
			floor := minFontSizeForTable
			if compactTypography {
				floor = engineDefaultRowFontSize
			}
			floor = max(floor, input.MinimumFontSize)
			if scaled < floor {
				scaled = floor
			}
			fontSize = min(scaled, preFontSize)
			findings = append(findings, patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path: input.Path,
					Code: patterns.ErrCodeTableFontScaled,
					Message: fmt.Sprintf(
						"predicted: table font will scale from %.0fpt to %.0fpt for %d rows (capacity %d)",
						float64(preFontSize)/100, float64(fontSize)/100, numRows, maxVisibleRows,
					),
					Fix: &patterns.FixSuggestion{
						Kind:   "review",
						Params: map[string]any{"reason": "rows", "rows": numRows},
					},
				},
				Action: "review",
			})
		}

		// Truncation uses the renderer's measured wrapped-row geometry so
		// preflight and the generated <a:tr h> values cannot disagree.
		colWidths, _ := tableSpecColumnWidths(&types.TableSpec{Headers: input.Headers, Rows: input.Rows, ColumnWidths: input.ColumnWidths}, input.Bounds.Width, fontSize, input.Font)
		plan := planTableRows(&types.TableSpec{Headers: input.Headers, Rows: input.Rows, HeaderGroups: input.HeaderGroups}, colWidths, TableRenderConfig{
			Bounds:            input.Bounds,
			DefaultFont:       tableMeasureFont([]string{input.Font}),
			DefaultSize:       fontSize,
			compactTypography: compactTypography,
			minimumFontSize:   input.MinimumFontSize,
		})
		if plan.HiddenRows > 0 {
			overflow := plan.HiddenRows
			tableID := strings.Join(input.Headers, ", ")
			splitRow := patterns.TableSplitRow(len(input.Rows), len(input.Rows)+1, plan.KeptRows, jsonschema.TDRMaxRows)
			findings = append(findings, patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path: input.Path,
					Code: patterns.ErrCodeTableRowsTruncated,
					Message: fmt.Sprintf(
						"predicted: table rows will be truncated — %d of %d rows hidden (headers: %s); the hidden rows would be absent from the deck, so split the table at row %d",
						overflow, len(input.Rows), tableID, splitRow,
					),
					Fix: &patterns.FixSuggestion{
						Kind: "split_at_row",
						Params: map[string]any{
							"visible_rows": plan.KeptRows,
							"hidden_rows":  overflow,
							"split_at_row": splitRow,
							"row":          splitRow,
						},
					},
				},
				// Data loss, not a layout nit — see the render-time site in
				// table.go (go-slide-creator-oaif).
				Action: "refuse",
			})
		}
	}

	// Column-width deficit: replicate calculateColumnWidthsWithDiag's deficit
	// signal without producing widths. The deficit fires when the total of
	// per-column content-aware minimums exceeds the available width.
	if input.Bounds.Width > 0 {
		if types.ResolveTableColumnWidths(input.ColumnWidths, numCols, input.Bounds.Width) == nil && hasColumnWidthDeficit(numCols, input.Bounds.Width, input.Headers, input.Rows, fontSize, input.Font) {
			findings = append(findings, patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path: input.Path,
					Code: patterns.ErrCodeColumnWidthDeficit,
					Message: fmt.Sprintf(
						"predicted: column widths will fall back to global floor (content-aware minimums exceed available width for %d columns)",
						numCols,
					),
					Fix: &patterns.FixSuggestion{
						Kind:   "review",
						Params: map[string]any{"columns": numCols},
					},
				},
				Action: "review",
			})
		}
	}

	return findings
}

// hasColumnWidthDeficit uses the renderer's allocator so preflight and render
// cannot disagree when table content or the allocation policy changes.
func hasColumnWidthDeficit(numCols int, availableWidth int64, headers []string, rows [][]types.TableCell, fontSize int, font string) bool {
	if numCols == 0 || availableWidth <= 0 {
		return false
	}
	_, deficit := calculateColumnWidthsWithDiag(numCols, availableWidth, headers, rows, fontSize, font)
	return deficit
}

// TableColumnWidths exposes the renderer's content-aware column allocator so
// fit-report measurement wraps each cell at the width generation gives it,
// not at an equal split (go-slide-creator-fabz4).
func TableColumnWidths(headers []string, rows [][]types.TableCell, widthEMU int64, fontSizeHPt int) []int64 {
	if len(headers) == 0 || widthEMU <= 0 {
		return nil
	}
	if fontSizeHPt <= 0 {
		fontSizeHPt = engineDefaultRowFontSize
	}
	return calculateColumnWidths(len(headers), widthEMU, headers, rows, fontSizeHPt)
}
