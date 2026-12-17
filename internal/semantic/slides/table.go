package slides

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

// table -> a native table content slide (go-slide-creator-e4h1).
//
// A plain table — the financials, the segment split, the pricing tiers — had no
// kind. The DeckSpec path could express an options × criteria matrix only as
// prose, and capability-gaps probing `kind: table` got "unknown slide kind", so
// the most ordinary business slide there is needed the raw escape hatch.

// TableMaxColumns is the widest table the renderer lays out before the density
// rules complain. Validation shares it so an author hears about a too-wide
// table before the render, not after.
const TableMaxColumns = jsonschema.TDRMaxCols

// TableWideColumns is the widest table validation accepts without advice: a
// frame that holds every column's content draws up to this many.
const TableWideColumns = jsonschema.TDRWideCols

// TableMaxRows is the tallest table (header included) before the same applies.
const TableMaxRows = jsonschema.TDRMaxRows

// CompileTable compiles a table slide to a native table content block: headers,
// rows, optional per-column alignment, an optional highlighted column, and an
// optional totals row. The engine's table renderer does the styling from the
// template's own table style, so nothing here hardcodes a colour.
func CompileTable(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	headers := tableHeaders(in.Body)
	rows := tableRows(in.Body, len(headers))
	if len(headers) == 0 || len(rows) == 0 || in.wantsContent() {
		// Without a header row there is no table to render; the rows still say
		// something, so they degrade to bullets rather than vanishing.
		return compileTableFallback(in, headers, rows)
	}

	table := &jsonschema.TableInput{Headers: headers, Rows: rows, ColumnWidths: TableColumnWidths(in.Body), Alt: visualAltText(in)}
	if alignments := tableColumnAlignments(in.Body, len(headers)); len(alignments) > 0 {
		table.ColumnAlignments = alignments
	}
	if style := tableStyle(in.Body, headers); style != nil {
		table.Style = style
	}
	table.HeaderGroups = tableHeaderGroups(in.Body)

	// The table rides in a one-cell grid on blank-title, the layout every other
	// content kind uses, so the title does not jump (go-slide-creator-ngbnf).
	slide := blankTitleCellSlide(&deckinput.GridCellInput{Table: table})
	links := titleLink(slide, in)
	links = append(links,
		SourceLink{
			RawPath:      in.rawSlide() + blankTitleCellPath + ".table.headers",
			SemanticPath: in.semSlide() + "." + tableHeadersField(in.Body),
		},
		SourceLink{
			RawPath:      in.rawSlide() + blankTitleCellPath + ".table.rows",
			SemanticPath: in.semSlide() + ".rows",
		},
	)

	if len(table.ColumnWidths) > 0 {
		links = append(links, SourceLink{RawPath: in.rawSlide() + blankTitleCellPath + ".table.column_widths", SemanticPath: in.semSlide() + ".column_widths"})
	}

	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// TableFeasible reports whether a table payload will render as a table rather
// than degrade to bullets: it needs a header row and at least one data row.
func TableFeasible(body map[string]any) bool {
	headers := tableHeaders(body)
	return len(headers) > 0 && len(tableRows(body, len(headers))) > 0
}

// UsableTableCounts returns the header and data-row counts that survive
// extraction, so validation counts what compile will render.
func UsableTableCounts(body map[string]any) (columns, rows int) {
	headers := tableHeaders(body)
	return len(headers), len(tableRows(body, len(headers)))
}

// tableHeaderGroups reads the group header row: header_groups (aliases groups,
// column_groups), each a {label, span?} object or a bare label spanning one
// column.
func tableHeaderGroups(body map[string]any) []jsonschema.TableHeaderGroupInput {
	raw, ok := firstList(body, "header_groups", "column_groups", "groups")
	if !ok {
		return nil
	}
	var out []jsonschema.TableHeaderGroupInput
	for _, e := range raw {
		switch t := e.(type) {
		case string:
			out = append(out, jsonschema.TableHeaderGroupInput{Label: strings.TrimSpace(t), Span: 1})
		case map[string]any:
			span := 1
			if n, isNum := t["span"].(float64); isNum && n >= 1 {
				span = int(n)
			} else if n, isInt := t["span"].(int); isInt && n >= 1 {
				span = n
			}
			out = append(out, jsonschema.TableHeaderGroupInput{Label: firstNonEmpty(strField(t, "label"), strField(t, "title"), strField(t, "name")), Span: span})
		}
	}
	return out
}

// tableHeadersField names the payload key the header row came from.
func tableHeadersField(body map[string]any) string {
	if _, ok := body["headers"].([]any); ok {
		return "headers"
	}
	return "columns"
}

// TableHeaderLabels returns the exact column labels a keyed row addresses.
func TableHeaderLabels(body map[string]any) []string {
	return tableHeaders(body)
}

// tableHeaders extracts the header row.
func tableHeaders(body map[string]any) []string {
	for _, field := range []string{"headers", "columns"} {
		if headers, ok := stringList(body, field); ok && len(headers) > 0 {
			return headers
		}
	}
	return nil
}

// tableRows extracts the data rows. A row is a list of cells, or an object
// keyed by header label — the shape an author reaches for when the columns are
// named. Short rows are padded and long ones are NOT truncated: the renderer
// squares the grid, and silently dropping a cell is worse than a ragged table.
func tableRows(body map[string]any, columns int) [][]jsonschema.TableCellInput {
	raw, ok := body["rows"].([]any)
	if !ok {
		return nil
	}
	headers := tableHeaders(body)
	out := make([][]jsonschema.TableCellInput, 0, len(raw))
	for _, entry := range raw {
		switch t := entry.(type) {
		case []any:
			cells := make([]jsonschema.TableCellInput, 0, len(t))
			for _, cell := range t {
				cells = append(cells, tableCell(cell))
			}
			out = append(out, padTableRow(cells, columns))
		case map[string]any:
			// An object row addresses its cells by header label; a "cells"/"values"
			// list inside one is the list form with a label attached.
			if list, ok := t["cells"].([]any); ok {
				out = append(out, tableRowFromList(list, columns))
				continue
			}
			if list, ok := t["values"].([]any); ok {
				out = append(out, tableRowFromList(list, columns))
				continue
			}
			cells := make([]jsonschema.TableCellInput, 0, len(headers))
			for _, h := range headers {
				cells = append(cells, tableCell(t[h]))
			}
			out = append(out, cells)
		case string:
			// A single-column table's row may be a bare string.
			out = append(out, padTableRow([]jsonschema.TableCellInput{{Content: strings.TrimSpace(t)}}, columns))
		}
	}
	return out
}

// tableRowFromList builds a padded row from a list of cell values.
func tableRowFromList(list []any, columns int) []jsonschema.TableCellInput {
	cells := make([]jsonschema.TableCellInput, 0, len(list))
	for _, cell := range list {
		cells = append(cells, tableCell(cell))
	}
	return padTableRow(cells, columns)
}

// padTableRow pads a short row with empty cells so the grid is square.
func padTableRow(cells []jsonschema.TableCellInput, columns int) []jsonschema.TableCellInput {
	for len(cells) < columns {
		cells = append(cells, jsonschema.TableCellInput{})
	}
	return cells
}

// TableCellKeys are the keys a cell object may carry: the text (content, with
// text / value / label as aliases) and its emphasis. Anything else is dropped,
// so validation reports it at its path (go-slide-creator-lz9rz).
var TableCellKeys = []string{"content", "text", "value", "label", "bold", "emphasis", "text_color", "fill", "conditional"}

// TableEmphases is the closed semantic emphasis vocabulary of a cell, resolved
// through the template's semantic colours by the renderer.
var TableEmphases = []string{"good", "bad", "neutral"}

// tableCell builds one cell: its text, with inline **bold** rendered as bold
// (the markers are not text), and the emphasis keys of a cell object.
func tableCell(v any) jsonschema.TableCellInput {
	cell := jsonschema.TableCellInput{}
	// The author's text keeps its **bold** markers: the table renderer sets
	// the marked span bold and nothing else (types.TableCell.Markup).
	cell.Content = tableCellText(v)
	m, ok := v.(map[string]any)
	if !ok {
		return cell
	}
	if b, ok := m["bold"].(bool); ok {
		cell.Bold = &b
	}
	if e := strings.ToLower(strField(m, "emphasis")); slices.Contains(TableEmphases, e) {
		cell.Emphasis = e
	}
	cell.TextColor = strField(m, "text_color")
	if c, ok := m["conditional"].(map[string]any); ok {
		if raw, err := json.Marshal(c); err == nil {
			var cond jsonschema.ConditionalFormatInput
			if json.Unmarshal(raw, &cond) == nil {
				cell.Conditional = &cond
			}
		}
	} else if fill := strField(m, "fill"); fill != "" {
		cell.Conditional = &jsonschema.ConditionalFormatInput{Rule: "always", Fill: fill}
	}
	return cell
}

// plainCellText is a cell's words without its emphasis markers, for matching
// a row by label or reading a total.
func plainCellText(c jsonschema.TableCellInput) string {
	plain, _ := pptx.SplitEmphasis(c.Content)
	return plain
}

// tableCellText renders one cell value. Numbers keep the author's own literal
// rather than picking up %v's exponent form, and a nil cell is empty, not "-".
func tableCellText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case bool:
		return strconv.FormatBool(t)
	case map[string]any:
		return firstNonEmpty(strField(t, "content"), strField(t, "text"), strField(t, "value"), strField(t, "label"))
	}
	return fmt.Sprintf("%v", v)
}

