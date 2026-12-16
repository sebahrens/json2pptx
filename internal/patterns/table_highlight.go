package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

// ---------------------------------------------------------------------------
// table-highlight pattern — options × criteria evaluation matrix with Harvey
// balls, RAG dots or short text, a highlighted (recommended) option row and an
// optional highlighted criterion column.
// ---------------------------------------------------------------------------
//
// Layout:
//
//     Option        Cost   Speed   Risk        ← unfilled 11pt bold dk1 header
//   ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━    ← 1pt dk1 rule
//     Option A       ◕      ●       ◑
//   ───────────────────────────────────────    ← 0.5pt dk1-at-15% hairline
//   ▌Option B ★      ●      ◕       ●          ← highlighted row: accent 10% + 3pt bar
//   ───────────────────────────────────────
//     Option C       ◔      ◑       ○
//     ● Fully meets  ◑ Partially meets  ○ Does not meet   ← legend
//
// The table follows the engine's consulting table default
// (go-slide-creator-1iiej): no header fill (a highlighted criterion's header
// is set in the accent instead), no zebra banding, no cell gaps, 12pt rows.
// Harvey balls and RAG dots are drawn as inline SVG icons (resolved theme hex
// for Harvey balls, conventional status colours for RAG) centred on the cell
// shape, so the row fill stays behind them. Rows are content-sized from the
// measured option / criterion text and pinned in points (min_height =
// max_height), never padded to fill, and the block is top-anchored under the
// title like a native table.
//
// A table taller than its content area gives up air, never type: row padding
// (rowPadStepsPt), then the header's top padding, option-column width where a
// wider column saves lines, legend height, the highlight tag's own line, a
// last point of row padding and an unworded RAG legend (thLayout.fit).

func init() {
	Default().Register(&tableHighlight{})
}

type tableHighlight struct{}

// Pattern budgets.
const (
	thMinOptions     = 2
	thMaxOptions     = 6
	thMinCriteria    = 2
	thMaxCriteria    = 6
	thNameMax        = 40
	thDetailMax      = 80
	thDenseDetailMax = 60
	thCriterionMax   = 30
	thTextCellMax    = 48
	thLabelMax       = 24
	thLegendMax      = 20

	// No gutters: rules separate the rows and a highlighted row / column
	// reads as one continuous band (go-slide-creator-1iiej).
	thColGapPt = 0.01 // 0 would mean the 8pt grid default
	thRowGapPt = 0.01
	// thHeaderRulePt / thRowRulePt are the rule under the header and the
	// hairline between option rows.
	thHeaderRulePt = 1.0
	thRowRulePt    = 0.5
	// thHighlightBarPt is the accent bar on the highlighted row's left edge.
	thHighlightBarPt = 3.0
	thMinRowPt       = 38.0
	thMinHeaderPt    = 24.0
	// thLegendPt is the height reserved per legend row. It must be generous:
	// the table's rows are scaled down proportionally when they over-fill, and
	// at 32pt the legend cell resolved to ~18pt, leaving a 10pt nested row that
	// shrank its labels to ~2pt (go-slide-creator-z0up).
	thLegendPt = 64.0
	// thLegendCompactPt is the legend row height a table that would not fit
	// its content area steps down to: the nested legend row plus the 4pt
	// sub-grid inset above and below it, and a little slack. Only a table
	// sized with writer-measured rows (thLayout.tight) uses it, and only while
	// any remaining over-fill cannot scale it below that nested row.
	thLegendCompactPt = thLegendRowPt + 2*4 + 2
	// thLegendSwatchPct / thLegendLabelPct are the swatch and label column
	// widths of a legend row, as a percentage of the table. Three entries per
	// row (one scale) leaves room for readable words; six squeezed them to ~3pt.
	thLegendSwatchPct = 2.5
	thLegendLabelPct  = 30.0
	// thLegendRowPt is the height of the nested legend row inside the legend
	// cell, which otherwise collapses and shrinks its labels to illegibility.
	thLegendRowPt = 24.0
	thSymbolPt    = 22.0 // rendered Harvey ball / RAG dot diameter
)

// What a table gives up, after its row padding, before any text shrinks
// (thLayout.fit, go-slide-creator-dwha2). None of it is text height.
const (
	// thLegendSlimRowPt is the nested legend row of a table that does not fit
	// with the compact one: a line of 12pt labels and swatches of the same
	// height, as a table note is set. thLegendSlimPt is its legend row (the
	// nested row plus the 4pt sub-grid inset above and below).
	thLegendSlimRowPt = 17.0
	thLegendSlimPt    = thLegendSlimRowPt + 2*4
	thLegendSlimPadPt = 1.0
	// thHeaderTrimTopPt is the margin above the header labels once the header
	// row gives up its top padding. The row is unfilled, bottom-anchored on
	// its rule and the first thing in the content area, so the padding above
	// its labels is not seen.
	thHeaderTrimTopPt = 1.0
	// thNameColStepsPct are the widths the option column grows by when a
	// wider column keeps the names and details on fewer lines.
	thNameColStepPct = 6.0
	thNameColSteps   = 2
	// thRowPadFloorPt is the top / bottom text margin of the rows once a slim
	// legend is still not enough: a point under the last shared step
	// (rowPadStepsPt) and still over PowerPoint's own table cell margin
	// (0.05 in, 3.6pt).
	thRowPadFloorPt = 4.0
	// thTagSep joins the highlight tag to the option name when the tag gives
	// up its own line.
	thTagSep = " · "
)

// Score scales.
const (
	thScaleHarvey = "harvey"
	thScaleRAG    = "rag"
	thScaleText   = "text"
)

// Conventional RAG status colours (see statusPalette); overrides.rag_colors
// swaps any of them for scheme names or other hex values.
var thDefaultRAG = map[string]string{
	"red":   statusPalette.Red,
	"amber": statusPalette.Amber,
	"green": statusPalette.Green,
}

func (p *tableHighlight) Name() string { return "table-highlight" }
func (p *tableHighlight) Description() string {
	return "Options × criteria evaluation matrix (2-6 × 2-6) scored with Harvey balls, RAG dots or short text, with a highlighted recommended row and optional highlighted criterion column"
}
func (p *tableHighlight) UseWhen() string {
	return "Evaluating 2–6 options against 2–6 criteria where each cell is a rating (Harvey ball 0–4, RAG status, or a short value) and one option is recommended; prefer comparison-2col for two options described in prose, horizontal-bar-with-callouts for a single ranked score per item, and a plain table content block for raw numeric data"
}
func (p *tableHighlight) NotWhen() string {
	return "Only two options described in sentences (use comparison-2col), one score per item (use horizontal-bar-with-callouts), dense numeric data (use a table content block or chart), or more than 6 options / criteria (split the matrix)"
}
func (p *tableHighlight) Version() int      { return 1 }
func (p *tableHighlight) CellsHint() string { return "(2-6 options + header) × (2-6 criteria + name)" }
func (p *tableHighlight) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:      "data-display",
		NarrativeRole: []string{"compare", "evidence", "conclude"},
		PairsWith:     []string{"exec-summary", "comparison-2col", "phase-roadmap"},
		DensityClass:  "high",
		AccentWeight:  "normal",
		DataVisual:    true,
	}
}

func (p *tableHighlight) SupportsInlineMarkdown() bool { return true }

