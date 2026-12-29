package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ---------------------------------------------------------------------------
// comparison-2col pattern — two-column compare (pros/cons, before/after)
// ---------------------------------------------------------------------------

func init() {
	Default().Register(&comparison2col{})
}

type comparison2col struct{}

func (c *comparison2col) Name() string { return "comparison-2col" }
func (c *comparison2col) Description() string {
	return "Two-column comparison: optional headers over open rows separated by hairline rules and aligned across the columns"
}
func (c *comparison2col) UseWhen() string {
	return "Two options evaluated side-by-side (pros/cons, option A vs B); prefer before-after when showing temporal transformation, card-grid when comparing more than 2 items"
}
func (c *comparison2col) NotWhen() string {
	return "Comparing a temporal before→after state (use before-after), more than 2 items (use card-grid), or positioned on two axes (use matrix-2x2)"
}
func (c *comparison2col) Version() int      { return 1 }
func (c *comparison2col) CellsHint() string { return "2 + header" }
func (c *comparison2col) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:      "narrative",
		NarrativeRole: []string{"compare", "evidence"},
		PairsWith:     []string{"kpi-3up", "process-flow", "pull-quote"},
		DensityClass:  "medium",
		AccentWeight:  "normal",
	}
}
func (c *comparison2col) SupportsCallout() bool        { return true }
func (c *comparison2col) SupportsInlineMarkdown() bool { return true }

func (c *comparison2col) ExemplarValues() any {
	return &Comparison2colValues{
		Headers: [2]string{"Pros", "Cons"},
		Rows: []Comparison2colRow{
			{Left: "Live in eight weeks on the vendor's proven platform", Right: "Licence fees add EUR 1.2M a year from year two"},
			{Left: "Vendor carries uptime and security patching risk", Right: "Custom pricing rules need costly change requests"},
		},
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// Comparison2colRow is a single row with a left and right cell.
// Supports string shorthand: "Left | Right" unmarshals to {left:"Left", right:"Right"}.
type Comparison2colRow struct {
	Left  string `json:"left"`
	Right string `json:"right"`
	// Highlight tints this row (at most one): the row the comparison turns on.
	Highlight bool `json:"highlight,omitempty"`
}

// UnmarshalJSON supports string shorthand "Left | Right" or object {left, right}.
func (r *Comparison2colRow) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		parts := strings.SplitN(s, " | ", 2)
		if len(parts) != 2 {
			return &ValidationError{
				Pattern: "comparison-2col",
				Path:    "rows[]",
				Code:    ErrCodeInvalidShape,
				Message: fmt.Sprintf("Comparison2colRow string must be \"Left | Right\", got %q", s),
				Fix:     ReshapeValueFix("rows[]", `string "Left | Right" or {"left": "...", "right": "..."}`, "left_value | right_value"),
			}
		}
		r.Left = parts[0]
		r.Right = parts[1]
		return nil
	}
	type alias Comparison2colRow
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return &ValidationError{
			Pattern: "comparison-2col",
			Path:    "rows[]",
			Code:    ErrCodeInvalidShape,
			Message: fmt.Sprintf("Comparison2colRow must be string \"Left | Right\" or {left, right}: %v", err),
			Fix:     ReshapeValueFix("rows[]", `string "Left | Right" or {"left": "...", "right": "..."}`, "left_value | right_value"),
		}
	}
	*r = Comparison2colRow(a)
	return nil
}

// Comparison2colValues is the values type for comparison-2col.
//
// Headers can be specified two ways (both optional):
//   - New: "headers": ["Left", "Right"]   (preferred, saves tokens)
//   - Legacy: "header_left": "Left", "header_right": "Right"
//
// If both are present, "headers" takes precedence. Internally the struct
// normalises to HeaderLeft / HeaderRight for Expand and Validate.
type Comparison2colValues struct {
	Headers     [2]string           `json:"headers,omitempty"`
	HeaderLeft  string              `json:"header_left,omitempty"`
	HeaderRight string              `json:"header_right,omitempty"`
	Rows        []Comparison2colRow `json:"rows"`
}

// UnmarshalJSON supports both "headers" array and legacy "header_left"/"header_right".
// If "headers" is present, it takes precedence and populates HeaderLeft/HeaderRight.
func (v *Comparison2colValues) UnmarshalJSON(data []byte) error {
	// headers is [left, right]: a different length used to be accepted
	// silently (extra entries dropped, a missing one left blank).
	var shape struct {
		Headers []json.RawMessage `json:"headers"`
	}
	if err := json.Unmarshal(data, &shape); err == nil && shape.Headers != nil && len(shape.Headers) != 2 {
		return fmt.Errorf("comparison-2col: headers must hold exactly 2 entries [left, right], got %d", len(shape.Headers))
	}
	// Use an alias to avoid recursion.
	type alias Comparison2colValues
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}

	// Normalise: headers array → HeaderLeft/HeaderRight
	if a.Headers != [2]string{} {
		a.HeaderLeft = a.Headers[0]
		a.HeaderRight = a.Headers[1]
	} else if a.HeaderLeft != "" || a.HeaderRight != "" {
		// Back-fill Headers from legacy fields so MarshalJSON is consistent.
		a.Headers = [2]string{a.HeaderLeft, a.HeaderRight}
	}

	*v = Comparison2colValues(a)
	return nil
}

// MarshalJSON emits the compact "headers" form when headers are present,
// omitting the legacy header_left/header_right fields.
func (v Comparison2colValues) MarshalJSON() ([]byte, error) {
	type compactForm struct {
		Headers [2]string           `json:"headers,omitempty"`
		Rows    []Comparison2colRow `json:"rows"`
	}
	if v.Headers != [2]string{} {
		return json.Marshal(compactForm{Headers: v.Headers, Rows: v.Rows})
	}
	// No headers at all — omit both fields.
	type rowsOnly struct {
		Rows []Comparison2colRow `json:"rows"`
	}
	return json.Marshal(rowsOnly{Rows: v.Rows})
}

