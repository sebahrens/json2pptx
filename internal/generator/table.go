package generator

import (
	"bytes"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// TableRenderConfig configures table rendering.
type TableRenderConfig struct {
	Bounds           types.BoundingBox  // Position and size in EMUs
	Theme            *types.ThemeInfo   // Theme colors and fonts (optional)
	Style            types.TableStyle   // Table styling options
	StyleResolver    TableStyleResolver // Template default and style definitions (optional)
	DefaultFont      string             // Font family (default: "Calibri")
	DefaultSize      int                // Font size in hundredths of point (default: 1200 = 12pt)
	ColumnAlignments []string           // Per-column alignment: "left", "center", "right"
	StrictFit        bool               // When true, measure cells and refuse if any overflow (--strict-fit=strict)
	AlignTop         bool               // Anchor content-sized table at the top of its bounds
	// GrowMaxFont, when above the table's base size, lets a table that fills
	// under 70% of its bounds grow type (up to this size, hundredths of a
	// point), then row pitch, then sit at the optical centre
	// (go-slide-creator-ik7hh). Zero keeps the table at its base size, hung
	// from the top.
	GrowMaxFont int
	// growFromTop keeps a grown table at the top of its bounds: a placeholder
	// table hangs from the body line its siblings share.
	growFromTop bool
	// darkCanvas is the dark-page rules of the page under the table, measured
	// from the layout's background as well as its colour map. Nil derives them
	// from the theme's colour map alone (go-slide-creator-njtks).
	darkCanvas *patterns.DarkCanvas
	// contrastSink collects authored cell inks that fail their surface
	// (go-slide-creator-afk4r); shared by the by-value copies of the config.
	contrastSink *tableContrastSink

	// engineDefault selects the engine's consulting default look (no header
	// fill, hairline row rules, no zebra, 12pt rows; go-slide-creator-1iiej).
	// Set by applyDefaultTableStyling for an unset style, or by
	// PopulateTableInShape when use_table_style falls back because the
	// template defines no formatting for its table style.
	engineDefault bool
	// labelColumn is set when the table's first column holds row labels (short
	// single-line text): only then does the engine default bold it. A column
	// of lists or sentences is body text and keeps its weight.
	labelColumn bool
	// templateStyle leaves unauthored appearance properties to a defined style.
	templateStyle bool
	// styleHeaderFill and styleHeaderText are the scheme colours the resolved
	// template style gives its header row ("" when unknown); the header text
	// is overridden when they do not contrast.
	styleHeaderFill, styleHeaderText string
	styleTotalFill, styleTotalText   string
	// styleBodyText and styleBodyFills are the body ink and the solid fills
	// (as <a:solidFill> XML) the resolved template style draws the body rows
	// on; the ink is replaced when it fails them (go-slide-creator-ijyao).
	styleBodyText  string
	styleBodyFills []string
	// compactTypography keeps the default type scale independent of appearance.
	compactTypography bool
	minimumFontSize   int
	// headerWordCap is the largest header size (hundredths of a point) at
	// which every header word fits its column; 0 leaves the header uncapped.
	headerWordCap int
	// renderRows is the number of emitted data rows (summary row included),
	// so cell borders can tell the last row.
	renderRows int
	// gridCols is the number of grid columns, so the "outer" and "vertical"
	// border modes can tell the table's left and right edge.
	gridCols int
}

// TableRenderResult contains the generated table XML.
type TableRenderResult struct {
	XML      string                // Complete graphicFrame XML
	Width    int64                 // Actual width used (EMUs)
	Height   int64                 // Actual height used (EMUs)
	OffsetY  int64                 // Distance of the frame below Bounds.Y (a grown table sits at the optical centre)
	Findings []patterns.FitFinding // Render-time fit findings (truncation, scaling)
	// ContrastSwaps are the table style inks replaced because they cannot be
	// read on the style's fills; Path holds the role (header, totals, body) until
	// the caller stamps the table's location.
	ContrastSwaps   []ContrastSwap
	ResolvedStyleID string // The post-resolution table style GUID written into <a:tableStyleId>, empty if no style was applied
}

const (
	// Default row height in EMUs (approximately 0.4 inch)
	defaultRowHeight = 370840
	// Legacy font budget for column-count scaling (18pt)
	defaultFontSize = 1800
	// DefaultTableFontSize is the exported default font size for table cells
	// in hundredths of a point (12pt). Used by the fit-report walker.
	DefaultTableFontSize = engineDefaultRowFontSize
	// Minimum font size for table cells in hundredths of point (10pt).
	// Below this, text becomes unreadable in projected presentations.
	minFontSizeForTable = 1000
	// MinTableFontSize is the exported minimum font size floor for table cells
	// in hundredths of a point (10pt). Used by the fit-report walker.
	MinTableFontSize = minFontSizeForTable
	// Border width in EMUs (1 point = 12700 EMUs)
	borderWidth = types.EMUPerPoint
	// Default font family
	defaultFontFamily = "Calibri"
	// Cell internal margin in EMUs (approximately 0.05 inch).
	// Applied to left and right inside each cell to prevent text from
	// touching the cell border.
	cellMargin = 45720
	// tableCellSideInset is the left and right padding a cell is drawn with:
	// the a:tcPr marL / marR default. A cell's bodyPr insets are not what
	// renderers use, so column widths are measured with this, or a column sized
	// to its longest word breaks it ("Mediu / m", go-slide-creator-vb65n).
	tableCellSideInset = 91440
)

// GenerateTableXML generates PPTX XML for a table.
// Returns nil if the table is nil or has no headers.
func GenerateTableXML(table *types.TableSpec, config TableRenderConfig) (*TableRenderResult, error) {
	if table == nil || len(table.Headers) == 0 {
		return nil, fmt.Errorf("table must have at least one header")
	}

	if err := table.CheckRowWidths(); err != nil {
		return nil, err
	}

	numCols := len(table.Headers)
	numRows := len(table.Rows) + 1 // +1 for header row

	applyTableRenderDefaults(table, &config, numCols)

	// Strict-fit path: measure every cell at the user-specified font size
	// BEFORE the shrink chain. If any cell overflows, return a ValidationError
	// instead of silently shrinking or truncating.
	if config.StrictFit {
		if err := measureTableCellsFit(table, config); err != nil {
			return nil, err
		}
	}

	var findings []patterns.FitFinding
	findings = scaleTableFontForColumns(&config, table.MinimumFontSize, numCols, findings)
	findings = scaleTableFontForRows(&config, table.MinimumFontSize, numRows, findings)

	// Calculate widths before row capacity. Wrapped line counts depend on the
	// actual column widths, so fixed-height capacity math can claim a table fits
	// while PowerPoint or LibreOffice grows its rows beyond the frame.
	colWidths, colWidthDeficit := tableSpecColumnWidths(table, config.Bounds.Width, config.DefaultSize, config.DefaultFont)

	// Determine how many measured rows fit. If the table still overflows at the
	// minimum font size, truncate data rows and replace the last visible row
	// with an italic summary. The same measured heights are emitted below.
	rowPlan := planTableRows(table, colWidths, config)
	renderRows, summaryRowIdx, truncated := truncateTableRows(table, rowPlan, numCols)
	if truncated != nil {
		findings = append(findings, *truncated)
	}

	// Site 10: emit warning when column widths fell back to global floor.
	if colWidthDeficit {
		findings = append(findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Code:    patterns.ErrCodeColumnWidthDeficit,
				Message: fmt.Sprintf("table column widths fell back to global floor: content-aware minimums exceed available width for %d columns", numCols),
				Fix:     &patterns.FixSuggestion{Kind: "review", Params: map[string]any{"columns": numCols}},
			},
			Action: "review",
		})
	}

	// A short table spends the spare height of its cell on type and row pitch.
	var offsetY int64
	if grown, ok := planTableGrowth(table, config, colWidths, rowPlan); ok {
		config.DefaultSize, colWidths, rowPlan, offsetY = grown.fontSize, grown.colWidth, grown.plan, grown.offsetY
		config.Bounds.Y += offsetY
	}

	config.headerWordCap = headerWordCapFor(table.Headers, colWidths, config)

	// Row heights come from the same content measurements used for capacity.
	totalHeight := rowPlan.TotalHeight

	var xml strings.Builder
	writeTableFrameOpen(&xml, table, config, totalHeight)
	writeTableProperties(&xml, config)

	// Column grid
	xml.WriteString(generateTableGrid(colWidths))

	config.renderRows = len(renderRows)
	config.gridCols = numCols
	config.contrastSink = &tableContrastSink{}
	writeTableRows(&xml, table, renderRows, summaryRowIdx, rowPlan, numCols, config)
	findings = append(findings, tableTextContrastFindings(config.contrastSink)...)

	// Close elements
	xml.WriteString(`</a:tbl></a:graphicData></a:graphic></p:graphicFrame>`)

	return &TableRenderResult{
		XML:             darkenTableXML(xml.String(), config.tableCanvas()),
		Width:           config.Bounds.Width,
		Height:          totalHeight,
		OffsetY:         offsetY,
		Findings:        findings,
		ContrastSwaps:   config.contrastSink.swaps,
		ResolvedStyleID: emittedTableStyleID(config.Style.StyleID),
	}, nil
}

// applyTableRenderDefaults resolves the table's appearance and fills the
// config fields GenerateTableXML measures with: base font size, typography
// mode, font family and the right alignment of financial columns.
func applyTableRenderDefaults(table *types.TableSpec, config *TableRenderConfig, numCols int) {
	resolveTableAppearance(config)
	applyDefaultTableStyling(table, config)
	if config.DefaultSize == 0 {
		config.DefaultSize = TableBaseFontSize(config.Style)
	}
	config.compactTypography = config.DefaultSize <= engineDefaultRowFontSize
	config.minimumFontSize = table.MinimumFontSize
	if config.DefaultFont == "" {
		config.DefaultFont = defaultFontFamily
	}
	if financialTableColumns(numCols, table.Rows) {
		alignments := make([]string, numCols)
		copy(alignments, config.ColumnAlignments)
		for i := 1; i < numCols; i++ {
			if i < len(config.Style.ColumnTypes) && config.Style.ColumnTypes[i] != "" {
				continue
			}
			if alignments[i] == "" {
				alignments[i] = "right"
			}
		}
		config.ColumnAlignments = alignments
	}
}

