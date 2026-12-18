package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ---------------------------------------------------------------------------
// waterfall-bridge pattern — horizontal P&L / driver-decomposition bridge.
//
// Layout:
//   N columns (3-10), one per component. Each column's "bar" floats vertically
//   so that the bar's top/bottom edges align with the running cumulative total
//   at that step, creating the classic waterfall/bridge silhouette.
//
//   Outer grid: 2 rows.
//     Row 1 — bar area: N column cells, each holding a vertical sub-grid
//             [top-spacer, bridge line, bar, bridge line, bottom-spacer] on a
//             [gutter, bar, gutter] split (see buildWaterfallColumnGrid). Unused rows collapse to
//             zero height. The value label sits outside the bar, in the spacer
//             above totals / increases and below decreases, and falls back into
//             the bar only when neither spacer can hold it. The range carries
//             a headroom band (>= the 0.5 cm inset) above the tallest bar.
//     Row 2 — labels: N column cells with the component name beneath each bar.
//
//   Column types:
//     "total"    — bar runs from 0 to value (e.g. opening revenue, EBITDA).
//     "delta"    — floating bar from prev_running to prev_running + value;
//                  an increase takes the accent solid and a decrease its
//                  Lighter 50% tint: the deltas are the story.
//     "subtotal" — bar runs from 0 to running total; value auto-computed when
//                  omitted. Totals and subtotals stand back in the neutral
//                  bar grey, dk1 at 38% (go-slide-creator-n978t).
// ---------------------------------------------------------------------------

func init() {
	Default().Register(&waterfallBridge{})
}

type waterfallBridge struct{}

// Pattern budgets.
const (
	wbMinColumns = 3
	// wbMaxMagnitude bounds a column value: the label prints every digit.
	wbMaxMagnitude = 1e12
	wbMaxColumns   = 10
	wbLabelMax     = 40
	wbUnitMax      = 8
	wbCaptionMax   = 60
)

// Column type tokens.
const (
	wbTypeTotal    = "total"
	wbTypeDelta    = "delta"
	wbTypeSubtotal = "subtotal"
)

func (w *waterfallBridge) Name() string { return "waterfall-bridge" }
func (w *waterfallBridge) Description() string {
	return "Waterfall / bridge bar chart of 3-10 columns showing how components sum to a total; floating delta bars with auto-computed subtotals"
}
func (w *waterfallBridge) UseWhen() string {
	return "P&L walk, cost-driver decomposition, gap-to-target analysis, or any composition where positive/negative components reconcile a start total to an end total in a single visual; prefer chart-insights-split when the chart needs paired commentary, kpi-Nup when only the end totals matter, and value-chain when the sequence is operational rather than additive"
}
func (w *waterfallBridge) NotWhen() string {
	return "All values are independent (use a chart or kpi-Nup), the sequence is not additive (use value-chain or process-flow), only the end total matters without component attribution (use stat-hero), or column count is below 3 / above 10"
}
func (w *waterfallBridge) Version() int      { return 1 }
func (w *waterfallBridge) CellsHint() string { return "3-10" }
func (w *waterfallBridge) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:           "data-display",
		NarrativeRole:      []string{"evidence", "compare"},
		PairsWith:          []string{"kpi-3up", "chart-insights-split", "stat-hero", "scqa-summary"},
		DensityClass:       "medium",
		AccentWeight:       "normal",
		SparseThresholdPct: 15,
		DataVisual:         true,
	}
}
func (w *waterfallBridge) SupportsInlineMarkdown() bool { return true }