func (p *tableHighlight) ExemplarValues() any {
	one := 1
	return &TableHighlightValues{
		Criteria: []TableHighlightCriterion{{Label: "Cost"}, {Label: "Time to value"}, {Label: "Scalability"}, {Label: "Delivery risk"}},
		Options: []TableHighlightOption{
			{Name: "Build in-house", Detail: "Custom platform", Scores: []TableHighlightScore{"1", "1", "4", "2"}},
			{Name: "Buy SaaS suite", Detail: "Configure and integrate", Scores: []TableHighlightScore{"3", "4", "3", "3"}},
			{Name: "Partner / JV", Detail: "Shared investment", Scores: []TableHighlightScore{"2", "2", "3", "1"}},
		},
		HighlightRow:   &one,
		HighlightLabel: "Recommended",
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// TableHighlightScore is one cell value. JSON numbers and strings are both
// accepted (Harvey levels are usually written as numbers).
type TableHighlightScore string

// UnmarshalJSON accepts a JSON string or number.
func (s *TableHighlightScore) UnmarshalJSON(b []byte) error {
	var str string
	if err := json.Unmarshal(b, &str); err == nil {
		*s = TableHighlightScore(str)
		return nil
	}
	var num json.Number
	if err := json.Unmarshal(b, &num); err != nil {
		return fmt.Errorf("table-highlight: score must be a string or number, got %s", string(b))
	}
	*s = TableHighlightScore(num.String())
	return nil
}

// TableHighlightCriterion is a column: a label plus an optional per-column
// scale overriding values.scale.
type TableHighlightCriterion struct {
	Label string `json:"label"`
	Scale string `json:"scale,omitempty"`
}

// UnmarshalJSON accepts a bare string label or the object form.
func (c *TableHighlightCriterion) UnmarshalJSON(b []byte) error {
	var label string
	if err := json.Unmarshal(b, &label); err == nil {
		*c = TableHighlightCriterion{Label: label}
		return nil
	}
	type plain TableHighlightCriterion
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return fmt.Errorf("table-highlight: criteria entries must be a string or {label, scale}: %w", err)
	}
	*c = TableHighlightCriterion(p)
	return nil
}

// TableHighlightOption is a row: option name, optional one-line detail, and
// one score per criterion.
type TableHighlightOption struct {
	Name   string                `json:"name"`
	Detail string                `json:"detail,omitempty"`
	Scores []TableHighlightScore `json:"scores"`
}

// TableHighlightValues holds the evaluation matrix.
type TableHighlightValues struct {
	Criteria     []TableHighlightCriterion `json:"criteria"`
	Options      []TableHighlightOption    `json:"options"`
	Scale        string                    `json:"scale,omitempty"` // harvey (default) | rag | text
	HighlightRow *int                      `json:"highlight_row,omitempty"`
	// HighlightRows highlights further rows the same way: a recommendation
	// that combines two options marks both (go-slide-creator-3hcw6).
	HighlightRows  []int    `json:"highlight_rows,omitempty"`
	HighlightCol   *int     `json:"highlight_col,omitempty"`
	HighlightLabel string   `json:"highlight_label,omitempty"`
	CornerLabel    string   `json:"corner_label,omitempty"`
	ShowLegend     *bool    `json:"show_legend,omitempty"`
	LegendLabels   []string `json:"legend_labels,omitempty"` // [high, mid, low]
	// LegendLabelsRAG is the wording for the RAG swatches, also [high, mid, low]
	// — i.e. [green, amber, red]. A deck mixing harvey and RAG columns used to
	// reuse LegendLabels for BOTH sets, so a green dot carried the harvey
	// "does not meet" label: a legend that says the opposite of the chart
	// (go-slide-creator-z0up).
	LegendLabelsRAG []string `json:"legend_labels_rag,omitempty"` // [green, amber, red]
}

// TableHighlightOverrides are the pattern-level overrides.
type TableHighlightOverrides struct {
	Accent         string            `json:"accent,omitempty"`
	SemanticAccent string            `json:"semantic_accent,omitempty"`
	HeaderSize     float64           `json:"header_size,omitempty"`
	BodySize       float64           `json:"body_size,omitempty"`
	RAGColors      map[string]string `json:"rag_colors,omitempty"`
}

func (p *tableHighlight) NewValues() any       { return &TableHighlightValues{} }
func (p *tableHighlight) NewOverrides() any    { return &TableHighlightOverrides{} }
func (p *tableHighlight) NewCellOverride() any { return &CellOverride{} }

// The paired name/detail target was measured against the written size (no run
// stored below its role floor) on every shipped template
// (go-slide-creator-n1muf), every shape keeping the uniform 0.5 cm text
// margin. It is guidance for a dense matrix, not a per-field validation limit:
// a sparse row can use its full schema maxima. From four option rows the
// target is the name alone (0), about tableHighlightNameOnlyBudget characters:
// a detail line is then reported only where the table does not fit the
// measured content area (PostExpandWarnings).
func tableHighlightPairedCopyBudget(options, criteria int) int {
	switch {
	case options <= 2:
		return 40
	case options == 3 && criteria <= 3:
		return 36
	case options == 3 && criteria == 4:
		return 32
	case options == 3:
		return 30
	default:
		return 0
	}
}

// thAreaWarning reports a table that does not fit this layout's content area
// even with its rows at the height the writer needs and a compact legend.
// The character budgets are measured against the shipped templates' full
// content areas; a shorter area (a template with a tall title band, or a
// takeaway bar above the table) holds fewer text lines, and the grid would
// shrink the option names below the 12pt floor (go-slide-creator-bzh34).
func thAreaWarning(ctx ExpandContext, v *TableHighlightValues, overrides any) string {
	if ctx.LayoutBounds.Width <= 0 || ctx.LayoutBounds.Height <= 0 || len(v.Options) == 0 || len(v.Criteria) == 0 {
		return "" // no measured content area: the budgets above apply
	}
	ovr := overridesOrZero[TableHighlightOverrides](overrides)
	l := newTHLayout(ctx, v, ovr)
	l.fit()
	// needPt is the least height the table can take: writer-measured rows at
	// their tightest padding, the widest option column that helps, a slim
	// legend and the highlight tag beside its name (thLayout.fit).
	if l.needPt <= l.areaH+0.5 {
		return ""
	}
	return fmt.Sprintf("%s: table-highlight needs about %.0fpt of height at readable sizes but this layout's content area holds %.0fpt — drop the option details or highlight_label, hide the legend (show_legend: false), drop the slide takeaway, or split the table", ErrCodeBodyTooLong, math.Ceil(l.needPt), math.Floor(l.areaH))
}

// tableHighlightNameOnlyBudget is the readable option name from four rows.
const tableHighlightNameOnlyBudget = 30

// TableHighlightTextLimit is the longest text score that keeps its cell to two
// lines at the column width a matrix of this many criteria leaves: the option
// column and the criteria share the slide, so more criteria means narrower
// cells. A longer score is not a pattern error (the cap is thTextCellMax and
// the cell wraps); callers that can fall back to a native table use this to
// choose it before a cell crowds the row (go-slide-creator-et3e3).
func TableHighlightTextLimit(criteria int) int {
	switch {
	case criteria <= 3:
		return thTextCellMax
	case criteria == 4:
		return 40
	case criteria == 5:
		return 32
	default:
		return 26
	}
}

// TableHighlightScoreReadable reports whether a raw score reads on a scale,
// the question table-highlight's validator asks of every cell.
func TableHighlightScoreReadable(raw, scale string) bool {
	if !validScale(scale) {
		return false
	}
	_, ok := parseTableHighlightScore(TableHighlightScore(raw), scale)
	return ok
}

// TableHighlightDetailLimit permits a longer descriptor only when the matrix
// has enough space to widen the option column without crowding score columns.
func TableHighlightDetailLimit(options, criteria int) int {
	if options <= 4 && criteria <= 4 {
		return thDetailMax
	}
	return thDenseDetailMax
}

func (p *tableHighlight) PostExpandWarnings(ctx ExpandContext, values, overrides any) []string {
	v := asPtr[TableHighlightValues](values)
	if v == nil {
		return nil
	}
	var warnings []string
	area := thAreaWarning(ctx, v, overrides)
	if area != "" {
		warnings = append(warnings, area)
	}
	// With the content area measured, the table's own rows say whether a
	// detail line is readable: each is as tall as its written text needs, and
	// a table that fits is written at its sizes. The budget below is the
	// answer for a layout that was not measured; on one that was, it refused
	// five one-line details the area held (go-slide-creator-u8orh).
	fits := area == "" && ctx.LayoutBounds.Width > 0 && ctx.LayoutBounds.Height > 0
	budget := tableHighlightPairedCopyBudget(len(v.Options), len(v.Criteria))
	if budget >= thNameMax {
		return warnings
	}
	if budget == 0 {
		for i, option := range v.Options {
			if !fits && strings.TrimSpace(option.Detail) != "" {
				warnings = append(warnings, fmt.Sprintf("%s: table-highlight options[%d].detail has %d characters; a %d-option matrix holds the option name and no readable detail — drop the details, use 3 or fewer options, or split the table", ErrCodeBodyTooLong, i, runeLen(option.Detail), len(v.Options)))
			}
			if n := runeLen(option.Name); n > tableHighlightNameOnlyBudget {
				warnings = append(warnings, fmt.Sprintf("%s: table-highlight options[%d].name is %d characters; a %d-option matrix holds about %d name characters — shorten the name or split the table", ErrCodeBodyTooLong, i, n, len(v.Options), tableHighlightNameOnlyBudget))
			}
		}
		return warnings
	}
	for i, option := range v.Options {
		// The two paragraphs share a row. The warning names the longer field
		// first with the length it can keep beside the other, so shortening
		// that one field clears it (a patch on the name alone could not clear
		// a 60-character detail).
		nameLen, detailLen := runeLen(option.Name), runeLen(option.Detail)
		if nameLen+detailLen > 2*budget {
			first, firstLen, other, otherLen := "name", nameLen, "detail", detailLen
			if detailLen > nameLen {
				first, firstLen, other, otherLen = "detail", detailLen, "name", nameLen
			}
			warnings = append(warnings, fmt.Sprintf("%s: table-highlight options[%d].%s has %d characters beside a %d-character %s; it holds about %d characters beside that (a %d-option x %d-criterion matrix pairs about %d each when both are populated) — shorten the option's %s, hide the legend, or split the table", ErrCodeBodyTooLong, i, first, firstLen, otherLen, other, 2*budget-otherLen, len(v.Options), len(v.Criteria), budget, first))
		}
	}
	return warnings
}

func (p *tableHighlight) Schema() *Schema {
	scaleEnum := func() *Schema { return EnumSchema(thScaleHarvey, thScaleRAG, thScaleText) }
	criterion := OneOfSchema(
		StringSchema(thCriterionMax),
		ObjectSchema(map[string]*Schema{
			"label": StringSchema(thCriterionMax),
			"scale": scaleEnum().WithDescription("Per-column scale overriding values.scale"),
		}, []string{"label"}).WithAdditionalProperties(false),
	).WithDescription("Criterion column: label string or {label, scale}")

	score := OneOfSchema(NumberSchema(0, 4), StringSchema(thTextCellMax)).
		WithDescription("harvey: 0-4 (or none/quarter/half/three-quarter/full); rag: red/amber/green (r/a/g); text: ≤48 chars, wrapped in the cell; any scale: \"-\" or \"n/a\" for not applicable").WithDefault(0)

	option := ObjectSchema(map[string]*Schema{
		"name":   StringSchema(thNameMax).WithDescription("Option name (≤40 chars); dense paired name/detail targets depend on matrix shape (about 36 each at 3 options; 30 for a name alone from 4 options)"),
		"detail": StringSchema(thDetailMax).WithDescription("Optional descriptor under the name (≤80 chars for up to 4 options × 4 criteria; ≤60 in denser matrices); from 4 options it is kept only where the table fits the content area"),
		"scores": ArraySchema(score, thMinCriteria, thMaxCriteria).WithDescription("One score per criterion, in criteria order"),
	}, []string{"name", "scores"}).WithAdditionalProperties(false).
		WithDescription("Paired name/detail readable characters by option rows x criteria: 2 rows about 40 each; 3 rows with 2-3/4/5-6 criteria about 36/32/30; from 4 rows a detail only where the table fits (name about 30 characters). Sparse rows can use field maxima; fit reports flag copy beyond dense paired targets")

	valuesSchema := ObjectSchema(map[string]*Schema{
		"criteria":          ArraySchema(criterion, thMinCriteria, thMaxCriteria).WithDescription("2-6 criteria (columns)"),
		"options":           ArraySchema(option, thMinOptions, thMaxOptions).WithDescription("2-6 options (rows)"),
		"scale":             scaleEnum().WithDescription("Default cell scale (default harvey)").WithDefault(thScaleHarvey),
		"highlight_row":     IntegerSchema(0, thMaxOptions-1).WithDescription("0-based option row to highlight (recommended option)"),
		"highlight_rows":    ArraySchema(IntegerSchema(0, thMaxOptions-1), 0, thMaxOptions).WithDescription("0-based option rows to highlight when the recommendation combines several options; each gets the tint, the accent bar and highlight_label (added to highlight_row)"),
		"highlight_col":     IntegerSchema(0, thMaxCriteria-1).WithDescription("0-based criterion column to highlight (decisive criterion)"),
		"highlight_label":   StringSchema(thLabelMax).WithDescription("Tag under the highlighted option name (beside it on a tight table), e.g. \"Recommended\""),
		"corner_label":      StringSchema(thLabelMax).WithDescription("Header of the option column (default \"Option\")"),
		"show_legend":       BooleanSchema().WithDescription("Legend row under the table for harvey / rag columns (default true; unset, a tight table drops a default-worded rag legend)"),
		"legend_labels":     ArraySchema(StringSchema(thLegendMax), 3, 3).WithDescription("Legend wording for the Harvey-ball scale, in the order [HIGH, MID, LOW] — the full ball first, the empty ball last. Default: [\"Fully meets\", \"Partially meets\", \"Does not meet\"]."),
		"legend_labels_rag": ArraySchema(StringSchema(thLegendMax), 3, 3).WithDescription("Legend wording for the RAG scale, in the same [HIGH, MID, LOW] order — i.e. [green, amber, red]. Default: [\"Green\", \"Amber\", \"Red\"]. Set this when the deck mixes harvey and rag columns: the two scales get their own legend row and their own words."),
	}, []string{"criteria", "options"}).WithAdditionalProperties(false)

	overridesSchema := ObjectSchema(map[string]*Schema{
		"accent":          StringSchema(0).WithDescription("Accent for the highlighted row / column (default accent1)").WithDefault("accent1"),
		"semantic_accent": semanticAccentSchema(),
		"header_size":     NumberSchema(11, 28).WithDescription("Header font size in points (default 11, the consulting table header)"),
		"body_size":       NumberSchema(12, 28).WithDescription("Option name / text cell font size in points (default 12)"),
		"rag_colors": ObjectSchema(map[string]*Schema{
			"red": StringSchema(0), "amber": StringSchema(0), "green": StringSchema(0),
		}, nil).WithAdditionalProperties(false).WithDescription("Replace the conventional RAG status colours (scheme name or hex)"),
	}, nil).WithAdditionalProperties(false)

	return ObjectSchema(map[string]*Schema{
		"values":         valuesSchema,
		"overrides":      overridesSchema,
		"cell_overrides": CellOverridesSchema("cellOverride"),
	}, []string{"values"}).AsRoot().WithDefs(map[string]*Schema{
		"cellOverride": CellOverrideDefSchema(),
	}).WithDescription("Options × criteria evaluation matrix with Harvey balls / RAG / text cells and a highlighted recommended row")
}

// thNormalizedScore is a parsed cell: kind is the resolved scale or "na".
type thNormalizedScore struct {
	kind  string // harvey | rag | text | na
	level int    // harvey 0-4
	rag   string // red | amber | green
	text  string
}

var thHarveyWords = map[string]int{
	"none": 0, "empty": 0, "quarter": 1, "half": 2,
	"three-quarter": 3, "three-quarters": 3, "three_quarters": 3, "threequarter": 3, "full": 4,
}

var thRAGWords = map[string]string{
	"red": "red", "r": "red", "amber": "amber", "a": "amber", "yellow": "amber",
	"green": "green", "g": "green",
}

// parseTableHighlightScore normalises a raw score for a scale.
func parseTableHighlightScore(raw TableHighlightScore, scale string) (thNormalizedScore, bool) {
	s := strings.TrimSpace(string(raw))
	switch strings.ToLower(s) {
	case "-", "–", "—", "n/a", "na":
		return thNormalizedScore{kind: "na"}, true
	}
	switch scale {
	case thScaleRAG:
		if c, ok := thRAGWords[strings.ToLower(s)]; ok {
			return thNormalizedScore{kind: thScaleRAG, rag: c}, true
		}
		return thNormalizedScore{}, false
	case thScaleText:
		if s == "" || runeLen(s) > thTextCellMax {
			return thNormalizedScore{}, false
		}
		return thNormalizedScore{kind: thScaleText, text: s}, true
	default:
		if lvl, ok := thHarveyWords[strings.ToLower(s)]; ok {
			return thNormalizedScore{kind: thScaleHarvey, level: lvl}, true
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || f != math.Trunc(f) || f < 0 || f > 4 {
			return thNormalizedScore{}, false
		}
		return thNormalizedScore{kind: thScaleHarvey, level: int(f)}, true
	}
}

// TableHighlightScoreRank reads a score on its scale as a 0–1 rank (Harvey
// level / 4, RAG red 0 / amber 0.5 / green 1). It reports false for a text
// score, "n/a", or a value the scale cannot read — cells that carry no order.
func TableHighlightScoreRank(raw TableHighlightScore, scale string) (float64, bool) {
	scale = strings.ToLower(strings.TrimSpace(scale))
	if scale == "" {
		scale = thScaleHarvey
	}
	n, ok := parseTableHighlightScore(raw, scale)
	if !ok {
		return 0, false
	}
	switch n.kind {
	case thScaleHarvey:
		return float64(n.level) / 4, true
	case thScaleRAG:
		return map[string]float64{"red": 0, "amber": 0.5, "green": 1}[n.rag], true
	}
	return 0, false
}

func (v *TableHighlightValues) scaleFor(col int) string {
	if col < len(v.Criteria) && v.Criteria[col].Scale != "" {
		return v.Criteria[col].Scale
	}
	if v.Scale != "" {
		return v.Scale
	}
	return thScaleHarvey
}

func validScale(s string) bool {
	return s == "" || s == thScaleHarvey || s == thScaleRAG || s == thScaleText
}

func (p *tableHighlight) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(p, overrides, p.validate(values, overrides, cellOverrides))
}

func (p *tableHighlight) validate(values, overrides any, cellOverrides map[int]any) error {
	v, err := valuesAs[TableHighlightValues]("table-highlight", values)
	if err != nil {
		return err
	}
	var errs []error
	if overrides != nil {
		ovr, ok := overrides.(*TableHighlightOverrides)
		if !ok {
			errs = append(errs, errWrongType[TableHighlightOverrides]("table-highlight", "overrides", overrides))
		} else {
			errs = append(errs, thValidateRAGColors(ovr.RAGColors)...)
		}
	}
	errs = append(errs, thValidateCriteria(v)...)
	errs = append(errs, thValidateOptions(v)...)
	errs = append(errs, thValidateExtras(v)...)
	if coErr := validateCellOverrideKeys(thName, cellOverrides, len(v.Options), "(index = option row)"); coErr != nil {
		errs = append(errs, coErr)
	}
	return errors.Join(errs...)
}

const thName = "table-highlight"

func thScaleError(path, got string) error {
	return newValidationError(thName, path, ErrCodeUnknownEnum,
		fmt.Sprintf("%s: %s must be one of harvey, rag, text; got %q", thName, path, got),
		UseOneOfFix(path, []string{thScaleHarvey, thScaleRAG, thScaleText}))
}

func thValidateRAGColors(colors map[string]string) []error {
	var errs []error
	for k, c := range colors {
		path := "overrides.rag_colors." + k
		if _, known := thDefaultRAG[k]; !known {
			errs = append(errs, errUnknownKey(thName, "overrides.rag_colors", k, "amber, green, red"))
		} else if !isCardGridColor(c) {
			errs = append(errs, newValidationError(thName, path, ErrCodeOutOfRange,
				fmt.Sprintf("%s: %s must be a scheme colour name or hex, got %q", thName, path, c), ProvideValueFix(path)))
		}
	}
	return errs
}

func thValidateCriteria(v *TableHighlightValues) []error {
	var errs []error
	if !validScale(v.Scale) {
		errs = append(errs, thScaleError("scale", v.Scale))
	}
	checkItemRange(&errs, thName, "criteria", len(v.Criteria), thMinCriteria, thMaxCriteria, "(hint: one criterion is a ranking — use horizontal-bar-with-callouts)", "(hint: group criteria or split the matrix across two slides)")
	for i, c := range v.Criteria {
		path := fmt.Sprintf("criteria[%d]", i)
		checkText(&errs, thName, path+".label", c.Label, thCriterionMax, textRequiredTrimmed)
		if !validScale(c.Scale) {
			errs = append(errs, thScaleError(path+".scale", c.Scale))
		}
	}
	return errs
}

func thValidateOptions(v *TableHighlightValues) []error {
	var errs []error
	checkItemRange(&errs, thName, "options", len(v.Options), thMinOptions, thMaxOptions, "(hint: describe a single option with card-grid or stat-hero)", "(hint: shortlist to 6 options or split across slides)")
	for i, o := range v.Options {
		path := fmt.Sprintf("options[%d]", i)
		checkText(&errs, thName, path+".name", o.Name, thNameMax, textRequiredTrimmed)
		checkText(&errs, thName, path+".detail", o.Detail, TableHighlightDetailLimit(len(v.Options), len(v.Criteria)), textOptional)
		if len(o.Scores) != len(v.Criteria) {
			errs = append(errs, errCountMismatch(thName, path+".scores", len(v.Criteria), len(o.Scores), "(one score per criterion)"))
			continue
		}
		errs = append(errs, thValidateScores(v, path, o.Scores)...)
	}
	return errs
}

func thValidateScores(v *TableHighlightValues, path string, scores []TableHighlightScore) []error {
	var errs []error
	for j, sc := range scores {
		scale := v.scaleFor(j)
		if !validScale(scale) {
			continue // already reported on the criterion
		}
		if _, ok := parseTableHighlightScore(sc, scale); !ok {
			spath := fmt.Sprintf("%s.scores[%d]", path, j)
			errs = append(errs, newValidationError(thName, spath, ErrCodeOutOfRange,
				fmt.Sprintf("%s: %s = %q is not a valid %s score (%s)", thName, spath, string(sc), scale, thScaleHelp(scale)), ProvideValueFix(spath)))
		}
	}
	return errs
}

func thValidateExtras(v *TableHighlightValues) []error {
	var errs []error
	if v.HighlightRow != nil {
		checkRange(&errs, thName, "highlight_row", *v.HighlightRow, 0, len(v.Options)-1)
	}
	for i, row := range v.HighlightRows {
		checkRange(&errs, thName, fmt.Sprintf("highlight_rows[%d]", i), row, 0, len(v.Options)-1)
	}
	if v.HighlightCol != nil {
		checkRange(&errs, thName, "highlight_col", *v.HighlightCol, 0, len(v.Criteria)-1)
	}
	checkText(&errs, thName, "highlight_label", v.HighlightLabel, thLabelMax, textOptional)
	checkText(&errs, thName, "corner_label", v.CornerLabel, thLabelMax, textOptional)
	if len(v.LegendLabels) != 0 && len(v.LegendLabels) != 3 {
		errs = append(errs, errCountMismatch(thName, "legend_labels", 3, len(v.LegendLabels), "([high, mid, low])"))
	}
	for i, l := range v.LegendLabels {
		checkText(&errs, thName, fmt.Sprintf("legend_labels[%d]", i), l, thLegendMax, textOptional)
	}
	if len(v.LegendLabelsRAG) != 0 && len(v.LegendLabelsRAG) != 3 {
		errs = append(errs, errCountMismatch(thName, "legend_labels_rag", 3, len(v.LegendLabelsRAG), "([green, amber, red])"))
	}
	for i, l := range v.LegendLabelsRAG {
		checkText(&errs, thName, fmt.Sprintf("legend_labels_rag[%d]", i), l, thLegendMax, textOptional)
	}
	return errs
}

func thScaleHelp(scale string) string {
	switch scale {
	case thScaleRAG:
		return `red / amber / green, r / a / g, or "-"`
	case thScaleText:
		return fmt.Sprintf("non-empty, ≤%d chars", thTextCellMax)
	default:
		return `integer 0-4, none / quarter / half / three-quarter / full, or "-"`
	}
}

// thLayout is the resolved geometry and styling of one table expansion.
type thLayout struct {
	ctx        ExpandContext
	v          *TableHighlightValues
	ovr        *TableHighlightOverrides
	accent     string
	hlRows     map[int]bool
	hlCol      int
	cols       []float64
	areaW      float64
	areaH      float64
	corner     string
	symbolInk  string
	legend     []string // symbol scales shown in the legend (empty = no legend)
	headerSize float64
	bodySize   float64
	detailSize float64
	headerPt   float64
	rowPt      []float64
	gapsPt     float64
	fixedPt    float64
	legendPt   float64 // height of each legend row
	// tight sizes rows at the height the shape writer needs
	// (writtenFitHeightPt) instead of the pattern estimate with its safety
	// margin; set when the estimated table does not fit the content area.
	tight bool
	// padPt is the top / bottom text margin of the header and option cells
	// when a tight table still does not fit (rowPadStepsPt); 0 keeps the
	// uniform margin.
	padPt float64
	// headTrim, slimLegend and tagInline are what a table at the tightest
	// padding gives up next, in that order (fit): the padding above the header
	// labels, the legend's height, and the highlight tag's own line.
	headTrim, slimLegend, tagInline bool
	// needPt is the least height the table takes when it does not fit its
	// content area even so; 0 for a table that fits.
	needPt float64
}

// legendFloorPt is the least a legend row may be left by the grid's
// scale-down: its nested row and the sub-grid inset around it.
func (l *thLayout) legendFloorPt() float64 {
	if l.slimLegend {
		return thLegendSlimPt
	}
	return thLegendCompactPt
}

// setNameCol sets the option column's width (percent) and shares the rest
// equally among the criteria.
func (l *thLayout) setNameCol(pct float64) {
	n := len(l.v.Criteria)
	l.cols = l.cols[:0]
	l.cols = append(l.cols, pct)
	for i := 0; i < n; i++ {
		l.cols = append(l.cols, (100-pct)/float64(n))
	}
}

// setLegend sets the legend rows and, with them, the rule and gap heights:
// one row per legend scale (go-slide-creator-z0up), plus the header rule and
// the hairlines between option rows.
func (l *thLayout) setLegend(kinds []string) {
	l.legend = kinds
	rowCount := 1 + len(l.v.Options) + len(l.legend) + len(l.v.Options)
	l.gapsPt = thRowGapPt*float64(rowCount-1) + thHeaderRulePt + thRowRulePt*float64(len(l.v.Options)-1)
}

// minRowPt is the least height of an option row: thMinRowPt at the uniform
// margin; with tightened rows, the row's padding less, but never so short that
// a Harvey ball or RAG dot touches the rules above and below it.
func (l *thLayout) minRowPt() float64 {
	return math.Max(thMinRowPt-rowPadTrimPt(l.padPt), thSymbolPt+4)
}

func (l *thLayout) colW(i int) float64 {
	return (l.areaW - thColGapPt*float64(len(l.cols)-1)) * l.cols[i] / 100
}

func (l *thLayout) bodyTotal() float64 {
	t := 0.0
	for _, h := range l.rowPt {
		t += h
	}
	return t
}

func (l *thLayout) total() float64 { return l.fixedPt + l.bodyTotal() }

// newTHLayout resolves column geometry, highlight indices and the legend.
func newTHLayout(ctx ExpandContext, v *TableHighlightValues, ovr *TableHighlightOverrides) *thLayout {
	l := &thLayout{ctx: ctx, v: v, ovr: ovr, accent: ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent), hlRows: map[int]bool{}, hlCol: -1, legendPt: thLegendPt}
	if v.HighlightRow != nil {
		l.hlRows[*v.HighlightRow] = true
	}
	for _, row := range v.HighlightRows {
		l.hlRows[row] = true
	}
	if v.HighlightCol != nil {
		l.hlCol = *v.HighlightCol
	}
	// The name column narrows as criteria are added but never below ~26% so
	// option names stay on one or two lines.
	nCrit := len(v.Criteria)
	nameColPct := 30.0
	switch {
	case nCrit >= 5:
		nameColPct = 26
	case nCrit == 4:
		nameColPct = 28
	}
	if len(v.Options) <= 4 {
		for _, option := range v.Options {
			if runeLen(option.Detail) <= thDenseDetailMax {
				continue
			}
			switch {
			case nCrit <= 3:
				nameColPct = 36
			case nCrit == 4:
				nameColPct = 32
			}
			break
		}
	}
	l.setNameCol(nameColPct)
	l.areaW, l.areaH = sizingAreaPt(ctx)
	l.symbolInk = inkOnLight(ctx, "dk2", 4.5)
	l.corner = v.CornerLabel
	if strings.TrimSpace(l.corner) == "" {
		l.corner = "Option"
	}
	var kinds []string
	if v.ShowLegend == nil || *v.ShowLegend {
		kinds = thLegendKinds(v)
	}
	l.setLegend(kinds)
	return l
}