// scaleTableFontForColumns scales the font size down for wide tables to
// prevent text overflow and vertical stacking, appending a finding when it does.
// Standard slide width (~9 in / 8229600 EMU) can
// comfortably fit 4 columns at 18pt.  Beyond that we reduce linearly,
// clamping to a readable minimum of 1000 (10pt). The 12pt engine default
// is only capped at that budget (see columnScaledFontSize).
func scaleTableFontForColumns(config *TableRenderConfig, minimumFontSize, numCols int, findings []patterns.FitFinding) []patterns.FitFinding {
	originalFontSize := config.DefaultSize
	scaled := columnScaledFontSize(config.DefaultSize, numCols, config.compactTypography)
	scaled = max(scaled, minimumFontSize)
	if scaled == config.DefaultSize {
		return findings
	}
	config.DefaultSize = scaled
	if scaled > originalFontSize {
		// A compact table whose type is enlarged to the column budget is
		// not a density problem; table_font_scaled reports a reduction
		// (go-slide-creator-gprh9).
		return findings
	}
	// Site 6: emit hint when font is scaled down due to column count.
	return append(findings, patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Code:    patterns.ErrCodeTableFontScaled,
			Message: fmt.Sprintf("table font scaled from %.0fpt to %.0fpt for %d columns", float64(originalFontSize)/100, float64(config.DefaultSize)/100, numCols),
			Fix:     &patterns.FixSuggestion{Kind: "review", Params: map[string]any{"reason": "columns", "columns": numCols}},
		},
		Action: "review",
	})
}

// scaleTableFontForRows scales the font down proportionally when the table has
// more rows than can fit at the current font size, appending a finding when it does.
// Capacity is counted at the compact pitch — the tightest rows
// planTableRows will set before truncating — so this estimate and the
// row plan agree (if they differed, a 12pt table would never be scaled
// and then lose rows at the 0.4in floor).
func scaleTableFontForRows(config *TableRenderConfig, minimumFontSize, numRows int, findings []patterns.FitFinding) []patterns.FitFinding {
	if config.Bounds.Height <= 0 {
		return findings
	}
	scaledRowHeight := compactRowHeight(config.DefaultSize)
	if scaledRowHeight < 1 {
		scaledRowHeight = 1
	}
	maxVisibleRows := int(config.Bounds.Height / scaledRowHeight)
	if numRows <= maxVisibleRows || maxVisibleRows <= 0 {
		return findings
	}
	preFontSize := config.DefaultSize
	rowScale := float64(maxVisibleRows) / float64(numRows)
	scaled := tokens.WholeHPt(int(float64(config.DefaultSize) * rowScale))
	// The engine default never shrinks below its 12pt: a table that
	// needs less is split, not made unreadable (the legacy 18pt
	// style keeps its 10pt floor).
	floor := minFontSizeForTable
	if config.compactTypography {
		floor = engineDefaultRowFontSize
	}
	floor = max(floor, minimumFontSize)
	if scaled < floor {
		scaled = floor
	}
	scaled = min(scaled, preFontSize)
	config.DefaultSize = scaled
	// Site 6: emit hint when font is scaled down due to row count.
	return append(findings, patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Code:    patterns.ErrCodeTableFontScaled,
			Message: fmt.Sprintf("table font scaled from %.0fpt to %.0fpt for %d rows (capacity %d)", float64(preFontSize)/100, float64(config.DefaultSize)/100, numRows, maxVisibleRows),
			Fix:     &patterns.FixSuggestion{Kind: "review", Params: map[string]any{"reason": "rows", "rows": numRows}},
		},
		Action: "review",
	})
}

// truncateTableRows returns the row set actually emitted, the index of the
// summary row in it (-1 when nothing is truncated) and the truncation finding.
// Rendering must be pure over the input spec, so truncation builds a fresh
// slice here instead of mutating the caller-owned table.Rows (and its shared
// backing array).
func truncateTableRows(table *types.TableSpec, rowPlan tableRowPlan, numCols int) ([][]types.TableCell, int, *patterns.FitFinding) {
	if rowPlan.HiddenRows == 0 {
		return table.Rows, -1, nil
	}
	overflow := rowPlan.HiddenRows
	keep := rowPlan.KeptRows
	// Copy the retained rows into a fresh slice so the append below
	// cannot write the summary row into the caller's backing array.
	truncatedRows := make([][]types.TableCell, keep, keep+1)
	copy(truncatedRows, table.Rows[:keep])
	// Build summary row with the correct number of columns.
	summaryRow := summaryTableRow(numCols, overflow)
	renderRows := append(truncatedRows, summaryRow)
	summaryRowIdx := len(renderRows) - 1

	// Warn about truncation so users don't ship decks with missing data.
	tableID := strings.Join(table.Headers, ", ")
	slog.Warn("table rows truncated: data exceeds allocated height",
		slog.String("headers", tableID),
		slog.Int("total_rows", len(truncatedRows)+overflow),
		slog.Int("visible_rows", len(truncatedRows)),
		slog.Int("hidden_rows", overflow),
	)

	// Site 5: dropping authored rows is DATA LOSS, not a layout nit —
	// three regions' financials simply vanish from the deck. The action
	// is "refuse" so the strict-fit gate and the deck score both treat
	// it as blocking; the fix (the row to split at) is already computed
	// here, so the deck is trivially repairable (go-slide-creator-oaif).
	splitRow := patterns.TableSplitRow(len(truncatedRows)+overflow, len(truncatedRows)+overflow+1, len(truncatedRows), jsonschema.TDRMaxRows)
	finding := patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Code:    patterns.ErrCodeTableRowsTruncated,
			Message: fmt.Sprintf("table rows truncated: %d of %d rows hidden (headers: %s) — the hidden rows are absent from the deck; split the table at row %d", overflow, len(truncatedRows)+overflow, tableID, splitRow),
			Fix: &patterns.FixSuggestion{
				Kind: "split_at_row",
				Params: map[string]any{
					"visible_rows": len(truncatedRows),
					"hidden_rows":  overflow,
					"split_at_row": splitRow,
					"row":          splitRow,
				},
			},
		},
		Action: "refuse",
	}
	return renderRows, summaryRowIdx, &finding
}

// writeTableFrameOpen writes the graphic frame wrapper up to <a:tbl>.
// Tables anchor at the top of their content area, directly under the
// title, as consulting slides do; centring a short table left a gap
// between title and table (reversing go-slide-creator-6jv7).
// The cNvPr carries the table's alt text: a table
// frame with no descr announces nothing at all to a screen reader, and the
// derived description at least says the table's shape and column names
// (go-slide-creator-6e8h). insertTableFrames renumbers this cNvPr id and
// preserves the descr it finds.
// The alt text is an argument, never part of the format string: a "%" in an
// authored description ("64% of FY26 revenue") would otherwise be read as a
// verb and shift every geometry value after it.
func writeTableFrameOpen(xml *strings.Builder, table *types.TableSpec, config TableRenderConfig, totalHeight int64) {
	offsetY := config.Bounds.Y
	fmt.Fprintf(xml, `<p:graphicFrame>`+
		`<p:nvGraphicFramePr>`+
		`<p:cNvPr id="4" name="Table 1" descr="%s"/>`+
		`<p:cNvGraphicFramePr><a:graphicFrameLocks noGrp="1"/></p:cNvGraphicFramePr>`+
		`<p:nvPr/>`+
		`</p:nvGraphicFramePr>`+
		`<p:xfrm>`+
		`<a:off x="%d" y="%d"/>`+
		`<a:ext cx="%d" cy="%d"/>`+
		`</p:xfrm>`+
		`<a:graphic>`+
		`<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table">`+
		`<a:tbl>`,
		escapeXMLText(TableAltText(table)),
		config.Bounds.X, offsetY,
		config.Bounds.Width, totalHeight,
	)
}

// writeTableProperties writes <a:tblPr>. Border rules are drawn per cell
// (generateBorderXMLAt) for every borders mode: the schema's CT_TableProperties
// has no tblBorders child (it belongs to WordprocessingML), and LibreOffice
// paints the table body black when it holds solid rules (go-slide-creator-9z5jj).
// The engine-default look draws every side of every cell too (noFill where it
// has no rule), so the referenced style's grid never shows through
// (go-slide-creator-rcsk0).
func writeTableProperties(xml *strings.Builder, config TableRenderConfig) {
	bandRow := "1"
	if !tableStriped(config) {
		bandRow = "0"
	}
	lastRow := ""
	if config.templateStyle && config.Style.TotalsRow {
		lastRow = ` lastRow="1"`
	}
	fmt.Fprintf(xml, `<a:tblPr firstRow="1" bandRow="%s"%s>`, bandRow, lastRow)
	// Only emit a tableStyleId reference for a GUID-shaped OOXML style ID. A
	// non-GUID value (typo or an injection attempt such as `bad"&<`) is dropped
	// so raw user-controlled text can never reach the <a:tableStyleId> sink and
	// produce malformed/attacker-influenced DrawingML.
	if types.IsValidTableStyleID(config.Style.StyleID) {
		fmt.Fprintf(xml, `<a:tableStyleId>%s</a:tableStyleId>`, config.Style.StyleID)
	}
	xml.WriteString(`</a:tblPr>`)
}