func (w *waterfallBridge) ExemplarValues() any {
	return &WaterfallBridgeValues{
		Unit: "$m",
		Columns: []WaterfallBridgeColumn{
			{Label: "Revenue", Value: 120, Type: wbTypeTotal},
			{Label: "COGS", Value: -45, Type: wbTypeDelta},
			{Label: "Gross Profit", Type: wbTypeSubtotal},
			{Label: "OpEx", Value: -30, Type: wbTypeDelta},
			{Label: "EBITDA", Value: 45, Type: wbTypeTotal},
		},
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// WaterfallBridgeColumn is one bar in the bridge. Type controls how Value is
// interpreted and how the bar floats.
type WaterfallBridgeColumn struct {
	Label string  `json:"label"`
	Value float64 `json:"value,omitempty"` // ignored for subtotal when omitted
	Type  string  `json:"type"`            // "total" | "delta" | "subtotal"
}

// WaterfallBridgeValues holds the ordered columns and an optional unit suffix
// (e.g. "$m", "%") appended to value labels.
type WaterfallBridgeValues struct {
	Columns []WaterfallBridgeColumn `json:"columns"`
	Unit    string                  `json:"unit,omitempty"`
	// Caption states the scale once, above the bars ("EUR millions",
	// "$m, constant FX"). A bridge has no value axis, so without it the reader
	// has to infer the scale from the bar labels (go-slide-creator-2fq1).
	Caption string `json:"caption,omitempty"`
}

// WaterfallBridgeOverrides reuses the standard text overrides plus a negative
// accent for downward delta bars.
type WaterfallBridgeOverrides struct {
	TextOverrides
	NegativeAccent string  `json:"negative_accent,omitempty"` // decrease fill, solid; default: the accent's Lighter 50% tint
	SubtotalAccent string  `json:"subtotal_accent,omitempty"` // subtotal fill; default: neutral dk1 at 38%
	ValueSize      float64 `json:"value_size,omitempty"`      // default 10
	LabelSize      float64 `json:"label_size,omitempty"`      // default 9
}

// ---------------------------------------------------------------------------
// Interface methods
// ---------------------------------------------------------------------------

func (w *waterfallBridge) NewValues() any       { return &WaterfallBridgeValues{} }
func (w *waterfallBridge) NewOverrides() any    { return &WaterfallBridgeOverrides{} }
func (w *waterfallBridge) NewCellOverride() any { return &CellOverride{} }

// wbLabelBudget is the readable column-label length for a column count.
func wbLabelBudget(columns int) int {
	switch {
	case columns <= 3:
		return wbLabelMax
	case columns <= 10:
		return [...]int{35, 26, 21, 17, 15, 11, 10}[columns-4]
	default:
		return 10
	}
}

// wbLabelMaxLines is the lines a column label wraps to before it is reported:
// the label band under the bars holds two lines of the label size on every
// shipped template (go-slide-creator-rc9ju).
const wbLabelMaxLines = 2

// wbLabelLines measures a label wrapped in a column colPt wide.
func wbLabelLines(ctx ExpandContext, label string, size, colPt float64) int {
	return paragraphLinesIn(ctx.Theme.BodyFont, sizedPara{text: label, sizePt: shapegrid.EffectiveTextSizePt(size)}, colPt)
}

// wbLabelWordTooWide reports whether a word of the label needs more than one
// line in the column, so it would break in the middle.
func wbLabelWordTooWide(ctx ExpandContext, label string, size, colPt float64) bool {
	for _, word := range strings.Fields(label) {
		if wbLabelLines(ctx, word, size, colPt) > 1 {
			return true
		}
	}
	return false
}

// wbLabelFitChars is the longest prefix of label that still wraps to
// wbLabelMaxLines: the length reported as what fits.
func wbLabelFitChars(ctx ExpandContext, label string, size, colPt float64) int {
	runes := []rune(label)
	for k := len(runes); k > 0; k-- {
		if wbLabelLines(ctx, string(runes[:k]), size, colPt) <= wbLabelMaxLines {
			return k
		}
	}
	return 0
}

func (w *waterfallBridge) PostExpandWarnings(ctx ExpandContext, values, overrides any) []string {
	v := asPtr[WaterfallBridgeValues](values)
	if v == nil {
		return nil
	}
	var warnings []string
	// Value labels share the column width with the unit: measured against the
	// written size on every shipped template with the uniform 0.5 cm shape
	// text margin (go-slide-creator-n1muf), 8/9/10 columns hold a 6/4/3
	// character unit.
	if labelUnit, _ := bridgeUnitPlacement(v.Unit, v.Caption); labelUnit != "" && runeLen(labelUnit) > map[int]int{8: 6, 9: 4, 10: 3}[len(v.Columns)] && map[int]int{8: 6, 9: 4, 10: 3}[len(v.Columns)] > 0 {
		unitBudget := map[int]int{8: 6, 9: 4, 10: 3}[len(v.Columns)]
		warnings = append(warnings, fmt.Sprintf("%s: waterfall-bridge unit has %d characters; %d columns hold about %d readable unit characters beside the value — shorten the unit or use fewer columns", ErrCodeBodyTooLong, runeLen(v.Unit), len(v.Columns), unitBudget))
	}
	// A label wraps: it is reported only when it needs more lines than the
	// band under the bars holds, measured at this column's width. Without a
	// known width the character budget stands.
	labelSize := sizeDenseCaptionPt
	if ovr := asPtr[WaterfallBridgeOverrides](overrides); ovr != nil {
		labelSize = ResolveSize(ovr.LabelSize, ResolveSize(ovr.HeaderSize, sizeDenseCaptionPt))
	}
	colPt := waterfallColumnWidthPt(ctx, len(v.Columns))
	labelBudget := wbLabelBudget(len(v.Columns))
	for i, column := range v.Columns {
		if colPt > 0 {
			// A single word wider than the column breaks mid-word, wrapped or
			// not: that is reported with the column's character budget.
			if wbLabelWordTooWide(ctx, column.Label, labelSize, colPt) {
				warnings = append(warnings, fmt.Sprintf("%s: waterfall-bridge columns[%d].label has %d characters; %d columns hold about %d readable label characters (a word wider than the %.0fpt column breaks mid-word) — shorten the label or split the bridge", ErrCodeBodyTooLong, i, runeLen(column.Label), len(v.Columns), labelBudget, colPt))
				continue
			}
			if lines := wbLabelLines(ctx, column.Label, labelSize, colPt); lines > wbLabelMaxLines {
				// Past two lines the band cannot grow enough: report it.
				warnings = append(warnings, fmt.Sprintf("%s: waterfall-bridge columns[%d].label has %d characters and wraps to %d lines in a %.0fpt-wide column (the label band holds %d); %d characters of it fit — shorten the label or split the bridge",
					ErrCodeBodyTooLong, i, runeLen(column.Label), lines, colPt, wbLabelMaxLines, wbLabelFitChars(ctx, column.Label, labelSize, colPt)))
			}
			continue
		}
		if runeLen(column.Label) > labelBudget {
			warnings = append(warnings, fmt.Sprintf("%s: waterfall-bridge columns[%d].label has %d characters; %d columns hold about %d readable label characters — shorten the label or split the bridge", ErrCodeBodyTooLong, i, runeLen(column.Label), len(v.Columns), labelBudget))
		}
	}
	return warnings
}

func (w *waterfallBridge) Schema() *Schema {
	columnSchema := ObjectSchema(
		map[string]*Schema{
			"label": StringSchema(wbLabelMax).WithDescription("Short column label (1-3 words); wraps to two lines, reported (BODY_TOO_LONG) only past that at the measured column width"),
			"value": NumberSchema(-wbMaxMagnitude, wbMaxMagnitude).WithDescription("Numeric value; sign determines direction for delta; omit for subtotal to auto-compute"),
			"type":  EnumSchema(wbTypeTotal, wbTypeDelta, wbTypeSubtotal).WithDescription("\"total\" (anchored bar from 0), \"delta\" (floating bar of length value), or \"subtotal\" (running total to date)"),
		},
		[]string{"label", "type"},
	).WithAdditionalProperties(false)

	valuesSchema := ObjectSchema(
		map[string]*Schema{
			"columns": ArraySchema(columnSchema, wbMinColumns, wbMaxColumns).WithDescription("Bridge columns left-to-right (3-10)"),
			"unit":    StringSchema(wbUnitMax).WithDescription("Optional unit, printed on every value label (e.g. \"$m\", \"%\"); a leading currency symbol renders as a prefix (\"$m\" → $210m); about 6 characters with 8 columns, 4 with 9, 3 with 10"),
			"caption": StringSchema(wbCaptionMax).WithDescription("Optional scale note rendered once above the bars (e.g. \"EUR millions\", \"$m, constant FX\"); a bridge draws no value axis, so this is where the scale is stated"),
		},
		[]string{"columns"},
	).WithAdditionalProperties(false)

	overridesSchema := ObjectSchema(
		map[string]*Schema{
			"accent":           StringSchema(0).WithDescription("Accent scheme color for the delta bars (default accent1): increases solid, decreases its lighter tint; totals and subtotals are neutral grey").WithDefault("accent1"),
			"semantic_accent":  semanticAccentSchema(),
			"header_size":      NumberSchema(6, 40).WithDescription("Column label font size (default 9)"),
			"body_size":        NumberSchema(6, 40).WithDescription("Value label font size (default 10)"),
			"cell_accent_mode": EnumSchema("uniform", "alternate", "progressive").WithDescription("Per-cell accent rotation for increase bars (default: the accent)"),
			"negative_accent":  StringSchema(0).WithDescription("Scheme color for decrease bars, solid (default: a tint of the accent)"),
			"subtotal_accent":  StringSchema(0).WithDescription("Scheme color for subtotal bars (default: neutral dk1 at 38%, like totals)"),
			"label_size":       NumberSchema(6, 40).WithDescription("Column label font size (default 9) — overrides header_size for this pattern"),
			"value_size":       NumberSchema(6, 40).WithDescription("Value label font size (default 10) — overrides body_size for this pattern"),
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
	}).WithDescription("Waterfall / bridge bar chart of 3-10 columns with total, delta, and subtotal types; floating delta bars and auto-computed subtotals")
}

func (w *waterfallBridge) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(w, overrides, w.validate(values, overrides, cellOverrides))
}

func (w *waterfallBridge) validate(values, overrides any, cellOverrides map[int]any) error {
	vals, err := valuesAs[WaterfallBridgeValues]("waterfall-bridge", values)
	if err != nil {
		return err
	}

	const name = "waterfall-bridge"
	var errs []error

	if overrides != nil {
		if ovr, ok := overrides.(*WaterfallBridgeOverrides); ok {
			if err := ValidateCellAccentMode(name, ovr.CellAccentMode); err != nil {
				errs = append(errs, err)
			}
		}
	}

	checkItemRange(&errs, name, "columns", len(vals.Columns), wbMinColumns, wbMaxColumns, "(hint: use stat-hero for a single number or kpi-Nup for fewer than 3 components)", "(hint: collapse minor deltas or split into two slides)")

	for i, col := range vals.Columns {
		labelPath := fmt.Sprintf("columns[%d].label", i)
		checkText(&errs, name, labelPath, col.Label, wbLabelMax, textRequiredTrimmed)

		if col.Value > wbMaxMagnitude || col.Value < -wbMaxMagnitude {
			valuePath := fmt.Sprintf("columns[%d].value", i)
			errs = append(errs, &ValidationError{
				Pattern: name,
				Path:    valuePath,
				Code:    ErrCodeOutOfRange,
				Message: fmt.Sprintf("%s: %s must be between -%g and %g, got %g", name, valuePath, wbMaxMagnitude, wbMaxMagnitude, col.Value),
				Fix:     ReplaceValueFix(valuePath, -int(wbMaxMagnitude), int(wbMaxMagnitude)),
			})
		}

		typePath := fmt.Sprintf("columns[%d].type", i)
		switch col.Type {
		case wbTypeTotal, wbTypeDelta, wbTypeSubtotal:
			// ok
		case "":
			errs = append(errs, errRequired(name, typePath))
		default:
			errs = append(errs, &ValidationError{
				Pattern: name,
				Path:    typePath,
				Code:    ErrCodeUnknownKey,
				Message: fmt.Sprintf("%s: %s must be one of \"total\", \"delta\", \"subtotal\"; got %q", name, typePath, col.Type),
				Fix:     UseOneOfFix(typePath, []string{wbTypeTotal, wbTypeDelta, wbTypeSubtotal}),
			})
		}
	}

	checkText(&errs, name, "caption", vals.Caption, wbCaptionMax, textOptional)
	checkText(&errs, name, "unit", vals.Unit, wbUnitMax, textOptional)

	if coErr := validateCellOverrideKeys(name, cellOverrides, len(vals.Columns), ""); coErr != nil {
		errs = append(errs, coErr)
	}

	return errors.Join(errs...)
}

// resolvedColumn carries the geometry data computed for one column.
type resolvedColumn struct {
	label      string
	typ        string
	value      float64 // the rendered value (auto-filled for subtotal)
	yStart     float64 // chart-space y at bar start
	yEnd       float64 // chart-space y at bar end
	isNegDelta bool
}

// belowZero reports whether the column is a total or subtotal standing below
// the zero level: its bar hangs from zero, its label belongs underneath, and
// it keeps its minus sign (go-slide-creator-ixlut).
func (c resolvedColumn) belowZero() bool {
	return c.typ != wbTypeDelta && c.value < 0
}

// risesToTop reports whether the bridge level leaves a column on its top edge:
// an increase, or a total standing above zero.
func (c resolvedColumn) risesToTop() bool {
	if c.typ == wbTypeDelta {
		return !c.isNegDelta
	}
	return !c.belowZero()
}

// labelSigned reports whether the column's value label carries an explicit
// sign: every delta, and any figure below zero.
func (c resolvedColumn) labelSigned() bool {
	return c.typ == wbTypeDelta || c.value < 0
}

// resolveColumns walks the columns left-to-right, computing running total,
// each bar's chart-space y-range, and filling in auto-computed subtotals.
func resolveColumns(columns []WaterfallBridgeColumn) []resolvedColumn {
	out := make([]resolvedColumn, len(columns))
	running := 0.0
	for i, col := range columns {
		r := resolvedColumn{label: col.Label, typ: col.Type, value: col.Value}
		switch col.Type {
		case wbTypeTotal:
			r.yStart = 0
			r.yEnd = col.Value
			running = col.Value
		case wbTypeDelta:
			r.yStart = running
			r.yEnd = running + col.Value
			r.isNegDelta = col.Value < 0
			running += col.Value
		case wbTypeSubtotal:
			// Auto-compute when value omitted (zero) or when the supplied
			// value disagrees with the running total: trust the running total
			// (subtotals are derived, not authored).
			r.value = running
			r.yStart = 0
			r.yEnd = running
		}
		out[i] = r
	}
	return out
}

// chartRange computes [yMin, yMax] across all resolved columns, ensuring 0 is
// included (the baseline) so total bars anchor to the bottom.
func chartRange(cols []resolvedColumn) (yMin, yMax float64) {
	yMin = 0
	yMax = 0
	for _, c := range cols {
		if c.yStart < yMin {
			yMin = c.yStart
		}
		if c.yEnd < yMin {
			yMin = c.yEnd
		}
		if c.yStart > yMax {
			yMax = c.yStart
		}
		if c.yEnd > yMax {
			yMax = c.yEnd
		}
	}
	return yMin, yMax
}

// Waterfall fills (go-slide-creator-n978t): the deltas carry the story, the
// increases in the accent and the decreases in its Lighter 50% tint, so the
// two directions are one family; totals / subtotals stand back in the neutral
// bar grey. Totals at dk1 60% were the heaviest marks on the slide.

// waterfallDecreaseLighter is the "Lighter N%" swatch of a decrease bar.
const waterfallDecreaseLighter = 50

// waterfallDecreaseTone is the decrease bar: the accent's Lighter 50% swatch.
// HSL lightening keeps a deep brand colour's saturation, so a navy accent turns
// a vivid blue the theme does not hold (go-slide-creator-saxwr); a dark accent
// is mixed toward the paper in linear light instead, which keeps its hue and
// its restraint.
func waterfallDecreaseTone(ctx ExpandContext, accent string) fillTone {
	if c, ok := resolveThemeColor(ctx, accent); ok && !isHexColor(accent) && c.Luminance() < waterfallDarkAccentLuminance {
		if _, sat, _ := toHSL(c); sat < waterfallVividSaturation {
			return tonalLighter(accent, waterfallDecreaseLighter)
		}
		return fillTone{Color: accent, Tint: waterfallDarkDecreaseKeep}
	}
	return tonalLighter(accent, waterfallDecreaseLighter)
}

const (
	// waterfallDarkAccentLuminance is the relative luminance under which an
	// accent counts as deep enough for its HSL tint to turn vivid.
	waterfallDarkAccentLuminance = 0.1
	// waterfallVividSaturation is the HSL saturation from which a deep accent
	// lightens into a vivid colour (a navy at 98%); a duller one keeps its
	// Lighter 50% swatch.
	waterfallVividSaturation = 0.85
	// waterfallDarkDecreaseKeep is the share (thousandths of a percent) of a
	// deep accent kept in a decrease bar.
	waterfallDarkDecreaseKeep = 50000
)

// waterfallHasIncrease reports whether any delta column of the bridge rises.
func waterfallHasIncrease(cols []resolvedColumn) bool {
	for _, c := range cols {
		if c.typ == wbTypeDelta && !c.isNegDelta {
			return true
		}
	}
	return false
}

// waterfallColumnTone picks a column's fill and whether it is an accent
// (highlighted) bar.
func waterfallColumnTone(ctx ExpandContext, col resolvedColumn, i int, decreaseAccent, subtotalAccent, baseAccent, cellAccentMode string) (fillTone, bool) {
	switch {
	case col.typ == wbTypeTotal:
		return barNeutralToneFor(ctx), false
	case col.typ == wbTypeSubtotal:
		if subtotalAccent != "" {
			return fillTone{Color: subtotalAccent}, false
		}
		return barNeutralToneFor(ctx), false
	case col.isNegDelta:
		if decreaseAccent != "" {
			// An explicit negative_accent is drawn as authored.
			return fillTone{Color: decreaseAccent}, true
		}
		return waterfallDecreaseTone(ctx, baseAccent), true
	case cellAccentMode != "":
		// An explicit per-cell rotation is the author's choice for increases.
		return fillTone{Color: ctx.ResolveCellAccent(baseAccent, i, cellAccentMode)}, false
	default:
		return fillTone{Color: baseAccent}, true
	}
}

// bridgeLabelUnit is the unit a bridge column's value label carries: every
// label states it, the first delta and the totals alike, so no bar reads as a
// bare number (round-2 judge, go-slide-creator-7aa56). The budget check on
// the unit's length keeps the labels inside their column.
func bridgeLabelUnit(unit string, _ int) string { return unit }

// wbLabelUnitMaxRunes is the longest unit that stays on every value label: a
// symbol or short code ("%", "$m", "pp", "EUR"). A longer or multi-word unit
// ("EUR M", "USD millions") wrapped inside its column and repeated on every
// bar, so it is stated once, in the scale note above the bars
// (go-slide-creator-zluod).
const wbLabelUnitMaxRunes = 3

// bridgeUnitPlacement splits a bridge's unit between its value labels and its
// scale note: a short symbol stays on the labels, a longer unit leaves them
// bare and becomes the note when none was authored.
func bridgeUnitPlacement(unit, caption string) (labelUnit, note string) {
	unit, note = strings.TrimSpace(unit), strings.TrimSpace(caption)
	if unit == "" || (runeLen(unit) <= wbLabelUnitMaxRunes && !strings.ContainsAny(unit, " \t")) {
		return unit, note
	}
	if note == "" {
		note = unit
	}
	return "", note
}

// wbTruncateMaxSpread is the largest share of a bridge's highest level its
// levels may span for the value axis to start above zero: past it the steps
// are already readable against the totals.
const wbTruncateMaxSpread = 0.4

// bridgeAxisFloor is the level a bridge's bars are drawn from when its steps
// are small against its totals. Starting at zero, a 1.4 step on a 24 -> 31
// walk is a sliver; the axis then starts at a round number below the lowest
// level and every total / subtotal carries a break mark where it was cut. ok
// is false when the walk crosses or touches zero, has no step, or its steps
// are already large enough.
func bridgeAxisFloor(cols []resolvedColumn) (floor float64, ok bool) {
	lo, hi := math.Inf(1), math.Inf(-1)
	steps := false
	for _, c := range cols {
		levels := []float64{c.yEnd}
		if c.typ == wbTypeDelta {
			steps = true
			levels = append(levels, c.yStart)
		}
		for _, l := range levels {
			lo, hi = math.Min(lo, l), math.Max(hi, l)
		}
	}
	if !steps || lo <= 0 || (hi-lo)/hi >= wbTruncateMaxSpread {
		return 0, false
	}
	// Half the spread below the lowest level, and never less than a quarter
	// of the peak, so the shortest total is not a stub.
	raw := lo - math.Max((hi-lo)/2, hi/4)
	step := niceStepBelow((hi - raw) / 4)
	floor = math.Floor(raw/step) * step
	return floor, floor > 0
}

// niceStepBelow is the largest 1, 2 or 5 times a power of ten that is at most v.
func niceStepBelow(v float64) float64 {
	if v <= 0 {
		return 1
	}
	pow := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{5, 2, 1} {
		if m*pow <= v {
			return m * pow
		}
	}
	return pow
}

// waterfallBarPcts places a bar vertically as percentages of the bar-area row
// (top spacer, bar, bottom spacer). Tiny bars get a 2pct minimum so the label
// still fits, squeezed from the larger spacer, and the three renormalise to 100.
func waterfallBarPcts(yStart, yEnd, yMin, yMax, scale float64) (topPct, barPct, bottomPct float64) {
	barTopY := math.Max(yStart, yEnd)
	barBottomY := math.Min(yStart, yEnd)
	topPct = (yMax - barTopY) / scale * 100
	barPct = (barTopY - barBottomY) / scale * 100
	bottomPct = (barBottomY - yMin) / scale * 100
	if barPct < 2 {
		barPct = 2
		if topPct >= bottomPct {
			topPct = math.Max(0, topPct-2)
		} else {
			bottomPct = math.Max(0, bottomPct-2)
		}
	}
	if total := topPct + barPct + bottomPct; total > 0 {
		topPct = topPct * 100 / total
		barPct = barPct * 100 / total
		bottomPct = bottomPct * 100 / total
	}
	return topPct, barPct, bottomPct
}

func (w *waterfallBridge) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	vals, ovr, err := expandTyped[WaterfallBridgeValues, WaterfallBridgeOverrides]("waterfall-bridge", values, overrides)
	if err != nil {
		return nil, err
	}

	baseAccent := highlightAccent(ctx, ovr.Accent, ovr.SemanticAccent)
	decreaseAccent := ovr.NegativeAccent
	labelSize := ResolveSize(ovr.LabelSize, ResolveSize(ovr.HeaderSize, sizeDenseCaptionPt))
	valueSize := ResolveSize(ovr.ValueSize, ResolveSize(ovr.BodySize, scaleCaptionPt))

	resolved := resolveColumns(vals.Columns)
	if grown := waterfallGrownSize(ctx, ovr, vals, resolved); grown > 0 {
		labelSize, valueSize = grown, grown
	}
	// A bridge that only steps down has nothing to tell its decreases apart
	// from: they are the whole story and take the accent itself.
	if decreaseAccent == "" && !waterfallHasIncrease(resolved) {
		decreaseAccent = baseAccent
	}
	yMin, yMax := chartRange(resolved)
	axisFloor, truncated := bridgeAxisFloor(resolved)
	if truncated {
		yMin = axisFloor
	}
	scale := yMax - yMin
	if scale <= 0 {
		scale = 1
	}

	n := len(resolved)
	// Column labels wrap: the label band under the bars grows to the wrapped
	// height of the longest one (up to wbLabelRowMaxPct) and the bars give it
	// up, so a long label costs bar height, not an abbreviation
	// (go-slide-creator-rc9ju).
	labelPct := waterfallLabelRowPct(ctx, resolved, labelSize)
	barRowPct := 100 - labelPct
	barAreaPt := waterfallBarAreaPtAt(ctx, barRowPct)
	// Headroom (go-slide-creator-h1smy): the tallest bar must not start flush
	// under the title. Reserve a band above it that holds an outside value
	// label and is never thinner than the 0.5 cm content inset.
	if headPt := waterfallHeadroomPt(valueSize); barAreaPt > 2*headPt {
		// A bridge that crosses zero hangs bars below it, and their labels
		// need the same clear band under the lowest one.
		bands := 1.0
		if yMin < 0 && barAreaPt > 3*headPt {
			bands = 2
		}
		extra := scale * headPt / (barAreaPt - bands*headPt)
		yMax += extra
		if bands == 2 {
			yMin -= extra
		}
		scale = yMax - yMin
	}
	// A bridge with bars below zero marks where zero is: the bars hang from a
	// level the reader cannot otherwise see (go-slide-creator-ixlut).
	zeroPct := -1.0
	if yMin < 0 {
		zeroPct = yMax / scale * 100
	}
	barCells := make([]*jsonschema.GridCellInput, n)
	labelCells := make([]*jsonschema.GridCellInput, n)

	// One shared label precision for the whole bridge so small deltas never
	// print as "+0" and distinct totals never print alike.
	labelValues := make([]float64, len(resolved))
	for i, col := range resolved {
		labelValues[i] = col.value
	}
	labelDecimals := bridgeLabelDecimals(labelValues)
	labelUnit, scaleNote := bridgeUnitPlacement(vals.Unit, vals.Caption)

	for i, col := range resolved {
		tone, _ := waterfallColumnTone(ctx, col, i, decreaseAccent, ovr.SubtotalAccent, baseAccent, ovr.CellAccentMode)
		yStart := col.yStart
		if truncated && yStart < yMin {
			yStart = yMin
		}
		topPct, barPct, bottomPct := waterfallBarPcts(yStart, col.yEnd, yMin, yMax, scale)

		valueText := FormatMagnitudeLabelDecimals(col.value, bridgeLabelUnit(labelUnit, i), col.labelSigned(), labelDecimals)
		barCells[i] = &jsonschema.GridCellInput{
			Grid: buildWaterfallColumnGrid(ctx, wbColumnLayout{
				tone:      tone,
				valueText: valueText,
				broken:    truncated && col.typ != wbTypeDelta,
				valueSize: valueSize,
				topPct:    topPct,
				barPct:    barPct,
				bottomPct: bottomPct,
				labelUp:   col.risesToTop(),
				zeroPct:   zeroPct,
				// Bridge lines: the level this column is entered at (from the
				// previous column) and left at (towards the next one).
				inOnTop:  col.typ != wbTypeDelta && !col.belowZero() || col.isNegDelta,
				outOnTop: col.risesToTop(),
				hasIn:    i > 0,
				hasOut:   i < n-1,
				areaPt:   barAreaPt,
				colPt:    waterfallColumnWidthPt(ctx, n),
			}),
		}

		// Per-column override accent bar: render along the left edge of the
		// label cell so it doesn't fight the bar's own fill.
		labelCell := &jsonschema.GridCellInput{
			Shape: &jsonschema.ShapeSpecInput{
				Geometry: "rect",
				Fill:     json.RawMessage(`{"color": "lt1", "alpha": 0}`),
				Text: holdFigureOnLine(ctx.themeFonts(), col.label,
					labelText(pptx.ConvertMarkdownEmphasis(col.label), labelSize, false, "dk1", "ctr"), waterfallColumnWidthPt(ctx, n)),
			},
		}
		applyCellOverride(labelCell, cellOverrides, i, baseAccent, "left", 2)
		labelCells[i] = labelCell
	}

	colsJSON, _ := json.Marshal(n)

	rows := []jsonschema.GridRowInput{
		{Height: barRowPct, Cells: barCells},
		{Height: labelPct, Cells: labelCells},
	}
	// The caption takes its band off the bars, so a deck without one expands
	// exactly as before.
	if caption := scaleNote; caption != "" {
		rows = []jsonschema.GridRowInput{
			{Height: wbCaptionRowPct, Cells: []*jsonschema.GridCellInput{{
				ColSpan: n,
				Shape: &jsonschema.ShapeSpecInput{
					Geometry: "rect",
					Fill:     json.RawMessage(`{"color": "lt1", "alpha": 0}`),
					// The scale note: small, dk2, top-left above the bars, where a
					// reader looks for a chart's unit and chart-insights-split
					// puts its caption; right-aligned it floated in the top-right
					// corner (go-slide-creator-cuszt). The band is thin, so the
					// writer clamps its margin as a degenerate shape and autofit
					// never shrinks the note below the minimum.
					Text: labelText(pptx.ConvertMarkdownEmphasis(caption), labelSize, false, "dk2", "l"),
				},
			}}},
			{Height: barRowPct - wbCaptionRowPct, Cells: barCells},
			{Height: labelPct, Cells: labelCells},
		}
	}

	grid := &jsonschema.ShapeGridInput{
		Columns: json.RawMessage(colsJSON),
		ColGap:  0.01, // columns carry their own inner gutter so bridge lines can cross it
		RowGap:  ctx.Gap(4),
		Rows:    rows,
	}
	return grid, nil
}