// thHeaderMaxLines is the lines of a header label the header row is sized to hold.
const thHeaderMaxLines = 2

// thHeaderRenderSlack is how much wider a renderer's face may set a header
// label than the face it was measured in (the same margin the
// SIBLING_SIZE_MISMATCH check uses); a substituted template face gets the
// atomic-token margin instead, which is wider.
const thHeaderRenderSlack = shapegrid.RenderFaceSlack

// thHeaderLineWidthPt is the column width a header label's line count is
// taken at (go-slide-creator-4fz04). Sizing the header row to its labels in
// the measured face goes wrong: "Commercial traction" is one line in the
// stand-in for a wide template face, the renderer wraps it in a box one line
// tall and shrinks that label alone, so the header reads at two sizes
// (a substituted Segoe UI or Tenorite face). Measured at the width the
// renderer may leave, such a label counts as two lines and the row holds
// them: every header keeps the one header size.
func thHeaderLineWidthPt(ctx ExpandContext, colW float64) float64 {
	text := colW - 2*defaultShapeInsetLRPt
	if text <= 0 {
		return colW
	}
	narrowed := text / thHeaderRenderSlack
	if textfit.FontSubstituted(ctx.Theme.BodyFont) {
		narrowed = math.Min(narrowed, textfit.AtomicTokenWidthPt(ctx.Theme.BodyFont, text))
	}
	return narrowed + 2*defaultShapeInsetLRPt
}