// writeTableRows writes the header row, the data rows and the summary row.
func writeTableRows(xml *strings.Builder, table *types.TableSpec, renderRows [][]types.TableCell, summaryRowIdx int, rowPlan tableRowPlan, numCols int, config TableRenderConfig) {
	// Group header row, then the header row
	headerHeight := rowPlan.HeaderHeight
	if len(table.HeaderGroups) > 0 && rowPlan.GroupHeight > 0 {
		groupConfig := config
		groupConfig.ColumnAlignments = centeredAlignments(numCols)
		xml.WriteString(generateHeaderRowWithMerges(table.HeaderGroups, rowPlan.GroupHeight, groupConfig))
		headerHeight -= rowPlan.GroupHeight
	}
	if len(table.HeaderCells) > 0 {
		xml.WriteString(generateHeaderRowWithMerges(table.HeaderCells, headerHeight, config))
	} else {
		xml.WriteString(generateHeaderRow(table.Headers, headerHeight, config))
	}

	// Data rows
	rowHeights := rowPlan.RowHeights
	lastDataRowIdx := len(renderRows) - 1
	if summaryRowIdx >= 0 {
		lastDataRowIdx = summaryRowIdx - 1
	}
	for rowIdx, row := range renderRows {
		rowHeight := rowHeights[rowIdx]
		if rowIdx == summaryRowIdx {
			xml.WriteString(generateSummaryRow(row, rowIdx, rowHeight, config))
		} else {
			isTotals := (config.Style.TotalsRow && rowIdx == lastDataRowIdx) || (config.engineDefault && isTotalRow(row))
			xml.WriteString(generateDataRow(row, numCols, rowIdx, rowHeight, config, isTotals))
		}
	}
}

// tableRowPlan is the measured row geometry used for both capacity decisions
// and emitted <a:tr h> values. RowHeights contains data-row heights and, when
// HiddenRows is non-zero, one final summary-row height.
type tableRowPlan struct {
	HeaderHeight int64
	// GroupHeight is the part of HeaderHeight that belongs to the group header
	// row above the column headers (0 without header_groups).
	GroupHeight int64
	RowHeights  []int64
	KeptRows    int
	HiddenRows  int
	TotalHeight int64
	// Compacted is set when the rows only fit at the compact pitch
	// (compactRowHeight) rather than the 0.4in floor. A truncated plan is
	// never Compacted: it already says the rows did not fit.
	Compacted bool
	// RowPitchEMU is the row floor the plan was measured at.
	RowPitchEMU int64
}

// planTableRows measures the rows at the 0.4in floor first, so every table
// that fits today keeps its look; a table that overflows is re-measured at the
// compact pitch before any row is truncated (go-slide-creator-plg7r). Both
// generation and preflight call it, so the two cannot disagree.
func planTableRows(table *types.TableSpec, colWidths []int64, config TableRenderConfig) tableRowPlan {
	plan := planTableRowsAt(table, colWidths, config, false)
	if plan.HiddenRows == 0 || config.Bounds.Height <= 0 {
		return plan
	}
	compact := planTableRowsAt(table, colWidths, config, true)
	compact.Compacted = compact.HiddenRows == 0
	return compact
}

func planTableRowsAt(table *types.TableSpec, colWidths []int64, config TableRenderConfig, compact bool) tableRowPlan {
	headerCells := table.HeaderCells
	if len(headerCells) == 0 {
		headerCells = make([]types.TableCell, len(table.Headers))
		for i, header := range table.Headers {
			headerCells[i] = types.TableCell{Content: header, ColSpan: 1, RowSpan: 1}
		}
	}
	pitch := contentRowHeight(config.DefaultSize)
	if compact {
		pitch = compactRowHeight(config.DefaultSize)
	}

	headerHeight := measureTableRowHeight(headerCells, colWidths, config, true, compact)
	var groupHeight int64
	if len(table.HeaderGroups) > 0 {
		groupHeight = measureTableRowHeight(table.HeaderGroups, colWidths, config, true, compact)
		headerHeight += groupHeight
	}
	allHeights := make([]int64, len(table.Rows))
	totalHeight := headerHeight
	for i, row := range table.Rows {
		allHeights[i] = measureTableRowHeight(row, colWidths, config, false, compact)
		totalHeight += allHeights[i]
	}

	if config.Bounds.Height <= 0 || totalHeight <= config.Bounds.Height {
		return tableRowPlan{
			HeaderHeight: headerHeight,
			GroupHeight:  groupHeight,
			RowHeights:   allHeights,
			KeptRows:     len(table.Rows),
			TotalHeight:  totalHeight,
			RowPitchEMU:  pitch,
		}
	}

	// Reserve a measured summary row before retaining authored rows. Recompute
	// it for each candidate because the hidden-row count changes its text.
	kept := 0
	used := headerHeight
	for candidate := 0; candidate < len(table.Rows); candidate++ {
		hidden := len(table.Rows) - (candidate + 1)
		if hidden == 0 {
			break
		}
		summaryHeight := measureTableRowHeight(summaryTableRow(len(table.Headers), hidden), colWidths, config, false, compact)
		if used+allHeights[candidate]+summaryHeight > config.Bounds.Height {
			break
		}
		used += allHeights[candidate]
		kept = candidate + 1
	}

	hidden := len(table.Rows) - kept
	summaryHeight := measureTableRowHeight(summaryTableRow(len(table.Headers), hidden), colWidths, config, false, compact)
	rowHeights := append([]int64(nil), allHeights[:kept]...)
	rowHeights = append(rowHeights, summaryHeight)
	return tableRowPlan{
		HeaderHeight: headerHeight,
		GroupHeight:  groupHeight,
		RowHeights:   rowHeights,
		KeptRows:     kept,
		HiddenRows:   hidden,
		TotalHeight:  headerHeight + sumTableRowHeights(rowHeights),
		RowPitchEMU:  pitch,
	}
}

func summaryTableRow(numCols, hidden int) []types.TableCell {
	row := make([]types.TableCell, numCols)
	if numCols > 0 {
		row[0] = types.TableCell{Content: fmt.Sprintf("...and %d more rows", hidden), ColSpan: 1, RowSpan: 1}
		for i := 1; i < numCols; i++ {
			row[i] = types.TableCell{ColSpan: 1, RowSpan: 1}
		}
	}
	return row
}

func measureTableRowHeight(cells []types.TableCell, colWidths []int64, config TableRenderConfig, header, compact bool) int64 {
	fontSize := config.DefaultSize
	if header {
		fontSize = headerFontSize(config, fontSize)
	}
	rowHeight := contentRowHeight(fontSize)
	if compact {
		rowHeight = compactRowHeight(fontSize)
	}
	fontPt := float64(fontSize) / 100.0
	for colIdx, cell := range cells {
		if cell.Content == "" || cell.IsMerged || colIdx >= len(colWidths) {
			continue
		}
		span := cell.ColSpan
		if span < 1 {
			span = 1
		}
		width := int64(0)
		for i := colIdx; i < colIdx+span && i < len(colWidths); i++ {
			width += colWidths[i]
		}
		measurement, err := textfit.MeasureRun(cell.Content, config.DefaultFont, fontPt, width, 0)
		if err != nil {
			continue
		}
		required := measurement.RequiredEMU + cellMargin // top + bottom insets
		if required > rowHeight {
			rowHeight = required
		}
	}
	return rowHeight
}

func sumTableRowHeights(heights []int64) int64 {
	var total int64
	for _, height := range heights {
		total += height
	}
	return total
}

// longestToken returns the length of the longest whitespace-separated token
// in s. For example, "North America" → 7 ("America"), "$42M" → 4.
// This identifies the minimum non-breakable unit that must fit on one line.
func longestToken(s string) int {
	longest := 0
	for _, word := range strings.Fields(s) {
		if len(word) > longest {
			longest = len(word)
		}
	}
	return longest
}

// calculateColumnWidths distributes width across columns (backward-compatible wrapper).
func calculateColumnWidths(numCols int, availableWidth int64, headers []string, rows [][]types.TableCell, fontSize int) []int64 {
	widths, _ := calculateColumnWidthsWithDiag(numCols, availableWidth, headers, rows, fontSize)
	return widths
}

func calculateColumnWidthsWithDiag(numCols int, availableWidth int64, headers []string, rows [][]types.TableCell, fontSize int, fonts ...string) ([]int64, bool) {
	if numCols == 0 {
		return nil, false
	}
	if fontSize <= 0 {
		fontSize = engineDefaultRowFontSize
	}
	if financialTableColumns(numCols, rows) {
		if widths, deficit, ok := financialTableWidths(numCols, availableWidth, headers, rows, fontSize, fonts...); ok {
			// Numeric columns sized to keep their headers on one line can
			// leave the label column under its longest word ("Managem /
			// ent"): the headers wrap between words instead
			// (go-slide-creator-vb65n).
			if labelWordFits(numCols, widths[0], headers, rows, fontSize, fonts) {
				return widths, deficit
			}
			if fit, ok := contentFitColumnWidths(numCols, availableWidth, headers, rows, fontSize, fonts...); ok {
				return fit, false
			}
			return widths, deficit
		}
	}

	maxLen, totalLen := columnContentLengths(numCols, headers, rows)
	if totalLen == 0 {
		return equalColumnWidths(numCols, availableWidth), false
	}
	if widths, ok := contentFitColumnWidths(numCols, availableWidth, headers, rows, fontSize, fonts...); ok {
		return widths, false
	}

	widths := proportionalColumnWidths(maxLen, totalLen, availableWidth)

	// ---- Pass 2: enforce minimum floor ----
	// Two floors are combined per column:
	//   (a) Global floor: prevents ugly lopsided layouts.
	//       ≤3 columns → 70% of equal share; >3 → 50% of equal share.
	//   (b) Content-aware floor: ensures the longest non-breakable token
	//       (word) in each column fits on one line without mid-token breaks.
	//       Estimated as tokenLen × avgCharWidth + 2×cellMargin.
	//
	// The effective minimum per column is max(global, content-aware).
	// If the total effective minimums exceed availableWidth, content-aware
	// floors are disabled and only the global floor is enforced.

	// Global floor
	var globalFloor int64
	if numCols <= 3 {
		globalFloor = availableWidth / int64(numCols) * 7 / 10
	} else {
		globalFloor = availableWidth / int64(numCols) / 2
	}
	if globalFloor < 1 {
		globalFloor = 1
	}

	contentFloor := columnContentFloors(numCols, headers, rows, fontSize)

	// Compute effective per-column minimum: max(globalFloor, contentFloor).
	// If the total exceeds availableWidth, fall back to globalFloor only.
	effectiveMin := make([]int64, numCols)
	var totalEffective int64
	for i := range effectiveMin {
		m := globalFloor
		if contentFloor[i] > m {
			m = contentFloor[i]
		}
		effectiveMin[i] = m
		totalEffective += m
	}
	floorFallback := totalEffective > availableWidth
	if floorFallback {
		for i := range effectiveMin {
			effectiveMin[i] = globalFloor
		}
	}

	clampColumnsToMinimum(widths, effectiveMin)

	return widths, floorFallback
}