// Comparison2colOverrides extends TextOverrides with an optional row_fill for
// body row background color (e.g. "lt2", "#F5F0E8").
type Comparison2colOverrides struct {
	Markers string `json:"markers,omitempty"`
	TextOverrides
	// RowFill paints every body row the same background color (scheme name or
	// hex). When omitted, body rows are zebra-striped between two surface tints
	// as a grouping cue; setting row_fill disables striping.
	RowFill string `json:"row_fill,omitempty"`
	// Connectors reserves a narrow gutter between the columns and draws a
	// per-row accent connector (a small accent circle with a chevron, joined
	// to both cells by an accent rule) so each left cell reads as leading to
	// its right cell ("from → to" comparisons). Left cells gain a left accent
	// stripe and right cells an accent tint. Default false: unchanged layout.
	Connectors bool `json:"connectors,omitempty"`
	// Style is "open" (default: unfilled rows separated by hairline rules,
	// headers over an accent rule) or "tiles" (every cell a filled tile, the
	// look before go-slide-creator-zawui).
	Style string `json:"style,omitempty"`
	// HighlightColumn emphasises one column in the open style: "left" or
	// "right". Its header takes the solid accent and its rows an accent tint.
	HighlightColumn string `json:"highlight_column,omitempty"`
}

var (
	// comparisonStyles are the accepted overrides.style values.
	comparisonStyles = []string{"open", "tiles"}
	// comparisonHighlightColumns are the accepted overrides.highlight_column values.
	comparisonHighlightColumns = []string{"left", "right"}
)

// comparisonOpen reports whether the comparison renders in the open style.
func comparisonOpen(ovr *Comparison2colOverrides) bool {
	return ovr == nil || ovr.Style != "tiles"
}

// ---------------------------------------------------------------------------
// Interface methods
// ---------------------------------------------------------------------------

func (c *comparison2col) NewValues() any       { return &Comparison2colValues{} }
func (c *comparison2col) NewOverrides() any    { return &Comparison2colOverrides{} }
func (c *comparison2col) NewCellOverride() any { return &CellOverride{} }

// Measured by TestComparisonBudgetProbe against the written size (no run
// stored below its role floor) on every shipped template at default text
// sizes, every cell keeping the uniform 0.5 cm shape text margin
// (go-slide-creator-n1muf). The budgets were measured with the header row
// taking the same height as one body row; content-sized rows (header at its
// written need) leave the body at least that much.
func comparisonBodyBudget(bodyRows int, headers bool) int {
	effectiveRows := bodyRows
	if headers {
		effectiveRows++
	}
	switch {
	case effectiveRows <= 3:
		return 200
	case effectiveRows == 4:
		return 193
	default:
		return 65
	}
}

// comparisonConnectorBudgetPct is the share of the plain two-column budget a
// cell keeps when overrides.connectors reserves the centre gutter: each text
// column narrows from 50% to comparisonConnectorColPct of the grid width.
const comparisonConnectorBudgetPct = 88

func (c *comparison2col) PostExpandWarnings(ctx ExpandContext, values, overrides any) []string {
	v := asPtr[Comparison2colValues](values)
	if v == nil {
		return nil
	}
	headers := v.Headers != [2]string{} || v.HeaderLeft != "" || v.HeaderRight != ""
	budget := comparisonBodyBudget(len(v.Rows), headers)
	connectors := false
	if ovr := asPtr[Comparison2colOverrides](overrides); ovr != nil && ovr.Connectors {
		connectors = true
		budget = budget * comparisonConnectorBudgetPct / 100
	}
	var warnings []string
	for i, row := range v.Rows {
		for _, field := range []struct{ name, text string }{{"left", row.Left}, {"right", row.Right}} {
			if n := runeLen(field.text); n > budget {
				warnings = append(warnings, fmt.Sprintf("%s: comparison-2col rows[%d].%s is %d characters; %d body rows with headers=%t%s hold about %d characters per cell before text shrinks below the readable minimum — shorten the cell or use fewer rows", ErrCodeBodyTooLong, i, field.name, n, len(v.Rows), headers, connectorNote(connectors), budget))
			}
		}
	}
	if len(warnings) > 0 || ctx.LayoutBounds.Width <= 0 || ctx.LayoutBounds.Height <= 0 || len(v.Rows) == 0 {
		return warnings
	}
	// The budgets assume a typical content area; with the template's own area
	// the rows are measured against it (go-slide-creator-n1muf).
	ovr := overridesOrZero[Comparison2colOverrides](overrides)
	if plan := comparisonLayout(ctx, v, ovr, nil); !plan.fits && comparisonShrinks(ctx, plan) {
		warnings = append(warnings, fmt.Sprintf("%s: comparison-2col rows need %s at readable sizes but the content area holds about %.0fpt — shorten the cells, use fewer rows, or split the comparison", ErrCodeBodyTooLong, readableNeedPhrase(plan.total), plan.avail))
	}
	return warnings
}

func connectorNote(connectors bool) string {
	if connectors {
		return " and connectors"
	}
	return ""
}