// measure sets the header height and body row heights at a type scale:
// uniform ordinary rows (the tallest sets them, so it reads as a table) and
// the highlighted row at its own height (it may carry an extra tag line).
func (l *thLayout) measure(headerSize, bodySize, detailSize float64) {
	ctx, v := l.ctx, l.v
	l.headerSize, l.bodySize, l.detailSize = headerSize, bodySize, detailSize
	// The header labels are siblings at one size, left to the renderer's
	// autofit: the row is as tall as its tallest label at thHeaderLineWidthPt,
	// the width a renderer's own face may leave it.
	if l.tight {
		l.headerPt = thMinHeaderPt
		if l.headTrim {
			l.headerPt = 0
		}
		for j, cell := range l.headerCells() {
			l.headerPt = math.Max(l.headerPt, writtenFitHeightPt(l.ctx.themeFonts(), cell.Shape.Text, thHeaderLineWidthPt(ctx, l.colW(j)), 0))
		}
	} else {
		l.headerPt = math.Max(thMinHeaderPt, sizedBlockHeightPt(ctx, []sizedPara{{text: l.corner, sizePt: headerSize, bold: true}}, thHeaderLineWidthPt(ctx, l.colW(0))))
		for j, c := range v.Criteria {
			l.headerPt = math.Max(l.headerPt, sizedBlockHeightPt(ctx, []sizedPara{{text: c.Label, sizePt: headerSize, bold: true}}, thHeaderLineWidthPt(ctx, l.colW(j+1))))
		}
	}
	// Both measures above can count a label that needs a second line as fitting
	// a one-line row (the writer may shrink it; the stand-in face is narrower), so on a wide
	// template (atlas-multimaster) "Commercial traction" was shrunk alone
	// and the header read at two sizes. The row holds the lines a renderer
	// may leave, unshrunk and in the bold face, at the size the writer writes
	// (it lifts the default 11pt header to its 12pt floor), so a label that
	// fits one line at 11pt but wraps at 12 gets its second line.
	// (go-slide-creator-4fz04)
	writtenPt := shapegrid.EffectiveTextSizePt(headerSize)
	top := l.padPt
	if l.headTrim {
		top = thHeaderTrimTopPt
	}
	topIn, botIn := defaultShapeInsetTBPt, defaultShapeInsetTBPt
	if t, b := rowPadInsets(l.padPt, top-l.padPt); t != nil {
		topIn, botIn = *t, *b
	}
	labels := []string{l.corner}
	for _, c := range v.Criteria {
		labels = append(labels, c.Label)
	}
	for j, label := range labels {
		textW := thHeaderLineWidthPt(ctx, l.colW(j)) - 2*defaultShapeInsetLRPt
		// The row holds two lines; a label of a third (the schema maximum) is
		// left to shrink, as it was, rather than push the body rows down.
		lines := min(measuredLines(label, ctx.Theme.BodyFont, true, writtenPt, textW), thHeaderMaxLines)
		l.headerPt = math.Max(l.headerPt, float64(lines)*writtenPt*contentLineHeight+topIn+botIn)
	}
	rowPt, hlPt := l.minRowPt(), 0.0
	for i, o := range v.Options {
		if l.tight {
			h := l.writtenOptionHeight(i)
			if l.hlRows[i] && v.HighlightLabel != "" && !l.tagInline {
				hlPt = math.Max(hlPt, h)
			} else {
				rowPt = math.Max(rowPt, h)
			}
			continue
		}
		h := l.optionHeight(o, bodySize, detailSize)
		if l.hlRows[i] && v.HighlightLabel != "" {
			hlPt = math.Max(hlPt, h+detailSize*contentLineHeight)
			continue
		}
		rowPt = math.Max(rowPt, h)
	}
	hlPt = math.Max(hlPt, rowPt)
	l.rowPt = make([]float64, len(v.Options))
	for i := range l.rowPt {
		l.rowPt[i] = rowPt
		if l.hlRows[i] {
			l.rowPt[i] = hlPt
		}
	}
	l.fixedPt = l.headerPt + l.gapsPt
	l.fixedPt += float64(len(l.legend)) * l.legendPt
}