// tableColumnAlignments resolves per-column alignment to the words the table
// renderer reads ("left" / "center" / "right"), accepting both those words and
// the shape-grid codes an author may carry over from a shape_grid text block.
func tableColumnAlignments(body map[string]any, columns int) []string {
	values, ok := stringList(body, "column_alignments")
	if !ok || len(values) == 0 {
		return nil
	}
	out := make([]string, 0, columns)
	for i := 0; i < columns; i++ {
		if i >= len(values) {
			out = append(out, "left")
			continue
		}
		out = append(out, tableAlignment(values[i]))
	}
	return out
}

// tableAlignment normalizes an alignment word. The renderer's own vocabulary is
// "left" / "center" / "right" (generator.alignmentToOOXML); anything else falls
// back to left rather than silently producing a code the renderer ignores.
func tableAlignment(word string) string {
	switch strings.ToLower(strings.TrimSpace(word)) {
	case "r", "right", "end":
		return "right"
	case "c", "ctr", "center", "centre", "middle":
		return "center"
	default:
		return "left"
	}
}

// tableStyle builds the table's style block from the payload's emphasis fields:
// a highlighted column (by header name or index) and a totals row.
func tableStyle(body map[string]any, headers []string) *jsonschema.TableStyleInput {
	style := &jsonschema.TableStyleInput{}
	set := false

	if idx, ok := tableHighlightColumn(body, headers); ok {
		// The renderer's highlight_column is 1-based; 0 means "none".
		style.HighlightColumn = idx + 1
		set = true
	}
	rows := tableRows(body, len(headers))
	if totals, ok := body["totals_row"].(bool); ok && totals {
		// Only the row the author labelled as the total is styled; a plain last
		// line item is never restyled silently (go-slide-creator-pwrlu).
		if i, found := tableTotalRow(rows); found {
			if i == len(rows)-1 {
				style.TotalsRow = true
			} else {
				style.HighlightRows = append(style.HighlightRows, i+1)
			}
			set = true
		}
	}
	if types, ok := stringList(body, "column_types"); ok && len(types) > 0 {
		style.ColumnTypes = types
		set = true
	}
	if hl := tableHighlightRows(body, rows); len(hl) > 0 {
		for _, r := range hl {
			if !slices.Contains(style.HighlightRows, r) {
				style.HighlightRows = append(style.HighlightRows, r)
			}
		}
		slices.Sort(style.HighlightRows)
		set = true
	}
	if !set {
		return nil
	}
	return style
}