func (c *comparison2col) Schema() *Schema {
	rowSchema := OneOfSchema(
		StringSchema(0).WithDescription("Shorthand: \"Left | Right\""),
		ObjectSchema(
			map[string]*Schema{
				"left":      StringSchema(200).WithDescription("Left cell; readable copy depends on row count and optional header row"),
				"right":     StringSchema(200).WithDescription("Right cell; readable copy depends on row count and optional header row"),
				"highlight": BooleanSchema().WithDescription("Tint this row (at most one, and not together with overrides.highlight_column)"),
			},
			[]string{"left", "right"},
		).WithAdditionalProperties(false),
	).WithDescription("Row: string \"Left | Right\" or {left, right, highlight?}. Approximate chars per cell by body rows plus one if headers: 1-3: 200, 4: 193, 5-11: 65")

	headersSchema := ArraySchema(StringSchema(60), 2, 2).
		WithDescription("Column headers [left, right] (preferred over header_left/header_right)")

	valuesSchema := ObjectSchema(
		map[string]*Schema{
			"headers":      headersSchema,
			"header_left":  StringSchema(60).WithDescription("Left column header (legacy, prefer headers)"),
			"header_right": StringSchema(60).WithDescription("Right column header (legacy, prefer headers)"),
			"rows":         ArraySchema(rowSchema, 1, 10).WithDescription("Comparison rows (1–10)"),
		},
		[]string{"rows"},
	).WithAdditionalProperties(false)

	overridesSchema := ObjectSchema(
		map[string]*Schema{
			"markers":          EnumSchema("tick-cross").WithDescription("Prefix every left item with a tick and right item with a cross; text keeps its readable measurement."),
			"accent":           accentSchema(),
			"semantic_accent":  semanticAccentSchema(),
			"header_size":      NumberSchema(6, 120).WithDescription("Font size for headers in points"),
			"body_size":        NumberSchema(6, 120).WithDescription("Font size for body text in points"),
			"cell_accent_mode": cellAccentModeSchema(),
			"row_fill":         StringSchema(0).WithDescription("Uniform background fill for body rows (scheme name like 'lt2' or hex like '#F5F0E8'). Omitted, open rows are unfilled and tiles are zebra-striped between two surface tints."),
			"connectors":       BooleanSchema().WithDescription("Reserve a narrow centre gutter and draw a per-row accent connector (circle + chevron joined to both cells) so each left cell reads as leading to its right cell. In the tiles style right cells also gain an accent tint. Text columns narrow to 45% each, so per-cell budgets drop to about 88% of the plain values.").WithDefault(false),
			"style":            EnumSchema(comparisonStyles...).WithDescription("open (default: unfilled rows separated by hairline rules, headers over an accent rule; a highlight_column header drops the rule under its solid band) or tiles (every cell a filled tile)").WithDefault("open"),
			"highlight_column": EnumSchema(comparisonHighlightColumns...).WithDescription("Open style: emphasise one column — its header takes the solid accent and its rows an accent tint, the only filled area"),
		},
		nil,
	).WithAdditionalProperties(false)

	return ObjectSchema(
		map[string]*Schema{
			"values":         valuesSchema,
			"overrides":      overridesSchema,
			"cell_overrides": CellOverridesSchema("cellOverride"),
		},
		[]string{"values"},
	).AsRoot().WithDefs(map[string]*Schema{
		"cellOverride": CellOverrideDefSchema(),
	}).WithDescription("Two-column comparison: optional headers over open, rule-separated rows")
}

func (c *comparison2col) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(c, overrides, c.validate(values, overrides, cellOverrides))
}

func (c *comparison2col) validate(values, overrides any, cellOverrides map[int]any) error {
	vals, err := valuesAs[Comparison2colValues]("comparison-2col", values)
	if err != nil {
		return err
	}

	const name = "comparison-2col"
	var errs []error

	// Validate cell_accent_mode
	if overrides != nil {
		if ovr, ok := overrides.(*Comparison2colOverrides); ok {
			if ovr.Markers != "" && ovr.Markers != "tick-cross" {
				errs = append(errs, errInvalidEnum(name, "overrides.markers", ovr.Markers, []string{"tick-cross"}))
			}
			if err := ValidateCellAccentMode(name, ovr.CellAccentMode); err != nil {
				errs = append(errs, err)
			}
			if ovr.Style != "" && !slices.Contains(comparisonStyles, ovr.Style) {
				errs = append(errs, errInvalidEnum(name, "overrides.style", ovr.Style, comparisonStyles))
			}
			if ovr.HighlightColumn != "" && !slices.Contains(comparisonHighlightColumns, ovr.HighlightColumn) {
				errs = append(errs, errInvalidEnum(name, "overrides.highlight_column", ovr.HighlightColumn, comparisonHighlightColumns))
			}
		}
	}
	errs = append(errs, comparisonEmphasisErrors(name, vals, overrides)...)

	// Rows required and count check
	if len(vals.Rows) == 0 {
		errs = append(errs, newValidationError(name, "rows", ErrCodeMinItems,
			"comparison-2col: rows must contain at least 1 row",
			AddItemsFix("rows", 1)))
	}
	if len(vals.Rows) > 10 {
		errs = append(errs, newValidationError(name, "rows", ErrCodeMaxItems,
			fmt.Sprintf("comparison-2col: rows must contain at most 10 rows, got %d", len(vals.Rows)),
			ReduceItemsFix("rows", 10)))
	}

	// Per-row validation
	for i, row := range vals.Rows {
		leftPath := fmt.Sprintf("rows[%d].left", i)
		checkText(&errs, name, leftPath, row.Left, 200, textRequired)
		rightPath := fmt.Sprintf("rows[%d].right", i)
		checkText(&errs, name, rightPath, row.Right, 200, textRequired)
	}

	// Header length checks
	checkText(&errs, name, "header_left", vals.HeaderLeft, 60, textOptional)
	checkText(&errs, name, "header_right", vals.HeaderRight, 60, textOptional)

	// Compute total cell count for cell_overrides validation
	totalCells := len(vals.Rows) * 2
	hasHeaders := vals.HeaderLeft != "" || vals.HeaderRight != ""
	if hasHeaders {
		totalCells += 2
	}

	// Validate cell_overrides keys (D15 whitelist)
	if coErr := validateCellOverrideKeys(name, cellOverrides, totalCells, ""); coErr != nil {
		errs = append(errs, coErr)
	}

	return errors.Join(errs...)
}