// writtenOptionHeight is the height the shape writer needs for option row
// i's name cell and text score cells, without autofit shrink.
func (l *thLayout) writtenOptionHeight(i int) float64 {
	tones := l.tones()
	h := writtenFitHeightPt(l.ctx.themeFonts(), thTextCell(tones.hlRow, "dk1", "l", l.padPt, l.nameParas(i, "dk1", tones.hlRow)).Shape.Text, l.colW(0), 0)
	for j := range l.v.Criteria {
		sc, ok := parseTableHighlightScore(safeScore(l.v.Options[i].Scores, j), l.v.scaleFor(j))
		if ok && sc.kind == thScaleText {
			cell := thScoreCell(l.ctx, sc, fillTone{Color: "none"}, l.symbolInk, l.ovr.RAGColors, l.bodySize, 1, l.padPt)
			h = math.Max(h, writtenFitHeightPt(l.ctx.themeFonts(), cell.Shape.Text, l.colW(j+1), 0))
		}
	}
	return h
}

// optionHeight is the natural height of one option row's name / detail /
// text cells.
func (l *thLayout) optionHeight(o TableHighlightOption, bodySize, detailSize float64) float64 {
	paras := []sizedPara{{text: o.Name, sizePt: bodySize, bold: true}}
	if o.Detail != "" {
		paras = append(paras, sizedPara{text: o.Detail, sizePt: detailSize})
	}
	h := sizedBlockHeightPt(l.ctx, paras, l.colW(0)-6)
	for j := range l.v.Criteria {
		if sc, ok := parseTableHighlightScore(safeScore(o.Scores, j), l.v.scaleFor(j)); ok && sc.kind == thScaleText {
			h = math.Max(h, sizedBlockHeightPt(l.ctx, []sizedPara{{text: sc.text, sizePt: bodySize}}, l.colW(j+1)))
		}
	}
	return h
}