var tableTotalLabel = regexp.MustCompile(`^(?:grand\s+|net\s+|overall\s+)?(?:totals?|sum|subtotal|sub-total|gesamt)\b`)

// tableTotalRow finds the row whose first cell labels it a total (the last
// such row wins), the row totals_row marks.
func tableTotalRow(rows [][]jsonschema.TableCellInput) (int, bool) {
	for i := len(rows) - 1; i >= 0; i-- {
		if len(rows[i]) > 0 && tableTotalLabel.MatchString(strings.ToLower(strings.TrimSpace(plainCellText(rows[i][0])))) {
			return i, true
		}
	}
	return 0, false
}

// TableTotalsRowUnmatched reports totals_row set with no row labelled as a total.
func TableTotalsRowUnmatched(body map[string]any) bool {
	if on, _ := body["totals_row"].(bool); !on {
		return false
	}
	_, found := tableTotalRow(tableRows(body, len(tableHeaders(body))))
	return !found
}

// tableHighlightRefs lists the authored row references: highlight_rows (a list
// or one value) and highlight_row, each a 0-based index or a cell's text.
func tableHighlightRefs(body map[string]any) []any {
	var refs []any
	for _, field := range []string{"highlight_rows", "highlight_row"} {
		switch t := body[field].(type) {
		case nil:
		case []any:
			refs = append(refs, t...)
		default:
			refs = append(refs, t)
		}
	}
	return refs
}