// comparisonEmphasisErrors enforces the one emphasis of the open comparison:
// a single highlighted row, or one highlighted column, never both.
func comparisonEmphasisErrors(name string, vals *Comparison2colValues, overrides any) []error {
	rowPath := func(i int) string { return fmt.Sprintf("rows[%d].highlight", i) }
	errs := singleHighlightErrors(name, "row", "rows", len(vals.Rows),
		func(i int) bool { return vals.Rows[i].Highlight }, rowPath)
	ovr := asPtr[Comparison2colOverrides](overrides)
	if ovr == nil || ovr.HighlightColumn == "" {
		return errs
	}
	for i, row := range vals.Rows {
		if row.Highlight {
			errs = append(errs, newValidationError(name, rowPath(i), ErrCodeInvalidShape,
				"comparison-2col: highlight a row or a column (overrides.highlight_column), not both", nil))
			break
		}
	}
	return errs
}

func (c *comparison2col) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	vals, ovr, err := expandTyped[Comparison2colValues, Comparison2colOverrides]("comparison-2col", values, overrides)
	if err != nil {
		return nil, err
	}

	vals = comparisonWithMarkers(vals, ovr)
	plan := comparisonLayout(ctx, vals, ovr, cellOverrides)
	plan.sizeRows()

	grid := &jsonschema.ShapeGridInput{
		Columns:       json.RawMessage(`2`),
		Gap:           ctx.Gap(comparisonGapPt),
		Rows:          plan.rows,
		VerticalAlign: GridVerticalAlignDefault,
	}
	if plan.rowGap != ctx.Gap(comparisonGapPt) {
		grid.RowGap = plan.rowGap
	}
	if comparisonOpen(ovr) {
		grid.Rows = comparisonRuledRows(ctx, plan, ovr)
		grid.RowGap = comparisonRuleRowGapPt
	}
	if ovr.Connectors {
		grid.Columns = json.RawMessage(fmt.Sprintf(`[%d, %d, %d]`, comparisonConnectorColPct, 100-2*comparisonConnectorColPct, comparisonConnectorColPct))
		grid.ColGap = comparisonConnectorColGap
	}

	return grid, nil
}

// comparisonGapPt is the default row and column gap.
const comparisonGapPt = 8.0

// Open-style rules (go-slide-creator-zawui).
const (
	// comparisonRulePt is the hairline between two body rows;
	// comparisonHeaderRulePt the accent rule under the headers.
	comparisonRulePt       = 0.75
	comparisonHeaderRulePt = 1.5
	// comparisonRuleRowGapPt is the grid row gap of the open style: the rows
	// and their rules touch, so a highlighted column is one unbroken band.
	// The whitespace the tiles' row gap gave is added to the rows instead.
	comparisonRuleRowGapPt = 0.01
)

// comparisonRulesPt is the height the open style's rules take between n rows.
func comparisonRulesPt(n int, header bool) float64 {
	if n < 2 {
		return 0
	}
	total := float64(n-1) * comparisonRulePt
	if header {
		total += comparisonHeaderRulePt - comparisonRulePt
	}
	return total
}

// comparisonRuledRows is the open style's row list: the plan's text rows,
// each grown by its share of the row gaps the tiles would have had (the grid
// row gap is zero), with a rule row between every two — the accent rule under
// the headers, a hairline elsewhere. Rules are drawn per column, so the
// gutter stays open and the two columns read as two aligned lists.
func comparisonRuledRows(ctx ExpandContext, plan comparisonPlan, ovr *Comparison2colOverrides) []jsonschema.GridRowInput {
	n := len(plan.rows)
	if n == 0 {
		return plan.rows
	}
	pad := plan.rowGap * float64(n-1) / float64(n)
	baseAccent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	hairline := fillTone{Color: "dk1", Alpha: 30}.fillJSON()
	rule := func(fill json.RawMessage) *jsonschema.GridCellInput {
		return &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: fill, Line: noLine}}
	}
	out := make([]jsonschema.GridRowInput, 0, 2*n-1)
	for i, row := range plan.rows {
		if row.MaxHeight > 0 {
			row.MinHeight += pad
			row.MaxHeight += pad
		}
		out = append(out, row)
		if i == n-1 {
			break
		}
		h := comparisonRulePt
		left, right := rule(hairline), rule(hairline)
		if i == 0 && plan.header {
			h = comparisonHeaderRulePt
			left = rule(accentFillJSON(ctx.ResolveCellAccent(baseAccent, 0, ovr.CellAccentMode)))
			right = rule(accentFillJSON(ctx.ResolveCellAccent(baseAccent, 1, ovr.CellAccentMode)))
			// The highlighted column has a solid header band over a tint: a
			// rule there would be an accent strip on the tint's top edge
			// (go-slide-creator-cpqzp).
			switch ovr.HighlightColumn {
			case "left":
				left = rule(noFill)
			case "right":
				right = rule(noFill)
			}
		}
		cells := []*jsonschema.GridCellInput{left, right}
		if ovr.Connectors {
			cells = []*jsonschema.GridCellInput{left, {}, right}
		}
		out = append(out, jsonschema.GridRowInput{MinHeight: h, MaxHeight: h, Cells: cells})
	}
	return out
}

// comparisonPlan is one candidate layout: the rows built at a type size and
// row gap, each row's written-fit height and the height the rows share.
type comparisonPlan struct {
	rows   []jsonschema.GridRowInput
	needs  []float64
	avail  float64
	rowGap float64
	textW  float64
	fits   bool
	header bool    // rows[0] is the header row
	total  float64 // the rows' written-fit heights together
	// tightHeader: the header row is one line tall although a header sits
	// within shapegrid.RenderFaceSlack of its box width, because the rows
	// have no room for the second line a renderer's wider face needs.
	tightHeader bool
	// tightRows: a body cell sits within the same slack of its box width and
	// the rows have no room for its second line.
	tightRows bool
}

