package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/textcapacity"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ---------------------------------------------------------------------------
// card-grid pattern — parameterized N×M titled cards (D5)
// ---------------------------------------------------------------------------

func init() {
	Default().Register(&cardGrid{})
}

type cardGrid struct{}

func (c *cardGrid) Name() string { return "card-grid" }
func (c *cardGrid) Description() string {
	return "Grid of 2–12 titled cards; columns and rows are optional and a last row that is not full stays short"
}
func (c *cardGrid) UseWhen() string {
	return "2-12 freeform titled cards with custom content per cell, any count (5 render as 3 + 2, 7 as 4 + 3); prefer kpi-3up for exactly 3 KPIs, comparison-2col for 2-column tradeoffs, bmc-canvas for a 9-block business model"
}
func (c *cardGrid) NotWhen() string {
	return "Exactly 3 numeric KPIs (use kpi-3up), two-column pros/cons (use comparison-2col), standard BMC (use bmc-canvas), or a single hero metric (use stat-hero)"
}
func (c *cardGrid) Version() int      { return 2 }
func (c *cardGrid) CellsHint() string { return "2-12" }
func (c *cardGrid) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		IconSupport:   "svg_and_text",
		Category:      "data-display",
		NarrativeRole: []string{"evidence"},
		PairsWith:     []string{"kpi-3up", "process-flow", "pull-quote"},
		DensityClass:  "medium",
		AccentWeight:  "normal",
	}
}
func (c *cardGrid) SupportsCallout() bool { return true }

// CardGridBodyBudgets measures each card's pre-authoring body capacity at its
// authored font size. It divides the available content area into equal rows
// before looking at the supplied body text, so adding copy cannot raise the
// reported budget by making a content-sized row taller. The header and card
// padding are reserved before measuring the body; budgets are capped at the
// schema's 300-character hard limit.
func CardGridBodyBudgets(ctx ExpandContext, v *CardGridValues, o *CardGridOverrides) []int {
	if v == nil {
		return nil
	}
	columns, gridRows, ok := v.Shape()
	if !ok {
		return nil
	}
	if o == nil {
		o = &CardGridOverrides{}
	}
	areaW, areaH := sizingAreaPt(ctx)
	cardW := equalColumnWidthPt(areaW, columns, ctx.Gap(contentSizedRowGapPt))
	textW := cardW - 2*defaultShapeInsetLRPt
	rowH := (areaH - float64(gridRows-1)*ctx.Gap(contentSizedRowGapPt)) / float64(gridRows)
	if textW <= 0 || rowH <= 0 {
		return make([]int, len(v.Cells))
	}

	headerSize := ResolveSize(o.HeaderSize, sizeHeaderPt)
	bodySize := ResolveSize(o.BodySize, scaleBodyPt)
	budgets := make([]int, len(v.Cells))
	headerHeights := make([]float64, len(v.Cells))
	rowHeaderHeights := make([]float64, gridRows)
	cellWidths := make([]float64, len(v.Cells))
	cellHeights := make([]float64, len(v.Cells))
	for i, cell := range v.Cells {
		cellW, cellH := cardGridTextSpace(cardW, textW, rowH, cell)
		cellWidths[i], cellHeights[i] = cellW, cellH
		headerH := cardGridHeaderHeight(ctx.Theme.BodyFont, cellW, headerSize, o.Style, cell.Header, i)
		if o.Style == "soft-card" && cell.Recommended {
			headerH += 9 * contentLineHeight
		}
		headerHeights[i] = headerH
		row := i / columns
		if row < len(rowHeaderHeights) && headerH > rowHeaderHeights[row] {
			rowHeaderHeights[row] = headerH
		}
	}
	for i := range v.Cells {
		headerH := headerHeights[i]
		if row := i / columns; row < len(rowHeaderHeights) && rowHeaderHeights[row] > headerH {
			headerH = rowHeaderHeights[row]
		}
		bodyH := cellHeights[i] - headerH
		if bodyH <= 0 || cellWidths[i] <= 0 {
			continue
		}
		budget := textcapacity.ForPlaceholder(types.PlaceholderInfo{
			Bounds:   types.BoundingBox{Width: int64(cellWidths[i] * types.EMUPerPoint), Height: int64(bodyH * types.EMUPerPoint)},
			FontSize: int(bodySize * 100),
		}, "").MaxChars
		if budget > 300 {
			budget = 300
		}
		budgets[i] = budget
	}
	return budgets
}

func cardGridTextSpace(cardW, textW, rowH float64, cell CardGridCell) (float64, float64) {
	shapeH := rowH
	if cell.Secondary != nil {
		shapeH *= 0.6 // lower 40% is the secondary chart
	}
	cellH := shapeH - 2*defaultShapeInsetTBPt - cardPadPt
	if cell.Icon == nil {
		return textW, cellH
	}
	icon := cell.Icon.Resolve("", "top")
	if icon == nil {
		return textW, cellH
	}
	scale := 0.6
	explicitScale := icon.Scale > 0 && icon.Scale <= 1
	if explicitScale {
		scale = icon.Scale
	}
	iconSize := math.Min(cardW, shapeH) * scale
	switch icon.Position {
	case "left":
		return textW - math.Min(iconSize, cardW*0.25) - 6, cellH
	case "top":
		if !explicitScale && cardW > shapeH*1.2 {
			iconSize = math.Min(iconSize, shapeH*0.4)
		}
		return textW, cellH - iconSize - 6
	default:
		return textW, cellH
	}
}

func cardGridHeaderHeight(font string, textW, headerSize float64, style, header string, cellIndex int) float64 {
	if style == "numbered-badge" {
		_, header = extractNumberPrefix(header, cellIndex+1)
	}
	height := sizedTextHeightPt(font, math.Max(textW, 1),
		textParagraph{text: header, size: headerSize, bold: true})
	if style == "numbered-badge" {
		badgeSize := math.Min(headerSize*1.5, sizeBadgeNumeralMaxPt)
		height += badgeSize * contentLineHeight
	}
	return height
}

// PostExpandWarnings reports a card body past the budget for its own grid
// shape. The schema's 300-character maximum is the budget of a small grid, so
// an agent sizing its copy by the schema alone fills a dense grid with text
// that renders at a few points; this says how much the shape actually holds
// (go-slide-creator-0g6p).
func (c *cardGrid) PostExpandWarnings(ctx ExpandContext, values, overrides any) []string {
	v := asPtr[CardGridValues](values)
	if v == nil {
		return nil
	}
	o := overridesOrZero[CardGridOverrides](overrides)
	budgets := CardGridBodyBudgets(ctx, v, o)
	var warnings []string
	// Character budgets are planning hints. A post-expansion overflow warning
	// must first establish that the actual open composition exceeds its frame.
	if cardGridStyle(v, o) == cardGridStyleOpen {
		grid, err := c.Expand(ctx, v, o, nil)
		_, areaH := sizingAreaPt(ctx)
		if err == nil && cardGridHeight(grid) <= areaH {
			return nil
		}
	}
	for i, cell := range v.Cells {
		budget := budgets[i]
		if n := runeLen(cell.Body); n > budget {
			warnings = append(warnings, fmt.Sprintf(
				"%s: card-grid cells[%d].body is %d characters; this card holds about %d at %.0fpt in the selected content area — trim it, or use fewer cards",
				ErrCodeBodyTooLong, i, n, budget, ResolveSize(o.BodySize, scaleBodyPt)))
		}
	}
	// Every card-grid card is filled, so an authored border outlines a filled
	// shape. Honoured, but reported (go-slide-creator-pgdkp).
	if line := buildCardGridLineOverride(o, "accent1"); line != nil && string(line) != `"none"` {
		warnings = append(warnings, ErrCodeFilledShapeOutlined+": card-grid overrides draw a border (border / line_color / line_width) round filled cards; drop it — the grid gap and neutral card tints already separate the cards")
	}
	return warnings
}
func (c *cardGrid) SupportsInlineMarkdown() bool { return true }