// tableHighlightRows resolves highlight_rows to the renderer's 1-based data
// rows: an index, or the text of a cell in the row (the first column wins).
func tableHighlightRows(body map[string]any, rows [][]jsonschema.TableCellInput) []int {
	var out []int
	for _, ref := range tableHighlightRefs(body) {
		if i, ok := tableRowRef(ref, rows); ok && !slices.Contains(out, i+1) {
			out = append(out, i+1)
		}
	}
	slices.Sort(out)
	return out
}

// TableUnresolvedHighlightRows names each authored row reference that matches
// no row, so validation can say the highlight will not render.
func TableUnresolvedHighlightRows(body map[string]any) []string {
	rows := tableRows(body, len(tableHeaders(body)))
	var out []string
	for _, ref := range tableHighlightRefs(body) {
		if _, ok := tableRowRef(ref, rows); !ok {
			out = append(out, fmt.Sprint(ref))
		}
	}
	return out
}

func tableRowRef(ref any, rows [][]jsonschema.TableCellInput) (int, bool) {
	if i, ok := optionMatrixIndexValue(ref, len(rows)); ok {
		return i, true
	}
	label, ok := ref.(string)
	if !ok {
		return 0, false
	}
	label = strings.TrimSpace(label)
	for col := 0; ; col++ {
		more := false
		for i, row := range rows {
			if col < len(row) {
				more = true
				if strings.EqualFold(plainCellText(row[col]), label) {
					return i, true
				}
			}
		}
		if !more {
			return 0, false
		}
	}
}

// tableHighlightColumn resolves the emphasised column by header label or index.
func tableHighlightColumn(body map[string]any, headers []string) (int, bool) {
	for _, field := range []string{"highlight_column", "highlight_col"} {
		v, ok := body[field]
		if !ok {
			continue
		}
		if idx, ok := optionMatrixIndexValue(v, len(headers)); ok {
			return idx, true
		}
		label, ok := v.(string)
		if !ok {
			continue
		}
		for i, h := range headers {
			if strings.EqualFold(strings.TrimSpace(label), h) {
				return i, true
			}
		}
	}
	return 0, false
}

// compileTableFallback renders the rows as bullets when there is no header row
// to build a table from, so the content still reaches the slide.
func compileTableFallback(in Input, headers []string, rows [][]jsonschema.TableCellInput) (*deckinput.SlideInput, []SourceLink, error) {
	bullets := make([]string, 0, len(rows))
	for _, row := range rows {
		parts := make([]string, 0, len(row))
		for i, cell := range row {
			if cell.Content == "" {
				continue
			}
			if i < len(headers) && headers[i] != "" {
				parts = append(parts, headers[i]+": "+cell.Content)
				continue
			}
			parts = append(parts, cell.Content)
		}
		if len(parts) > 0 {
			bullets = append(bullets, strings.Join(parts, "; "))
		}
	}
	if len(bullets) == 0 {
		bullets = headers
	}
	return contentFallback(in, "rows", bullets)
}

// TableColumnWidths returns positive relative column weights, preserving the
// authored proportions through native-table compilation.
func TableColumnWidths(body map[string]any) []float64 {
	raw, ok := body["column_widths"].([]any)
	if !ok {
		return nil
	}
	widths := make([]float64, len(raw))
	for i, value := range raw {
		switch n := value.(type) {
		case float64:
			widths[i] = n
		case int:
			widths[i] = float64(n)
		}
	}
	return widths
}