// fit sets the consulting table type scale — 11pt bold header over 12pt
// rows (go-slide-creator-1iiej); explicit header_size / body_size pin it.
// Rows stay content-height: a short table is never padded to fill.
func (l *thLayout) fit() {
	headerSize, bodySize := ResolveSize(l.ovr.HeaderSize, scaleDenseBodyPt), ResolveSize(l.ovr.BodySize, scaleBodyPt)
	if l.growStep() {
		return
	}
	l.measure(headerSize, bodySize, 12)
	if l.total() > l.areaH {
		// Taller than this template's content area (a short layout, or a
		// takeaway band above the table): size rows at the height the writer
		// needs and drop the legend's over-fill reserve. An over-filled grid
		// scales every row down proportionally and the writer then shrinks
		// 12pt option names below the floor (go-slide-creator-bzh34).
		l.tight, l.legendPt = true, thLegendCompactPt
		l.measure(headerSize, bodySize, 12)
		// Still too tall: the padding inside the rows gives way before any
		// text does, the way a six-row table is set (go-slide-creator-vg73u).
		for _, padPt := range rowPadStepsPt {
			if l.total() <= l.areaH {
				break
			}
			l.padPt = padPt
			l.measure(headerSize, bodySize, 12)
		}
		// Still too tall at the tightest padding. What gives way next is still
		// not text (go-slide-creator-dwha2): a five-row status board with a
		// line of detail under each name and a takeaway band was 5 to 35pt
		// taller than the shipped templates' content areas and was refused.
		for _, step := range []func() bool{l.trimHeader, l.widenNameColumn, l.slimTheLegend, l.inlineTag, l.floorRowPad, l.dropDefaultRAGLegend} {
			if l.total() <= l.areaH {
				break
			}
			if step() {
				l.measure(headerSize, bodySize, 12)
			}
		}
		if l.padPt > 0 && l.total() <= l.areaH {
			spreadRowSlack(l.rowPt, l.total(), l.areaH)
		}
		if l.total() > l.areaH {
			l.needPt = l.total()
			// Not even the tightest rows fit (thAreaWarning says so). The grid
			// scales every row down by the same factor, so the rows keep their
			// written height and tightest padding: the text then shrinks by
			// what the table is short of, and the size a refusal reports is
			// that shortfall. Rows at the uniform margin lost the same points
			// from far less text height, and a table 5pt too tall was reported
			// at 6.5pt (go-slide-creator-u8orh).
			l.reserveLegend(headerSize, bodySize)
		}
	}
}

// thGrowSteps are the table type steps above the consulting default, header /
// body / detail, largest first, per the deck's type scale: a short matrix is
// set in 14pt rows (18 under presentation) instead of a strip of 12pt rows
// (go-slide-creator-byh7s). The header labels and the option names are bold
// peers at the default step, so they grow together and share one size at every
// step. Compact has none.
func thGrowSteps(ctx ExpandContext) [][3]float64 {
	switch ctx.typeScaleMode() {
	case typeScalePresentation:
		return [][3]float64{{scaleLeadPt, scaleLeadPt, scaleSubheadPt}, {scaleSubheadPt, scaleSubheadPt, scaleBodyPt}}
	case typeScaleCompact:
		return nil
	}
	return [][3]float64{{scaleSubheadPt, scaleSubheadPt, scaleBodyPt}}
}

// growStep sets the largest type step above the default at which the table
// fits its area at the uniform margin and with the full legend, and reports
// whether one did. Authored header_size / body_size pin the scale.
func (l *thLayout) growStep() bool {
	if l.ovr.HeaderSize > 0 || l.ovr.BodySize > 0 {
		return false
	}
	for _, st := range thGrowSteps(l.ctx) {
		l.measure(st[0], st[1], st[2])
		if l.total() <= l.areaH {
			return true
		}
	}
	return false
}

// trimHeader drops the padding above the header labels (thHeaderTrimTopPt).
func (l *thLayout) trimHeader() bool {
	l.headTrim = true
	return true
}

// widenNameColumn gives the option column the width that keeps its names and
// details on the fewest lines. In a template face that sets wide, a detail
// that is one line elsewhere wraps in the standard column and every row takes
// the extra line (rows are uniform); the criteria columns of a table that
// short of room mostly hold a number or a status dot. Everything is measured,
// so a width that wraps a criterion label or a text score instead is not
// taken: the narrowest width that fits wins, else the one with the least
// height.
func (l *thLayout) widenNameColumn() bool {
	base, best, bestPt := l.cols[0], l.cols[0], l.total()
	for i := 1; i <= thNameColSteps; i++ {
		l.setNameCol(base + float64(i)*thNameColStepPct)
		l.measure(l.headerSize, l.bodySize, l.detailSize)
		if l.total() < bestPt-0.5 {
			best, bestPt = l.cols[0], l.total()
			if bestPt <= l.areaH {
				break
			}
		}
	}
	l.setNameCol(best)
	return true
}

// slimTheLegend sets each legend row as a table note: one line of labels with
// swatches of the same height.
func (l *thLayout) slimTheLegend() bool {
	if len(l.legend) == 0 {
		return false
	}
	l.slimLegend, l.legendPt = true, thLegendSlimPt
	return true
}

// floorRowPad takes the rows to the table's own padding floor.
func (l *thLayout) floorRowPad() bool {
	l.padPt = thRowPadFloorPt
	return true
}

// inlineTag sets the highlight tag beside the option name instead of on a
// line of its own, when every tagged name holds it on one line: the tagged
// rows are then as tall as the others.
func (l *thLayout) inlineTag() bool {
	if strings.TrimSpace(l.v.HighlightLabel) == "" || len(l.hlRows) == 0 {
		return false
	}
	for i, o := range l.v.Options {
		if !l.hlRows[i] {
			continue
		}
		joined := sizedPara{text: o.Name + thTagSep + l.v.HighlightLabel, sizePt: l.bodySize, bold: true}
		if paragraphLines(l.ctx, joined, l.colW(0)-6) > 1 {
			return false
		}
	}
	l.tagInline = true
	return true
}

// dropDefaultRAGLegend removes the RAG legend row from a table whose author
// neither asked for a legend nor worded it: "Green / Amber / Red" beside
// three dots of those colours says nothing the cells do not, and it is the
// one thing on the table that can go without a word being lost. A worded
// legend (legend_labels_rag) or show_legend: true keeps its row.
func (l *thLayout) dropDefaultRAGLegend() bool {
	if l.v.ShowLegend != nil || len(l.v.LegendLabelsRAG) == 3 {
		return false
	}
	var kept []string
	for _, kind := range l.legend {
		if kind != thScaleRAG {
			kept = append(kept, kind)
		}
	}
	if len(kept) == len(l.legend) {
		return false
	}
	l.setLegend(kept)
	return true
}

// reserveLegend sizes the legend rows of an over-full table so the grid's
// proportional scale-down leaves each its nested row (legendFloorPt); a
// legend scaled below it shrinks its labels to a few points
// (go-slide-creator-z0up). A table so over-full that the reserve would pass
// the generous thLegendPt keeps the estimated rows and that reserve instead.
func (l *thLayout) reserveLegend(headerSize, bodySize float64) {
	n := float64(len(l.legend))
	if n == 0 {
		return
	}
	rest := l.total() - n*l.legendPt
	floor := l.legendFloorPt()
	if room := l.areaH - n*floor; room > 0 {
		if reserve := floor * rest / room; reserve <= thLegendPt {
			l.legendPt = math.Max(reserve, floor)
			l.measure(headerSize, bodySize, 12)
			return
		}
	}
	l.tight, l.legendPt, l.padPt = false, thLegendPt, 0
	l.headTrim, l.slimLegend, l.tagInline = false, false, false
	l.measure(headerSize, bodySize, 12)
}

func (p *tableHighlight) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	v, ovr, err := expandTyped[TableHighlightValues, TableHighlightOverrides]("table-highlight", values, overrides)
	if err != nil {
		return nil, err
	}

	l := newTHLayout(ctx, v, ovr)
	l.fit()

	rows := make([]jsonschema.GridRowInput, 0, 2*len(v.Options)+1+len(l.legend))
	rows = append(rows, jsonschema.GridRowInput{MinHeight: l.headerPt, MaxHeight: l.headerPt, Cells: l.headerCells()})
	rows = append(rows, thRuleRow(len(l.cols), thHeaderRulePt, fillTone{Color: "dk1"}))
	for i := range v.Options {
		if i > 0 {
			rows = append(rows, thRuleRow(len(l.cols), thRowRulePt, fillTone{Color: "dk1", Alpha: 15}))
		}
		rows = append(rows, jsonschema.GridRowInput{MinHeight: l.rowPt[i], MaxHeight: l.rowPt[i], Cells: l.optionCells(i, cellOverrides)})
	}
	// One row per scale. Both scales on one row gave each label a twelfth of the
	// table and squeezed the text to ~3pt; a row of its own gives each label a
	// third (go-slide-creator-z0up).
	for _, kind := range l.legend {
		rows = append(rows, jsonschema.GridRowInput{
			MinHeight: l.legendPt, MaxHeight: l.legendPt,
			Cells: []*jsonschema.GridCellInput{thLegendCell(ctx, v, kind, l.symbolInk, ovr.RAGColors, len(l.cols), l.slimLegend)},
		})
	}

	colsJSON, _ := json.Marshal(l.cols)
	grid := &jsonschema.ShapeGridInput{
		Columns: json.RawMessage(colsJSON),
		ColGap:  thColGapPt,
		RowGap:  thRowGapPt,
		Rows:    rows,
		// Top-anchored under the title, like a native table.
		VerticalAlign: "top",
	}
	return grid, nil
}