func (c *cardGrid) BudgetConfigurations() []BudgetConfig {
	return []BudgetConfig{
		{Columns: 2, Rows: 2},
		{Columns: 3, Rows: 2},
		{Columns: 2, Rows: 3},
	}
}

func (c *cardGrid) ExemplarValues() any {
	return &CardGridValues{
		Columns: 3,
		Rows:    2,
		Cells: []CardGridCell{
			// Realistic 1-2 line consulting copy: exemplars are agent-visible
			// (show_pattern, plan_deck fit prediction), and numbered
			// placeholders fit trivially (go-slide-creator-swt4x).
			{Header: "Pricing discipline", Body: "Retire ad-hoc discounts and enforce one price corridor per segment"},
			{Header: "Procurement", Body: "Consolidate 1,400 suppliers into 300 strategic partners by 2026"},
			{Header: "Network footprint", Body: "Close four sub-scale depots and serve their regions from two hubs"},
			{Header: "Digital channel", Body: "Move repeat orders to self-service and free up sales capacity"},
			{Header: "Working capital", Body: "Cut inventory days from 62 to 45 through demand-driven planning"},
			{Header: "Organisation", Body: "Merge regional back offices into one shared-service centre"},
		},
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// CardGridCell is a single card with a header and body.
// Supports string shorthand: "Header | Body" unmarshals to {header:"Header", body:"Body"}.
// The optional Icon field is used only with the "icon-card" style.
//
// The optional Secondary field embeds a small chart (sparkline / bar_chart /
// line_chart) rendered below the card's title+body via a composite cell. Only
// one secondary is allowed per card (enforced by the field being a single
// pointer rather than an array).
type CardGridCell struct {
	Header      string          `json:"header"`
	Body        string          `json:"body"`
	Recommended bool            `json:"recommended,omitempty"` // accent-filled recommended card in soft-card style
	Icon        *IconRef        `json:"icon,omitempty"`        // Icon: bundled-name string shorthand or {name|path|url|svg_data, fill?, alt?, position?} object
	Secondary   *SecondaryChart `json:"secondary,omitempty"`   // Optional embedded chart (one per cell)
}

// UnmarshalJSON supports string shorthand "Header | Body" (or a bare "Header") or object {header, body}.
func (c *CardGridCell) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		// "Header | Body", or a bare "Header": a named list entry without a body.
		parts := strings.SplitN(s, " | ", 2)
		if strings.TrimSpace(parts[0]) == "" {
			return &ValidationError{
				Pattern: "card-grid",
				Path:    "cells[]",
				Code:    ErrCodeInvalidShape,
				Message: fmt.Sprintf("CardGridCell string must be \"Header | Body\" or a bare \"Header\", got %q", s),
				Fix:     ReshapeValueFix("cells[]", `string "Header | Body" or {"header": "...", "body": "..."}`, "Header | Body"),
			}
		}
		c.Header = parts[0]
		if len(parts) == 2 {
			c.Body = parts[1]
		}
		return nil
	}
	type alias CardGridCell
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return &ValidationError{
			Pattern: "card-grid",
			Path:    "cells[]",
			Code:    ErrCodeInvalidShape,
			Message: fmt.Sprintf("CardGridCell must be string \"Header | Body\" or {header, body}: %v", err),
			Fix:     ReshapeValueFix("cells[]", `string "Header | Body" or {"header": "...", "body": "..."}`, "Header | Body"),
		}
	}
	*c = CardGridCell(a)
	return nil
}

// CardGridValues is the values type for card-grid.
//
// Columns and Rows are optional (go-slide-creator-0w4va): the grid follows the
// cards, not the other way round. With neither set the cards are arranged by
// count (cardGridAutoColumns); with one set the other is derived; with both
// set the grid may be larger than the card count, and the last row is then
// left short instead of the input being refused. See Shape.
type CardGridValues struct {
	Columns int            `json:"columns,omitempty"`
	Rows    int            `json:"rows,omitempty"`
	Cells   []CardGridCell `json:"cells"`
}

// Card-grid bounds: an explicit column or row count, and the cards one grid
// holds.
const (
	cardGridMaxColumns = 5
	cardGridMaxRows    = 5
	cardGridMaxCells   = cardGridMaxColumns * cardGridMaxRows
)

// cardGridAutoColumns is the column count for n cards when the author gives
// neither columns nor rows: a balanced arrangement whose short last row is at
// most one card shorter than the rows above it where the count allows
// (5 = 3 + 2, 7 = 4 + 3, 11 = 4 + 4 + 3).
func cardGridAutoColumns(n int) int {
	switch {
	case n <= 3:
		return max(n, 1)
	case n == 4:
		return 2
	case n <= 6, n == 9:
		return 3
	case n == 10:
		return 5
	case n <= 12:
		return 4
	default:
		return cardGridMaxColumns
	}
}

// Shape resolves the grid the cards are laid out on: the column count and the
// number of rows actually used. ok is false when the cards cannot be placed —
// no cards, a column or row count outside 1–5, or more cards than the stated
// grid holds; Validate reports which.
func (v *CardGridValues) Shape() (columns, rows int, ok bool) {
	n := len(v.Cells)
	if n == 0 || v.Columns < 0 || v.Rows < 0 || v.Columns > cardGridMaxColumns || v.Rows > cardGridMaxRows {
		return 0, 0, false
	}
	columns = v.Columns
	if columns == 0 {
		if v.Rows > 0 {
			columns = (n + v.Rows - 1) / v.Rows
		} else {
			columns = cardGridAutoColumns(n)
		}
	}
	rows = (n + columns - 1) / columns
	if columns > cardGridMaxColumns || rows > cardGridMaxRows || (v.Rows > 0 && rows > v.Rows) {
		return 0, 0, false
	}
	return columns, rows, true
}

// cardGridLastRowAligns are the accepted overrides.last_row values.
var cardGridLastRowAligns = []string{"center", "left"}