// ---------------------------------------------------------------------------
// Text builders
// ---------------------------------------------------------------------------

const (
	// wbBarRowPct / wbLabelRowPct are the pattern's two bands: bars over
	// column labels. wbCaptionRowPct is taken off the bar band when a caption
	// is supplied.
	wbBarRowPct     = 85.0
	wbLabelRowPct   = 15.0
	wbCaptionRowPct = 7.0
)

// wbColumnLayout describes one waterfall column's vertical split (percent of
// the bar area) and bridge-line attachment.
type wbColumnLayout struct {
	tone                      fillTone
	broken                    bool // truncated value axis: a break mark cuts the bar near its foot
	valueText                 string
	valueSize                 float64
	topPct, barPct, bottomPct float64
	labelUp                   bool // preferred side for an outside label
	inOnTop, outOnTop         bool // bridge levels sit on the bar's top edge?
	hasIn, hasOut             bool // bridge line from the previous / to the next column
	areaPt                    float64
	colPt                     float64 // column width in points (0 = unknown)
	zeroPct                   float64 // zero level, percent from the top of the column; < 0 = none
}

const (
	// wbGutterPct is each column's inner gutter (left and right) — the gap
	// between bars. The bridge lines run across it.
	wbGutterPct = 7.0
	// wbBridgeLinePt is the bridge line thickness.
	wbBridgeLinePt = 0.75
)