// columnContentLengths measures the max content length per column (header +
// all data cells) and their total. Headers are rendered at 1.1× bold, so they
// are weighted ~20% heavier to prevent awkward wrapping (e.g., "Category" →
// "Categ"/"ory"). No column has zero length (avoids div-by-zero).
func columnContentLengths(numCols int, headers []string, rows [][]types.TableCell) ([]int, int) {
	maxLen := make([]int, numCols)
	for i, h := range headers {
		weighted := len(h) * 6 / 5 // ~1.2× to account for bold+size
		if i < numCols && weighted > maxLen[i] {
			maxLen[i] = weighted
		}
	}
	for _, row := range rows {
		for i, cell := range row {
			if i < numCols && len(cell.Content) > maxLen[i] {
				maxLen[i] = len(cell.Content)
			}
		}
	}

	var totalLen int
	for i := range maxLen {
		if maxLen[i] == 0 {
			maxLen[i] = 1
		}
		totalLen += maxLen[i]
	}
	return maxLen, totalLen
}

// proportionalColumnWidths is pass 1: pure proportional allocation, with the
// rounding residual given to the widest column so the sum is availableWidth.
func proportionalColumnWidths(maxLen []int, totalLen int, availableWidth int64) []int64 {
	numCols := len(maxLen)
	widths := make([]int64, numCols)
	var allocated int64
	for i, l := range maxLen {
		w := availableWidth * int64(l) / int64(totalLen)
		widths[i] = w
		allocated += w
	}

	residual := availableWidth - allocated
	if residual != 0 {
		widest := 0
		for i := 1; i < numCols; i++ {
			if widths[i] > widths[widest] {
				widest = i
			}
		}
		widths[widest] += residual
	}
	return widths
}

// columnContentFloors estimates, per column, the EMU width its longest
// non-breakable token needs at the current font size.
// Character width ≈ 60% of font em height (conservative for Calibri).
// Em height in EMU = fontSize × 914400 / 7200 = fontSize × 127.
func columnContentFloors(numCols int, headers []string, rows [][]types.TableCell, fontSize int) []int64 {
	emHeight := int64(fontSize) * 127
	charWidthEst := emHeight * 6 / 10

	contentFloor := make([]int64, numCols)
	for i := 0; i < numCols; i++ {
		maxToken := 0
		if i < len(headers) {
			if t := longestToken(headers[i]); t > maxToken {
				maxToken = t
			}
		}
		for _, row := range rows {
			if i < len(row) {
				if t := longestToken(row[i].Content); t > maxToken {
					maxToken = t
				}
			}
		}
		if maxToken > 0 {
			contentFloor[i] = int64(maxToken)*charWidthEst + 2*tableCellSideInset
		}
	}
	return contentFloor
}

// clampColumnsToMinimum raises columns below their effective minimum and
// reclaims the deficit from columns with surplus (above their effective
// minimum), proportional to how much they exceed it.
func clampColumnsToMinimum(widths, effectiveMin []int64) {
	var deficit int64
	for i := range widths {
		if widths[i] < effectiveMin[i] {
			deficit += effectiveMin[i] - widths[i]
			widths[i] = effectiveMin[i]
		}
	}

	if deficit == 0 {
		return
	}
	var surplusTotal int64
	for i := range widths {
		if widths[i] > effectiveMin[i] {
			surplusTotal += widths[i] - effectiveMin[i]
		}
	}
	if surplusTotal == 0 {
		return
	}
	var reclaimed int64
	lastSurplus := -1
	for i := range widths {
		excess := widths[i] - effectiveMin[i]
		if excess > 0 {
			share := deficit * excess / surplusTotal
			widths[i] -= share
			reclaimed += share
			lastSurplus = i
		}
	}
	// Fix rounding residual in deficit redistribution
	if remainder := deficit - reclaimed; remainder != 0 && lastSurplus >= 0 {
		widths[lastSurplus] -= remainder
	}
}

// financialTableColumns identifies a label column followed by numeric values.
// It is deliberately strict: mixed or sparse numeric columns retain the
// general-purpose allocator instead of being silently treated as financials.
func financialTableColumns(numCols int, rows [][]types.TableCell) bool {
	if numCols < 2 || len(rows) == 0 {
		return false
	}
	labelSeen := false
	seen := make([]bool, numCols)
	for _, row := range rows {
		if len(row) > 0 && strings.TrimSpace(row[0].Content) != "" {
			if numericTableCell(row[0].Content) {
				return false
			}
			labelSeen = true
		}
		for i := 1; i < numCols && i < len(row); i++ {
			value := strings.TrimSpace(row[i].Content)
			if value == "" {
				continue
			}
			if row[i].IsMerged || !numericTableCell(value) {
				return false
			}
			seen[i] = true
		}
	}
	if !labelSeen {
		return false
	}
	for i := 1; i < numCols; i++ {
		if !seen[i] {
			return false
		}
	}
	return true
}

var numericTableCellRe = regexp.MustCompile(`(?i)^\(?[+-]?\s*(?:(?:[$€£]|EUR|USD|CHF)\s*)?\d[\d,]*(?:\.\d+)?\s*(?:[%xkmb])?\)?$`)

func numericTableCell(value string) bool {
	return numericTableCellRe.MatchString(strings.TrimSpace(value))
}

// labelWordFits reports whether the first column, width wide, holds its longest
// word on one line.
func labelWordFits(numCols int, width int64, headers []string, rows [][]types.TableCell, fontSize int, fonts []string) bool {
	_, minimum, _, ok := measureTableColumns(numCols, headers, rows, fontSize, tableMeasureFont(fonts))
	return !ok || width >= minimum[0]
}

// financialTableWidths measures actual text widths at the rendering size,
// leaves just enough room for the label column, then gives every numeric
// column an equal share. A 1.4-inch numeric floor on a full-width table keeps
// quarter headers intact; narrow placeholders scale that floor to their size.
func financialTableWidths(numCols int, availableWidth int64, headers []string, rows [][]types.TableCell, fontSize int, fonts ...string) ([]int64, bool, bool) {
	if availableWidth <= int64(numCols) {
		return nil, false, false
	}
	measure := func(value string, size int) (int64, bool) {
		width, err := textfit.MeasureLineWidth(value, tableMeasureFont(fonts), float64(size)/100)
		return width + 2*tableCellSideInset, err == nil
	}
	var labelWidth, numericWidth int64
	for i, header := range headers {
		if i >= numCols {
			break
		}
		width, ok := measure(header, fontSize*11/10)
		if !ok {
			return nil, false, false
		}
		if i == 0 && width > labelWidth {
			labelWidth = width
		} else if i > 0 && width > numericWidth {
			numericWidth = width
		}
	}
	for _, row := range rows {
		for i, cell := range row {
			if i >= numCols || cell.IsMerged {
				continue
			}
			width, ok := measure(cell.Content, fontSize)
			if !ok {
				return nil, false, false
			}
			if i == 0 && width > labelWidth {
				labelWidth = width
			} else if i > 0 && width > numericWidth {
				numericWidth = width
			}
		}
	}
	equalShare := availableWidth / int64(numCols)
	numericFloor := equalShare * 8 / 10
	if numericFloor > 14*types.EMUPerInch/10 {
		numericFloor = 14 * types.EMUPerInch / 10
	}
	if numericWidth > numericFloor {
		numericFloor = numericWidth
	}
	maxLabel := availableWidth - int64(numCols-1)*numericFloor
	if maxLabel <= 0 {
		return equalColumnWidths(numCols, availableWidth), true, true
	}
	if labelWidth < equalShare {
		labelWidth = equalShare
	}
	deficit := labelWidth > maxLabel
	if deficit {
		labelWidth = maxLabel
	}
	remaining := availableWidth - labelWidth
	widths := make([]int64, numCols)
	widths[0] = labelWidth
	for i := 1; i < numCols; i++ {
		widths[i] = remaining / int64(numCols-1)
	}
	widths[numCols-1] += remaining % int64(numCols-1)
	return widths, deficit, true
}

// equalColumnWidths distributes width evenly across columns (fallback).
func equalColumnWidths(numCols int, availableWidth int64) []int64 {
	baseWidth := availableWidth / int64(numCols)
	remainder := availableWidth % int64(numCols)
	widths := make([]int64, numCols)
	for i := range widths {
		widths[i] = baseWidth
		if int64(i) < remainder {
			widths[i]++
		}
	}
	return widths
}

// generateTableGrid generates the <a:tblGrid> element with column widths.
func generateTableGrid(colWidths []int64) string {
	var xml strings.Builder
	xml.WriteString(`<a:tblGrid>`)
	for _, w := range colWidths {
		fmt.Fprintf(&xml, `<a:gridCol w="%d"/>`, w)
	}
	xml.WriteString(`</a:tblGrid>`)
	return xml.String()
}

// generateHeaderRow generates the header row XML.
func generateHeaderRow(headers []string, height int64, config TableRenderConfig) string {
	var xml strings.Builder
	fmt.Fprintf(&xml, `<a:tr h="%d">`, height)

	for colIdx, header := range headers {
		xml.WriteString(generateHeaderCell(header, colIdx, config))
	}

	xml.WriteString(`</a:tr>`)
	return xml.String()
}