// CardGridOverrides extends TextOverrides with a Style field for visual variants
// plus generic surface overrides (card_fill, line_color, line_width, border) that
// apply on top of any style. The surface overrides let a caller paint cards with a
// pale brand surface (e.g. card_fill "#FFF5ED") and control the card border without
// hardcoding any template-specific color in the engine.
type CardGridOverrides struct {
	TextOverrides
	Style string `json:"style,omitempty"` // "open" (default), "filled", "accent-stripe", "numbered-badge", "icon-card", "tinted", "soft-card"
	// CardFill overrides every card's fill with a caller-supplied hex (e.g. "#FFF5ED")
	// or scheme color name. Applies across all styles.
	CardFill string `json:"card_fill,omitempty"`
	// LineColor sets an explicit card border color (hex or scheme name). Takes
	// precedence over Border when set.
	LineColor string `json:"line_color,omitempty"`
	// LineWidth sets the card border width in points (0–12). Takes precedence over
	// Border when set; defaults to 1pt when LineColor is set without a width.
	LineWidth float64 `json:"line_width,omitempty"`
	// Border is a convenience border keyword: "none" (explicit no border), "subtle"
	// (thin dk1 hairline), or "accent" (1pt accent-colored border). Ignored when
	// LineColor/LineWidth are set.
	Border string `json:"border,omitempty"`
	// LastRow places a last row that holds fewer cards than the rows above
	// it: "center" (default) or "left". Card widths are the same either way.
	LastRow string `json:"last_row,omitempty"`
}

// validCardGridStyles enumerates the allowed style values.
var validCardGridStyles = map[string]bool{
	"":               true, // default = open
	"open":           true,
	"filled":         true,
	"accent-stripe":  true,
	"numbered-badge": true,
	"icon-card":      true,
	"tinted":         true,
	"soft-card":      true,
}

// validCardGridBorders enumerates the allowed border keyword values.
var validCardGridBorders = map[string]bool{
	"":       true,
	"none":   true,
	"subtle": true,
	"accent": true,
}

// ---------------------------------------------------------------------------
// Interface methods
// ---------------------------------------------------------------------------

func (c *cardGrid) NewValues() any       { return &CardGridValues{} }
func (c *cardGrid) NewOverrides() any    { return &CardGridOverrides{} }
func (c *cardGrid) NewCellOverride() any { return &CellOverride{} }

func (c *cardGrid) Schema() *Schema {
	cellSchema := OneOfSchema(
		StringSchema(0).WithDescription("\"Header | Body\" or \"Header\""),
		ObjectSchema(
			map[string]*Schema{
				"header":      StringSchema(80).WithDescription("Card header/title"),
				"body":        StringSchema(300).WithDescription("Optional. 300 characters is a hard maximum, not a fit guarantee; a denser grid holds less. expand_pattern reports a template- and font-aware pre-authoring budget for each card and emits BODY_TOO_LONG above it."),
				"recommended": BooleanSchema().WithDescription("Highlight this card with accent fill and a Recommended badge (soft-card style)"),
				"icon":        IconRefSchema("Optional icon: bundled name string (e.g. \"rocket\") or {name|path|url|svg_data, fill?, alt?, position?} object. Used with icon-card style; also rendered as overlay when set with other styles."),
				"secondary":   SecondaryChartSchema(),
			},
			[]string{"header"},
		).WithAdditionalProperties(false),
	).WithDescription("Card cell: \"Header | Body\", a bare \"Header\", or {header, body?, icon?, secondary?}; header-only cards are tiles")

	valuesSchema := ObjectSchema(
		map[string]*Schema{
			"columns": IntegerSchema(1, cardGridMaxColumns).WithDescription("Optional columns (1–5); omitted, the cards are arranged by count (5 as 3 + 2, 7 as 4 + 3)"),
			"rows":    IntegerSchema(1, cardGridMaxRows).WithDescription("Optional rows (1–5); a grid larger than the card count leaves the last row short"),
			"cells":   ArraySchema(cellSchema, 1, cardGridMaxCells).WithDescription("Cards in row-major order (2–12 read well); the count need not equal columns × rows"),
		},
		[]string{"cells"},
	).WithAdditionalProperties(false)

	overridesSchema := ObjectSchema(
		map[string]*Schema{
			"accent":           accentSchema(),
			"semantic_accent":  semanticAccentSchema(),
			"header_size":      NumberSchema(6, 120).WithDescription("Font size for headers in points"),
			"body_size":        NumberSchema(6, 120).WithDescription("Font size for body text in points"),
			"style":            EnumSchema("open", "filled", "accent-stripe", "numbered-badge", "icon-card", "tinted", "soft-card").WithDescription("Visual style: open (default: bold heading on one rule over the body, no tile; card_fill / border / secondary keep filled), filled (pale tile, accent header), accent-stripe (accent-outlined cards), numbered-badge (circled numbers), icon-card (bundled icon badge above header), tinted (alternating lt1/lt2), soft-card (single pale surface, dark text, no border)").WithDefault("open"),
			"cell_accent_mode": cellAccentModeSchema(),
			"card_fill":        StringSchema(0).WithDescription("Override every card's fill with a hex color (e.g. \"#FFF5ED\") or scheme color name. Applies across all styles; pair with soft-card or accent-stripe for a pale surface."),
			"line_color":       StringSchema(0).WithDescription("Card border color as a hex value or scheme color name. Takes precedence over border when set."),
			"line_width":       NumberSchema(0, 12).WithDescription("Card border width in points (0–12). Defaults to 1 when line_color is set without a width."),
			"border":           EnumSchema("none", "subtle", "accent").WithDescription("Border keyword: none (explicit no border), subtle (thin dk1 hairline), accent (1pt accent-colored border). Ignored when line_color/line_width are set."),
			"last_row":         EnumSchema(cardGridLastRowAligns...).WithDescription("Short last row: center (tiles) or left (open style default); equal card widths").WithDefault("center"),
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
	}).WithDescription("Grid of titled cards; columns and rows are optional and a last row that is not full stays short")
}

func (c *cardGrid) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(c, overrides, c.validate(values, overrides, cellOverrides))
}

func (c *cardGrid) validate(values, overrides any, cellOverrides map[int]any) error {
	vals, err := valuesAs[CardGridValues]("card-grid", values)
	if err != nil {
		return err
	}

	const name = "card-grid"
	var errs []error

	// Validate overrides enums
	errs = append(errs, validateCardGridOverrides(name, overrides)...)

	// columns and rows are optional; a stated one must be 1–5.
	checkNonZeroRange(&errs, name, "columns", vals.Columns, 1, cardGridMaxColumns)
	checkNonZeroRange(&errs, name, "rows", vals.Rows, 1, cardGridMaxRows)
	checkMinItems(&errs, name, "cells", 1, len(vals.Cells), "")

	// The grid only has to hold the cards (go-slide-creator-0w4va): fewer
	// cards than columns × rows leave the last row short. More cards than the
	// grid holds is the one count that cannot be placed.
	_, _, placed := vals.Shape()
	if capacity := cardGridCapacity(vals); capacity > 0 && len(vals.Cells) > capacity {
		e := errCountMismatch(name, "cells", capacity, len(vals.Cells), "")
		e.Message = fmt.Sprintf("card-grid: cells holds %d cards but the grid has room for %d %s", len(vals.Cells), capacity, cardGridCapacityHint(vals))
		errs = append(errs, e)
	}

	// When the cards can be placed but all headers look like KPI metrics,
	// suggest the more specific KPI pattern (fewer tokens, better semantics).
	if placed && cellsLookLikeKPIs(vals.Cells) {
		if swaps := SuggestSwap(Default(), name, len(vals.Cells), true); len(swaps) > 0 {
			errs = append(errs, ErrWrongPatternFor(name, len(vals.Cells), swaps))
		}
	}

	// Per-cell validation
	style := ""
	if ovr := asPtr[CardGridOverrides](overrides); ovr != nil {
		style = ovr.Style
	}
	for i, cell := range vals.Cells {
		errs = append(errs, validateRecommendedCardStyle(cell, style, i))
		path := fmt.Sprintf("cells[%d].header", i)
		checkText(&errs, name, path, cell.Header, 80, textRequired)
		bodyPath := fmt.Sprintf("cells[%d].body", i)
		checkText(&errs, name, bodyPath, cell.Body, 300, textOptional)
		if cell.Secondary != nil {
			errs = append(errs, validateSecondaryChart(name, fmt.Sprintf("cells[%d].secondary", i), cell.Secondary)...)
		}
		if cell.Icon != nil {
			errs = append(errs, validateIconRef(name, fmt.Sprintf("cells[%d].icon", i), *cell.Icon)...)
		}
	}

	// Validate cell_overrides keys (D15 whitelist)
	if coErr := validateCellOverrideKeys(name, cellOverrides, len(vals.Cells), ""); coErr != nil {
		errs = append(errs, coErr)
	}

	return errors.Join(errs...)
}