// waterfallBarAreaPt estimates the bar-area row height in points (85% of the
// content height) for label-fit and line-thickness decisions.
func waterfallBarAreaPt(ctx ExpandContext) float64 {
	return waterfallBarAreaPtAt(ctx, wbBarRowPct)
}

// waterfallBarAreaPtAt is waterfallBarAreaPt for a bar band of barPct percent.
func waterfallBarAreaPtAt(ctx ExpandContext, barPct float64) float64 {
	_, h := expandContentSize(ctx)
	if h <= 0 {
		h = shapegrid.DefaultBounds(12192000, 6858000).CY
	}
	return float64(h) / types.EMUPerPoint * barPct / 100
}

// wbLabelRowMaxPct caps the label band: past it the bars lose more than a
// third of their height, and the label is reported instead.
const wbLabelRowMaxPct = 30.0

// wbLabelRowGrowMaxPct is the label band a grown type step may take. The band
// is measured with the cell's text insets, so two lines at 14pt need about
// 66pt, a quarter of a typical 270pt chart area: at 22% they never fitted and
// the bridge stayed at 12pt (Wave 21, go-slide-creator-7fn58).
const wbLabelRowGrowMaxPct = 25.0

// waterfallLabelRowPct is the label band's share of the content height: the
// default band, or what the longest wrapped label needs, up to
// wbLabelRowMaxPct. It stays at the default when the column width or content
// height is unknown.
func waterfallLabelRowPct(ctx ExpandContext, cols []resolvedColumn, labelSize float64) float64 {
	colPt := waterfallColumnWidthPt(ctx, len(cols))
	_, h := expandContentSize(ctx)
	if colPt <= 0 || h <= 0 {
		return wbLabelRowPct
	}
	need := 0.0
	size := shapegrid.EffectiveTextSizePt(labelSize)
	for _, c := range cols {
		// A label that sets on one line within a renderer's wider face of its
		// column wraps there: the band holds the second line.
		need = math.Max(need, sizedBlockHeightPt(ctx, []sizedPara{{text: c.label, sizePt: size}}, colPt/shapegrid.RenderFaceSlack))
	}
	pct := need / (float64(h) / types.EMUPerPoint) * 100
	return math.Min(math.Max(wbLabelRowPct, math.Ceil(pct)), wbLabelRowMaxPct)
}