// generateHeaderRowWithMerges generates the header row XML when headers have colspan/rowspan.
func generateHeaderRowWithMerges(cells []types.TableCell, height int64, config TableRenderConfig) string {
	var xml strings.Builder
	fmt.Fprintf(&xml, `<a:tr h="%d">`, height)

	colIdx := 0
	for _, cell := range cells {
		if cell.IsMerged {
			if cell.ColSpan == 0 {
				xml.WriteString(`<a:tc hMerge="1"><a:txBody><a:bodyPr wrap="square" vert="horz"/><a:lstStyle/><a:p/></a:txBody><a:tcPr/></a:tc>`)
			} else if cell.RowSpan == 0 {
				overrides := &cellBorderOverrides{suppressTop: true}
				fmt.Fprintf(&xml, `<a:tc vMerge="1"><a:txBody><a:bodyPr wrap="square" vert="horz"/><a:lstStyle/><a:p/></a:txBody>%s</a:tc>`,
					generateCellProperties(config, true, 0, overrides, colIdx, false, nil, "", cellPlace{}))
			}
			colIdx++
			continue
		}

		var attrs string
		if cell.ColSpan > 1 {
			attrs += fmt.Sprintf(` gridSpan="%d"`, cell.ColSpan)
		}
		if cell.RowSpan > 1 {
			attrs += fmt.Sprintf(` rowSpan="%d"`, cell.RowSpan)
		}

		var overrides *cellBorderOverrides
		if cell.RowSpan > 1 {
			overrides = &cellBorderOverrides{suppressBottom: true}
		}
		fmt.Fprintf(&xml, `<a:tc%s>%s%s</a:tc>`,
			attrs,
			generateCellContent(cell.Content, true, config, colIdx),
			generateCellProperties(config, true, 0, overrides, colIdx, false, nil, "", cellPlace{colSpan: cell.ColSpan, rowSpan: cell.RowSpan}),
		)
		colIdx++
	}

	xml.WriteString(`</a:tr>`)
	return xml.String()
}

// generateHeaderCell generates a header cell with styling.
func generateHeaderCell(text string, colIdx int, config TableRenderConfig) string {
	return fmt.Sprintf(`<a:tc>%s%s</a:tc>`,
		generateCellContent(text, true, config, colIdx),
		generateCellProperties(config, true, 0, nil, colIdx, false, nil, "", cellPlace{}),
	)
}

// generateDataRow generates a data row XML, handling merges.
func generateDataRow(row []types.TableCell, numCols, rowIdx int, height int64, config TableRenderConfig, isTotalsRow bool) string {
	var xml strings.Builder
	fmt.Fprintf(&xml, `<a:tr h="%d">`, height)

	for colIdx, cell := range row {
		xml.WriteString(generateDataCell(cell, rowIdx, colIdx, config, isTotalsRow))
	}
	// Pad a short row with empty cells so every <a:tr> carries one <a:tc>
	// per <a:gridCol>; a ragged row otherwise failed OOXML_INVALID_TABLE
	// (go-slide-creator-s1uvj.26). JSON input is already padded by
	// ToTableSpec; this covers TableSpecs built directly.
	for colIdx := types.RowGridWidth(row); colIdx < numCols; colIdx++ {
		xml.WriteString(generateDataCell(types.TableCell{ColSpan: 1, RowSpan: 1}, rowIdx, colIdx, config, isTotalsRow))
	}

	xml.WriteString(`</a:tr>`)
	return xml.String()
}

// generateSummaryRow generates the italic summary row for truncated tables.
func generateSummaryRow(row []types.TableCell, rowIdx int, height int64, config TableRenderConfig) string {
	var xml strings.Builder
	fmt.Fprintf(&xml, `<a:tr h="%d">`, height)

	for colIdx, cell := range row {
		fmt.Fprintf(&xml, `<a:tc>%s%s</a:tc>`,
			generateItalicCellContent(cell.Content, config, colIdx),
			generateCellProperties(config, false, rowIdx, nil, colIdx, false, nil, "", cellPlace{}),
		)
	}

	xml.WriteString(`</a:tr>`)
	return xml.String()
}

// generateItalicCellContent generates an italic text body for a summary cell.
func generateItalicCellContent(text string, config TableRenderConfig, colIdx int) string {
	fontSize := config.DefaultSize

	algn := "l"
	if colIdx >= 0 && colIdx < len(config.ColumnAlignments) {
		algn = alignmentToOOXML(config.ColumnAlignments[colIdx])
	}

	return fmt.Sprintf(
		`<a:txBody>`+
			`<a:bodyPr wrap="square" vert="horz" lIns="%d" rIns="%d" tIns="%d" bIns="%d" spcFirstLastPara="1">`+
			`<a:normAutofit/>`+
			`</a:bodyPr>`+
			`<a:lstStyle/>`+
			`<a:p><a:pPr algn="%s"/>%s</a:p></a:txBody>`,
		cellMargin, cellMargin, cellMargin/2, cellMargin/2,
		algn, cellRunsXML(fmt.Sprintf(`<a:rPr lang="en-US" sz="%d" b="0" i="1"/>`, fontSize), text),
	)
}

// generateDataCell generates a single data cell, handling colspan/rowspan.
func generateDataCell(cell types.TableCell, rowIdx int, colIdx int, config TableRenderConfig, isTotalsRow bool) string {
	// Handle merged cells (part of colspan or rowspan)
	if cell.IsMerged {
		if cell.ColSpan == 0 {
			// Horizontal merge continuation
			return `<a:tc hMerge="1"><a:txBody><a:bodyPr wrap="square" vert="horz"/><a:lstStyle/><a:p/></a:txBody><a:tcPr/></a:tc>`
		}
		if cell.RowSpan == 0 {
			// Vertical merge continuation — suppress top border for visual merge
			overrides := &cellBorderOverrides{suppressTop: true}
			return fmt.Sprintf(`<a:tc vMerge="1"><a:txBody><a:bodyPr wrap="square" vert="horz"/><a:lstStyle/><a:p/></a:txBody>%s</a:tc>`,
				generateCellProperties(config, false, rowIdx, overrides, colIdx, isTotalsRow, nil, "", cellPlace{}))
		}
	}

	// Build cell attributes for colspan/rowspan
	var attrs string
	if cell.ColSpan > 1 {
		attrs += fmt.Sprintf(` gridSpan="%d"`, cell.ColSpan)
	}
	if cell.RowSpan > 1 {
		attrs += fmt.Sprintf(` rowSpan="%d"`, cell.RowSpan)
	}

	// Suppress bottom border on rowspan origin cells — the bottom border
	// will come from the last continuation cell instead.
	var overrides *cellBorderOverrides
	if cell.RowSpan > 1 {
		overrides = &cellBorderOverrides{suppressBottom: true}
	}
	if isTotalsRow {
		if overrides == nil {
			overrides = &cellBorderOverrides{}
		}
		overrides.totalsTopBorder = true
	}

	authoredInk := cell.TextColor
	conditional := cell.Conditional
	if conditional == nil {
		conditional = emphasisFill(cell.Emphasis, config)
		if conditional != nil && cell.TextColor == "" {
			// Ink that reads on the emphasis tint, whatever the template's text colour.
			cell.TextColor = emphasisInk(conditional.Fill, config.Theme)
		}
	}
	if cell.Emphasis != "" || tableRowHighlighted(config, rowIdx) {
		cell.Bold = true
	}

	tcPr := generateCellProperties(config, false, rowIdx, overrides, colIdx, isTotalsRow, conditional, cell.Content, cellPlace{colSpan: cell.ColSpan, rowSpan: cell.RowSpan})
	authored := cell
	authored.TextColor = authoredInk
	config.noteAuthoredCellInk(authored, rowIdx, colIdx, tcPr)
	if hasRatingMark(cell) {
		tcPr = lowerCellText(tcPr, config.DefaultSize)
	}
	return fmt.Sprintf(`<a:tc%s>%s%s</a:tc>`,
		attrs,
		generateDataCellContent(cell, isTotalsRow, config, colIdx),
		tcPr,
	)
}

// alignmentToOOXML maps alignment names to OOXML paragraph alignment values.
func alignmentToOOXML(alignment string) string {
	switch alignment {
	case "center":
		return "ctr"
	case "right":
		return "r"
	default:
		return "l"
	}
}

// generateCellContent generates the text body for a cell.
//
// The <a:bodyPr> element is critical for wide tables: without explicit
// wrap="square" and vert="horz", PowerPoint may auto-rotate text vertically
// when column widths are narrow.  We also set lIns/rIns/tIns/bIns to keep
// text from touching cell borders, and spcFirstLastPara="1" so paragraph
// spacing applies uniformly.
func generateCellContent(text string, isHeader bool, config TableRenderConfig, colIdx int) string {
	fontSize := config.DefaultSize
	bold := "0"
	// When a table style is active and no explicit header_background is set,
	// the style's firstRow > tcTxStyle controls text formatting (bold, color).
	// Only force bold when we are NOT deferring to the table style.
	// When use_table_style is set, always defer to the style.
	styleControlsHeader := config.Style.UseTableStyle || config.templateStyle ||
		(!config.engineDefault && config.Style.StyleID != "" && config.Style.HeaderBackground == "")
	if isHeader {
		// Headers are bold: 110% of the body, or 11pt over 12pt rows in the
		// engine-default look.
		fontSize = headerFontSize(config, fontSize)
		if !styleControlsHeader {
			bold = "1"
		}
	}

	// Determine paragraph alignment from column alignments
	algn := "l" // default left
	if colIdx >= 0 && colIdx < len(config.ColumnAlignments) {
		algn = alignmentToOOXML(config.ColumnAlignments[colIdx])
	}
	// Headers of numeric columns inherit the right-alignment that data cells
	// already get from column_types. Without this, "Revenue" sits left-aligned
	// over a column of right-aligned dollar figures (tokens.TableNumericHeaderAlignRight).
	if isHeader && tokens.TableNumericHeaderAlignRight &&
		colIdx >= 0 && colIdx < len(config.Style.ColumnTypes) &&
		tokens.NumericColumnType(config.Style.ColumnTypes[colIdx]) {
		algn = "r"
	}

	var color string
	if isHeader {
		color = headerTextColorXML(config)
	}
	rPr := tableRunPropertiesXML(fontSize, bold, color, isHeader && styleControlsHeader)

	return fmt.Sprintf(
		`<a:txBody>`+
			`<a:bodyPr wrap="square" vert="horz" lIns="%d" rIns="%d" tIns="%d" bIns="%d" spcFirstLastPara="1">`+
			`<a:normAutofit/>`+
			`</a:bodyPr>`+
			`<a:lstStyle/>`+
			`<a:p><a:pPr algn="%s"/>%s</a:p></a:txBody>`,
		cellMargin, cellMargin, cellMargin/2, cellMargin/2,
		algn, cellRunsXML(rPr, text),
	)
}