// sizeRows hands the rows their heights. Rows that fit are content-sized
// (go-slide-creator-x0b82): the header band is exactly its written need, and
// each body row its need grown by an equal share of the surplus up to
// comparisonMinFillFrac of the area, at most comparisonStretchMax x its need
// — equal flex rows turned a one-word header into a body-row-tall band and
// one-line items into ~100px tinted slabs. The grid centres the block. Rows
// that cannot fit share what the header band leaves in proportion to their
// needs, so the header keeps its band and the crowded rows take height from
// the sparse ones.
func (p comparisonPlan) sizeRows() {
	if p.fits {
		p.contentSizeRows()
		return
	}
	for i := range p.rows {
		if i == 0 && p.header {
			p.rows[i].MinHeight, p.rows[i].MaxHeight = math.Ceil(p.needs[i]), math.Ceil(p.needs[i])
			continue
		}
		p.rows[i].Flex = math.Max(math.Ceil(p.needs[i]), 1)
	}
}

// Content-sized comparison rows: body rows grow towards
// comparisonMinFillFrac of the area, each at most comparisonStretchMax x its
// written need, so a one-line item keeps its text above a quarter of its row.
const (
	comparisonMinFillFrac  = 0.5
	comparisonStretchMax   = 1.15
	comparisonRowMinGrowPt = 0.5
)

// contentSizeRows pins every row at its written need and shares the surplus
// up to comparisonMinFillFrac of the area among the body rows.
func (p comparisonPlan) contentSizeRows() {
	used := p.total
	body := 0
	for i := range p.rows {
		h := math.Ceil(p.needs[i])
		p.rows[i].MinHeight, p.rows[i].MaxHeight, p.rows[i].Flex = h, h, 0
		if !(i == 0 && p.header) {
			body++
		}
	}
	gaps := float64(len(p.rows)-1) * p.rowGap
	target := (p.avail+gaps)*comparisonMinFillFrac - gaps
	if body == 0 || used >= target {
		return
	}
	extra := (target - used) / float64(body)
	if extra < comparisonRowMinGrowPt {
		return
	}
	for i := range p.rows {
		if i == 0 && p.header {
			continue
		}
		grown := math.Min(p.rows[i].MaxHeight+extra, math.Ceil(p.needs[i]*comparisonStretchMax))
		p.rows[i].MinHeight, p.rows[i].MaxHeight = grown, grown
	}
}

// heights are the row heights sizeRows leads the grid to.
func (p comparisonPlan) heights() []float64 {
	out := append([]float64(nil), p.needs...)
	if p.fits {
		return out
	}
	avail, total, from := p.avail, 0.0, 0
	if p.header && len(out) > 0 {
		avail -= out[0]
		from = 1
	}
	for _, n := range out[from:] {
		total += n
	}
	for i := from; i < len(out) && total > 0; i++ {
		out[i] = math.Max(avail, 0) * out[i] / total
	}
	return out
}

// comparisonLayout sizes the rows to the written fit of their tallest cell at
// the real column width (go-slide-creator-n1muf). When the rows do not fit the
// content area at the default sizes, the row gap gives way first, then the
// type steps to the 12pt body / 14pt header floor; an authored size is kept.
// A step is taken only when it makes the rows fit, so overflowing payloads
// keep the default sizes (and report BODY_TOO_LONG when the area is known).
func comparisonLayout(ctx ExpandContext, vals *Comparison2colValues, ovr *Comparison2colOverrides, cellOverrides map[int]any) comparisonPlan {
	headerSize := ResolveSize(ovr.HeaderSize, scaleLeadPt)
	bodySize := ResolveSize(ovr.BodySize, scaleSubheadPt)
	type step struct{ header, body, gap float64 }
	steps := []step{{headerSize, bodySize, ctx.Gap(comparisonGapPt)}, {headerSize, bodySize, ctx.Gap(comparisonMinRowGapPt)}}
	if ovr.HeaderSize == 0 || ovr.BodySize == 0 {
		st := step{headerSize, bodySize, ctx.Gap(comparisonMinRowGapPt)}
		if ovr.HeaderSize == 0 {
			st.header = comparisonMinHeaderPt
		}
		if ovr.BodySize == 0 {
			st.body = comparisonMinBodyPt
		}
		steps = append(steps, st)
	}
	// Short rows read at the template's body step: the lead heading over 18pt
	// rows, at the default and then the minimum row gap, ahead of the 14pt rows
	// and taken only while the rows need at most comparisonGrowMaxFill of the
	// area and no header sits within the renderer's face slack of its width
	// (go-slide-creator-umknm).
	grown := 0
	if ovr.HeaderSize == 0 && ovr.BodySize == 0 && ctx.growsType() && ctx.wide() {
		steps = append([]step{{scaleLeadPt, scaleLeadPt, ctx.Gap(comparisonGapPt)}, {scaleLeadPt, scaleLeadPt, ctx.Gap(comparisonMinRowGapPt)}}, steps...)
		grown = 2
	}
	plans := make([]comparisonPlan, 0, len(steps))
	for i, st := range steps {
		plan := comparisonMeasure(ctx, vals, ovr, cellOverrides, st.header, st.body, st.gap)
		if i < grown {
			maxFill := comparisonGrowMaxFill
			if i == grown-1 {
				maxFill = comparisonGrowTightFill
			}
			if comparisonGrownHolds(ctx, vals, plan, st.header, maxFill) {
				return plan
			}
			continue
		}
		if plan.fits {
			// A header left on one line within a renderer's face slack of its
			// width is wrapped and shrunk by that renderer alone, and the two
			// headers read at two sizes. With no room for its second line —
			// a source line or a takeaway took it — the headers step down one
			// size together, where the long one holds its line with room
			// (go-slide-creator-0d9xy).
			if plan.tightHeader && ovr.HeaderSize == 0 && st.header > comparisonMinHeaderPt {
				if lower := comparisonMeasure(ctx, vals, ovr, cellOverrides, comparisonMinHeaderPt, st.body, st.gap); lower.fits && !lower.tightHeader {
					return lower
				}
			}
			return plan
		}
		plans = append(plans, plan)
	}
	// No step holds every row at its full margins. Rows that share the area
	// are still written whole where the writer's one-line margin clamp lets
	// them be, and the first step at which every cell is — the default sizes
	// before the floor — keeps the comparison at one size. Keeping the default
	// sizes regardless would let the writer shrink the crowded rows alone
	// (14pt rows beside a 13.4pt one) where the 12pt step sets every row
	// whole (go-slide-creator-bhoo3).
	for _, plan := range plans {
		if ctx.LayoutBounds.Width > 0 && ctx.LayoutBounds.Height > 0 && !comparisonShrinks(ctx, plan) {
			return plan
		}
	}
	return plans[0]
}