// thRuleRow is a full-width horizontal rule row of the given weight.
func thRuleRow(cols int, weightPt float64, tone fillTone) jsonschema.GridRowInput {
	return jsonschema.GridRowInput{
		MinHeight: weightPt, MaxHeight: weightPt,
		Cells: []*jsonschema.GridCellInput{{
			ColSpan: cols,
			Shape:   &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: tone.fillJSON()},
		}},
	}
}

// thTones are the table fills. The header is unfilled; the highlighted row
// is an accent 10% tint (plus a 3pt accent bar) and the highlighted column a
// "Lighter 80%" accent tint.
type thTones struct {
	header, hlRow, hlCol fillTone
}

func (l *thLayout) tones() thTones {
	t := thTones{
		header: fillTone{Color: "none"},
		hlRow:  fillTone{Color: l.accent, LumMod: 10000, LumOff: 90000},
		hlCol:  fillTone{Color: l.accent, LumMod: tintLumMod, LumOff: tintLumOff},
	}
	if isHexColor(l.accent) {
		// lumMod / lumOff only apply to scheme colours; fall back to neutral.
		t.hlRow, t.hlCol = fillTone{Color: "lt2"}, fillTone{Color: "lt2", Alpha: 70}
	}
	return t
}

// headerCells sets the criteria as unfilled bold dk1 type; a highlighted
// criterion is set in the accent when it reads, instead of a filled cell.
func (l *thLayout) headerCells() []*jsonschema.GridCellInput {
	tones := l.tones()
	ink := readableTextOn(l.ctx, tones.header, "dk1")
	cells := make([]*jsonschema.GridCellInput, 0, len(l.cols))
	topPt := l.padPt
	if l.headTrim {
		topPt = thHeaderTrimTopPt
	}
	cells = append(cells, thTextCellInsets(tones.header, ink, "l", "b", topPt, l.padPt,
		[]textPara{{Content: l.corner, Size: l.headerSize, Bold: true}}))
	for j, c := range l.v.Criteria {
		colInk := ink
		if j == l.hlCol {
			colInk = thTagInk(l.ctx, l.accent, tones.header)
		}
		cells = append(cells, thTextCellInsets(tones.header, colInk, "ctr", "b", topPt, l.padPt,
			[]textPara{{Content: pptx.ConvertMarkdownEmphasis(c.Label), Size: l.headerSize, Bold: true}}))
	}
	// The header row is one line of sibling labels and keeps the header size.
	// The grid's type scale grows sparse text cell by cell: a short label grew
	// to 14pt while a label whose longest word would not fit its column wider
	// stayed at 12pt — two sizes in one row (go-slide-creator-fr538). At one
	// declared size the row also shares one autofit shrink when the table is
	// too tall for its area.
	for _, cell := range cells {
		cell.Shape.TypeScale = "compact"
	}
	return cells
}

func (l *thLayout) optionCells(i int, cellOverrides map[int]any) []*jsonschema.GridCellInput {
	tones := l.tones()
	o := l.v.Options[i]
	rowTone := fillTone{Color: "none"}
	if l.hlRows[i] {
		rowTone = tones.hlRow
	}
	nameInk := readableTextOn(l.ctx, rowTone, "dk1")
	nameCell := thTextCell(rowTone, nameInk, "l", l.padPt, l.nameParas(i, nameInk, rowTone))
	co, hasCO := cellOverrides[i].(*CellOverride)
	// Index i is option row i; its name cell is the primary text (D15 text keys).
	applyCellTextOverride(nameCell, co)
	if l.hlRows[i] || (hasCO && co.AccentBar) {
		nameCell.AccentBar = &jsonschema.AccentBarInput{Position: "left", Color: l.accent, Width: thHighlightBarPt}
	}
	cells := []*jsonschema.GridCellInput{nameCell}
	for j := range l.v.Criteria {
		tone := rowTone
		if j == l.hlCol && !l.hlRows[i] {
			tone = tones.hlCol
		}
		sc, _ := parseTableHighlightScore(safeScore(o.Scores, j), l.v.scaleFor(j))
		cells = append(cells, thScoreCell(l.ctx, sc, tone, l.symbolInk, l.ovr.RAGColors, l.bodySize, l.rowPt[i], l.padPt))
	}
	return cells
}

// nameParas is option row i's name cell text: bold name, optional detail
// and, on the highlighted row, the highlight tag.
func (l *thLayout) nameParas(i int, nameInk string, rowTone fillTone) []textPara {
	o := l.v.Options[i]
	tagged := l.hlRows[i] && l.v.HighlightLabel != ""
	paras := []textPara{{Content: pptx.ConvertMarkdownEmphasis(o.Name), Size: l.bodySize, Bold: true, Color: nameInk}}
	if tagged && l.tagInline {
		// One line, one ink: the name stays bold and the tag follows it in
		// the regular weight (a paragraph carries one colour; the row's tint
		// and accent bar already mark it).
		paras[0].Content, paras[0].Bold = "<b>"+paras[0].Content+"</b>"+thTagSep+l.v.HighlightLabel, false
	}
	if o.Detail != "" {
		paras = append(paras, textPara{Content: pptx.ConvertMarkdownEmphasis(o.Detail), Size: l.detailSize, Color: nameInk})
	}
	if tagged && !l.tagInline {
		paras = append(paras, textPara{Content: l.v.HighlightLabel, Size: l.detailSize, Bold: true, Color: thTagInk(l.ctx, l.accent, rowTone)})
	}
	return paras
}

func safeScore(scores []TableHighlightScore, j int) TableHighlightScore {
	if j < len(scores) {
		return scores[j]
	}
	return ""
}

// thTagInk colours the highlight tag: the accent when it reads on the row
// fill, else the row's readable text colour.
func thTagInk(ctx ExpandContext, accent string, tone fillTone) string {
	fill, ok := effectiveFillColor(ctx, tone)
	ac, aok := resolveThemeColor(ctx, accent)
	if ok && aok && ac.ContrastWith(fill) >= 4.5 {
		return accent
	}
	return readableTextOn(ctx, tone, "dk1")
}

// thTextCell builds a filled (or transparent) vertically centred text cell.
func thTextCell(tone fillTone, ink, align string, padPt float64, paras []textPara) *jsonschema.GridCellInput {
	return thTextCellAnchored(tone, ink, align, "ctr", padPt, paras)
}

// thTextCellAnchored is thTextCell with an explicit vertical anchor; header
// labels sit on the rule under them ("b"). padPt, when set, is the cell's top
// and bottom text margin (thLayout.padPt).
func thTextCellAnchored(tone fillTone, ink, align, anchor string, padPt float64, paras []textPara) *jsonschema.GridCellInput {
	return thTextCellInsets(tone, ink, align, anchor, padPt, padPt, paras)
}

// thTextCellInsets is thTextCellAnchored with separate top and bottom text
// margins; bottomPt 0 keeps the uniform margin on both.
func thTextCellInsets(tone fillTone, ink, align, anchor string, topPt, bottomPt float64, paras []textPara) *jsonschema.GridCellInput {
	for i := range paras {
		if paras[i].Color == "" {
			paras[i].Color = ink
		}
		paras[i].Align = align
	}
	text := textBox{Paragraphs: paras, Align: align, VerticalAlign: anchor}
	if top, bottom := rowPadInsets(bottomPt, topPt-bottomPt); top != nil {
		text.InsetTop, text.InsetBottom = optPt(*top), optPt(*bottom)
	}
	textJSON := text.json()
	return &jsonschema.GridCellInput{
		Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: thFill(tone), Text: textJSON},
	}
}

func thFill(tone fillTone) json.RawMessage {
	if tone.Color == "none" {
		return noFill
	}
	return tone.fillJSON()
}

// thScoreCell renders one score: a Harvey ball / RAG dot icon centred on the
// cell shape, short text, or an en dash for not-applicable.
func thScoreCell(ctx ExpandContext, sc thNormalizedScore, tone fillTone, symbolInk string, ragColors map[string]string, bodySize, rowPt, padPt float64) *jsonschema.GridCellInput {
	switch sc.kind {
	case thScaleHarvey, thScaleRAG:
		svg, alt := thSymbolSVG(ctx, sc, ctx.symbolInkOn(tone, symbolInk), ragColors)
		scale := math.Max(0.3, math.Min(0.8, thSymbolPt/math.Max(rowPt, 1)))
		return &jsonschema.GridCellInput{
			Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: thFill(tone)},
			Icon:  &jsonschema.IconInput{SVGData: svg, Alt: alt, Position: "center", Scale: math.Round(scale*100) / 100},
		}
	case thScaleText:
		return thTextCell(tone, readableTextOn(ctx, tone, "dk1"), "ctr", padPt, []textPara{{Content: pptx.ConvertMarkdownEmphasis(sc.text), Size: bodySize}})
	default:
		return thTextCell(tone, readableTextOn(ctx, tone, "dk1"), "ctr", padPt, []textPara{{Content: "–", Size: bodySize}})
	}
}