// cardGridCapacity is the most cards the stated grid holds: columns × rows
// when both are given, else the given dimension × 5 (the other is derived, up
// to its maximum), else 25. It is 0 when a stated dimension is out of range,
// which Validate reports on its own.
func cardGridCapacity(v *CardGridValues) int {
	if v.Columns < 0 || v.Rows < 0 || v.Columns > cardGridMaxColumns || v.Rows > cardGridMaxRows {
		return 0
	}
	columns, rows := v.Columns, v.Rows
	if columns == 0 {
		columns = cardGridMaxColumns
	}
	if rows == 0 {
		rows = cardGridMaxRows
	}
	return columns * rows
}

// cardGridCapacityHint says how to make room for cards the grid cannot hold.
func cardGridCapacityHint(v *CardGridValues) string {
	switch {
	case v.Columns > 0 && v.Rows > 0:
		return fmt.Sprintf("(columns=%d × rows=%d; raise columns or rows, or omit both and the grid is arranged from the card count)", v.Columns, v.Rows)
	case v.Columns > 0:
		return fmt.Sprintf("(columns=%d allows at most %d rows; raise columns or omit it)", v.Columns, cardGridMaxRows)
	case v.Rows > 0:
		return fmt.Sprintf("(rows=%d allows at most %d columns; raise rows or omit it)", v.Rows, cardGridMaxColumns)
	}
	return "(hint: split the cards across two slides)"
}

func validateRecommendedCardStyle(cell CardGridCell, style string, index int) error {
	if cell.Recommended && style != "soft-card" {
		return newValidationError("card-grid", fmt.Sprintf("cells[%d].recommended", index), ErrCodeInvalidShape,
			"recommended is supported only by soft-card style", nil)
	}
	return nil
}

func (c *cardGrid) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	vals, ovr, err := expandTyped[CardGridValues, CardGridOverrides]("card-grid", values, overrides)
	if err != nil {
		return nil, err
	}

	baseAccent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	headerSize := ResolveSize(ovr.HeaderSize, sizeHeaderPt)
	bodySize := ResolveSize(ovr.BodySize, scaleBodyPt)
	style := cardGridStyle(vals, ovr)

	columns, gridRows, ok := vals.Shape()
	if !ok {
		return nil, fmt.Errorf("card-grid: %d cells cannot be placed on columns=%d rows=%d", len(vals.Cells), vals.Columns, vals.Rows)
	}
	if vals.Columns == 0 && vals.Rows == 0 {
		columns, gridRows = c.chooseShape(ctx, vals, ovr, cellOverrides, columns, gridRows)
	}
	// A last row that is not full keeps the card width of the rows above it
	// and is centred by default. Centring needs half-column steps, so a
	// ragged grid is laid out on twice the columns with every card spanning
	// two; a full grid keeps one column per card, as before.
	short := columns*gridRows - len(vals.Cells)
	centred := short > 0 && ovr.LastRow != "left"
	if style == cardGridStyleOpen && !cardGridNameOnly(vals) && ovr.LastRow == "" {
		// Open items hang from rules and left-aligned text: a centred short
		// row would sit off the columns above it, so the rows of an open
		// grid align unless the author asks for "center"
		// (go-slide-creator-pctbc).
		centred = false
	}
	span := 1
	if centred {
		span = 2
	}

	nameOnly := cardGridNameOnly(vals)
	if nameOnly && style == cardGridStyleOpen {
		// A named list has no body to stand under a rule: the names are tiles
		// that share the content area (go-slide-creator-g8i1d).
		style = "accent-stripe"
	}
	if nameOnly && ovr.HeaderSize == 0 {
		headerSize = scaleLeadPt
	}
	if style == cardGridStyleOpen {
		return c.expandOpen(ctx, vals, ovr, cellOverrides, columns, gridRows, span, centred, baseAccent, headerSize, bodySize), nil
	}

	build := func(headerSize, bodySize float64) *jsonschema.ShapeGridInput {
		return c.tileGrid(ctx, vals, ovr, cellOverrides, style, columns, gridRows, span, centred, nameOnly, baseAccent, headerSize, bodySize)
	}
	grid := build(headerSize, bodySize)
	// No stretch-to-fill (go-slide-creator-wntyw): rows keep their
	// content-sized max_height and the block is middle-anchored in the body
	// zone, so a sparse card never becomes a mostly empty panel.
	if grown := c.growTiles(ctx, vals, ovr, style, columns, nameOnly, build); grown != nil {
		return grown, nil
	}
	return grid, nil
}

// tileGrid lays the tile styles' cards out at one heading and body size, a
// row of content-sized cards per grid row.
func (c *cardGrid) tileGrid(ctx ExpandContext, vals *CardGridValues, ovr *CardGridOverrides, cellOverrides map[int]any, style string, columns, gridRows, span int, centred, nameOnly bool, baseAccent string, headerSize, bodySize float64) *jsonschema.ShapeGridInput {
	var rows []jsonschema.GridRowInput
	cellIdx := 0

	for r := 0; r < gridRows; r++ {
		inRow := min(columns, len(vals.Cells)-cellIdx)
		gridCells := make([]*jsonschema.GridCellInput, inRow)
		for col := 0; col < inRow; col++ {
			cell := vals.Cells[cellIdx]
			accent := ctx.ResolveCellAccent(baseAccent, cellIdx, ovr.CellAccentMode)
			gc := c.expandCell(ctx, cell, cellIdx, style, accent, headerSize, bodySize, ovr)

			// Apply cell overrides
			applyCellOverride(gc, cellOverrides, cellIdx, accent)
			if gc.Shape != nil {
				gc.Shape.Text = markSparseSteps(gc.Shape.Text)
			}

			gridCells[col] = gc
			cellIdx++
		}
		// Sized on the cards alone, at the full row's card width: the short
		// row shares the body baseline rule and the content-sized height.
		row := cardGridContentRow(ctx, gridCells, columns)
		if nameOnly {
			cardGridNameOnlyRow(&row, gridCells)
		}
		row.Cells = cardGridPlaceRow(gridCells, columns, span, centred)
		rows = append(rows, row)
	}
	holdCardGridSizes(rows)

	return &jsonschema.ShapeGridInput{
		Columns:       json.RawMessage(fmt.Sprintf(`%d`, columns*span)),
		Gap:           ctx.Gap(10),
		Rows:          rows,
		VerticalAlign: GridVerticalAlignDefault,
	}
}