// waterfallColumnWidthPt is one column's width in points, or 0 when the
// content width is unknown.
func waterfallColumnWidthPt(ctx ExpandContext, n int) float64 {
	w, _ := expandContentSize(ctx)
	if w <= 0 || n <= 0 {
		return 0
	}
	return float64(w) / types.EMUPerPoint / float64(n)
}

// waterfallGrownSize is the size the labels and values take when the deck's
// type scale lets the bridge grow (go-slide-creator-byh7s): the largest step,
// at most the scale's body ceiling, at which every column label fits its band
// in two lines and every value stays on one line inside its bar. It returns 0
// when the scale is compact, a size is authored, or no step above the default
// fits. The bridge's text is pinned compact so the engine does not grow it
// cell by cell; this is the one size every label and value shares.
func waterfallGrownSize(ctx ExpandContext, ovr *WaterfallBridgeOverrides, vals *WaterfallBridgeValues, resolved []resolvedColumn) float64 {
	if !ctx.growsType() || ovr.LabelSize > 0 || ovr.HeaderSize > 0 || ovr.ValueSize > 0 || ovr.BodySize > 0 {
		return 0
	}
	n := len(resolved)
	colW := waterfallColumnWidthPt(ctx, n)
	_, contentH := expandContentSize(ctx)
	if colW <= 0 || contentH <= 0 || n == 0 {
		return 0
	}
	// The label band widens to what the grown labels need (waterfallLabelRowPct):
	// up to wbLabelRowGrowMaxPct, where two lines at 14pt fit (Wave 20,
	// go-slide-creator-1hdn1). The bars keep the rest.
	bandPt := float64(contentH) / types.EMUPerPoint * wbLabelRowGrowMaxPct / 100
	barW := colW * (100 - 2*wbGutterPct) / 100
	values := make([]float64, n)
	for i, col := range resolved {
		values[i] = col.value
	}
	decimals := bridgeLabelDecimals(values)
	for pt := ctx.bodyCeilingPt(); pt > scaleBodyPt; pt = nextLowerScaleStep(pt) {
		oneLine := sizedBlockHeightPt(ctx, []sizedPara{{text: "0", sizePt: pt}}, barW)
		fits := true
		for ci, col := range resolved {
			text := FormatMagnitudeLabelDecimals(col.value, bridgeLabelUnit(vals.Unit, ci), col.labelSigned(), decimals)
			if sizedBlockHeightPt(ctx, []sizedPara{{text: text, sizePt: pt, bold: true}}, barW) > oneLine+0.5 ||
				wbLabelLines(ctx, col.label, pt, colW) > wbLabelMaxLines || !wbFigureLabelHolds(ctx, col.label, pt, colW) ||
				sizedBlockHeightPt(ctx, []sizedPara{{text: pptx.ConvertMarkdownEmphasis(col.label), sizePt: pt}}, colW) > math.Min(bandPt, 2*oneLine) {
				fits = false
				break
			}
		}
		if fits {
			return pt
		}
	}
	return 0
}

