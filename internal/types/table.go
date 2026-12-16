package types

import (
	"fmt"
	"math"
	"regexp"
)

// TableSpec represents a parsed markdown table.
type TableSpec struct {
	MinimumFontSize  int           // Internal measured-pattern floor, in hundredths of a point.
	MaxFontSize      int           // Internal measured-pattern ceiling for table growth, in hundredths of a point; 0 for none.
	GrowRowPitch     bool          // Internal measured-pattern opt-in: grow the row pitch to the cell even when the type is already at its ceiling.
	ColumnWidths     []float64     // Optional positive relative column weights, one per header.
	Headers          []string      // Column headers (expanded: merged cells have empty strings)
	HeaderCells      []TableCell   // Header cells with colspan/rowspan info (nil if no merges in header)
	HeaderGroups     []TableCell   // Group header row above Headers: spanning cells expanded to the grid (nil when the table has none)
	Rows             [][]TableCell // Data rows (each row is a slice of cells)
	Style            TableStyle    // Table styling options
	Merges           []CellMerge   // List of merge regions
	ColumnAlignments []string      // Per-column alignment: "left", "center", "right" (from separator row)

	// Alt is the description a screen reader announces for this table. Write
	// one sentence saying what it shows; the engine derives a fallback from
	// the table's own shape (columns by rows, and the column names) when it is
	// absent (go-slide-creator-6e8h).
	Alt string
}

// RowGridWidth is the number of grid columns a data row occupies: each cell
// counts as one column (merge continuations included), and an origin cell
// whose ColSpan has not been expanded into continuations counts as ColSpan.
func RowGridWidth(row []TableCell) int {
	width := 0
	expanded := false
	for _, c := range row {
		if c.IsMerged {
			expanded = true
			break
		}
	}
	for _, c := range row {
		if !expanded && c.ColSpan > 1 {
			width += c.ColSpan
			continue
		}
		width++
	}
	return width
}

// CheckRowWidths reports the first data row that spans more grid columns than
// the table has headers. The header count defines <a:tblGrid>, so such a row
// can never render as a valid table; shorter rows are padded instead
// (go-slide-creator-s1uvj.26). Authored column widths must also match this grid
// and contain only finite positive weights.
func (t *TableSpec) CheckRowWidths() error {
	if t == nil || len(t.Headers) == 0 {
		return nil
	}
	if t.ColumnWidths != nil && ResolveTableColumnWidths(t.ColumnWidths, len(t.Headers), 1000000) == nil {
		return fmt.Errorf("column_widths requires one finite positive number per header")
	}
	for i, row := range t.Rows {
		if w := RowGridWidth(row); w > len(t.Headers) {
			return fmt.Errorf("table row %d spans %d columns (counting col_span) but headers define %d; remove the extra cells or add headers",
				i+1, w, len(t.Headers))
		}
	}
	return t.CheckTextColors()
}

// TableCell represents a single cell in a table.
type TableCell struct {
	// SourceColumn records the one-based authored index before merge expansion.
	SourceColumn int                `json:"-"`
	TextColor    string             // Optional theme or six-digit hex text ink (used by RAG symbols).
	Content      string             // Text content of the cell
	ColSpan      int                // Number of columns this cell spans (default 1)
	RowSpan      int                // Number of rows this cell spans (default 1)
	IsMerged     bool               // True if this cell is part of a merge (not the origin)
	Conditional  *ConditionalFormat // Optional conditional formatting rule
	Bold         bool               // Render the cell's text bold
	// NotBold records an explicit bold:false: the engine-default label-column
	// weight is not drawn on this cell.
	NotBold bool
	// Markup is Content with its inline **bold** / *italic* as <b>/<i> tags
	// ("" when the text has no emphasis). Content stays the plain words, so
	// measurement and matching never see markers.
	Markup   string
	Emphasis string // "good", "bad" or "neutral": a tint from the template's semantic colours
}

// CellMerge represents a merge region in the table.
type CellMerge struct {
	StartRow int // Starting row index (0-based, relative to data rows, not header)
	StartCol int // Starting column index (0-based)
	EndRow   int // Ending row index (inclusive)
	EndCol   int // Ending column index (inclusive)
}

// TableStyle defines table appearance options.
type TableStyle struct {
	HeaderBackground string   // "accent1"-"accent6", "none", or hex color
	Borders          string   // "all", "horizontal", "vertical", "outer", "none" (others draw the full grid and are reported)
	Striped          *bool    // Alternating row colors (nil = default on, explicit false = off)
	StyleID          string   // OOXML table style GUID (e.g., "{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}")
	UseTableStyle    bool     // When true, suppress all explicit formatting and let the table style control appearance
	HighlightColumn  int      // 1-indexed column to highlight with a 20% tint of HighlightAccent (0 = none)
	HighlightAccent  string   // Theme slot the highlight column tints; set by the renderer to the template's primary fill ("" = accent1). Not an input field.
	TotalsRow        bool     // When true, last data row rendered bold with top border
	ColumnTypes      []string // Per-column type: "text", "number", "currency", "percent", "delta"
	HighlightRows    []int    // 1-indexed data rows tinted with HighlightAccent and set bold
}

