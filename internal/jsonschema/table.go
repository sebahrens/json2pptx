package jsonschema

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Table density rule (TDR) thresholds. TDRMaxRows counts the header: ten
// logical rows is what the compact row pitch (generator.compactRowHeight,
// about 0.3in at 12pt) holds on the shortest shipped body with a takeaway
// band; the renderer's measured row plan (table_rows_truncated) is the real
// guard above and below it (go-slide-creator-plg7r).
const (
	TDRMaxRows = 10
	TDRMaxCols = 6
	// TDRWideCols is the widest table a measured frame may hold: up to it,
	// columns that fit their content are not flagged.
	TDRWideCols  = 8
	TDRMinFontPt = 9
)

// TableInput represents a table with headers, rows, and optional styling.
type TableInput struct {
	// MinimumFontSize is an internal readable floor set by measured native matrices.
	MinimumFontSize int `json:"-"`
	// MaxFontSize caps the table's grow-to-fill step (hundredths of a point).
	MaxFontSize int `json:"-"`
	// GrowRowPitch lets the row pitch fill the cell when the type cannot grow.
	GrowRowPitch     bool               `json:"-"`
	ColumnWidths     []float64          `json:"column_widths,omitempty"`
	Headers          []string           `json:"headers"`
	Rows             [][]TableCellInput `json:"rows"`
	Style            *TableStyleInput   `json:"style,omitempty"`
	ColumnAlignments []string           `json:"column_alignments,omitempty"`
	// Alt is the description a screen reader announces for the table. One
	// sentence saying what it shows; without it the engine derives one from
	// the table's shape and column names (go-slide-creator-6e8h).
	Alt string `json:"alt,omitempty"`
	// HeaderGroups is a second header row above Headers: each group labels
	// Span consecutive columns. The spans cover the columns once; a shortfall is
	// left blank, an excess is clipped. The group row repeats with the header
	// when a long table continues.
	HeaderGroups []TableHeaderGroupInput `json:"header_groups,omitempty"`
}

// TableHeaderGroupInput is one label spanning Span columns (default 1) of a
// table's group header row; an empty Label is a blank cell.
type TableHeaderGroupInput struct {
	Label string `json:"label"`
	Span  int    `json:"span,omitempty"`
}

// ToTableSpec converts TableInput to types.TableSpec.
func (t *TableInput) ToTableSpec() *types.TableSpec {
	if t == nil {
		return nil
	}
	spec := &types.TableSpec{
		Headers:          t.Headers,
		MinimumFontSize:  t.MinimumFontSize,
		MaxFontSize:      t.MaxFontSize,
		GrowRowPitch:     t.GrowRowPitch,
		ColumnWidths:     t.ColumnWidths,
		ColumnAlignments: t.ColumnAlignments,
		Alt:              t.Alt,
	}
	for _, row := range t.Rows {
		cells := make([]types.TableCell, len(row))
		for j, cell := range row {
			plain, markup := pptx.SplitEmphasis(cell.Content)
			cells[j] = types.TableCell{
				SourceColumn: j + 1,
				Content:      plain,
				Markup:       markup,
				TextColor:    cell.TextColor,
				Bold:         cell.Bold != nil && *cell.Bold,
				NotBold:      cell.Bold != nil && !*cell.Bold,
				Emphasis:     cell.Emphasis,
				ColSpan:      cell.ColSpan,
				RowSpan:      cell.RowSpan,
			}
			if cell.Conditional != nil {
				threshold, _ := cell.Conditional.ThresholdValue()
				cells[j].Conditional = &types.ConditionalFormat{
					Rule:      cell.Conditional.Rule,
					Threshold: threshold,
					Fill:      cell.Conditional.Fill,
				}
			}
		}
		spec.Rows = append(spec.Rows, cells)
	}
	spec.Rows = expandCellSpans(spec.Rows, len(t.Headers))
	spec.HeaderGroups = headerGroupCells(t.HeaderGroups, len(t.Headers))
	if t.Style != nil {
		spec.Style = types.TableStyle{
			Borders:         t.Style.Borders,
			Striped:         t.Style.Striped, // nil means unset (default banding on)
			UseTableStyle:   t.Style.UseTableStyle,
			StyleID:         t.Style.StyleID,
			HighlightColumn: t.Style.HighlightColumn,
			TotalsRow:       t.Style.TotalsRow,
			ColumnTypes:     t.Style.ColumnTypes,
			HighlightRows:   t.Style.HighlightRows,
		}
		if t.Style.HeaderBackground != nil {
			spec.Style.HeaderBackground = *t.Style.HeaderBackground
		}
	} else {
		spec.Style = types.DefaultTableStyle
	}
	return spec
}