// tableRatingMark is the dot a coloured rating cell opens with.
const tableRatingMark = "●"

// hasRatingMark reports a cell whose leading dot is drawn as a mark.
func hasRatingMark(cell types.TableCell) bool {
	return cell.TextColor != "" && cell.Markup == "" && strings.HasPrefix(cell.Content, tableRatingMark)
}

// lowerCellText moves a centred cell's text down by margin taken from below
// it and given above it, so the row keeps its height. A dot larger than its
// words is centred higher than they are; this brings it back level with the
// neighbouring cells.
func lowerCellText(tcPr string, fontSize int) string {
	const marginEMU = 45720 // the OOXML default top and bottom cell margin
	shift := min(fontSize*127*22/100, marginEMU)
	return strings.Replace(tcPr, `<a:tcPr `, fmt.Sprintf(`<a:tcPr marT="%d" marB="%d" `, marginEMU+shift, marginEMU-shift), 1)
}

// generateDataCellContent generates text body for a data cell with totals row
// and column type awareness (bold for totals, alignment from column_types).
func generateDataCellContent(cell types.TableCell, isTotalsRow bool, config TableRenderConfig, colIdx int) string {
	fontSize := config.DefaultSize
	bold := "0"
	// Totals rows are bold; so is the engine-default first (label) column.
	if !config.Style.UseTableStyle && (isTotalsRow || cell.Bold || (config.engineDefault && config.labelColumn && colIdx == 0 && !cell.NotBold)) {
		bold = "1"
	}

	// Determine alignment: column_types override column_alignments
	algn := "l"
	if colIdx >= 0 && colIdx < len(config.ColumnAlignments) {
		algn = alignmentToOOXML(config.ColumnAlignments[colIdx])
	}
	if colIdx >= 0 && colIdx < len(config.Style.ColumnTypes) {
		switch config.Style.ColumnTypes[colIdx] {
		case "number", "currency", "percent", "delta":
			algn = "r"
		}
	}

	fontColorXML := dataCellInkXML(cell, isTotalsRow, config, colIdx)
	inheritBold := (config.templateStyle || config.Style.UseTableStyle) && bold == "0"
	rPr := tableRunPropertiesXML(fontSize, bold, fontColorXML, inheritBold)
	runs := cellRunsXML(rPr, cell.Content)
	pPr := fmt.Sprintf(`<a:pPr algn="%s"/>`, algn)
	if rest := strings.TrimPrefix(cell.Content, tableRatingMark); hasRatingMark(cell) {
		// A coloured rating dot is a mark, not a letter: at the text's size it
		// is far smaller than the text's capitals (go-slide-creator-73kyc).
		// The line keeps the text's height, so the rows measure the same.
		markSize := int(float64(fontSize)*tokens.TableMarkScale/100) * 100
		markPr := tableRunPropertiesXML(markSize, bold, fontColorXML, inheritBold)
		runs = `<a:r>` + markPr + `<a:t>` + tableRatingMark + `</a:t></a:r>`
		if rest != "" {
			runs += cellRunsXML(rPr, rest)
		}
		pPr = fmt.Sprintf(`<a:pPr algn="%s"><a:lnSpc><a:spcPts val="%d"/></a:lnSpc></a:pPr>`, algn, fontSize*6/5)
	}
	if cell.Markup != "" {
		// Inline emphasis sets the marked span bold or italic and nothing
		// else; the rest of the cell keeps the cell's own weight.
		runs = cellMarkupRunsXML(cell.Markup, func(spanBold, spanItalic bool) string {
			b, inherit := bold, inheritBold
			if spanBold {
				b, inherit = "1", false
			}
			x := tableRunPropertiesXML(fontSize, b, fontColorXML, inherit)
			if spanItalic {
				x = strings.Replace(x, `<a:rPr `, `<a:rPr i="1" `, 1)
			}
			return x
		})
	}

	return fmt.Sprintf(
		`<a:txBody>`+
			`<a:bodyPr wrap="square" vert="horz" lIns="%d" rIns="%d" tIns="%d" bIns="%d" spcFirstLastPara="1">`+
			`<a:normAutofit/>`+
			`</a:bodyPr>`+
			`<a:lstStyle/>`+
			`<a:p>%s%s</a:p></a:txBody>`,
		cellMargin, cellMargin, cellMargin/2, cellMargin/2,
		pPr, runs,
	)
}

// cellMarkupRunsXML renders cell text carrying <b>/<i> emphasis tags as runs,
// one per styled span, with newlines as line breaks like cellRunsXML.
func cellMarkupRunsXML(markup string, rPrFor func(bold, italic bool) string) string {
	var b strings.Builder
	for _, run := range pptx.SplitInlineTags(pptx.Run{Text: strings.ReplaceAll(markup, "\r\n", "\n")}) {
		rPr := rPrFor(run.Bold, run.Italic)
		for i, line := range strings.Split(run.Text, "\n") {
			if i > 0 {
				b.WriteString(`<a:br>` + rPr + `</a:br>`)
			}
			if line != "" {
				b.WriteString(`<a:r>` + rPr + `<a:t>` + escapeXMLText(line) + `</a:t></a:r>`)
			}
		}
	}
	return b.String()
}

// dataCellInkXML is the fill XML of a data cell's text colour, empty when the
// cell inherits it: the authored colour, else a delta column's red or green,
// else the template style's readable ink for a totals or body row.
func dataCellInkXML(cell types.TableCell, isTotalsRow bool, config TableRenderConfig, colIdx int) string {
	if cell.TextColor != "" {
		var ink bytes.Buffer
		pptx.ResolveColorString(cell.TextColor).WriteTo(&ink)
		return ink.String()
	}
	if !config.Style.UseTableStyle && colIdx >= 0 && colIdx < len(config.Style.ColumnTypes) && config.Style.ColumnTypes[colIdx] == "delta" {
		if c := deltaTextColor(cell.Content, config.Theme); c != "" {
			return c
		}
	}
	var ink string
	switch {
	case !config.templateStyle && !config.Style.UseTableStyle:
	case isTotalsRow:
		ink = templateTotalTextOverride(config)
	default:
		ink = templateBodyTextOverride(config)
	}
	if ink == "" && config.inheritedInkAmbiguous() {
		return `<a:solidFill><a:schemeClr val="tx1"/></a:solidFill>`
	}
	return ink
}

// inheritedInkAmbiguous reports whether text that names no colour can draw in
// the wrong ink: the template's first slide master maps tx1 to another theme
// slot than the layout's master does, and a renderer that resolves unstyled
// table text without the slide's own master (LibreOffice) takes the first
// master's. A multi-master designer template with a dark first master then
// draws white body text on a white page (go-slide-creator-zy8rl). Naming tx1
// on the run pins it through the slide's own map.
func (c TableRenderConfig) inheritedInkAmbiguous() bool {
	if c.Theme == nil || c.Theme.DefaultColorMap == nil {
		return false
	}
	slot := func(m map[string]string) string {
		if v := m["tx1"]; v != "" {
			return v
		}
		return "dk1"
	}
	return slot(c.Theme.DefaultColorMap) != slot(c.Theme.ColorMap)
}

// tableRunPropertiesXML overrides only the authored run properties, preserving
// a template style's boldness even when a local fill changes the text color.
func tableRunPropertiesXML(fontSize int, bold, color string, inheritBold bool) string {
	attrs := fmt.Sprintf(`lang="en-US" sz="%d"`, fontSize)
	if !inheritBold {
		attrs += ` b="` + bold + `"`
	}
	if color == "" {
		return `<a:rPr ` + attrs + `/>`
	}
	return `<a:rPr ` + attrs + `>` + color + `</a:rPr>`
}

// cellRunsXML renders cell text as runs. An explicit newline in the cell
// content becomes an <a:br/> line break carrying the same run properties, so
// "In Progress\n65% complete" renders as two left-aligned lines instead of a
// raw LF inside <a:t> (which renderers treat inconsistently and which an
// spTree re-indenter would pad with leading spaces).
func cellRunsXML(rPr, text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var b strings.Builder
	for i, line := range lines {
		if i > 0 {
			b.WriteString(`<a:br>` + rPr + `</a:br>`)
		}
		b.WriteString(`<a:r>` + rPr + `<a:t>` + escapeXMLText(line) + `</a:t></a:r>`)
	}
	return b.String()
}

// deltaTextColor returns OOXML solidFill XML for delta column cells.
// Positive values get green, negative values get red.
func deltaTextColor(content string, themes ...*types.ThemeInfo) string {
	value, ok := parseCellNumber(content)
	if !ok || value == 0 {
		return ""
	}
	role, fallback := "positive", "007A33"
	if value < 0 {
		role, fallback = "negative", "CC0000"
	}
	var out bytes.Buffer
	pptx.ResolveColorString(tableSemanticColor(role, fallback, themes...)).WriteTo(&out)
	return out.String()
}