// wbFigureLabelHolds reports whether a figure label ("2023 EBITDA") stays on
// one line at pt in a column colW wide with the narrowed side margin: a grown
// step that would break it is not taken.
func wbFigureLabelHolds(ctx ExpandContext, label string, pt, colW float64) bool {
	if !isFigureLabel(label) {
		return true
	}
	text := withTextInsetSides(labelText(pptx.ConvertMarkdownEmphasis(label), pt, false, "dk1", "ctr"), figureLabelInsetPt, "inset_left", "inset_right")
	return figureHoldsLine(ctx.themeFonts(), text, colW, figureLabelInsetPt)
}

// nextLowerScaleStep is the type-scale step below pt (18 -> 14 -> 12).
func nextLowerScaleStep(pt float64) float64 {
	switch {
	case pt > scaleLeadPt:
		return scaleLeadPt
	case pt > scaleSubheadPt:
		return scaleSubheadPt
	}
	return scaleBodyPt
}

// wbLabelBandPt is the height one line of value text needs at size.
// Measure at the size the writer emits: a 10pt label is raised to the 12pt
// shape-text floor, and a bar sized for 10pt stored the 12pt label at 90%
// autofit, below the floor (go-slide-creator-n1muf). The +6 margin covers the
// column-area estimate running a little above the written bar height (a short area
// stored a 21.1pt bar's label at 96%).
func wbLabelBandPt(size float64) float64 {
	return shapegrid.EffectiveTextSizePt(size)*1.5 + 6
}