// comparisonGrowMaxFill is the share of the content area the rows may need at
// a grown type step.
const comparisonGrowMaxFill = 0.85

// comparisonGrowTightFill is the share the rows may need at the lead step
// with the row gap at its minimum, the last grown step before the 14pt rows.
const comparisonGrowTightFill = 0.95

// comparisonGrownHolds reports whether the rows at a grown type step fit with
// every cell and header on the lines it was measured at, and need at most
// maxFill of the area.
func comparisonGrownHolds(ctx ExpandContext, vals *Comparison2colValues, plan comparisonPlan, headerPt, maxFill float64) bool {
	return plan.fits && !plan.tightHeader && !plan.tightRows && plan.total <= plan.avail*maxFill && comparisonHeadersHold(ctx, vals, plan, headerPt)
}

// comparisonHeadersHold reports whether both column headers set on one line
// at size, with the renderer's face slack to spare.
func comparisonHeadersHold(ctx ExpandContext, vals *Comparison2colValues, plan comparisonPlan, size float64) bool {
	w := plan.textW/shapegrid.RenderFaceSlack - 2*defaultShapeInsetLRPt
	for _, h := range []string{vals.HeaderLeft, vals.HeaderRight} {
		if h != "" && measuredLines(h, ctx.Theme.BodyFont, true, size, w) > 1 {
			return false
		}
	}
	return true
}

// Floors the comparison steps down to before it reports BODY_TOO_LONG.
const (
	comparisonMinRowGapPt = 4.0
	comparisonMinHeaderPt = 14.0
	comparisonMinBodyPt   = 12.0
)

// comparisonMeasure builds the rows at one type size and row gap and measures
// each row's written fit at the real text-column width.
func comparisonMeasure(ctx ExpandContext, vals *Comparison2colValues, ovr *Comparison2colOverrides, cellOverrides map[int]any, headerSize, bodySize, rowGap float64) comparisonPlan {
	areaW, areaH := sizingAreaPt(ctx)
	textW := (areaW - ctx.Gap(comparisonGapPt)) / 2
	if ovr.Connectors {
		textW = (areaW - 2*comparisonConnectorColGap) * comparisonConnectorColPct / 100
	}
	rows := buildComparison2colRows(ctx, vals, ovr, cellOverrides, headerSize, bodySize)
	plan := comparisonPlan{rows: rows, rowGap: rowGap, textW: textW, header: vals.HeaderLeft != "" || vals.HeaderRight != ""}
	plan.avail = areaH - float64(len(rows)-1)*rowGap
	if comparisonOpen(ovr) {
		plan.avail -= comparisonRulesPt(len(rows), plan.header)
	}
	// A row is as tall as its tallest cell needs. A cell that sits on one line
	// within shapegrid.RenderFaceSlack of its box takes the two lines a
	// renderer's wider face wraps it to (labelRowNeedPt), while the rows
	// still fit with them: a row one line tall left that renderer to shrink
	// the one cell, and the comparison read at two sizes
	// (go-slide-creator-bhoo3).
	total, wrapTotal := 0.0, 0.0
	var wrapNeeds []float64
	for _, r := range rows {
		need, wrapNeed := 0.0, 0.0
		for _, cell := range r.Cells {
			if cell != nil && cell.Shape != nil && len(cell.Shape.Text) > 0 {
				n := rowTextNeedPt(ctx.themeFonts(), cell.Shape.Text, textW)
				need = max(need, n)
				wrapNeed = max(wrapNeed, labelRowNeedPt(ctx.themeFonts(), cell.Shape.Text, textW, n))
			}
		}
		plan.needs = append(plan.needs, need)
		wrapNeeds = append(wrapNeeds, wrapNeed)
		total += need
		wrapTotal += wrapNeed
	}
	if wrapTotal > plan.avail {
		for i, w := range wrapNeeds {
			if w > plan.needs[i] && !(i == 0 && plan.header) {
				plan.tightRows = true
			}
		}
	}
	switch {
	case wrapTotal <= plan.avail:
		plan.needs, total = wrapNeeds, wrapTotal
	case plan.header && wrapNeeds[0] > plan.needs[0]:
		// The header row comes first: its second line is what keeps the two
		// headers at one size.
		if grown := total + wrapNeeds[0] - plan.needs[0]; grown <= plan.avail {
			plan.needs[0], total = wrapNeeds[0], grown
		} else {
			plan.tightHeader = total <= plan.avail
		}
	}
	plan.fits = total <= plan.avail
	plan.total = total
	if !plan.fits {
		// Rows past the fit share the area in proportion to their needs; a
		// need beyond the whole area counts as the area.
		for i := range plan.needs {
			plan.needs[i] = math.Min(plan.needs[i], plan.avail)
		}
	}
	return plan
}