func tableSemanticColor(role, fallback string, themes ...*types.ThemeInfo) string {
	if len(themes) > 0 && themes[0] != nil {
		if color := themes[0].SemanticAccents[role]; color != "" {
			return color
		}
	}
	return fallback
}

// resolveConditionalFill returns an OOXML solidFill element for a conditional
// format rule that the cell's content satisfies, and "" when it does not.
//
// The rule is evaluated, not decorative: a rule that does not match leaves the
// cell with the table's normal fill, which is what "conditional" means
// (go-slide-creator-6hlu).
func resolveConditionalFill(cond *types.ConditionalFormat, content string, themes ...*types.ThemeInfo) string {
	if cond == nil || !conditionalMatches(cond, content) {
		return ""
	}
	fill := cond.Fill
	if fill == "" {
		// Default fills based on rule
		switch cond.Rule {
		case "positive":
			fill = tableSemanticColor("positive", "accent6", themes...)
		case "negative":
			fill = tableSemanticColor("negative", "accent2", themes...)
		default:
			fill = "accent4"
		}
	}
	// Render as scheme color with a light tint (20% saturation)
	if pptx.IsSchemeColor(fill) {
		return fmt.Sprintf(`<a:solidFill><a:schemeClr val="%s"><a:lumMod val="20000"/><a:lumOff val="80000"/></a:schemeClr></a:solidFill>`, fill)
	}
	// Hex color fallback — only emit when the value is a strict 6-digit hex
	// color (optionally prefixed with '#'). Anything else (typos or injection
	// attempts such as `bad"/><a:evil/>`) is dropped so arbitrary text never
	// reaches the srgbClr val attribute.
	hex := strings.TrimPrefix(fill, "#")
	if types.IsHex6(hex) {
		return fmt.Sprintf(`<a:solidFill><a:srgbClr val="%s"/></a:solidFill>`, hex)
	}
	return ""
}

// conditionalMatches reports whether a cell's content satisfies its rule. An
// empty rule means "always": that is how a cell asks for a plain tint, and it
// is the only form that was ever reliable before rules were evaluated.
func conditionalMatches(cond *types.ConditionalFormat, content string) bool {
	text := strings.TrimSpace(content)
	switch cond.Rule {
	case "", types.ConditionalRuleAlways:
		return true
	case types.ConditionalRulePositive:
		n, ok := parseCellNumber(text)
		return ok && n > 0
	case types.ConditionalRuleNegative:
		n, ok := parseCellNumber(text)
		return ok && n < 0
	case types.ConditionalRuleThreshold, types.ConditionalRuleGTE:
		return compareCellNumber(cond.Threshold, text, func(cell, want float64) bool { return cell >= want })
	case types.ConditionalRuleLTE:
		return compareCellNumber(cond.Threshold, text, func(cell, want float64) bool { return cell <= want })
	case types.ConditionalRuleBetween:
		bounds, ok := cond.Threshold.([]float64)
		if !ok || len(bounds) != 2 {
			return false
		}
		n, parsed := parseCellNumber(text)
		lo, hi := bounds[0], bounds[1]
		if lo > hi {
			lo, hi = hi, lo
		}
		return parsed && n >= lo && n <= hi
	case types.ConditionalRuleEquals:
		return cellEquals(cond.Threshold, text)
	case types.ConditionalRuleContains:
		want, ok := cond.Threshold.(string)
		return ok && want != "" && strings.Contains(strings.ToLower(text), strings.ToLower(strings.TrimSpace(want)))
	default:
		// An unrecognised rule applies nothing; validation reports it by name
		// with the allowed list.
		return false
	}
}

// compareCellNumber applies a numeric comparison between the cell and a numeric
// threshold. A non-numeric threshold or cell matches nothing.
func compareCellNumber(threshold any, text string, cmp func(cell, want float64) bool) bool {
	want, ok := numericThreshold(threshold)
	if !ok {
		return false
	}
	n, parsed := parseCellNumber(text)
	return parsed && cmp(n, want)
}

// numericThreshold reads a numeric operand, accepting the string form ("0.5")
// an author may write so a quoted number is not silently inert.
func numericThreshold(threshold any) (float64, bool) {
	switch v := threshold.(type) {
	case float64:
		return v, true
	case string:
		return parseCellNumber(v)
	default:
		return 0, false
	}
}

// cellEquals compares the cell's text with the threshold, case- and
// space-insensitively, and numerically when both sides are numbers (so 0.5
// matches a cell of "50%").
func cellEquals(threshold any, text string) bool {
	switch v := threshold.(type) {
	case string:
		if strings.EqualFold(strings.TrimSpace(v), text) {
			return true
		}
		want, okW := parseCellNumber(v)
		got, okG := parseCellNumber(text)
		return okW && okG && want == got
	case float64:
		got, ok := parseCellNumber(text)
		return ok && got == v
	default:
		return false
	}
}

// cellNumberRe captures the first number in a cell, with an optional sign,
// thousands separators and a decimal part. Currency symbols, units and a
// trailing percent sign are ignored.
var cellNumberRe = regexp.MustCompile(`-?\d[\d,\s]*(?:\.\d+)?`)

// parseCellNumber reads the number a table cell states: "+5%", "(3.2)",
// "EUR 1,186.4M" and "-0.5" all resolve. Accounting parentheses mean negative.
// A percent sign is a unit, not a scale: "50%" is 50, so a threshold written
// for percentages is written in the same units the cell shows.
func parseCellNumber(content string) (float64, bool) {
	text := strings.ReplaceAll(strings.TrimSpace(content), "−", "-")
	if text == "" {
		return 0, false
	}
	negative := strings.HasPrefix(text, "(") && strings.HasSuffix(text, ")")
	match := cellNumberRe.FindString(text)
	if match == "" {
		return 0, false
	}
	cleaned := strings.NewReplacer(",", "", " ", "", "\u00a0", "").Replace(match)
	n, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, false
	}
	if negative && n > 0 {
		n = -n
	}
	return n, true
}

// cellBorderOverrides controls which borders to suppress for merged cells.
type cellBorderOverrides struct {
	suppressTop     bool
	suppressBottom  bool
	totalsTopBorder bool // When true, render a dk1 top border for totals row
}

// highlightColumnFillXML is the fill of a highlight_column body cell: the
// template's primary fill at a 20% tint, not a fixed accent3, which is an
// unrelated hue on most themes — blue (#1565C0) on a green theme
// (go-slide-creator-290o9). The slot is the one patterns default
// to and list_templates reports as color_roles.primary_fill. The renderer that
// knows the template sets it on Style.HighlightAccent; a config carrying a
// theme resolves it here; accent1 when the theme is unknown.
func highlightColumnFillXML(config TableRenderConfig) string {
	slot := config.Style.HighlightAccent
	if slot == "" && config.Theme != nil {
		slot = patterns.PrimaryFill(config.Theme.Colors)
	}
	if slot == "" {
		slot = "accent1"
	}
	return `<a:solidFill><a:schemeClr val="` + slot + `"><a:lumMod val="20000"/><a:lumOff val="80000"/></a:schemeClr></a:solidFill>`
}

// tableRowHighlighted reports whether data row rowIdx (0-based) is one of the
// authored highlight_rows (1-based): tinted like highlight_column and bold,
// the table counterpart of option_matrix's recommended row
// (go-slide-creator-lz9rz).
func tableRowHighlighted(config TableRenderConfig, rowIdx int) bool {
	for _, r := range config.Style.HighlightRows {
		if r == rowIdx+1 {
			return true
		}
	}
	return false
}

// generateCellProperties generates the <a:tcPr> element with borders and fill.
// The overrides parameter controls border suppression for merged cells (nil = no overrides).
// colIdx, isTotalsRow, conditional and cellContent are used for highlight
// column, totals row, and conditional formatting fills — the cell's own content
// is what a conditional rule is evaluated against.
func generateCellProperties(config TableRenderConfig, isHeader bool, rowIdx int, overrides *cellBorderOverrides, colIdx int, isTotalsRow bool, conditional *types.ConditionalFormat, cellContent string, place cellPlace) string {
	var xml strings.Builder
	// anchor="ctr" vertically centers text within the cell, which is especially
	// important for rowspan cells where the merged height is larger than the text.
	xml.WriteString(`<a:tcPr anchor="ctr">`)

	// When use_table_style is set, skip explicit borders and fills entirely
	// so the table style controls all cell appearance.
	if !config.Style.UseTableStyle {
		xml.WriteString(tableCellBordersXML(config, isHeader, rowIdx, colIdx, overrides, isTotalsRow, place))

		// Determine cell fill — priority: conditional > highlight column > header/stripe
		fillXML := ""
		if !isHeader && conditional != nil {
			fillXML = resolveConditionalFill(conditional, cellContent, config.Theme)
		}
		if fillXML == "" && !isHeader && config.Style.HighlightColumn > 0 && colIdx == config.Style.HighlightColumn-1 {
			fillXML = highlightColumnFillXML(config)
		}
		if fillXML == "" && !isHeader && tableRowHighlighted(config, rowIdx) {
			fillXML = highlightColumnFillXML(config)
		}

		if fillXML != "" {
			xml.WriteString(fillXML)
		} else if isHeader {
			hdrBg := effectiveHeaderBackground(config)
			if hdrBg != "none" && hdrBg != "" {
				fill := pptx.ResolveColorString(hdrBg)
				if !fill.IsZero() {
					var cb bytes.Buffer
					fill.WriteTo(&cb)
					xml.WriteString(cb.String())
				}
			} else if config.engineDefault || hdrBg == "none" {
				// Explicit noFill so the referenced table style's firstRow
				// fill never shows through the unfilled header.
				xml.WriteString(`<a:noFill/>`)
			}
		} else if tableStriped(config) && rowIdx%2 == 1 && (!config.templateStyle || config.Style.Striped != nil) {
			// Use accent1 at 15% saturation for a reliably visible alternating stripe.
			xml.WriteString(`<a:solidFill><a:schemeClr val="accent1"><a:lumMod val="15000"/><a:lumOff val="85000"/></a:schemeClr></a:solidFill>`)
		} else if config.engineDefault {
			// No zebra: override the referenced style's band fill.
			xml.WriteString(`<a:noFill/>`)
		}
	}

	xml.WriteString(`</a:tcPr>`)
	return xml.String()
}