// wbMinHeadroomPt is the 0.5 cm content inset in points: the least clear
// space kept between the title zone and the tallest bar.
const wbMinHeadroomPt = 0.5 / 2.54 * 72

// waterfallHeadroomPt is the band reserved above the tallest bar: room for
// its outside value label (plus the bridge line carved from the same spacer),
// never less than the 0.5 cm inset.
func waterfallHeadroomPt(valueSize float64) float64 {
	return math.Max(wbMinHeadroomPt, wbLabelBandPt(valueSize)+wbBridgeLinePt+0.5)
}

// waterfallLabelSide returns where a column's value label goes. Labels sit
// outside the bar (go-slide-creator-h1smy): in the spacer on the preferred
// side (l.labelUp: above for totals and increases, below for decreases), else
// the other spacer, and inside the bar only when neither spacer has room.
func waterfallLabelSide(l wbColumnLayout, topPct, barPct, bottomPct float64) string {
	if l.areaPt <= 0 {
		return "bar"
	}
	needPt := wbLabelBandPt(l.valueSize)
	// A value too wide for one line in its column wraps; an outside spacer
	// sized for one line would shrink it, so a wrapping label stays in a bar
	// tall enough to hold it (schema-maximum values with long units).
	if l.colPt > 0 {
		textPt := float64(runeLen(l.valueText)) * shapegrid.EffectiveTextSizePt(l.valueSize) * 0.6
		if lines := math.Ceil(textPt / (l.colPt * 0.9)); lines > 1 {
			if l.areaPt*barPct/100 >= needPt*lines {
				return "bar"
			}
			needPt *= lines
		}
	}
	first, second := "top", "bottom"
	firstPct, secondPct := topPct, bottomPct
	if !l.labelUp {
		first, second = second, first
		firstPct, secondPct = secondPct, firstPct
	}
	switch {
	case l.areaPt*firstPct/100 >= needPt:
		return first
	case l.areaPt*secondPct/100 >= needPt:
		return second
	}
	return "bar"
}

// buildWaterfallColumnGrid builds a column's sub-grid:
//
//	[top spacer] [top bridge line] [bar] [bottom bridge line] [bottom spacer]
//
// on a [gutter, bar, gutter] column split. Bridge lines are hairline rows at
// the bar edge the running total enters / leaves at; the entering segment
// covers the left gutter and the leaving segment the right gutter, so
// adjacent columns' segments meet across the gap at the same level. A bar too
// thin to hold its value label gets the label in the adjacent spacer (above
// for totals and increases, below for decreases) in dark text.
func buildWaterfallColumnGrid(ctx ExpandContext, l wbColumnLayout) *jsonschema.ShapeGridInput {
	linePct := 0.0
	if l.areaPt > 0 {
		linePct = wbBridgeLinePt / l.areaPt * 100
	}
	topPct, barPct, bottomPct := l.topPct, l.barPct, l.bottomPct

	top, bottom := wbEdgeLines(l)
	// Carve line rows out of the adjacent spacer (or the bar when flush).
	take := func(spacer *float64) {
		if *spacer >= linePct+0.5 {
			*spacer -= linePct
		} else {
			barPct -= linePct
		}
	}
	if top.left || top.right {
		take(&topPct)
	}
	if bottom.left || bottom.right {
		take(&bottomPct)
	}

	labelSide := waterfallLabelSide(l, topPct, barPct, bottomPct)

	spacer := func(pct float64, side, anchor string) jsonschema.GridRowInput {
		shape := &jsonschema.ShapeSpecInput{
			Geometry:  "rect",
			TypeScale: peerTextTypeScale,
			Fill:      json.RawMessage(`{"color": "lt1", "alpha": 0}`),
		}
		if labelSide == side {
			// A label pushed out of a thin bar is anchored to the spacer edge
			// the bar sits on and keeps the uniform shape text margin; a spacer
			// too short for one line plus the margin has it clamped by the
			// writer, which pulls the label back against its bar
			// (go-slide-creator-2fq1).
			shape.Text = simpleText(l.valueText, l.valueSize, false, "dk1", "ctr", anchor)
		}
		return jsonschema.GridRowInput{Height: pct, Cells: []*jsonschema.GridCellInput{{ColSpan: 3, Shape: shape}}}
	}
	barShape := &jsonschema.ShapeSpecInput{
		Geometry:  "rect",
		TypeScale: peerTextTypeScale,
		Fill:      l.tone.fillJSON(),
	}
	if labelSide == "bar" {
		barShape.Text = labelText(l.valueText, l.valueSize, false, readableTextOn(ctx, l.tone, "lt1"), "ctr")
	}

	var rows []jsonschema.GridRowInput
	var kinds []string
	add := func(kind string, r jsonschema.GridRowInput) {
		rows = append(rows, r)
		kinds = append(kinds, kind)
	}
	if topPct > 0.5 {
		add("top", spacer(topPct, "top", "b"))
	}
	if (top.left || top.right) && linePct > 0 {
		add("line", wbLineRow(top, linePct))
	}
	if gapPct, tailPct := wbBreakPcts(l, barPct); l.broken && gapPct > 0 {
		// The value axis was cut below this total: a band of the page shows
		// through the bar near its foot, the usual mark of a broken axis.
		tail := *barShape
		tail.Text = nil
		add("bar", jsonschema.GridRowInput{
			Height: barPct - gapPct - tailPct,
			Cells:  []*jsonschema.GridCellInput{{}, {Shape: barShape}},
		})
		add("break", jsonschema.GridRowInput{Height: gapPct, Cells: []*jsonschema.GridCellInput{{}, {}}})
		add("bar", jsonschema.GridRowInput{Height: tailPct, Cells: []*jsonschema.GridCellInput{{}, {Shape: &tail}}})
	} else {
		add("bar", jsonschema.GridRowInput{
			Height: barPct,
			Cells:  []*jsonschema.GridCellInput{{}, {Shape: barShape}},
		})
	}
	if (bottom.left || bottom.right) && linePct > 0 {
		add("line", wbLineRow(bottom, linePct))
	}
	if bottomPct > 0.5 {
		add("bottom", spacer(bottomPct, "bottom", "t"))
	}
	if l.zeroPct >= 0 && linePct > 0 {
		rows = wbInsertZeroLine(rows, kinds, l.zeroPct, linePct)
	}

	cols, _ := json.Marshal([]float64{wbGutterPct, 100 - 2*wbGutterPct, wbGutterPct})
	return &jsonschema.ShapeGridInput{
		Columns: cols,
		ColGap:  0.01,
		RowGap:  0.01,
		Rows:    rows,
	}
}