// comparisonShrinks reports whether the writer would store a shrink for some
// cell of plan at the heights sizeRows leads to. A one-line cell in a short
// row can still be written whole (the writer clamps a degenerate shape's
// margin), so this is measured rather than read off the needs.
func comparisonShrinks(ctx ExpandContext, plan comparisonPlan) bool {
	heights := plan.heights()
	for i, r := range plan.rows {
		h := heights[i]
		for _, cell := range r.Cells {
			if cell == nil || cell.Shape == nil || len(cell.Shape.Text) == 0 {
				continue
			}
			tb, err := shapegrid.ResolveTextInput(cell.Shape.Text)
			if err != nil || tb == nil {
				continue
			}
			tb.ThemeFonts = ctx.themeFonts()
			if !pptx.AutofitFitsFor(tb, pptx.RectEmu{CX: int64(plan.textW * types.EMUPerPoint), CY: int64(h * types.EMUPerPoint)}) {
				return true
			}
		}
	}
	return false
}

// buildComparison2colRows builds the header row (when headers are given) and
// one row per comparison at the given type sizes.
func buildComparison2colRows(ctx ExpandContext, vals *Comparison2colValues, ovr *Comparison2colOverrides, cellOverrides map[int]any, headerSize, bodySize float64) []jsonschema.GridRowInput {
	baseAccent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)

	// Body-row fills. When no explicit row_fill is given, alternate body rows
	// between two surface tints (zebra striping). The banding is a grouping cue:
	// it makes each left/right pair read as one unit and keeps sparse 3-row
	// comparisons from looking like floating, ungrouped cells. An explicit
	// row_fill overrides striping and paints every body row the same color.
	//
	// The two bands are the template's declared subtle / paper surfaces, or
	// the dk1 neutral steps (4% / 8%) where a role is undeclared or is the
	// page colour; no row is outlined (go-slide-creator-pgdkp).
	open := comparisonOpen(ovr)
	striped := ovr.RowFill == "" && !open
	stripeFillA, stripeFillB := surfacePairJSON(ctx) // even / odd body rows
	uniformFill := json.RawMessage(fmt.Sprintf(`"%s"`, ovr.RowFill))
	if open && ovr.RowFill == "" {
		// Open rows carry no fill: rules and whitespace group them.
		uniformFill = noFill
	}
	if striped && ovr.Connectors && !open {
		// Connector rows are already grouped by the connector rule, so the
		// left column takes one neutral (non-white) surface instead of zebra
		// bands; the right column carries the accent tint.
		striped = false
		uniformFill = stripeFillA
	}

	hasHeaders := vals.HeaderLeft != "" || vals.HeaderRight != ""
	cellIdx := 0 // running cell index for cell_overrides

	var rows []jsonschema.GridRowInput

	// Header row (optional)
	if hasHeaders {
		rows = append(rows, comparison2colHeaderRow(ctx, vals, ovr, cellOverrides, baseAccent, headerSize, open))
		cellIdx += 2
	}

	// Connector mode: right cells sit on an accent tint (their text colour is
	// measured against the tinted fill) and left cells gain an accent stripe.
	rightTint := inactiveTintTone(baseAccent)
	rightTintJSON := rightTint.fillJSON()
	rightTextColor := readableTextOn(ctx, rightTint, "dk1")

	// Body rows — apply inline markdown emphasis (**bold**, *italic*)
	for bi, row := range vals.Rows {
		// Rows alternate two tints and carry no outline: outlined-white
		// beside filled-grey read as a rendering bug (go-slide-creator-pgdkp).
		// An authored row_fill is kept as written.
		rowFillJSON := uniformFill
		if striped {
			rowFillJSON = stripeFillA
			if bi%2 == 1 {
				rowFillJSON = stripeFillB
			}
		}
		rowLine := noLine

		leftText := labelText(pptx.ConvertMarkdownEmphasis(row.Left), bodySize, false, "dk1", "l")
		rightColor := "dk1"
		if ovr.Connectors && !open {
			rightColor = rightTextColor
		}
		rightText := labelText(pptx.ConvertMarkdownEmphasis(row.Right), bodySize, false, rightColor, "l")

		leftCell := &jsonschema.GridCellInput{
			Shape: &jsonschema.ShapeSpecInput{
				Geometry: "rect",
				Fill:     rowFillJSON,
				Line:     rowLine,
				Text:     leftText,
			},
		}
		applyCellOverride(leftCell, cellOverrides, cellIdx, baseAccent)
		cellIdx++

		rightCell := &jsonschema.GridCellInput{
			Shape: &jsonschema.ShapeSpecInput{
				Geometry: "rect",
				Fill:     rowFillJSON,
				Line:     rowLine,
				Text:     rightText,
			},
		}
		if ovr.Connectors && !open {
			rightCell.Shape.Fill = rightTintJSON
			rightCell.Shape.Line = nil
		}
		if open {
			openComparisonEmphasis(leftCell, rightCell, row, ovr.HighlightColumn, bodySize, rightTintJSON, strongestReadableInk(ctx, rightTint, "dk1"))
		}
		applyCellOverride(rightCell, cellOverrides, cellIdx, baseAccent)
		cellIdx++

		if !ovr.Connectors {
			rows = append(rows, jsonschema.GridRowInput{
				Cells: []*jsonschema.GridCellInput{leftCell, rightCell},
			})
			continue
		}
		connectorRow := jsonschema.GridRowInput{
			Cells:     []*jsonschema.GridCellInput{leftCell, comparison2colConnectorCell(ctx, baseAccent), rightCell},
			Connector: &jsonschema.ConnectorSpecInput{Style: "line", Color: baseAccent, Width: 1.5},
		}
		if open {
			// Open rows have no tile edge for a rule to join: the badge in
			// the gutter carries the "leads to" on its own.
			connectorRow.Connector = nil
		}
		rows = append(rows, connectorRow)
	}

	return rows
}