// TableCellInput supports both string shorthand and full object form.
type TableCellInput struct {
	TextColor   string                  `json:"text_color,omitempty"`
	Content     string                  `json:"content"`
	ColSpan     int                     `json:"col_span,omitempty"`
	RowSpan     int                     `json:"row_span,omitempty"`
	Conditional *ConditionalFormatInput `json:"conditional,omitempty"`
	// Bold renders the cell's text bold; Emphasis tints it good / bad / neutral
	// from the template's semantic colours (go-slide-creator-lz9rz).
	// A nil Bold leaves the weight to the table's style; false switches the
	// engine's label-column weight off for this cell.
	Bold     *bool  `json:"bold,omitempty"`
	Emphasis string `json:"emphasis,omitempty"`
}

// UnmarshalJSON supports string shorthand: "cell text" or {"content":"cell text","col_span":2}.
func (c *TableCellInput) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		c.Content = s
		c.ColSpan = 1
		c.RowSpan = 1
		return nil
	}
	type alias TableCellInput
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return fmt.Errorf("TableCellInput must be string or {content, col_span, row_span}: %w", err)
	}
	*c = TableCellInput(a)
	if c.ColSpan == 0 {
		c.ColSpan = 1
	}
	if c.RowSpan == 0 {
		c.RowSpan = 1
	}
	return nil
}

// TableStyleInput maps to types.TableStyle.
type TableStyleInput struct {
	HeaderBackground *string  `json:"header_background,omitempty"`
	Borders          string   `json:"borders,omitempty"`
	Striped          *bool    `json:"striped,omitempty"`
	UseTableStyle    bool     `json:"use_table_style,omitempty"`
	StyleID          string   `json:"style_id,omitempty"`
	HighlightColumn  int      `json:"highlight_column,omitempty"`
	TotalsRow        bool     `json:"totals_row,omitempty"`
	ColumnTypes      []string `json:"column_types,omitempty"`
	// HighlightRows are 1-based data rows tinted and bolded like the
	// option_matrix recommended row (go-slide-creator-lz9rz).
	HighlightRows []int `json:"highlight_rows,omitempty"`

	// StyleIDFromDefaults and HeaderBackgroundFromDefaults record that the table
	// wrote no value of its own and took the deck-level defaults.table_style
	// one, so a finding about the value names the field the author wrote.
	StyleIDFromDefaults          bool `json:"-"`
	HeaderBackgroundFromDefaults bool `json:"-"`
}

// ConditionalFormatInput represents a conditional formatting rule for a cell.
//
// Threshold is deliberately untyped: a float64 would abort the WHOLE deck at
// parse time on the natural RAG rule {"rule":"equals","threshold":"On track"},
// with a Go type error that names the wrong struct and no path
// (go-slide-creator-6hlu). Whatever JSON the author wrote is kept here and
// interpreted per rule.
type ConditionalFormatInput struct {
	Rule      string          `json:"rule"`
	Threshold json.RawMessage `json:"threshold,omitempty"`
	Fill      string          `json:"fill,omitempty"`
}

// ThresholdValue decodes the authored threshold into the operand the renderer
// compares against: a float64, a string, or a []float64 for "between". It
// returns nil when there is none, and ok=false when the JSON is a shape no rule
// can use (an object, say), which validation reports at the threshold's path.
func (c *ConditionalFormatInput) ThresholdValue() (value any, ok bool) {
	if c == nil || len(c.Threshold) == 0 {
		return nil, true
	}
	var num float64
	if err := json.Unmarshal(c.Threshold, &num); err == nil {
		return num, true
	}
	var text string
	if err := json.Unmarshal(c.Threshold, &text); err == nil {
		return text, true
	}
	var pair []float64
	if err := json.Unmarshal(c.Threshold, &pair); err == nil && len(pair) == 2 {
		return pair, true
	}
	var b bool
	if err := json.Unmarshal(c.Threshold, &b); err == nil {
		return strconv.FormatBool(b), true
	}
	return nil, false
}