// holdCardGridSizes keeps every card of the grid at its size when one row has
// its heading breaks written in, so the cards of a grid stay one type size.
func holdCardGridSizes(rows []jsonschema.GridRowInput) {
	held := false
	for _, row := range rows {
		for _, gc := range row.Cells {
			held = held || gc != nil && gc.Shape != nil && gc.Shape.TypeScale == peerTextTypeScale
		}
	}
	if !held {
		return
	}
	for _, row := range rows {
		for _, gc := range row.Cells {
			if gc != nil && gc.Shape != nil {
				gc.Shape.TypeScale = peerTextTypeScale
			}
		}
	}
}

// cardGridTileGrowFillFrac is the share of the content area a tile grid may
// need at a grown type step.
const cardGridTileGrowFillFrac = 0.8

// growTiles sets a tile grid whose short cards would stand in an empty page at
// the next type step instead (go-slide-creator-z6929): a card with one short
// line was drawn at its 16 / 12pt measure and grown by the renderer into a
// card too tall for it, text on top and the rest of the tile empty. The cards
// are measured at the grown size, so they hug it. It returns nil when the
// sizes are authored, the deck's scale is compact, a card carries an icon, a
// chart or a badge, or no step holds: the heading wraps further, a line sits
// at its column edge, or the grid needs more than cardGridTileGrowFillFrac of
// the area.
func (c *cardGrid) growTiles(ctx ExpandContext, vals *CardGridValues, ovr *CardGridOverrides, style string, columns int, nameOnly bool, build func(headerSize, bodySize float64) *jsonschema.ShapeGridInput) *jsonschema.ShapeGridInput {
	if ovr.HeaderSize != 0 || ovr.BodySize != 0 || nameOnly || !ctx.growsType() || ctx.LayoutBounds.Width <= 0 {
		return nil
	}
	switch style {
	case "filled", "accent-stripe", "numbered-badge", "tinted", "soft-card":
	default:
		return nil
	}
	for _, cell := range vals.Cells {
		if cell.Icon != nil || cell.Secondary != nil {
			return nil
		}
	}
	// Cards that all carry a body have their heading breaks written in
	// (alignCardHeaderLines), so a heading near its column edge cannot wrap
	// further.
	headingsBroken := len(vals.Cells) > 1
	for _, cell := range vals.Cells {
		headingsBroken = headingsBroken && cell.Body != ""
	}
	_, areaH := sizingAreaPt(ctx)
	scales := [][2]float64{{sparseHeadPt, sparseBodyMidPt}, {stylishMidHeadPt, stylishMidBodyPt}, {scaleLeadPt, scaleSubheadPt}}
	if ctx.wide() {
		scales = append([][2]float64{{scaleDisplayPt, scaleLeadPt}}, scales...)
	}
	for _, sc := range scales {
		grid := build(sc[0], sc[1])
		need, fixed := fixedRowsHeightPt(grid)
		if !fixed {
			return nil
		}
		if need <= areaH*cardGridTileGrowFillFrac && cardGridWordsFit(ctx, vals, columns, sc[0], sc[1]) && (headingsBroken || !c.openLinesTight(ctx, vals, columns, sc[0], sc[1])) {
			// The composition policy may still scale a sparse grid's rows
			// (shapegrid zoom): text centred in its tile keeps a taller tile
			// a card with its text in the middle, not a box open below.
			contentW, _ := contentAreaPt(ctx)
			textW := equalColumnWidthPt(contentW, columns, ctx.Gap(contentSizedRowGapPt)) - 2*defaultShapeInsetLRPt
			for _, row := range grid.Rows {
				var cards []*jsonschema.GridCellInput
				for _, gc := range row.Cells {
					if gc != nil && gc.Shape != nil && len(gc.Shape.Text) > 0 {
						gc.Shape.Text = withVerticalAlign(gc.Shape.Text, "ctr")
						cards = append(cards, gc)
					}
				}
				alignCardRowAnchors(cards, ctx.Theme.BodyFont, textW)
			}
			return grid
		}
	}
	return nil
}

// fixedRowsHeightPt is the height of grid's rows with the gaps between them;
// false when a row has no fixed height.
func fixedRowsHeightPt(grid *jsonschema.ShapeGridInput) (float64, bool) {
	need := 0.0
	for i, row := range grid.Rows {
		if row.MaxHeight <= 0 {
			return 0, false
		}
		need += row.MaxHeight
		if i > 0 {
			need += grid.Gap
		}
	}
	return need, true
}

// cardGridNameOnly reports whether no card carries a body, an icon or a
// chart: the grid is a list of names.
func cardGridNameOnly(vals *CardGridValues) bool {
	for _, cell := range vals.Cells {
		if cell.Body != "" || cell.Icon != nil || cell.Secondary != nil {
			return false
		}
	}
	return len(vals.Cells) > 0
}

// cardGridNameOnlyRow keeps a row of name-only tiles at the height of its
// names with every name centred in its tile: a name in a taller tile reads as
// an empty box, so the tile hugs it and the type, not the tile, takes the room
// (owner review of the road to 9/10, go-slide-creator-m273o).
func cardGridNameOnlyRow(row *jsonschema.GridRowInput, cells []*jsonschema.GridCellInput) {
	row.MinHeight = row.MaxHeight
	for _, gc := range cells {
		if gc != nil && gc.Shape != nil {
			gc.Shape.Text = withVerticalAlign(gc.Shape.Text, "ctr")
		}
	}
}

// cardGridPlaceRow places one row's cards on the grid: each card spans span
// grid columns, and a row with fewer cards than columns is padded with empty
// spacer cells — after the cards (left-aligned) or split around them
// (centred), where the half-column step of span 2 keeps an odd shortfall
// centred.
func cardGridPlaceRow(cards []*jsonschema.GridCellInput, columns, span int, centred bool) []*jsonschema.GridCellInput {
	if span > 1 {
		for _, c := range cards {
			c.ColSpan = span
		}
	}
	missing := columns - len(cards)
	if missing <= 0 {
		return cards
	}
	out := make([]*jsonschema.GridCellInput, 0, len(cards)+2)
	if centred {
		// span is 2 here: the missing cards are missing × 2 grid columns,
		// half of them on each side.
		out = append(out, &jsonschema.GridCellInput{ColSpan: missing})
		out = append(out, cards...)
		return append(out, &jsonschema.GridCellInput{ColSpan: missing})
	}
	out = append(out, cards...)
	return append(out, &jsonschema.GridCellInput{ColSpan: missing * span})
}

// cardGridContentRow builds a card-grid row whose height hugs its tallest
// card (go-slide-creator-3i7c) instead of flexing over the content area;
// sparse cards in the row get vertically centred text. Rows holding a
// secondary chart (composite cells) keep the flex height the chart needs.
func cardGridContentRow(ctx ExpandContext, cells []*jsonschema.GridCellInput, cols int) jsonschema.GridRowInput {
	row := jsonschema.GridRowInput{Cells: cells}
	for _, c := range cells {
		if c == nil || c.Shape == nil || c.Composite != nil {
			return row
		}
	}
	// Reconcile the header zones first: a header that wraps to two lines while
	// its neighbour's fits on one pushes only that card's body down, and three
	// panels meant to read as one comparison come out ragged
	// (go-slide-creator-ommn). This runs BEFORE the sizing so the padding is
	// part of the card the row is sized to.
	contentW, _ := contentAreaPt(ctx)
	cardW := equalColumnWidthPt(contentW, cols, ctx.Gap(contentSizedRowGapPt))
	textW := cardW - 2*defaultShapeInsetLRPt
	alignCardHeaderLines(cells, ctx.Theme.BodyFont, textW)

	row = contentSizedRow(ctx, cells, cols)
	alignCardRowAnchors(cells, ctx.Theme.BodyFont, textW)
	return row
}