// comparison2colHeaderRow is the header row: the two column headers (with a
// gap cell between them in connector mode), taking cell indices 0 and 1 of
// cell_overrides.
func comparison2colHeaderRow(ctx ExpandContext, vals *Comparison2colValues, ovr *Comparison2colOverrides, cellOverrides map[int]any, baseAccent string, headerSize float64, open bool) jsonschema.GridRowInput {
	leftAccent := ctx.ResolveCellAccent(baseAccent, 0, ovr.CellAccentMode)
	rightAccent := ctx.ResolveCellAccent(baseAccent, 1, ovr.CellAccentMode)

	leftHeader := labelText(vals.HeaderLeft, headerSize, true, "lt1", "ctr")
	rightHeader := labelText(vals.HeaderRight, headerSize, true, "lt1", "ctr")

	leftCell := &jsonschema.GridCellInput{
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "rect",
			Fill:     json.RawMessage(fmt.Sprintf(`"%s"`, leftAccent)),
			Text:     leftHeader,
		},
	}
	rightCell := &jsonschema.GridCellInput{
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "rect",
			Fill:     json.RawMessage(fmt.Sprintf(`"%s"`, rightAccent)),
			Text:     rightHeader,
		},
	}
	if open {
		openComparisonHeader(ctx, leftCell, vals.HeaderLeft, headerSize, leftAccent, ovr.HighlightColumn == "left")
		openComparisonHeader(ctx, rightCell, vals.HeaderRight, headerSize, rightAccent, ovr.HighlightColumn == "right")
	}
	applyCellOverride(leftCell, cellOverrides, 0, leftAccent)
	applyCellOverride(rightCell, cellOverrides, 1, rightAccent)

	headerCells := []*jsonschema.GridCellInput{leftCell, rightCell}
	if ovr.Connectors {
		headerCells = []*jsonschema.GridCellInput{leftCell, {}, rightCell}
	}
	return jsonschema.GridRowInput{Cells: headerCells}
}

// openComparisonHeader restyles a header cell for the open style: a bold
// heading over its accent rule, not a filled band. Only a highlighted
// column's header takes the solid accent.
func openComparisonHeader(ctx ExpandContext, cell *jsonschema.GridCellInput, text string, size float64, accent string, highlight bool) {
	cell.Shape.Fill, cell.Shape.Line = noFill, noLine
	ink := "dk1"
	if highlight {
		var tone fillTone
		tone, ink = accentFillAndInk(ctx, fillTone{Color: accent}, 4.5)
		cell.Shape.Fill = tone.fillJSON()
	}
	cell.Shape.Text = labelText(text, size, true, ink, "l")
}

// openComparisonEmphasis tints the cells of the one emphasis of an open
// comparison: both cells of a highlighted row, or the cell in the highlighted
// column.
func openComparisonEmphasis(left, right *jsonschema.GridCellInput, row Comparison2colRow, column string, bodySize float64, tint json.RawMessage, ink string) {
	if row.Highlight || column == "left" {
		left.Shape.Fill = tint
		left.Shape.Text = labelText(pptx.ConvertMarkdownEmphasis(row.Left), bodySize, true, ink, "l")
	}
	if row.Highlight || column == "right" {
		right.Shape.Fill = tint
		right.Shape.Text = labelText(pptx.ConvertMarkdownEmphasis(row.Right), bodySize, true, ink, "l")
	}
}

// Connector-mode geometry: each text column keeps comparisonConnectorColPct of
// the grid width and the centre gutter takes the rest. The column gap is kept
// small so the accent rule visibly joins each cell to the connector badge.
const (
	comparisonConnectorColPct    = 45
	comparisonConnectorColGap    = 2
	comparisonConnectorBadgeSize = 24.0 // pt; the badge is a circle this tall, centred on its row
)

// comparison2colConnectorCell is the gutter cell of one connector row: a small
// accent circle carrying a chevron, vertically centred on the row. The row's
// line connector joins it to the left and right cells.
func comparison2colConnectorCell(ctx ExpandContext, accent string) *jsonschema.GridCellInput {
	fill := json.RawMessage(fmt.Sprintf(`"%s"`, accent))
	return &jsonschema.GridCellInput{
		MaxHeight: comparisonConnectorBadgeSize,
		Fit:       "contain",
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "ellipse",
			Fill:     fill,
			Icon: &jsonschema.IconInput{
				Name:  "chevron-right",
				Fill:  iconFillOn(ctx, fill, accent),
				Scale: 0.7,
			},
		},
	}
}

func comparisonWithMarkers(values *Comparison2colValues, ovr *Comparison2colOverrides) *Comparison2colValues {
	if ovr.Markers != "tick-cross" {
		return values
	}
	copyValues := *values
	copyValues.Rows = append([]Comparison2colRow(nil), values.Rows...)
	for i := range copyValues.Rows {
		copyValues.Rows[i].Left = markedCell("✓ ", copyValues.Rows[i].Left)
		copyValues.Rows[i].Right = markedCell("✗ ", copyValues.Rows[i].Right)
	}
	return &copyValues
}

// markedCell puts the mark before a cell's text unless the cell already starts
// with a tick or a cross (a pro or a con the author sorted by meaning).
func markedCell(mark, text string) string {
	if strings.HasPrefix(text, "✓") || strings.HasPrefix(text, "✗") {
		return text
	}
	return mark + text
}