// LogicalRowCount returns the effective row count for this table, accounting
// for multiline cells. The count includes the header row.
func (t *TableInput) LogicalRowCount() int {
	if t == nil || len(t.Headers) == 0 {
		return 0
	}
	logicalRows := len(t.Rows) + 1 // +1 for header row
	for _, row := range t.Rows {
		for _, cell := range row {
			logicalRows += CellExtraLogicalRows(cell.Content)
		}
	}
	return logicalRows
}

// commaListWrapChars is the cell length from which a comma-separated list
// is counted as one logical row per item: a shorter list ("size, growth,
// segments") sits on one line of a 12pt column and is not refused as
// three rows (go-slide-creator-plg7r). Longer lists wrap item by item.
const commaListWrapChars = 48

// CellExtraLogicalRows returns the number of extra logical rows a cell's
// content contributes beyond 1. A cell with N newlines contributes N extra rows.
// A cell of commaListWrapChars or more with a comma-separated list of ≥3 items
// contributes (items-1) extra rows. The higher of the two counts is used.
//
// This matches the multiline cell counting rule in the generate-deck skill:
// effective logical rows = max(line_count, comma_items).
func CellExtraLogicalRows(content string) int {
	if content == "" {
		return 0
	}

	// Count newline-separated lines.
	lineCount := strings.Count(content, "\n") + 1

	// Count comma-separated items (only if ≥3 and the cell is long enough
	// to wrap).
	commaItems := 0
	parts := strings.Split(content, ",")
	if len(parts) >= 3 && len([]rune(content)) >= commaListWrapChars {
		// Verify these look like list items (non-empty after trim).
		count := 0
		for _, p := range parts {
			if strings.TrimSpace(p) != "" {
				count++
			}
		}
		if count >= 3 {
			commaItems = count
		}
	}

	// Effective logical row count for this cell.
	effective := int(math.Max(float64(lineCount), float64(commaItems)))

	// Extra rows beyond the 1 row the cell already occupies.
	if effective <= 1 {
		return 0
	}
	return effective - 1
}

// takeCoveredContinuation returns the continuation cell for a grid column a
// vertical span from an earlier row still covers, consuming one row of that
// coverage. The interior column of a rectangle merge gets a horizontal
// continuation (horizontal wins).
func takeCoveredContinuation(covered, hSpanOf map[int]int, col int) (types.TableCell, bool) {
	n := covered[col]
	if n <= 0 {
		return types.TableCell{}, false
	}
	covered[col] = n - 1
	cont := types.TableCell{IsMerged: true, RowSpan: 0, ColSpan: 1}
	if hSpanOf[col] == 0 {
		cont.ColSpan = 0
	}
	return cont, true
}