// alignCardHeaderLines pads the cards in a row so every card's heading and body
// start on the same baselines. A card with fewer paragraphs above its heading
// (no RECOMMENDED badge) takes a blank line at the badge's size, and a shorter
// heading takes blank lines of its own — exactly the height the badge or the
// wrapped heading would have taken.
//
// The line counts hold only if the renderer breaks the headings where they were
// counted (go-slide-creator-56991): the breaks are written into the heading,
// with cardHeadingWrapSlack of width to spare, and the cards keep these sizes
// (no composition type step afterwards, which wrapped the headings again).
//
// The header is the paragraph before the body, so this works for the plain
// (header, body) cards and for numbered-badge's (badge, header, body) alike.
// Cards with no body have nothing to align.
func alignCardHeaderLines(cells []*jsonschema.GridCellInput, font string, textWPt float64) {
	if len(cells) < 2 || textWPt <= 0 {
		return
	}

	type headerRef struct {
		obj   textBox
		cell  *jsonschema.GridCellInput
		index int // paragraph index of the header
		lines []string
	}

	wrapW := textfit.AtomicTokenWidthPt(font, textWPt) * (1 - cardHeadingWrapSlack)
	refs := make([]headerRef, 0, len(cells))
	maxLines, minLead, maxLead := 0, math.MaxInt, 0
	var badge textPara
	for _, c := range cells {
		var obj textBox
		if json.Unmarshal(c.Shape.Text, &obj) != nil || len(obj.Paragraphs) < 2 {
			return // not the header+body shape this pass understands
		}
		idx := len(obj.Paragraphs) - 2
		header := obj.Paragraphs[idx]
		lines := wrapHeading(header.Content, font, header.Size, wrapW)
		maxLines = max(maxLines, len(lines))
		minLead = min(minLead, idx)
		if idx > maxLead {
			maxLead, badge = idx, obj.Paragraphs[0]
		}
		refs = append(refs, headerRef{obj: obj, cell: c, index: idx, lines: lines})
	}
	// A badge on some cards only pushes their heading down and sets the
	// heading tight on its body: the others take the badge's line, and every
	// heading in the row keeps the same space under it.
	badged := maxLead > minLead
	// One-line headings with room to grow align as they are: the composition
	// policy keeps its type step for them.
	if !badged && maxLines <= 1 {
		roomy := true
		for _, ref := range refs {
			h := ref.obj.Paragraphs[ref.index]
			roomy = roomy && len(wrapHeading(h.Content, font, h.Size, wrapW*cardHeadingGrowRoom)) <= 1
		}
		if roomy {
			return
		}
	}

	// The badge and the blank that stands for it are one size.
	badge.Size = math.Max(badge.Size, cardBadgeRowPt)
	for _, ref := range refs {
		ref.cell.Shape.TypeScale = peerTextTypeScale
		header := ref.obj.Paragraphs[ref.index]
		header.Content = strings.Join(ref.lines, "\n")
		// A no-break space keeps each padding line at the heading's size.
		header.Content += strings.Repeat("\n\u00a0", maxLines-len(ref.lines))
		if badged {
			for i := 0; i < ref.index; i++ {
				ref.obj.Paragraphs[i].Size = badge.Size
			}
			header.SpaceAfter = cardHeadingGapPt
		}
		var paras []textPara
		for i := ref.index; i < maxLead; i++ {
			// A no-break space, set as the badge is, so it is sized with it.
			paras = append(paras, textPara{Content: "\u00a0", Size: badge.Size, Bold: badge.Bold, Align: badge.Align})
		}
		paras = append(paras, ref.obj.Paragraphs[:ref.index]...)
		paras = append(paras, header)
		paras = append(paras, ref.obj.Paragraphs[ref.index+1:]...)
		ref.obj.Paragraphs = paras
		ref.cell.Shape.Text = ref.obj.json()
	}
}

// cardHeadingWrapSlack is the share of its width a heading line leaves free, so
// a renderer whose face runs wider still breaks it only where it was broken.
const cardHeadingWrapSlack = 0.06

// cardHeadingGrowRoom is the share of a line a one-line heading may take and
// still take the composition type step without wrapping.
const cardHeadingGrowRoom = 0.75

// wrapHeading breaks a heading into the lines it takes at sizePt in widthPt,
// at spaces and after hyphens, as a renderer does. A word wider than the line
// stands alone.
func wrapHeading(text, font string, sizePt, widthPt float64) []string {
	var lines []string
	for _, word := range strings.Fields(text) {
		for i, part := range strings.SplitAfter(word, "-") {
			sep := " "
			if i > 0 {
				sep = ""
			}
			if part == "" {
				continue
			}
			if n := len(lines); n > 0 && measuredLines(lines[n-1]+sep+part, font, true, sizePt, widthPt) <= 1 {
				lines[n-1] += sep + part
				continue
			}
			lines = append(lines, part)
		}
	}
	if len(lines) == 0 {
		return []string{text}
	}
	return lines
}

// cardHeadingGapPt is the space under a card heading in a row that carries a
// badge on some cards.
const cardHeadingGapPt = 6.0

// cardBadgeRowPt is the badge size in such a row.
const cardBadgeRowPt = 14.0

// alignCardRowAnchors gives a row of cards one vertical anchor. Centring suits
// cards whose text is the same height; with differing heights it starts each
// card's heading at its own height, so the whole row hangs from the top
// (go-slide-creator-vb65n).
func alignCardRowAnchors(cells []*jsonschema.GridCellInput, font string, textWPt float64) {
	least, most := math.MaxFloat64, 0.0
	for _, c := range cells {
		if c == nil || c.Shape == nil || len(c.Shape.Text) == 0 || c.Shape.Icon != nil {
			return
		}
		h := shapeTextHeightPt(font, c.Shape.Text, textWPt)
		least, most = math.Min(least, h), math.Max(most, h)
	}
	if most-least <= 1 {
		return
	}
	for _, c := range cells {
		c.Shape.Text = withVerticalAlign(c.Shape.Text, "t")
	}
}