// tableCellBordersXML leaves unauthored borders to a defined template style.
func tableCellBordersXML(config TableRenderConfig, isHeader bool, rowIdx, colIdx int, overrides *cellBorderOverrides, isTotalsRow bool, place cellPlace) string {
	if config.engineDefault && config.Style.Borders == "" {
		return engineDefaultBordersXML(isHeader, rowIdx, rowIdx == config.renderRows-1, overrides)
	}
	if !config.templateStyle || config.Style.Borders != "" {
		return generateBorderXMLAt(config.Style.Borders, overrides, tableCellEdges(config, isHeader, rowIdx, colIdx, place))
	}
	if isTotalsRow && (overrides == nil || !overrides.suppressTop) {
		// An authored totals row adds only its top rule to the style.
		return engineDefaultRuleXML("T", engineDefaultHeaderRuleW, false)
	}
	return ""
}

// generateBorderXMLWithOverrides generates border elements based on style,
// with optional overrides for merged cells.
func generateBorderXMLWithOverrides(borderStyle string, overrides *cellBorderOverrides) string {
	return generateBorderXMLAt(borderStyle, overrides, cellEdges{})
}

// cellPlace is the grid extent of a cell: its column and row span (0 reads as
// 1), which the "outer" and "vertical" border modes need.
type cellPlace struct{ colSpan, rowSpan int }

// cellEdges says which sides of a cell lie on the table's outside edge.
type cellEdges struct{ left, right, top, bottom bool }

// tableCellEdges places a cell in the grid: its left edge is the table's left
// edge in column 0, its right edge the table's when its span reaches the last
// grid column; the header row is the top edge and the row whose span reaches
// the last emitted row the bottom (a header-only table's header is both).
func tableCellEdges(config TableRenderConfig, isHeader bool, rowIdx, colIdx int, place cellPlace) cellEdges {
	cols, rows := max(place.colSpan, 1), max(place.rowSpan, 1)
	e := cellEdges{left: colIdx == 0, right: colIdx+cols >= config.gridCols, top: isHeader}
	if isHeader {
		e.bottom = config.renderRows == 0 && rows == 1
	} else {
		e.bottom = rowIdx+rows >= config.renderRows
	}
	return e
}

// generateBorderXMLAt is generateBorderXMLWithOverrides for a cell whose place
// in the grid is known, which "outer" (a frame round the table, no rule
// inside) and "vertical" (rules between columns, none on the frame) need.
func generateBorderXMLAt(borderStyle string, overrides *cellBorderOverrides, at cellEdges) string {
	solidLine := func(side string) string {
		return fmt.Sprintf(`<a:ln%s w="%d" cap="flat" cmpd="sng">`+
			`<a:solidFill><a:schemeClr val="tx1"/></a:solidFill>`+
			`</a:ln%s>`, side, borderWidth, side)
	}
	// Thicker dk1 border for totals row top
	totalsBorderLine := func(side string) string {
		return fmt.Sprintf(`<a:ln%s w="%d" cap="flat" cmpd="sng">`+
			`<a:solidFill><a:schemeClr val="dk1"/></a:solidFill>`+
			`</a:ln%s>`, side, borderWidth, side)
	}
	noLine := func(side string) string {
		return fmt.Sprintf(`<a:ln%s w="0"><a:noFill/></a:ln%s>`, side, side)
	}

	borderFor := func(side string, wantSolid bool) string {
		// Check merge overrides
		if overrides != nil {
			if side == "T" && overrides.suppressTop {
				return noLine(side)
			}
			if side == "T" && overrides.totalsTopBorder {
				return totalsBorderLine(side)
			}
			if side == "B" && overrides.suppressBottom {
				return noLine(side)
			}
		}
		if wantSolid {
			return solidLine(side)
		}
		return noLine(side)
	}

	switch borderStyle {
	case "none":
		return borderFor("L", false) + borderFor("R", false) + borderFor("T", false) + borderFor("B", false)
	case "horizontal":
		// Horizontal-only: top and bottom borders on all rows, no vertical borders anywhere.
		return borderFor("L", false) + borderFor("R", false) + borderFor("T", true) + borderFor("B", true)
	case "outer":
		return borderFor("L", at.left) + borderFor("R", at.right) + borderFor("T", at.top) + borderFor("B", at.bottom)
	case "vertical":
		return borderFor("L", !at.left) + borderFor("R", !at.right) + borderFor("T", false) + borderFor("B", false)
	case "all":
		return borderFor("L", true) + borderFor("R", true) + borderFor("T", true) + borderFor("B", true)
	default:
		return borderFor("L", true) + borderFor("R", true) + borderFor("T", true) + borderFor("B", true)
	}
}

// escapeXMLText escapes special characters for XML text content and strips XML
// 1.0 illegal control characters (see pptx.IsIllegalXMLChar).
func escapeXMLText(s string) string {
	// Preserve the table writer's existing apostrophe entity spelling.
	return strings.ReplaceAll(pptx.EscapeXMLAttr(s), "'", "&apos;")
}

// measureTableCellsFit checks every cell in the table at the configured font
// size and bounds. Returns a patterns.ValidationError with code fit_overflow
// if any cell's text cannot fit within the allocated cell dimensions.
// This is the strict-fit gate: no shrinking, no truncation, just measurement.
func measureTableCellsFit(table *types.TableSpec, config TableRenderConfig) error {
	numCols := len(table.Headers)
	numRows := len(table.Rows) + 1 // +1 for header

	fontPt := float64(config.DefaultSize) / 100.0
	fontName := config.DefaultFont

	// Estimate column widths — use the same proportional algorithm as rendering.
	colWidths, _ := tableSpecColumnWidths(table, config.Bounds.Width, config.DefaultSize, config.DefaultFont)

	// Row height for maxLines calculation.
	var rowHeightEMU int64
	if config.Bounds.Height > 0 {
		rowHeightEMU = config.Bounds.Height / int64(numRows)
		if rowHeightEMU < defaultRowHeight {
			rowHeightEMU = defaultRowHeight
		}
	} else {
		rowHeightEMU = defaultRowHeight
	}

	const defaultLineSpacing = 1.2
	lineHeightPt := fontPt * defaultLineSpacing
	maxLines := int(float64(rowHeightEMU) / (lineHeightPt * float64(types.EMUPerPoint)))
	if maxLines < 1 {
		maxLines = 1
	}

	// Check header cells.
	for hi, header := range table.Headers {
		widthEMU := colWidths[hi]
		m, err := textfit.MeasureRun(header, fontName, fontPt, widthEMU, maxLines)
		if err != nil {
			continue // font cache unavailable — skip strict check
		}
		if !m.Fits {
			return &patterns.ValidationError{
				Pattern: "table",
				Path:    fmt.Sprintf("headers[%d]", hi),
				Code:    patterns.ErrCodeFitOverflow,
				Message: fmt.Sprintf("table: header %q needs %d lines at %.0fpt; cell allows %d (strict-fit refused)", header, m.Lines, fontPt, maxLines),
				Fix:     &patterns.FixSuggestion{Kind: "reduce_text"},
			}
		}
	}

	// Check data cells.
	for ri, row := range table.Rows {
		for ci, cell := range row {
			if cell.Content == "" || ci >= numCols {
				continue
			}
			widthEMU := colWidths[ci]
			m, err := textfit.MeasureRun(cell.Content, fontName, fontPt, widthEMU, maxLines)
			if err != nil {
				continue // font cache unavailable — skip strict check
			}
			if !m.Fits {
				return &patterns.ValidationError{
					Pattern: "table",
					Path:    fmt.Sprintf("rows[%d][%d]", ri, ci),
					Code:    patterns.ErrCodeFitOverflow,
					Message: fmt.Sprintf("table: cell [%d,%d] text needs %d lines at %.0fpt; cell allows %d (strict-fit refused)", ri, ci, m.Lines, fontPt, maxLines),
					Fix:     &patterns.FixSuggestion{Kind: "split_at_row", Params: map[string]any{"row": ri}},
				}
			}
		}
	}

	// Check total row capacity: if there are more rows than fit at this font,
	// strict-fit refuses rather than truncating.
	if config.Bounds.Height > 0 {
		maxVisibleRows := int(config.Bounds.Height / rowHeightEMU)
		if numRows > maxVisibleRows {
			return &patterns.ValidationError{
				Pattern: "table",
				Path:    "rows",
				Code:    patterns.ErrCodeFitOverflow,
				Message: fmt.Sprintf("table: %d rows (incl. header) exceed capacity of %d at %.0fpt (strict-fit refused)", numRows, maxVisibleRows, fontPt),
				Fix:     &patterns.FixSuggestion{Kind: "split_at_row", Params: map[string]any{"row": maxVisibleRows - 1}},
			}
		}
	}

	return nil
}

// tableSpecColumnWidths is shared by strict fit and rendering.
func tableSpecColumnWidths(table *types.TableSpec, width int64, fontSize int, fonts ...string) ([]int64, bool) {
	if widths := types.ResolveTableColumnWidths(table.ColumnWidths, len(table.Headers), width); widths != nil {
		return widenToWordMinimums(widths, table, fontSize, fonts...), false
	}
	return calculateColumnWidthsWithDiag(len(table.Headers), width, table.Headers, table.Rows, fontSize, fonts...)
}

func tableMeasureFont(fonts []string) string {
	if len(fonts) > 0 && fonts[0] != "" {
		return fonts[0]
	}
	return defaultFontFamily
}

// centeredAlignments is n "center" column alignments: a group header label
// sits over the middle of the columns it spans.
func centeredAlignments(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "center"
	}
	return out
}