// expandCellSpans materialises the continuation cells a merge requires.
//
// ECMA-376 expresses a merge as a gridSpan/rowSpan on the origin cell PLUS an
// explicit placeholder <a:tc hMerge="1"/> or <a:tc vMerge="1"/> for every grid
// column the merge covers, so each <a:tr> still carries exactly one <a:tc> per
// <a:gridCol>. The generator already knew how to emit those placeholders (the
// cell.IsMerged branches in generateDataCell / generateHeaderRowWithMerges) but
// nothing ever set IsMerged from JSON input, so the branch was dead: a col_span
// row emitted 3 cells against 5 grid columns and LibreOffice dropped the text
// of the second merged cell, painting it as an empty block
// (go-slide-creator-chvf).
//
// The pass walks each row against a grid-occupancy model. Positions covered by
// a span reuse an author-supplied empty filler cell when there is one — decks
// in the wild pad rowspans by hand — and get a synthetic continuation
// otherwise. Rows that already carry IsMerged cells are left untouched, so
// re-converting an expanded spec is a no-op.
//
// When numCols > 0 a row whose cells run out before the grid width is padded
// to numCols: columns a vertical span still covers get their continuation,
// the rest get an empty cell. A short row otherwise rendered fewer <a:tc> than
// <a:gridCol> and failed OOXML_INVALID_TABLE (go-slide-creator-s1uvj.26).
// Rows wider than numCols are left as they are; types.TableSpec.CheckRowWidths
// reports them.
func expandCellSpans(rows [][]types.TableCell, numCols int) [][]types.TableCell {
	if len(rows) == 0 {
		return rows
	}
	for _, row := range rows {
		for _, c := range row {
			if c.IsMerged {
				return rows // already expanded
			}
		}
	}

	// covered[col] counts how many further rows a vertical span still covers,
	// and hSpanOf[col] carries that span's horizontal width so a rectangle
	// merge gets a placeholder at every position it covers.
	covered := map[int]int{}
	hSpanOf := map[int]int{}

	out := make([][]types.TableCell, len(rows))
	for i, row := range rows {
		var expanded []types.TableCell
		col := 0
		src := 0

		emit := func(c types.TableCell) {
			expanded = append(expanded, c)
			col++
		}

		for {
			// Fill any grid columns a span from an earlier row covers.
			if cont, ok := takeCoveredContinuation(covered, hSpanOf, col); ok {
				// Consume an author-supplied empty filler at this position
				// rather than inserting a second cell for it.
				if src < len(row) && row[src].Content == "" && row[src].ColSpan <= 1 && row[src].RowSpan <= 1 {
					src++
				}
				emit(cont)
				continue
			}
			if src >= len(row) {
				if col < numCols {
					emit(types.TableCell{ColSpan: 1, RowSpan: 1})
					continue
				}
				break
			}

			cell := row[src]
			src++
			emit(cell)

			// Reserve the rows this cell's vertical span covers, across every
			// column its horizontal span covers.
			if cell.RowSpan > 1 {
				covered[col-1] = cell.RowSpan - 1
				hSpanOf[col-1] = cell.ColSpan
			}
			for k := 1; k < cell.ColSpan; k++ {
				emit(types.TableCell{IsMerged: true, ColSpan: 0, RowSpan: 1})
				if cell.RowSpan > 1 {
					covered[col-1] = cell.RowSpan - 1
					hSpanOf[col-1] = 0
				}
			}
		}

		out[i] = expanded
	}
	return out
}

// LogicalRowCountAtWidth measures authored column proportions at their actual
// frame width. A row occupies its tallest cell, rather than summing every
// cell's wrapping. Tables without explicit widths keep the legacy heuristic.
func (t *TableInput) LogicalRowCountAtWidth(width int64) int {
	if t == nil {
		return 0
	}
	widths := types.ResolveTableColumnWidths(t.ColumnWidths, len(t.Headers), width)
	if widths == nil {
		return t.LogicalRowCount()
	}
	rowLines := func(cells []types.TableCell) int {
		lines := 1
		for i, cell := range cells {
			if i >= len(widths) || cell.IsMerged {
				continue
			}
			cellWidth := int64(0)
			for j := i; j < i+max(cell.ColSpan, 1) && j < len(widths); j++ {
				cellWidth += widths[j]
			}
			if measured, err := textfit.MeasureRun(cell.Content, "Calibri", 12, cellWidth, 0); err == nil {
				lines = max(lines, measured.Lines)
			}
		}
		return lines
	}
	headers := make([]types.TableCell, len(t.Headers))
	for i, header := range t.Headers {
		headers[i] = types.TableCell{Content: header}
	}
	total := rowLines(headers)
	for _, row := range t.ToTableSpec().Rows {
		total += rowLines(row)
	}
	return total
}

// headerGroupCells expands a group header row to the table's grid: each group
// is one origin cell with its ColSpan followed by merged continuations, the
// shape the renderer's merged header row writes. Columns the groups do not
// reach are blank cells; spans past the last column are clipped.
func headerGroupCells(groups []TableHeaderGroupInput, columns int) []types.TableCell {
	if len(groups) == 0 || columns == 0 {
		return nil
	}
	cells := make([]types.TableCell, 0, columns)
	for _, g := range groups {
		span := max(g.Span, 1)
		span = min(span, columns-len(cells))
		if span <= 0 {
			break
		}
		cells = append(cells, types.TableCell{Content: g.Label, ColSpan: span, RowSpan: 1})
		for i := 1; i < span; i++ {
			cells = append(cells, types.TableCell{IsMerged: true, ColSpan: 0, RowSpan: 1})
		}
	}
	for len(cells) < columns {
		cells = append(cells, types.TableCell{ColSpan: 1, RowSpan: 1})
	}
	return cells
}