// expandCell produces a single GridCellInput based on the selected visual style.
func (c *cardGrid) expandCell(ctx ExpandContext, cell CardGridCell, idx int, style, accent string, headerSize, bodySize float64, ovr *CardGridOverrides) *jsonschema.GridCellInput {
	var gc *jsonschema.GridCellInput
	switch style {
	case "accent-stripe":
		gc = c.expandAccentStripe(cell, accent, headerSize, bodySize)
	case "numbered-badge":
		gc = c.expandNumberedBadge(cell, idx, accent, headerSize, bodySize)
	case "icon-card":
		gc = c.expandIconCard(cell, accent, headerSize, bodySize)
	case "tinted":
		gc = c.expandTinted(ctx, cell, idx, accent, headerSize, bodySize)
	case "soft-card":
		gc = c.expandSoftCard(ctx, cell, accent, headerSize, bodySize)
	default: // "filled"
		gc = c.expandFilled(cell, accent, headerSize, bodySize)
	}
	// Apply generic surface overrides (card_fill / border) on top of the style.
	applyCardGridSurfaceOverrides(gc, ovr, accent, cell.Recommended && style == "soft-card")
	// Add SVG icon overlay when a bundled icon name or rich icon spec is provided.
	if cell.Icon != nil && gc.Shape != nil && gc.Shape.Icon == nil {
		gc.Shape.Icon = cell.Icon.Resolve(iconFillOn(ctx, gc.Shape.Fill, accent), "top")
	}
	// When a secondary chart is attached, convert the cell to a composite
	// stack so the existing text shape is rendered on top and the chart below.
	if cell.Secondary != nil {
		gc = wrapCellWithSecondary(gc, cell.Secondary, accent)
	}
	return gc
}

// expandFilled is the original style: solid accent fill, white text.
func (c *cardGrid) expandFilled(cell CardGridCell, accent string, headerSize, bodySize float64) *jsonschema.GridCellInput {
	return &jsonschema.GridCellInput{
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "roundRect",
			Fill:     json.RawMessage(fmt.Sprintf(`"%s"`, accent)),
			Text:     buildCardGridTextContent(cell.Header, headerSize, cell.Body, bodySize),
		},
	}
}

// expandAccentStripe: light card with a whole accent outline. The style name
// predates the outline (go-slide-creator-cpqzp).
func (c *cardGrid) expandAccentStripe(cell CardGridCell, accent string, headerSize, bodySize float64) *jsonschema.GridCellInput {
	return &jsonschema.GridCellInput{
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "roundRect",
			Fill:     neutralFillJSON(NeutralTint4), // no white card on white paper
			Text:     buildCardGridDarkTextContent(cell.Header, headerSize, cell.Body, bodySize, accent),
			Line:     json.RawMessage(fmt.Sprintf(`{"color":%q,"width":%g}`, accent, markOutlinePt)),
		},
	}
}

// expandNumberedBadge: extracts leading number from header into a badge paragraph.
func (c *cardGrid) expandNumberedBadge(cell CardGridCell, idx int, accent string, headerSize, bodySize float64) *jsonschema.GridCellInput {
	badge, header := extractNumberPrefix(cell.Header, idx+1)
	return &jsonschema.GridCellInput{
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "roundRect",
			Fill:     neutralFillJSON(NeutralTint4), // no white card on white paper
			Text:     buildNumberedBadgeTextContent(badge, header, headerSize, cell.Body, bodySize, accent),
		},
	}
}

// expandIconCard: bundled SVG icon badge above header text on a light card with
// the header in the accent. The icon overlay itself is attached by expandCell when
// cell.Icon resolves to a bundled icon; when no icon is supplied the card
// renders gracefully as header+body.
func (c *cardGrid) expandIconCard(cell CardGridCell, accent string, headerSize, bodySize float64) *jsonschema.GridCellInput {
	return &jsonschema.GridCellInput{
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "roundRect",
			Fill:     neutralFillJSON(NeutralTint4), // no white card on white paper
			Text:     buildCardGridDarkTextContent(cell.Header, headerSize, cell.Body, bodySize, accent),
		},
	}
}

// expandTinted: alternating surface tint backgrounds with dark text.
// Uses SurfaceTints from template metadata when available (subtle/paper roles),
// falling back to lt1/lt2 for templates without surface tint definitions.
func (c *cardGrid) expandTinted(ctx ExpandContext, cell CardGridCell, idx int, accent string, headerSize, bodySize float64) *jsonschema.GridCellInput {
	// Two neutral steps, never outlined-white beside filled: a white card on
	// white paper gets the 4% tint, its neighbour the 8% tint
	// (go-slide-creator-pgdkp). Template surface roles still win.
	fillJSON, paperJSON := surfacePairJSON(ctx)
	if idx%2 == 1 {
		fillJSON = paperJSON
	}
	return &jsonschema.GridCellInput{
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "roundRect",
			Fill:     fillJSON,
			Line:     noLine,
			Text:     buildCardGridDarkTextContent(cell.Header, headerSize, cell.Body, bodySize, accent),
		},
	}
}

// expandSoftCard: a single pale surface card with dark text and no visible border.
// An explicit subtle role wins; a white fallback becomes the neutral 4% step so
// the panel stays visible on white templates without an accent wash competing
// with the recommended card (go-slide-creator-8xsj3). card_fill still
// overrides it.
func (c *cardGrid) expandSoftCard(ctx ExpandContext, cell CardGridCell, accent string, headerSize, bodySize float64) *jsonschema.GridCellInput {
	fillJSON := surfaceFillJSON(ctx)
	textContent := buildCardGridDarkTextContent(cell.Header, headerSize, cell.Body, bodySize, accent)
	if cell.Recommended {
		tone, ink := accentFillAndInk(ctx, fillTone{Color: accent}, 4.5)
		fillJSON = tone.fillJSON()
		paras := []textPara{
			{Content: "RECOMMENDED", Size: sizeBadgePt, Bold: true, Color: ink, Align: "l"},
			{Content: cell.Header, Size: headerSize, Bold: true, Color: ink, Align: "l"},
		}
		if cell.Body != "" {
			paras = append(paras, textPara{Content: pptx.ConvertMarkdownEmphasis(cell.Body), Size: bodySize, Color: ink, Align: "l"})
		}
		textContent = textOf("l", "t", paras...)
	}
	return &jsonschema.GridCellInput{
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "roundRect",
			Fill:     fillJSON,
			Line:     noFill,
			Text:     textContent,
		},
	}
}

// applyCardGridSurfaceOverrides applies the generic card_fill / border overrides
// onto an already-styled card shape. A recommended soft-card keeps its accent
// fill; borders still apply, and other cards keep card_fill as authored.
func applyCardGridSurfaceOverrides(gc *jsonschema.GridCellInput, ovr *CardGridOverrides, accent string, keepRecommendedFill bool) {
	if gc == nil || gc.Shape == nil || ovr == nil {
		return
	}
	if ovr.CardFill != "" && !keepRecommendedFill {
		gc.Shape.Fill = json.RawMessage(fmt.Sprintf("%q", ovr.CardFill))
	}
	if line := buildCardGridLineOverride(ovr, accent); line != nil {
		gc.Shape.Line = line
	}
}

// buildCardGridLineOverride resolves the card border from the line_color/line_width
// or border overrides, returning nil when neither is set (style default preserved).
func buildCardGridLineOverride(ovr *CardGridOverrides, accent string) json.RawMessage {
	// Explicit color/width take precedence over the border keyword.
	if ovr.LineColor != "" || ovr.LineWidth > 0 {
		color := ovr.LineColor
		if color == "" {
			color = "dk1"
		}
		width := ovr.LineWidth
		if width <= 0 {
			width = 1
		}
		return json.RawMessage(fmt.Sprintf(`{"color":%q,"width":%s}`, color, formatFloat(width)))
	}
	switch ovr.Border {
	case "none":
		return noFill
	case "subtle":
		return json.RawMessage(`{"color":"dk1","width":0.5}`)
	case "accent":
		return json.RawMessage(fmt.Sprintf(`{"color":%q,"width":1}`, accent))
	}
	return nil
}