// Break mark geometry: the band through a cut bar and the stub of bar left
// under it, and the shortest bar that carries them.
const (
	wbBreakGapPt    = 4.0
	wbBreakTailPt   = 10.0
	wbBreakMinBarPt = 40.0
)

// wbBreakPcts is the break band and the foot below it, as percent of the bar
// area, or 0 when the bar is too short to be cut.
func wbBreakPcts(l wbColumnLayout, barPct float64) (gapPct, tailPct float64) {
	if !l.broken || l.areaPt <= 0 || l.areaPt*barPct/100 < wbBreakMinBarPt {
		return 0, 0
	}
	return wbBreakGapPt / l.areaPt * 100, wbBreakTailPt / l.areaPt * 100
}

// wbEdgeLine says which gutters of a column carry a bridge line at one bar edge.
type wbEdgeLine struct{ left, right bool }

// wbEdgeLines places the entering (left) and leaving (right) bridge segments of
// a column on its top or bottom bar edge.
func wbEdgeLines(l wbColumnLayout) (top, bottom wbEdgeLine) {
	if l.hasIn {
		if l.inOnTop {
			top.left = true
		} else {
			bottom.left = true
		}
	}
	if l.hasOut {
		if l.outOnTop {
			top.right = true
		} else {
			bottom.right = true
		}
	}
	return top, bottom
}

// wbLineRow is the hairline row for one bar edge: across all three columns
// when both segments are drawn, else the left or the right gutter and the bar.
func wbLineRow(e wbEdgeLine, linePct float64) jsonschema.GridRowInput {
	line := func(span int) *jsonschema.GridCellInput {
		return &jsonschema.GridCellInput{ColSpan: span, Shape: &jsonschema.ShapeSpecInput{
			Geometry: "rect",
			Fill:     json.RawMessage(`{"color":"dk1","lumMod":50000,"lumOff":50000}`),
		}}
	}
	var cells []*jsonschema.GridCellInput
	switch {
	case e.left && e.right:
		cells = []*jsonschema.GridCellInput{line(3)}
	case e.left:
		cells = []*jsonschema.GridCellInput{line(2)}
	default:
		cells = []*jsonschema.GridCellInput{{}, line(2)}
	}
	return jsonschema.GridRowInput{Height: linePct, Cells: cells}
}

// wbInsertZeroLine cuts a full-width hairline into a column's stacked rows at
// zeroPct (percent from the top), clipping the rows it overlaps so the column
// still sums to the same height. A row split in two keeps its fill on both
// halves; its text stays on the half beside the bar.
func wbInsertZeroLine(rows []jsonschema.GridRowInput, kinds []string, zeroPct, linePct float64) []jsonschema.GridRowInput {
	lo, hi := zeroPct-linePct/2, zeroPct+linePct/2
	zero := jsonschema.GridRowInput{Height: linePct, Cells: []*jsonschema.GridCellInput{{
		ColSpan: 3,
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "rect",
			Fill:     json.RawMessage(`{"color":"dk1","lumMod":50000,"lumOff":50000}`),
		},
	}}}
	var out []jsonschema.GridRowInput
	placed := false
	pos := 0.0
	for i, r := range rows {
		start, end := pos, pos+r.Height
		pos = end
		split := start < lo && end > hi
		if end <= lo || start >= hi {
			if start >= hi && !placed {
				out = append(out, zero)
				placed = true
			}
			out = append(out, r)
			continue
		}
		if start < lo {
			out = append(out, wbRowPart(r, kinds[i], lo-start, true, split))
		}
		if !placed {
			out = append(out, zero)
			placed = true
		}
		if end > hi {
			out = append(out, wbRowPart(r, kinds[i], end-hi, false, split))
		}
	}
	if !placed {
		out = append(out, zero)
	}
	return out
}

// wbRowPart is the part of row r of the given height: the upper part when
// upper is true, else the lower. Text is kept on the part beside the bar (the
// lower part of a top spacer, the upper part of a bottom spacer); a bar keeps
// it on its larger part.
func wbRowPart(r jsonschema.GridRowInput, kind string, height float64, upper, split bool) jsonschema.GridRowInput {
	part := jsonschema.GridRowInput{Height: height}
	keepText := true
	switch {
	case !split:
	case kind == "top":
		keepText = !upper
	case kind == "bottom":
		keepText = upper
	default:
		keepText = height*2 >= r.Height
	}
	for _, c := range r.Cells {
		if c == nil || c.Shape == nil {
			part.Cells = append(part.Cells, c)
			continue
		}
		cc := *c
		sh := *c.Shape
		if !keepText {
			sh.Text = nil
		}
		cc.Shape = &sh
		part.Cells = append(part.Cells, &cc)
	}
	return part
}

// bridgeLabelDecimals is the label precision of a bridge: the shared precision
// that keeps small deltas and distinct totals apart (LabelDecimals), raised to
// the most decimals any authored value carries, so 12.34 is not printed as
// 12.3 (go-slide-creator-7aa56). Capped at labelMaxDecimals.
func bridgeLabelDecimals(values []float64) int {
	d := LabelDecimals(values)
	for _, v := range values {
		for k := d + 1; k <= labelMaxDecimals; k++ {
			p := math.Pow(10, float64(k-1))
			if math.Abs(v*p-math.Round(v*p)) > 1e-7*math.Max(1, math.Abs(v*p)) {
				d = k
			}
		}
	}
	return d
}