// ConditionalFormat defines a rule-based cell fill for conditional formatting.
// The rule is evaluated against the cell's own content: a cell that does not
// satisfy it keeps the table's normal fill (go-slide-creator-6hlu).
type ConditionalFormat struct {
	// Rule is one of the ConditionalRule* values. An empty rule means "always",
	// which is how a cell asks for a plain tint.
	Rule string
	// Threshold is the operand the rule compares the cell against: a float64
	// for the numeric rules, a string for equals / contains, and a
	// [2]float64-shaped []float64 for between. It is nil when the rule needs
	// none. Text and numbers are both legitimate here — a RAG table compares
	// against "On track", a variance table against 0 — so this is deliberately
	// untyped rather than a number the parser would reject a string for.
	Threshold any
	// Fill is the scheme color or 6-digit hex applied when the rule matches.
	Fill string
}

// Conditional formatting rules. The vocabulary is closed: an unrecognised rule
// is reported by validation and applies no fill.
const (
	// ConditionalRuleAlways tints the cell unconditionally; it is what an empty
	// rule means, and the form a hand-highlighted cell uses.
	ConditionalRuleAlways = "always"
	// ConditionalRulePositive / Negative read the cell as a number.
	ConditionalRulePositive = "positive"
	ConditionalRuleNegative = "negative"
	// ConditionalRuleThreshold is the historical spelling of gte.
	ConditionalRuleThreshold = "threshold"
	ConditionalRuleGTE       = "gte"
	ConditionalRuleLTE       = "lte"
	ConditionalRuleBetween   = "between"
	// ConditionalRuleEquals / Contains compare the cell's text, case- and
	// space-insensitively. equals also matches numerically when both sides
	// parse as numbers, so 0.5 matches "50%".
	ConditionalRuleEquals   = "equals"
	ConditionalRuleContains = "contains"
)

// ConditionalRules is the closed rule vocabulary, in the order validation
// reports it.
var ConditionalRules = []string{
	ConditionalRuleAlways,
	ConditionalRulePositive,
	ConditionalRuleNegative,
	ConditionalRuleThreshold,
	ConditionalRuleGTE,
	ConditionalRuleLTE,
	ConditionalRuleBetween,
	ConditionalRuleEquals,
	ConditionalRuleContains,
}

// ConditionalRuleKnown reports whether a rule is in the vocabulary. The empty
// rule is known: it means "always".
func ConditionalRuleKnown(rule string) bool {
	if rule == "" {
		return true
	}
	for _, r := range ConditionalRules {
		if r == rule {
			return true
		}
	}
	return false
}

// DefaultTableStyleID is the OOXML GUID for "Medium Style 2 - Accent 1",
// a professional themed table style that adapts to the presentation color scheme.
const DefaultTableStyleID = "{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"

// tableStyleIDPattern matches an OOXML ST_Guid table style identifier: braces
// around five hyphen-separated hexadecimal groups (8-4-4-4-12). This is the
// only shape PowerPoint and stricter readers accept for the value of
// <a:tableStyleId> and the styleId attribute in ppt/tableStyles.xml.
var tableStyleIDPattern = regexp.MustCompile(`^\{[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}\}$`)

// IsValidTableStyleID reports whether id is a GUID-shaped OOXML table style
// identifier. It gates user-authored style_id values before they reach the
// OOXML sinks: any other value — a typo, or an XML attribute/element injection
// attempt such as `bad"&<` — is rejected so raw text can never be emitted into
// <a:tableStyleId> text or a styleId="..." attribute.
func IsValidTableStyleID(id string) bool {
	return tableStyleIDPattern.MatchString(id)
}

// DefaultTableStyle is the style of a table authored without a style block.
// StyleID and appearance properties stay empty until the template is known.
// A defined template default controls appearance; otherwise the renderer draws
// its consulting fallback. Set properties explicitly to override.
var DefaultTableStyle = TableStyle{
	HeaderBackground: "",
	Borders:          "",
	Striped:          nil,
	StyleID:          "",
}

// ResolveTableColumnWidths converts authored positive relative weights to EMU.
// Invalid weights return nil so callers can retain the automatic allocator.
func ResolveTableColumnWidths(weights []float64, columns int, width int64) []int64 {
	if len(weights) != columns || columns == 0 || width < int64(columns) {
		return nil
	}
	largest := 0.0
	for _, w := range weights {
		if w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) {
			return nil
		}
		largest = math.Max(largest, w)
	}
	sum := 0.0
	for _, w := range weights {
		sum += w / largest
	}
	out := make([]int64, columns)
	remaining := width
	for i, w := range weights {
		out[i] = 1 + int64(float64(width-int64(columns))*(w/largest)/sum)
		remaining -= out[i]
	}
	out[columns-1] += remaining
	return out
}

// InvalidTableTextColor identifies the precise authored cell ink field.
type InvalidTableTextColor struct{ Row, Col int }

func (e *InvalidTableTextColor) Error() string {
	return fmt.Sprintf("table rows[%d][%d].text_color must be a theme reference or six-digit hex colour", e.Row, e.Col)
}

var tableInkRE = regexp.MustCompile(`^(?:accent[1-6]|dk[12]|lt[12]|tx[12]|bg[12]|hlink|folHlink|#?[0-9a-fA-F]{6})$`)

func (t *TableSpec) CheckTextColors() error {
	for ri, row := range t.Rows {
		for ci, cell := range row {
			if cell.TextColor != "" && !tableInkRE.MatchString(cell.TextColor) {
				col := ci
				if cell.SourceColumn > 0 {
					col = cell.SourceColumn - 1
				}
				return &InvalidTableTextColor{Row: ri, Col: col}
			}
		}
	}
	return nil
}