// formatFloat renders a float without a trailing ".0" so widths stay compact in
// the emitted JSON (e.g. 1 → "1", 0.75 → "0.75").
func formatFloat(f float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", f), "0"), ".")
}

// validateCardGridOverrides checks card-grid-specific override enums.
func validateCardGridOverrides(name string, overrides any) []error {
	if overrides == nil {
		return nil
	}
	ovr, ok := overrides.(*CardGridOverrides)
	if !ok {
		return nil
	}
	var errs []error
	if ovr.Style != "" && !validCardGridStyles[ovr.Style] {
		errs = append(errs, &ValidationError{
			Pattern: name,
			Path:    "overrides.style",
			Code:    "invalid_enum",
			Message: fmt.Sprintf("card-grid: overrides.style must be one of open, filled, accent-stripe, numbered-badge, icon-card, tinted, soft-card; got %q", ovr.Style),
		})
	}
	if ovr.CardFill != "" && !isCardGridColor(ovr.CardFill) {
		errs = append(errs, &ValidationError{
			Pattern: name,
			Path:    "overrides.card_fill",
			Code:    "invalid_color",
			Message: fmt.Sprintf("card-grid: overrides.card_fill must be a hex color (e.g. \"#FFF5ED\") or scheme color name; got %q", ovr.CardFill),
		})
	}
	if ovr.LineColor != "" && !isCardGridColor(ovr.LineColor) {
		errs = append(errs, &ValidationError{
			Pattern: name,
			Path:    "overrides.line_color",
			Code:    "invalid_color",
			Message: fmt.Sprintf("card-grid: overrides.line_color must be a hex color (e.g. \"#888888\") or scheme color name; got %q", ovr.LineColor),
		})
	}
	if ovr.LineWidth < 0 || ovr.LineWidth > 12 {
		errs = append(errs, &ValidationError{
			Pattern: name,
			Path:    "overrides.line_width",
			Code:    "out_of_range",
			Message: fmt.Sprintf("card-grid: overrides.line_width must be between 0 and 12 points; got %g", ovr.LineWidth),
		})
	}
	if ovr.Border != "" && !validCardGridBorders[ovr.Border] {
		errs = append(errs, &ValidationError{
			Pattern: name,
			Path:    "overrides.border",
			Code:    "invalid_enum",
			Message: fmt.Sprintf("card-grid: overrides.border must be one of none, subtle, accent; got %q", ovr.Border),
		})
	}
	if ovr.LastRow != "" && !slices.Contains(cardGridLastRowAligns, ovr.LastRow) {
		errs = append(errs, errInvalidEnum(name, "overrides.last_row", ovr.LastRow, cardGridLastRowAligns))
	}
	if err := ValidateCellAccentMode(name, ovr.CellAccentMode); err != nil {
		errs = append(errs, err)
	}
	return errs
}

// isCardGridColor reports whether s is an accepted color value for the card-grid
// surface overrides: a scheme color name (accent1, lt1, dk1, …) or a 3-/6-digit
// hex string (with or without a leading "#").
func isCardGridColor(s string) bool {
	if s == "" {
		return false
	}
	if pptx.SchemeColorNames[s] {
		return true
	}
	hex := strings.TrimPrefix(s, "#")
	if len(hex) != 3 && len(hex) != 6 {
		return false
	}
	for _, ch := range hex {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Text content builders
// ---------------------------------------------------------------------------

// buildCardGridTextContent creates a JSON text object with header + body paragraphs
// using light text (for dark/accent backgrounds).
func buildCardGridTextContent(header string, headerSize float64, body string, bodySize float64) json.RawMessage {
	paras := []textPara{{Content: header, Size: headerSize, Bold: true, Color: "lt1", Align: "l"}}
	if body != "" {
		paras = append(paras, textPara{Content: pptx.ConvertMarkdownEmphasis(body), Size: bodySize, Color: "lt1", Align: "l"})
	}
	return textOf("l", "t", paras...)
}

// buildCardGridDarkTextContent creates text for light backgrounds: accent-colored header, dk1 body.
func buildCardGridDarkTextContent(header string, headerSize float64, body string, bodySize float64, accent string) json.RawMessage {
	paras := []textPara{{Content: header, Size: headerSize, Bold: true, Color: accent, Align: "l"}}
	if body != "" {
		paras = append(paras, textPara{Content: pptx.ConvertMarkdownEmphasis(body), Size: bodySize, Color: "dk1", Align: "l"})
	}
	return textOf("l", "t", paras...)
}

// buildNumberedBadgeTextContent renders a large number badge, header, and body.
func buildNumberedBadgeTextContent(badge, header string, headerSize float64, body string, bodySize float64, accent string) json.RawMessage {
	badgeSize := math.Min(headerSize*1.5, sizeBadgeNumeralMaxPt)
	paras := []textPara{
		{Content: badge, Size: badgeSize, Bold: true, Color: accent, Align: "l"},
		{Content: header, Size: headerSize, Bold: true, Color: "dk1", Align: "l"},
	}
	if body != "" {
		paras = append(paras, textPara{Content: pptx.ConvertMarkdownEmphasis(body), Size: bodySize, Color: "dk1", Align: "l"})
	}
	return textOf("l", "t", paras...)
}

// extractNumberPrefix extracts a leading "N. " or "N) " prefix from header text.
// If no prefix is found, the fallback number is used (1-based cell index).
func extractNumberPrefix(header string, fallback int) (badge string, remainder string) {
	// Try "1. Header" or "1) Header" patterns
	for i, ch := range header {
		if ch >= '0' && ch <= '9' {
			continue
		}
		if i > 0 && (ch == '.' || ch == ')') {
			rest := header[i+1:]
			rest = strings.TrimLeft(rest, " ")
			if rest != "" {
				return header[:i], rest
			}
		}
		break
	}
	return fmt.Sprintf("%d", fallback), header
}

// cellsLookLikeKPIs returns true when every cell's header looks like a short
// metric value (e.g. "$4.2M", "127%", "12d"). The heuristic is: header ≤ 8
// chars and contains at least one digit.
func cellsLookLikeKPIs(cells []CardGridCell) bool {
	for _, cell := range cells {
		if !looksLikeMetric(cell.Header) {
			return false
		}
	}
	return true
}

// looksLikeMetric returns true when s resembles a KPI big number: short (≤ 8
// chars), starts with a digit or currency/sign prefix followed by a digit, and
// digits outnumber letters. Examples: "$4.2M", "127%", "12d", "99.9%", "+15%".
func looksLikeMetric(s string) bool {
	if len(s) == 0 || len(s) > 8 {
		return false
	}
	runes := []rune(s)
	// First rune must be a digit or a common metric prefix ($, €, £, +, -, ~).
	first := runes[0]
	metricPrefix := first == '$' || first == '€' || first == '£' ||
		first == '+' || first == '-' || first == '~'
	if !unicode.IsDigit(first) && !metricPrefix {
		return false
	}
	// Count digits vs letters — metrics are digit-heavy.
	var digits, letters int
	for _, ch := range runes {
		if unicode.IsDigit(ch) {
			digits++
		} else if unicode.IsLetter(ch) {
			letters++
		}
	}
	return digits > 0 && digits >= letters
}