// thHex resolves a scheme name / hex to "#RRGGBB", falling back when the
// theme is unavailable.
func thHex(ctx ExpandContext, color, fallback string) string {
	if c, ok := resolveThemeColor(ctx, color); ok {
		return c.Hex()
	}
	if isHexColor(color) {
		return "#" + strings.TrimPrefix(color, "#")
	}
	return fallback
}

// thSymbolSVG returns inline SVG markup and alt text for a Harvey ball or RAG
// dot. Harvey balls use the resolved theme ink on an lt1 disc; RAG dots use
// the (overridable) status colours.
func thSymbolSVG(ctx ExpandContext, sc thNormalizedScore, symbolInk string, ragColors map[string]string) (svg, alt string) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" width="100" height="100">`
	if sc.kind == thScaleRAG {
		color := thDefaultRAG[sc.rag]
		if c, ok := ragColors[sc.rag]; ok && c != "" {
			color = c
		}
		hex := thHex(ctx, color, thDefaultRAG[sc.rag])
		return head + fmt.Sprintf(`<circle cx="50" cy="50" r="44" fill="%s"/></svg>`, hex), "RAG status: " + sc.rag
	}
	ink := thHex(ctx, symbolInk, "#1F2A44")
	paper := thHex(ctx, "lt1", "#FFFFFF")
	if c, ok := resolveThemeColor(ctx, symbolInk); ok && c.Luminance() > 0.5 {
		// Light ink means a dark page: the unfilled part of the ball is the page.
		paper = thHex(ctx, ctx.CanvasHex, "#000000")
	}
	var b strings.Builder
	b.WriteString(head)
	fmt.Fprintf(&b, `<circle cx="50" cy="50" r="45" fill="%s" stroke="%s" stroke-width="7"/>`, paper, ink)
	switch sc.level {
	case 1:
		fmt.Fprintf(&b, `<path d="M50,50 L50,5 A45,45 0 0,1 95,50 Z" fill="%s"/>`, ink)
	case 2:
		fmt.Fprintf(&b, `<path d="M50,5 A45,45 0 0,1 50,95 Z" fill="%s"/>`, ink)
	case 3:
		fmt.Fprintf(&b, `<path d="M50,50 L50,5 A45,45 0 1,1 5,50 Z" fill="%s"/>`, ink)
	case 4:
		fmt.Fprintf(&b, `<circle cx="50" cy="50" r="45" fill="%s"/>`, ink)
	}
	b.WriteString(`</svg>`)
	return b.String(), fmt.Sprintf("Harvey ball %d of 4", sc.level)
}

// thLegendKinds lists the symbol scales used in the matrix (harvey before rag).
func thLegendKinds(v *TableHighlightValues) []string {
	seen := map[string]bool{}
	for j := range v.Criteria {
		seen[v.scaleFor(j)] = true
	}
	var kinds []string
	for _, k := range []string{thScaleHarvey, thScaleRAG} {
		if seen[k] && (k != thScaleRAG || len(thUsedRAG(v)) > 0) {
			kinds = append(kinds, k)
		}
	}
	return kinds
}

// thLegendLabelInsetPt is the gap between a legend swatch and its label.
const thLegendLabelInsetPt = 4.0

// thLegendCell builds the legend row: a nested grid of [symbol, label] pairs
// for high / mid / low, spanning the whole table width.
func thLegendCell(ctx ExpandContext, v *TableHighlightValues, kind string, symbolInk string, ragColors map[string]string, span int, slim bool) *jsonschema.GridCellInput {
	rowPt, padPt := thLegendRowPt, 0.0
	if slim {
		rowPt, padPt = thLegendSlimRowPt, thLegendSlimPadPt
	}
	labels := thLegendLabelsFor(v, kind)
	samples := []thNormalizedScore{{kind: thScaleHarvey, level: 4}, {kind: thScaleHarvey, level: 2}, {kind: thScaleHarvey, level: 0}}
	if kind == thScaleRAG {
		samples = nil
		ragLabels := labels
		labels = nil
		used := thUsedRAG(v)
		for i, color := range []string{"red", "amber", "green"} {
			if used[color] {
				samples = append(samples, thNormalizedScore{kind: thScaleRAG, rag: color})
				labels = append(labels, ragLabels[2-i])
			}
		}
	} else if thHarveyUsesQuarters(v) {
		// Quarter / three-quarter balls in the matrix need their own legend
		// entries (go-slide-creator-csclk.100). The three authored labels stay
		// on the full / half / empty balls; the in-between balls take the
		// default wording only when the author left the labels at default.
		samples = []thNormalizedScore{{kind: thScaleHarvey, level: 4}, {kind: thScaleHarvey, level: 3}, {kind: thScaleHarvey, level: 2}, {kind: thScaleHarvey, level: 1}, {kind: thScaleHarvey, level: 0}}
		mostly, slightly := "Mostly meets", "Slightly meets"
		if len(v.LegendLabels) == 3 {
			mostly, slightly = "", ""
		}
		labels = []string{labels[0], mostly, labels[1], slightly, labels[2]}
	}
	noInset := 0.0
	labelPct := thLegendLabelPct
	if n := float64(len(samples)); n*(thLegendSwatchPct+labelPct) > 100 {
		labelPct = 100/n - thLegendSwatchPct
	}

	var cells []*jsonschema.GridCellInput
	var cols []float64
	for i, sc := range samples {
		svg, alt := thSymbolSVG(ctx, sc, ctx.symbolInkOn(fillTone{Color: "none"}, symbolInk), ragColors)
		cells = append(cells, &jsonschema.GridCellInput{Fit: "contain", Icon: &jsonschema.IconInput{SVGData: svg, Alt: alt}})
		textJSON := textBox{
			Paragraphs:    []textPara{{Content: labels[i], Size: scaleBodyPt, Color: "dk1", Align: "l"}},
			Align:         "l",
			VerticalAlign: "ctr",
			// A legend label sits beside its swatch and needs no cell margin:
			// the default 14pt left and right insets left a five-ball legend
			// label under 85pt, so "Partially meets" autofit to ~11pt
			// (go-slide-creator-7fn58).
			InsetLeft:   optPt(thLegendLabelInsetPt),
			InsetRight:  &noInset,
			InsetTop:    optPt(padPt),
			InsetBottom: optPt(padPt),
		}.json()
		cells = append(cells, &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: noFill, Text: textJSON}})
		cols = append(cols, thLegendSwatchPct, labelPct)
	}
	used := 0.0
	for _, c := range cols {
		used += c
	}
	if used < 100 {
		cells = append(cells, &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: noFill}})
		cols = append(cols, 100-used)
	}
	colsJSON, _ := json.Marshal(cols)
	return &jsonschema.GridCellInput{
		ColSpan: span,
		Grid: &jsonschema.ShapeGridInput{
			Columns: json.RawMessage(colsJSON),
			ColGap:  ctx.Gap(2),
			// Without an explicit height the nested row collapsed to ~10pt
			// inside its 32pt cell and the labels autofit down to ~2pt
			// (go-slide-creator-z0up).
			Rows: []jsonschema.GridRowInput{{MinHeight: rowPt, MaxHeight: rowPt, Cells: cells}},
		},
	}
}

// thHarveyUsesQuarters reports whether any Harvey cell scores 1 or 3.
func thHarveyUsesQuarters(v *TableHighlightValues) bool {
	for _, o := range v.Options {
		for j, raw := range o.Scores {
			if v.scaleFor(j) != thScaleHarvey {
				continue
			}
			if sc, ok := parseTableHighlightScore(raw, thScaleHarvey); ok && sc.kind == thScaleHarvey && (sc.level == 1 || sc.level == 3) {
				return true
			}
		}
	}
	return false
}

// thLegendLabelsFor returns the three legend words for one scale, in
// [high, mid, low] order. The RAG scale has its own set: reusing the Harvey
// words put "does not meet" beside a green dot (go-slide-creator-z0up).
func thLegendLabelsFor(v *TableHighlightValues, kind string) []string {
	if kind == thScaleRAG {
		if len(v.LegendLabelsRAG) == 3 {
			return v.LegendLabelsRAG
		}
		return []string{"Green", "Amber", "Red"}
	}
	if len(v.LegendLabels) == 3 {
		return v.LegendLabels
	}
	return []string{"Fully meets", "Partially meets", "Does not meet"}
}

// thUsedRAG counts only scores rendered as RAG symbols, respecting column scales.
func thUsedRAG(v *TableHighlightValues) map[string]bool {
	used := map[string]bool{}
	for _, option := range v.Options {
		for j, raw := range option.Scores {
			if j >= len(v.Criteria) || v.scaleFor(j) != thScaleRAG {
				continue
			}
			if sc, ok := parseTableHighlightScore(raw, thScaleRAG); ok && sc.kind == thScaleRAG {
				used[sc.rag] = true
			}
		}
	}
	return used
}
