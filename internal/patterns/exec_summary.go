package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ---------------------------------------------------------------------------
// exec-summary pattern — 3-5 bold lead-in statements, each with a short
// supporting sentence, plus an optional bottom-line takeaway band.
// ---------------------------------------------------------------------------
//
// Layout (one row per point, thin rules between rows):
//
//   [ 1 ]  Bold lead-in statement            Supporting evidence sentence …
//   ─────────────────────────────────────────────────────────────────────────
//   [ 2 ]  …                                  …
//   ▌Bottom line: optional takeaway band (flush accent bar, bold text)
//
// Rows start at their measured text height and short summaries distribute
// surplus content-zone height into the point rows. Dividers and the bottom
// line retain their own heights.

func init() {
	Default().Register(&execSummary{})
}

type execSummary struct{}

// Pattern budgets.
const (
	execSummaryMinPoints     = 3
	execSummaryMaxPoints     = 5
	execSummaryLeadMax       = 90
	execSummarySupportMax    = 200
	execSummaryBottomLineMax = 160

	execSummaryMarkerNumber = "number"
	execSummaryMarkerDot    = "dot"
	execSummaryDotGlyph     = "\u2022"

	execSummaryNumColPct = 5.0
	// execSummaryNumColMinPt is the least width the number column keeps.
	execSummaryNumColMinPt = 32.0
	execSummaryLeadColPct  = 45.0
	execSummaryColGapPt    = 12.0
	execSummaryRowGapPt    = 7.0
	execSummaryMinGapPt    = 2.0 // row gap when the default gaps would push text below the floor
	execSummaryRulePt      = 0.75
	execSummaryMinFillPct  = 72.0 // SLIDE_UNDERUSED reports a lower third left empty
	execSummaryMaxGapScale = 3.0  // the row gap opens at most this far to reach the fill
)

func (e *execSummary) Name() string { return "exec-summary" }
func (e *execSummary) Description() string {
	return "Executive summary of 3-5 bold lead-in statements, each with a supporting sentence, separated by thin rules; optional bottom-line takeaway band"
}
func (e *execSummary) UseWhen() string {
	return "Executive summary or key-messages slide stating 3–5 conclusions as bold lead-ins with one supporting sentence each (answer-first / pyramid-principle style); prefer scqa-summary when the story must follow Situation / Complication / Questions / Answer, pull-quote for a single takeaway, card-grid when items are parallel features rather than conclusions, labeled-rows when each row is a keyword label (WHY / WHAT / HOW) with body text, metric-list when each row leads with a number"
}
func (e *execSummary) NotWhen() string {
	return "The narrative is an explicit SCQA arc (use scqa-summary), there is one headline message (use pull-quote or stat-hero), items are a deck section list (use agenda), or there are fewer than 3 / more than 5 messages (split or merge)"
}
func (e *execSummary) Version() int      { return 1 }
func (e *execSummary) CellsHint() string { return "3-5 (rows)" }
func (e *execSummary) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:      "narrative",
		NarrativeRole: []string{"open", "conclude"},
		PairsWith:     []string{"kpi-3up", "chart-insights-split", "table-highlight"},
		DensityClass:  "medium",
		AccentWeight:  "normal",
	}
}

func (e *execSummary) SupportsInlineMarkdown() bool { return true }

func (e *execSummary) ExemplarValues() any {
	return &ExecSummaryValues{
		Points: []ExecSummaryPoint{
			// Four points with a bottom line hold about 57 lead characters
			// (execSummaryBudgets); the leads stay well inside it so they fit
			// the shortest shipped content area too.
			{Lead: "Core growth is slowing", Support: "Revenue grew 4% in FY25 versus 11% for the market."},
			{Lead: "Cost to serve drags margin", Support: "Service costs rose 18% while volumes rose 6%."},
			{Lead: "Self-service closes the gap", Support: "Peers that automated onboarding cut cost to serve 25–30%."},
			{Lead: "Fund a three-wave program", Support: "Wave 1 targets $12M run-rate and funds waves 2–3."},
		},
		BottomLine: "Approve the $8M wave-1 budget to start in Q1.",
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// ExecSummaryPoint is one key message: a bold lead-in plus optional support.
type ExecSummaryPoint struct {
	Lead    string `json:"lead"`
	Support string `json:"support,omitempty"`
}

// ExecSummaryValues holds the 3-5 key messages and the optional bottom line.
type ExecSummaryValues struct {
	Points     []ExecSummaryPoint `json:"points"`
	BottomLine string             `json:"bottom_line,omitempty"`
}

// ExecSummaryOverrides embeds the shared text overrides (accent, sizes,
// cell_accent_mode for the numbers) plus a numbering toggle.
type ExecSummaryOverrides struct {
	TextOverrides
	Numbered *bool `json:"numbered,omitempty"` // default true
	// Marker is "number" (default) or "dot": an open list with an accent dot per
	// point and no rules, which keeps a plain list from reading as the executive
	// summary (go-slide-creator-amj2v).
	Marker string `json:"marker,omitempty"`
	// Layout is "rows" (default: numbered or dotted rows) or "cards" (4-5 short
	// points as a card grid) (go-slide-creator-hlzxw).
	Layout string `json:"layout,omitempty"`
	// TakeawayEmphasis styles the bottom-line band: "" (the accent bar), "bar",
	// "subtle" (5% neutral tint) or "strong" (solid accent).
	TakeawayEmphasis string `json:"takeaway_emphasis,omitempty"`
}

func (e *execSummary) NewValues() any       { return &ExecSummaryValues{} }
func (e *execSummary) NewOverrides() any    { return &ExecSummaryOverrides{} }
func (e *execSummary) NewCellOverride() any { return &CellOverride{} }

// execSummaryBudgets returns the per-point lead limit and the average support
// budget, measured against the written size (no run stored below its role
// floor) on every shipped template with every point at the same length and
// every shape keeping the uniform 0.5 cm text margin (go-slide-creator-n1muf).
// A bottom line longer than a short ask (about 40 characters) takes room from
// the supports.
func execSummaryBudgets(points int, bottomLine string) (lead, support int) {
	bottom := runeLen(strings.TrimSpace(bottomLine))
	// Re-measured by TestExecSummaryBudgetProbe for the 45% lead column
	// (go-slide-creator-n7q73). They are the no-template contract: with the
	// template's content area PostExpandWarnings measures the real layout.
	switch {
	case points >= 5:
		return 52, 60
	case points == 4 && bottom > 0:
		return 57, 65
	case points == 4:
		return execSummaryLeadMax, 128
	case bottom > 40:
		return execSummaryLeadMax, 182
	case bottom > 0:
		return execSummaryLeadMax, 193
	default:
		return execSummaryLeadMax, execSummarySupportMax
	}
}

// ExecSummaryTextBudgets returns the exec-summary text budgets for a point
// count: the readable lead and support lengths (what PostExpandWarnings
// measures against without a template) and the pattern's hard limits, past
// which the pattern refuses the values. A finding that asks for a rewrite names
// the readable budget, so one rewrite lands inside both.
func ExecSummaryTextBudgets(points int, bottomLine string) (lead, support, leadMax, supportMax int) {
	lead, support = execSummaryBudgets(points, bottomLine)
	return lead, support, execSummaryLeadMax, execSummarySupportMax
}

// execSummaryBottomLineBudget is the readable bottom-line length: the schema
// maximum with three points, about 102 characters with four or five.
func execSummaryBottomLineBudget(points int) int {
	if points >= 4 {
		return 102
	}
	return execSummaryBottomLineMax
}

func (e *execSummary) PostExpandWarnings(ctx ExpandContext, values, overrides any) []string {
	v := asPtr[ExecSummaryValues](values)
	if v == nil {
		return nil
	}
	if ovr := overridesOrZero[ExecSummaryOverrides](overrides); ovr.Layout == execSummaryLayoutCards && ctx.LayoutBounds.Width > 0 && ctx.LayoutBounds.Height > 0 {
		return execSummaryCardsWarnings(ctx, v, ovr)
	}
	if len(v.Points) == 0 || ctx.LayoutBounds.Width <= 0 || ctx.LayoutBounds.Height <= 0 {
		// Without the template's content area the measured character budgets
		// are the contract.
		return execSummaryBudgetWarnings(v)
	}
	// With it, the layout is measured against the real area and only text that
	// does not fit at a readable size is reported. The character budgets are
	// worst-case averages (every support at full length on the smallest
	// shipped area): a 43-character lead beside one-line supports fits on two
	// lines, yet the budget flagged it and blocked the quality gate
	// (go-slide-creator-n7q73).
	var warnings []string
	// The character budgets are template-averaged; the measured layout is the
	// one this content area gets. A summary whose rows need more than the area
	// at the floor sizes would otherwise only surface as a writer shrink below
	// the readability floor (go-slide-creator-k3eb3).
	ovr := overridesOrZero[ExecSummaryOverrides](overrides)
	cols, lay := layoutExecSummary(ctx, v, ovr)
	if _, areaH := sizingAreaPt(ctx); lay.writtenNatural() > areaH+1 {
		need := math.Min(lay.writtenNatural(), execSummaryLeastHeightPt(ctx, v, ovr, cols))
		warnings = append(warnings, fmt.Sprintf("%s: exec-summary needs %.0fpt at the smallest readable type scale but the content area holds about %.0fpt — shorten the leads and supporting sentences, shorten the bottom line, or use fewer points", ErrCodeBodyTooLong, need, areaH))
	}
	return warnings
}

// execSummaryBudgetWarnings reports leads, supports and a bottom line longer
// than the measured character budgets.
func execSummaryBudgetWarnings(v *ExecSummaryValues) []string {
	leadBudget, supportBudget := execSummaryBudgets(len(v.Points), v.BottomLine)
	var warnings []string
	total := 0
	for i, point := range v.Points {
		total += runeLen(point.Support)
		if n := runeLen(point.Lead); n > leadBudget {
			warnings = append(warnings, fmt.Sprintf("%s: exec-summary points[%d].lead is %d characters; %d points hold about %d lead characters each with this bottom line — shorten the lead or split the summary", ErrCodeBodyTooLong, i, n, len(v.Points), leadBudget))
		}
	}
	if b := execSummaryBottomLineBudget(len(v.Points)); runeLen(strings.TrimSpace(v.BottomLine)) > b {
		warnings = append(warnings, fmt.Sprintf("%s: exec-summary bottom_line is %d characters; %d points leave room for about %d readable bottom-line characters — shorten the ask or use three points", ErrCodeBodyTooLong, runeLen(strings.TrimSpace(v.BottomLine)), len(v.Points), b))
	}
	if total > supportBudget*len(v.Points) {
		warnings = append(warnings, fmt.Sprintf("%s: exec-summary points.support contains %d characters across %d points; the shared space holds about %d support characters per point with this bottom line — shorten supporting sentences or split the summary", ErrCodeBodyTooLong, total, len(v.Points), supportBudget))
	}
	return warnings
}

func (e *execSummary) Schema() *Schema {
	pointSchema := ObjectSchema(
		map[string]*Schema{
			"lead":    StringSchema(execSummaryLeadMax).WithDescription("Bold lead-in statement — the conclusion, stated as a full sentence (≤90 chars)"),
			"support": StringSchema(execSummarySupportMax).WithDescription("One supporting sentence with the evidence (≤200 chars); average support per point: 3 points with a bottom line about 193 (182 with one over 40 characters); 4 points about 128 (65 with a bottom line); 5 points about 60. Leads: up to 90 with 3 points or 4 without a bottom line, about 57 with 4 points and a bottom line, 52 with 5. A point with no support at all spans the lead across the width"),
		},
		[]string{"lead"},
	).WithAdditionalProperties(false)

	valuesSchema := ObjectSchema(
		map[string]*Schema{
			"points":      ArraySchema(pointSchema, execSummaryMinPoints, execSummaryMaxPoints).WithDescription("3-5 key messages, most important first"),
			"bottom_line": StringSchema(execSummaryBottomLineMax).WithDescription("Optional recommendation / ask rendered as the takeaway band under the points (flush accent bar, bold dk1 text, no box); about 102 readable characters with 4-5 points"),
		},
		[]string{"points"},
	).WithAdditionalProperties(false)

	overridesSchema := ObjectSchema(
		map[string]*Schema{
			"accent":            StringSchema(0).WithDescription("Accent scheme color for numbers and the bottom-line accent bar (default accent1)").WithDefault("accent1"),
			"semantic_accent":   semanticAccentSchema(),
			"header_size":       NumberSchema(12, 40).WithDescription("Lead-in font size in points (default 17; 16 with 5 points)"),
			"body_size":         NumberSchema(12, 40).WithDescription("Support text font size in points (default 14; 13 with 5 points)"),
			"cell_accent_mode":  EnumSchema("uniform", "alternate", "progressive").WithDescription("Per-point accent rotation for the numbers"),
			"numbered":          BooleanSchema().WithDescription("Show the 1..N number column (default true)"),
			"marker":            EnumSchema(execSummaryMarkerNumber, execSummaryMarkerDot).WithDescription("number (default) or dot: open list, accent dots, no rules"),
			"layout":            EnumSchema(execSummaryLayoutRows, execSummaryLayoutCards).WithDescription("rows (default) or cards (4-5 short points as a card grid)"),
			"takeaway_emphasis": TakeawayEmphasisSchema(),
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
	}).WithDescription("Executive summary: 3-5 bold lead-in statements with supporting sentences, separated by rules, plus an optional bottom-line takeaway band")
}

func (e *execSummary) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(e, overrides, e.validate(values, overrides, cellOverrides))
}

func (e *execSummary) validate(values, overrides any, cellOverrides map[int]any) error {
	vals, err := valuesAs[ExecSummaryValues]("exec-summary", values)
	if err != nil {
		return err
	}
	const name = "exec-summary"
	var errs []error

	if overrides != nil {
		ovr, ok := overrides.(*ExecSummaryOverrides)
		if !ok {
			errs = append(errs, errWrongType[ExecSummaryOverrides]("exec-summary", "overrides", overrides))
		} else {
			if err := ValidateCellAccentMode(name, ovr.CellAccentMode); err != nil {
				errs = append(errs, err)
			}
			if err := validateTakeawayEmphasis(name, ovr.TakeawayEmphasis); err != nil {
				errs = append(errs, err)
			}
			if l := ovr.Layout; l != "" && l != execSummaryLayoutRows && l != execSummaryLayoutCards {
				errs = append(errs, fmt.Errorf("%s: overrides.layout %q must be %q or %q", name, l, execSummaryLayoutRows, execSummaryLayoutCards))
			}
			if ovr.Marker != "" && ovr.Marker != execSummaryMarkerNumber && ovr.Marker != execSummaryMarkerDot {
				errs = append(errs, fmt.Errorf("%s: overrides.marker %q must be %q or %q", name, ovr.Marker, execSummaryMarkerNumber, execSummaryMarkerDot))
			}
		}
	}

	checkItemRange(&errs, name, "points", len(vals.Points), execSummaryMinPoints, execSummaryMaxPoints, "(hint: use pull-quote or stat-hero for one or two messages)", "(hint: merge messages or split across two slides)")
	for i, p := range vals.Points {
		leadPath := fmt.Sprintf("points[%d].lead", i)
		checkText(&errs, name, leadPath, p.Lead, execSummaryLeadMax, textRequiredTrimmed)
		checkText(&errs, name, fmt.Sprintf("points[%d].support", i), p.Support, execSummarySupportMax, textOptional)
	}
	checkText(&errs, name, "bottom_line", vals.BottomLine, execSummaryBottomLineMax, textOptional)
	if coErr := validateCellOverrideKeys(name, cellOverrides, len(vals.Points), "(index = point)"); coErr != nil {
		errs = append(errs, coErr)
	}
	return errors.Join(errs...)
}

func (e *execSummary) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	vals, ovr, err := expandTyped[ExecSummaryValues, ExecSummaryOverrides]("exec-summary", values, overrides)
	if err != nil {
		return nil, err
	}

	if ovr.Layout == execSummaryLayoutCards {
		return expandExecSummaryCards(ctx, vals, ovr, cellOverrides), nil
	}
	n := len(vals.Points)
	baseAccent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	numbered := ovr.Numbered == nil || *ovr.Numbered
	leadInk := execSummaryLeadInk(ctx)
	areaW, _ := sizingAreaPt(ctx)
	cols, lay := layoutExecSummary(ctx, vals, ovr)
	leadSize, supportSize, numSize := lay.leadSize, lay.supportSize, lay.numSize
	rowPt, bottomPt := lay.rowPt, lay.bottomPt
	rowCount := lay.rowCount()

	ruleFill := fillTone{Color: "dk1", Alpha: 30}.fillJSON()
	dots := ovr.Marker == execSummaryMarkerDot
	if dots {
		ruleFill = noFill
	}
	rows := make([]jsonschema.GridRowInput, 0, rowCount)
	for i, p := range vals.Points {
		if i > 0 {
			rows = append(rows, jsonschema.GridRowInput{
				MinHeight: execSummaryRulePt, MaxHeight: execSummaryRulePt,
				Cells: []*jsonschema.GridCellInput{{
					ColSpan: len(cols),
					Shape:   &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: ruleFill},
				}},
			})
		}
		accent := ctx.ResolveCellAccent(baseAccent, i, ovr.CellAccentMode)
		cells := make([]*jsonschema.GridCellInput, 0, len(cols))
		// Every cell in a row is top-anchored so the lead and its support share
		// a first baseline. Centred, the support floated between the two lines
		// of a wrapping lead, and across five rows the right column visibly
		// stair-stepped — a consulting exec summary aligns the first baseline of
		// every pair (go-slide-creator-kol0). The smaller text is nudged down by
		// the difference in ascent so "top-anchored" means "same baseline"
		// rather than "same box edge".
		// The row's tallest text sets the shared baseline: the number when the
		// summary is numbered, the lead otherwise.
		tallest := leadSize
		if numbered {
			tallest = numSize
			marker := strconv.Itoa(i + 1)
			if dots {
				marker = execSummaryDotGlyph
			}
			cells = append(cells, execSummaryNumberCell(marker, numSize, inkOnLight(ctx, accent, 3.0), lay.padPt))
		}
		leadCell := execSummaryLeadCellFor(p, execSummaryStacked(vals), leadSize, supportSize, tallest, leadInk, lay.padPt)
		applyCellOverride(leadCell, cellOverrides, i, accent, "left", 4)
		cells = append(cells, leadCell)
		if len(cells) < len(cols) {
			cells = append(cells, execSummarySupportCell(p.Support, supportSize, tallest, lay.padPt))
		}
		rows = append(rows, jsonschema.GridRowInput{MinHeight: rowPt[i], MaxHeight: rowPt[i], Cells: cells})
	}

	if bottomPt > 0 {
		// The ask is the shared takeaway component: a flush accent bar and
		// bold dk1 text, no box, no outline (go-slide-creator-7b5o6).
		rows = append(rows, TakeawayRows(ctx, execSummaryTakeaway(vals.BottomLine, baseAccent, ovr.TakeawayEmphasis, lay.bottomSize, lay.leadSize), len(cols), areaW, lay.rowGapPt)...)
	}

	colsJSON, _ := json.Marshal(cols)
	grid := &jsonschema.ShapeGridInput{
		Columns: json.RawMessage(colsJSON),
		// Conclusions read down from the template body line. Optical centring
		// leaves a blank band above the first point even with five messages.
		VerticalAlign: "top",
		ColGap:        ctx.Gap(execSummaryColGapPt),
		RowGap:        lay.rowGapPt,
		Rows:          rows,
	}
	elasticCappedRows(grid, execSummaryMinFillPct/100, func(i int) bool {
		return i < 2*n-1 && i%2 == 0
	})
	grid.RowGap = execSummaryOpenGap(ctx, grid)
	return grid, nil
}

// execSummaryOpenGap widens the air between the rows, at most to
// execSummaryMaxGapScale x the gap, when the elastic rows at their grow cap
// still leave the summary short of execSummaryMinFillPct: short one-line
// points then spread on both sides of each rule instead of sitting as a strip
// over an empty lower third. This is a row-gap rule, not row slack: the grid
// shares slack among rows only. When the gap opens the rows are pinned at
// their cap, so the gap takes exactly what the rows could not.
func execSummaryOpenGap(ctx ExpandContext, grid *jsonschema.ShapeGridInput) float64 {
	rows, gapPt := grid.Rows, grid.RowGap
	_, areaH := sizingAreaPt(ctx)
	if areaH <= 0 || len(rows) < 2 || gapPt <= 0 {
		return gapPt
	}
	used := gapPt * float64(len(rows)-1)
	for _, r := range rows {
		if r.Grow > 0 && r.GrowMax > r.MaxHeight {
			used += r.GrowMax
		} else {
			used += r.MaxHeight
		}
	}
	short := areaH*execSummaryMinFillPct/100 - used
	if short <= 0 {
		return gapPt
	}
	for i := range grid.Rows {
		if r := &grid.Rows[i]; r.Grow > 0 {
			r.MinHeight, r.MaxHeight = r.GrowMax, r.GrowMax
			r.Grow, r.GrowMax = 0, 0
		}
	}
	grid.GrowFill = 0
	open := math.Min(gapPt+short/float64(len(rows)-1), gapPt*execSummaryMaxGapScale)
	return math.Round(open*10) / 10
}

// execSummarySteps is the type scale, lead / support, largest first. The last
// step sets the lead at the 12pt floor: a tall summary gets a readable size
// the pattern chose instead of a larger one the writer has to shrink below the
// floor (go-slide-creator-k3eb3). Each step is a pair of scale steps, measured
// at the size it renders (go-slide-creator-vmdfm).
var execSummarySteps = [][2]float64{{scaleLeadPt, scaleSubheadPt}, {scaleLeadPt, scaleBodyPt}, {execSummaryTightLeadPt, scaleBodyPt}, {scaleSubheadPt, scaleBodyPt}}

// execSummaryTightLeadPt is the lead of the last ladder step: 16pt over the
// 12pt floor keeps the lead at 1.25x the support or more (go-slide-creator-amj2v),
// where the old 14 / 12 and 12 / 12 steps set a bold lead barely above, or at,
// the detail. Off the scale, so the lead is marked a figure (execSummaryLeadFigure).
// The ladder's very last step, 14 / 12, is reached only when even this does not
// fit the area: a summary set that tight is refused less often than shown.
const execSummaryTightLeadPt = 16.0

// execSummaryLadder is the step ladder for a point count and type scale: a
// compact deck does not grow, so it starts at the tight step; five points skip
// the largest step.
func execSummaryLadder(ctx ExpandContext, points int) [][2]float64 {
	steps := execSummarySteps
	if !ctx.growsType() {
		steps = steps[len(steps)-2:]
	} else if points >= execSummaryMaxPoints {
		steps = steps[1:]
	}
	return steps
}

// execSummaryGrowSteps are the steps above the ladder, tried largest first:
// the lead at 18pt over a 14pt support (an 18pt support under presentation).
// A short summary takes one (go-slide-creator-byh7s) instead of spreading
// three one-line points over rows of air; which ones the deck allows follows
// its type scale (ExpandContext.growSteps). A step is taken when the summary
// then fits the area.
func execSummaryGrowSteps(ctx ExpandContext) [][2]float64 {
	var out [][2]float64
	for _, st := range ctx.growSteps() {
		out = append(out, [2]float64{st.lead, st.body})
	}
	return out
}

// execSummaryStackedMax is the largest summary that stacks each support under
// its lead: with up to three points the pair reads as one statement, where
// two columns set the support half a slide from the sentence it proves
// (go-slide-creator-ola3n). Four and five points keep the two columns, which
// scan faster down a long list.
const execSummaryStackedMax = 3

// execSummaryStacked reports whether the supports sit under their leads.
func execSummaryStacked(vals *ExecSummaryValues) bool {
	if len(vals.Points) > execSummaryStackedMax {
		return false
	}
	for _, p := range vals.Points {
		if strings.TrimSpace(p.Support) == "" {
			return false
		}
	}
	return true
}

// execSummaryStackGapPt is the air between a stacked lead and its support.
const execSummaryStackGapPt = 4.0

// layoutExecSummary returns the column split and the largest type step whose
// natural height fits the content area (never below the 12pt readability
// floor). Explicit header_size / body_size overrides pin the scale. The bottom
// line is set at the lead step (execSummaryBottomPt) and only gives way to the
// 14pt takeaway size when the summary fits no other way.
func layoutExecSummary(ctx ExpandContext, vals *ExecSummaryValues, ovr *ExecSummaryOverrides) ([]float64, execSummaryLayout) {
	numbered := ovr.Numbered == nil || *ovr.Numbered
	cols := execSummaryColumnsFor(ctx, vals, numbered, execSummaryHasSupport(vals) && !execSummaryStacked(vals))
	if numbered {
		sizeExecSummaryMarkerColumn(ctx, vals, ovr, cols)
	}
	var lay execSummaryLayout
	// The support keeps the 14pt subhead step before the bottom line keeps its
	// 18pt: a short band under readable detail beats a large band over 12pt
	// detail on a short content area (go-slide-creator-7fn58). Only the pass
	// that allows any support size may fail the summary.
	attempts := []struct{ bottomPt, minSupportPt float64 }{
		{execSummaryBottomPt, scaleSubheadPt}, {TakeawaySizePt, scaleSubheadPt},
		{execSummaryBottomPt, 0}, {TakeawaySizePt, 0},
	}
	for _, at := range attempts {
		var ok bool
		lay, ok = layoutExecSummarySized(ctx, vals, ovr, cols, numbered, at.bottomPt, at.minSupportPt)
		if ok {
			break
		}
	}
	_, areaH := sizingAreaPt(ctx)
	return cols, lay.evenRows(areaH)
}

// Reserve room for the largest marker and the text insets in the width
// remaining after column gaps. A narrower box makes the writer proportionally
// clamp the insets, moving the marker left of the title edge.
func sizeExecSummaryMarkerColumn(ctx ExpandContext, vals *ExecSummaryValues, ovr *ExecSummaryOverrides, cols []float64) {
	areaW, _ := sizingAreaPt(ctx)
	usableW := areaW - ctx.Gap(execSummaryColGapPt)*float64(len(cols)-1)
	if usableW <= 0 || len(cols) < 2 {
		return
	}

	leadSize := execSummaryLadder(ctx, len(vals.Points))[0][0]
	if ovr.HeaderSize > 0 || ovr.BodySize > 0 {
		leadSize = ResolveSize(ovr.HeaderSize, leadSize)
	} else {
		for _, step := range execSummaryFeatured(ctx, len(vals.Points)) {
			leadSize = max(leadSize, step[0])
		}
		for _, step := range execSummaryGrowSteps(ctx) {
			leadSize = max(leadSize, step[0])
		}
	}
	size := execSummaryMarkerSize(leadSize)
	needPt := execSummaryNumColMinPt
	for i := range vals.Points {
		marker := strconv.Itoa(i + 1)
		if ovr.Marker == execSummaryMarkerDot {
			marker = execSummaryDotGlyph
		}
		if w, ok := pptx.WordLineNeedEMU(marker, ctx.Theme.BodyFont, size, true, 0); ok {
			needPt = max(needPt, float64(w)/types.EMUPerPoint+2*defaultShapeInsetLRPt)
		}
	}
	pct := math.Ceil(needPt/usableW*1000) / 10
	// Keep the adjacent column usable even on a very narrow composition.
	last := len(cols) - 1
	pct = min(pct, cols[0]+cols[last]/2)
	if pct > cols[0] {
		cols[last] -= pct - cols[0]
		cols[0] = pct
	}
}

func execSummaryMarkerSize(leadSize float64) float64 {
	return max(leadSize+8, 22)
}

// evenRows sets every point row at the tallest row's height when the summary
// still fits the area, so the rows keep one pitch: a row whose lead wraps no
// longer pushes its neighbours into rows of unequal air
// (go-slide-creator-hlzxw). The written heights stay as measured.
func (l execSummaryLayout) evenRows(areaH float64) execSummaryLayout {
	if len(l.rowPt) < 2 {
		return l
	}
	tall := 0.0
	for _, h := range l.rowPt {
		tall = math.Max(tall, h)
	}
	even := l
	even.rowPt = make([]float64, len(l.rowPt))
	for i := range even.rowPt {
		even.rowPt[i] = tall
	}
	if even.natural() > areaH {
		return l
	}
	return even
}

// execSummaryBottomPt is the bottom line's size: a prominent band, never
// under the 16pt the review asked for (go-slide-creator-8n3ai).
const execSummaryBottomPt = scaleLeadPt

// execSummaryFeatured are the type steps above the ladder, lead / support,
// largest first: the lead is the message of the slide. Three points set it
// at the display step, then 24 / 22 / 20pt (marked as figures so the render
// keeps them off the 18pt snap); four and five points take the two-column
// split with a 22 / 20pt lead; the compact type scale takes none. Fewer points get the larger type because the
// slide holds less text (go-slide-creator-8n3ai).
func execSummaryFeatured(ctx ExpandContext, points int) [][2]float64 {
	if len(ctx.growSteps()) == 0 {
		return nil // the compact type scale does not grow
	}
	if points <= execSummaryStackedMax {
		// The support grows with the lead: a 28pt lead over 14pt detail is 2x and
		// reads as fine print (go-slide-creator-hlzxw).
		return [][2]float64{{scaleDisplayPt, scaleLeadPt}, {24, scaleLeadPt}, {22, execSummarySupportFeaturedPt}, {20, execSummarySupportFeaturedPt}, {scaleDisplayPt, scaleSubheadPt}, {24, scaleSubheadPt}, {22, scaleSubheadPt}, {20, scaleSubheadPt}}
	}
	// Four and five points set the support at 16pt first: at 14pt beside a 22pt
	// lead it read as fine print (go-slide-creator-8n3ai).
	return [][2]float64{{22, execSummarySupportFeaturedPt}, {20, execSummarySupportFeaturedPt}, {22, scaleSubheadPt}, {20, scaleSubheadPt}}
}

// execSummarySupportFeaturedPt is the support size of the two-column summary at
// its featured lead sizes, between the 14pt subhead and 18pt lead steps.
const execSummarySupportFeaturedPt = 16.0

// execSummaryLeadFigure reports a lead size between the 18pt and display
// steps: the render snaps such a size to 18pt unless the run is marked a
// figure, which keeps it as measured.
// execSummarySupportFigure reports a support size between the 14pt and 18pt
// steps, which the render keeps only for a run marked a figure.
func execSummarySupportFigure(size float64) bool { return size > scaleSubheadPt && size < scaleLeadPt }

func execSummaryLeadFigure(size float64) bool {
	return size > scaleSubheadPt && size != scaleLeadPt && size < scaleDisplayPt
}

func layoutExecSummarySized(ctx ExpandContext, vals *ExecSummaryValues, ovr *ExecSummaryOverrides, cols []float64, numbered bool, bottomPt, minSupportPt float64) (execSummaryLayout, bool) {
	areaW, areaH := sizingAreaPt(ctx)
	steps := execSummaryLadder(ctx, len(vals.Points))
	if ovr.HeaderSize > 0 || ovr.BodySize > 0 {
		steps = [][2]float64{{ResolveSize(ovr.HeaderSize, steps[0][0]), ResolveSize(ovr.BodySize, steps[0][1])}}
	} else if minSupportPt > 0 {
		steps = slices.DeleteFunc(slices.Clone(steps), func(st [2]float64) bool { return st[1] < minSupportPt })
		if len(steps) == 0 {
			return execSummaryLayout{}, false
		}
	}
	if ovr.HeaderSize == 0 && ovr.BodySize == 0 {
		if lay, ok := execSummaryFeaturedFit(ctx, vals, cols, numbered, areaW, areaH, ovr.TakeawayEmphasis, bottomPt); ok {
			return lay, true
		}
	}
	if lay, ok := execSummaryWrittenGrow(ctx, vals, ovr, cols, numbered, steps, areaW, areaH, bottomPt); ok {
		return lay, true
	}
	var lay execSummaryLayout
	// The air between rows gives way before any text does: every step is
	// tried at the default row gap, then again at the minimum gap.
	for _, gap := range []float64{ctx.Gap(execSummaryRowGapPt), ctx.Gap(execSummaryMinGapPt)} {
		for _, st := range steps {
			lay = measureExecSummary(ctx, vals, cols, numbered, st[0], st[1], areaW, gap, ovr.TakeawayEmphasis, bottomPt, 0)
			if lay.natural() <= areaH {
				return lay, true
			}
		}
	}
	if l, ok := execSummaryTightened(ctx, vals, cols, numbered, steps, areaW, areaH, ovr.TakeawayEmphasis, bottomPt); ok {
		return l, true
	}
	return lay, false
}

// execSummaryWrittenGrow is the largest ladder step above the 12pt floor whose
// rows fit the area by the writer's own measure, at the default row gap and
// then the minimum one. Type grows into the room it was given before the air
// between rows is spent (Wave 20, go-slide-creator-1hdn1): the sizing estimate
// runs above what the writer stores, and the rows are sized to what they hold,
// as the tightened pass does for the last resort. A compact deck takes none.
func execSummaryWrittenGrow(ctx ExpandContext, vals *ExecSummaryValues, ovr *ExecSummaryOverrides, cols []float64, numbered bool, steps [][2]float64, areaW, areaH, bottomPt float64) (execSummaryLayout, bool) {
	if !ctx.growsType() {
		return execSummaryLayout{}, false
	}
	for _, st := range steps[:len(steps)-1] {
		for _, gap := range []float64{ctx.Gap(execSummaryRowGapPt), ctx.Gap(execSummaryMinGapPt)} {
			lay := measureExecSummary(ctx, vals, cols, numbered, st[0], st[1], areaW, gap, ovr.TakeawayEmphasis, bottomPt, 0)
			if lay.natural() <= areaH {
				return lay, true
			}
			if lay.writtenNatural() <= areaH {
				for i, w := range lay.writtenPt {
					lay.rowPt[i] = math.Ceil(w)
				}
				return lay, true
			}
		}
	}
	return execSummaryLayout{}, false
}

// execSummaryFeaturedFit is the summary at one of the featured lead sizes,
// the row padding giving way before the type does.
func execSummaryFeaturedFit(ctx ExpandContext, vals *ExecSummaryValues, cols []float64, numbered bool, areaW, areaH float64, emphasis string, bottomPt float64) (execSummaryLayout, bool) {
	for _, st := range execSummaryFeatured(ctx, len(vals.Points)) {
		for _, padPt := range append([]float64{0}, rowPadStepsPt[:2]...) {
			gap := ctx.Gap(execSummaryRowGapPt)
			if padPt > 0 {
				gap = ctx.Gap(execSummaryMinGapPt)
			}
			l := measureExecSummary(ctx, vals, cols, numbered, st[0], st[1], areaW, gap, emphasis, bottomPt, padPt)
			if l.natural() <= areaH && l.writtenNatural() <= areaH {
				return l, true
			}
		}
	}
	return execSummaryGrown(ctx, vals, cols, numbered, areaW, areaH, emphasis, bottomPt)
}

// execSummaryTightened is the summary whose rows fit by the writer's own
// measure. The sizing estimate is conservative: when no step fits by it, rows
// sized to their written fit store every run unshrunk, where rows the grid
// squeezes to share the area would not. Then the padding inside the rows gives
// way, largest type first at each padding step: five points and a bottom line
// on a short content area are set tighter, not refused
// (go-slide-creator-vg73u).
func execSummaryTightened(ctx ExpandContext, vals *ExecSummaryValues, cols []float64, numbered bool, steps [][2]float64, areaW, areaH float64, emphasis string, bottomPt float64) (execSummaryLayout, bool) {
	for _, padPt := range append([]float64{0}, rowPadStepsPt...) {
		for _, st := range steps {
			l := measureExecSummary(ctx, vals, cols, numbered, st[0], st[1], areaW, ctx.Gap(execSummaryMinGapPt), emphasis, bottomPt, padPt)
			if l.writtenNatural() <= areaH {
				for i, w := range l.writtenPt {
					l.rowPt[i] = math.Ceil(w)
				}
				return l, true
			}
		}
	}
	return execSummaryLayout{}, false
}

// execSummaryGrown is the summary set at one of the template's larger type
// steps (execSummaryGrowSteps), when it fits the area at the default row gap
// or, with the air giving way before the type does, at the minimum gap and
// tighter rows.
func execSummaryGrown(ctx ExpandContext, vals *ExecSummaryValues, cols []float64, numbered bool, areaW, areaH float64, emphasis string, bottomPt float64) (execSummaryLayout, bool) {
	for _, st := range execSummaryGrowSteps(ctx) {
		lay := measureExecSummary(ctx, vals, cols, numbered, st[0], st[1], areaW, ctx.Gap(execSummaryRowGapPt), emphasis, bottomPt, 0)
		if lay.natural() <= areaH && lay.writtenNatural() <= areaH {
			return lay, true
		}
	}
	// The air gives way before the type does, here as below: a summary
	// that fits a grow step once the rows sit closer keeps the larger
	// type (four two-line points at 14pt under a 20pt template body is a
	// summary read from the back of the room, go-slide-creator-jbugk).
	for _, padPt := range append([]float64{0}, rowPadStepsPt[:2]...) {
		for _, st := range execSummaryGrowSteps(ctx) {
			l := measureExecSummary(ctx, vals, cols, numbered, st[0], st[1], areaW, ctx.Gap(execSummaryMinGapPt), emphasis, bottomPt, padPt)
			if l.writtenNatural() <= areaH && execSummaryLeadsOneLine(ctx, vals, cols, numbered, st[0], areaW) {
				for i, w := range l.writtenPt {
					l.rowPt[i] = math.Ceil(w)
				}
				return l, true
			}
		}
	}
	return execSummaryLayout{}, false
}

// execSummaryLeastHeightPt is the height the summary needs at its smallest
// type and tightest rows: what a refusal reports.
func execSummaryLeastHeightPt(ctx ExpandContext, vals *ExecSummaryValues, ovr *ExecSummaryOverrides, cols []float64) float64 {
	areaW, _ := sizingAreaPt(ctx)
	st := execSummarySteps[len(execSummarySteps)-2]
	if ovr.HeaderSize > 0 || ovr.BodySize > 0 {
		st = [2]float64{ResolveSize(ovr.HeaderSize, st[0]), ResolveSize(ovr.BodySize, st[1])}
	}
	numbered := ovr.Numbered == nil || *ovr.Numbered
	return measureExecSummary(ctx, vals, cols, numbered, st[0], st[1], areaW, ctx.Gap(execSummaryMinGapPt), ovr.TakeawayEmphasis, TakeawaySizePt, rowPadStepsPt[len(rowPadStepsPt)-1]).writtenNatural()
}

// execSummaryHasSupport reports whether any point carries a supporting
// sentence. Without one there is no support column: plain-string points used to
// sit in the lead column beside an empty support column, wrapping short
// conclusions next to half a slide of white space (go-slide-creator-n7q73).
func execSummaryHasSupport(vals *ExecSummaryValues) bool {
	for _, p := range vals.Points {
		if strings.TrimSpace(p.Support) != "" {
			return true
		}
	}
	return false
}

// execSummaryColumns is the column split in percent: the optional number
// column, the bold lead column, and the support column when any point has one.
// The lead column takes 45% of the width: the conclusions are the message, and
// at 36% a two-clause lead wraps while a one-line support sits in white
// space (go-slide-creator-n7q73).
func execSummaryColumns(numbered, support bool) []float64 {
	return execSummaryColumnsAt(numbered, support, execSummaryLeadColPct)
}

// execSummaryLeadColNarrowPct are the narrower lead columns tried, narrowest
// first: the column is sized to the longest lead, not fixed wide, so a short
// lead is not followed by a gutter before its support
// (go-slide-creator-8n3ai, go-slide-creator-hlzxw).
var execSummaryLeadColNarrowPct = []float64{26, 29, 32, 36, 40}

// execSummaryColumnsFor is the column split for these points: the narrowest
// lead column that keeps every lead on as many lines as it takes at 45%.
func execSummaryColumnsFor(ctx ExpandContext, vals *ExecSummaryValues, numbered, support bool) []float64 {
	if !support || execSummaryStacked(vals) {
		return execSummaryColumns(numbered, support)
	}
	areaW, _ := sizingAreaPt(ctx)
	usable := areaW - ctx.Gap(execSummaryColGapPt)*2
	if !numbered {
		usable = areaW - ctx.Gap(execSummaryColGapPt)
	}
	// Measured at every lead size the summary can take, so a narrower column
	// never wraps a lead onto more lines than the 45% column would at that size.
	sizes := []float64{scaleLeadPt}
	if len(execSummaryFeatured(ctx, len(vals.Points))) > 0 {
		sizes = append(sizes, 22.0)
	}
	lines := func(pct, leadPt float64) int {
		most := 0
		for _, p := range vals.Points {
			most = max(most, paragraphLines(ctx, sizedPara{text: p.Lead, sizePt: leadPt, bold: true}, usable*pct/100))
		}
		return most
	}
	holds := func(pct float64) bool {
		for _, pt := range sizes {
			if lines(pct, pt) > lines(execSummaryLeadColPct, pt) {
				return false
			}
		}
		return true
	}
	for _, pct := range execSummaryLeadColNarrowPct {
		if holds(pct) {
			return execSummaryColumnsAt(numbered, support, pct)
		}
	}
	return execSummaryColumns(numbered, support)
}

func execSummaryColumnsAt(numbered, support bool, leadPct float64) []float64 {
	var cols []float64
	rest := 100.0
	if numbered {
		cols = append(cols, execSummaryNumColPct)
		rest -= execSummaryNumColPct
	}
	if !support {
		return append(cols, rest)
	}
	return append(cols, leadPct, rest-leadPct)
}

// execSummaryTakeaway is the bottom line as a takeaway band spec.
//
// The band never outweighs the leads above it: its size is at most the lead's
// and, when the lead is no larger than the 18pt lead step, its weight is
// regular where the leads are bold (go-slide-creator-hlzxw).
func execSummaryTakeaway(bottomLine, accent, emphasis string, size, leadSize float64) TakeawaySpec {
	size = math.Min(size, leadSize)
	if emphasis == "" {
		// A band, not a hairline: the 5% tint behind the ask.
		emphasis = TakeawayEmphasisSubtle
	}
	return TakeawaySpec{Text: pptx.ConvertMarkdownEmphasis(bottomLine), Accent: accent, Emphasis: emphasis, SizePt: size, Regular: leadSize <= scaleLeadPt}
}

// execSummaryTextCell builds one unfilled row cell: paragraphs, a top
// anchor, and a baseline nudge in points that puts the first baseline where
// the row wants it. The nudge is ADDED to the uniform top margin — a pattern
// may push text further from an edge to align baselines, never closer. padPt,
// when set, is the row's top / bottom text margin (rowPadStepsPt): a summary
// too tall for its content area tightens every cell of every row together.
func execSummaryTextCell(paras []textPara, nudge, padPt float64) *jsonschema.GridCellInput {
	insetTop, insetBottom := 0.0, 0.0
	if nudge > 0 {
		insetTop = defaultShapeInsetTBPt + nudge
	}
	if top, bottom := rowPadInsets(padPt, nudge); top != nil {
		insetTop, insetBottom = *top, *bottom
	}
	textJSON := textBox{Paragraphs: paras, Align: "l", VerticalAlign: "t", InsetTop: optPt(insetTop), InsetBottom: optPt(insetBottom)}.json()
	return &jsonschema.GridCellInput{
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "rect",
			// The pattern measured one type step for every row. The deck's
			// type-scale growth sizes each cell on its own spare height, so a
			// taller row's support grew a step while its neighbours stayed put
			// and the rows rendered at mixed sizes (go-slide-creator-a47pk).
			TypeScale: "compact",
			Fill:      noFill,
			Text:      textJSON,
		},
	}
}

// execSummaryLeadInk is the lead's colour: dk2 unless dk1 reads darker on the
// ground, so a bold lead is never paler than the support under it.
func execSummaryLeadInk(ctx ExpandContext) string {
	lead := inkOnLight(ctx, "dk2", 4.5)
	if lead == "dk1" {
		return lead
	}
	r2, ok2 := schemeContrast(ctx, lead)
	r1, ok1 := schemeContrast(ctx, "dk1")
	if ok1 && ok2 && r1 > r2 {
		return "dk1"
	}
	return lead
}

// execSummaryNumberCell, execSummaryLeadCell and execSummarySupportCell are
// the row cells, shared by measureExecSummary and Expand so a row is sized on
// exactly the text it is written with. tallest is the row's largest size,
// which sets the baseline every cell is nudged to.
func execSummaryNumberCell(marker string, size float64, ink string, padPt float64) *jsonschema.GridCellInput {
	return execSummaryTextCell([]textPara{
		{Content: marker, Size: size, Bold: true, Color: ink, Align: "l"},
	}, 0, padPt)
}

func execSummaryLeadCell(lead string, size, tallest float64, ink string, padPt float64) *jsonschema.GridCellInput {
	return execSummaryTextCell([]textPara{
		{Content: pptx.ConvertMarkdownEmphasis(lead), Size: size, Bold: true, Color: ink, Align: "l", Figure: execSummaryLeadFigure(size)},
	}, baselineInsetPt(tallest, size), padPt)
}

// execSummaryLeadCellFor is the lead cell: the lead alone, or with its support
// stacked under it (execSummaryStacked).
func execSummaryLeadCellFor(p ExecSummaryPoint, stacked bool, leadSize, supportSize, tallest float64, ink string, padPt float64) *jsonschema.GridCellInput {
	if !stacked {
		return execSummaryLeadCell(p.Lead, leadSize, tallest, ink, padPt)
	}
	return execSummaryTextCell([]textPara{
		{Content: pptx.ConvertMarkdownEmphasis(p.Lead), Size: leadSize, Bold: true, Color: ink, Align: "l", SpaceAfter: execSummaryStackGapPt, Figure: execSummaryLeadFigure(leadSize)},
		{Content: pptx.ConvertMarkdownEmphasis(p.Support), Size: supportSize, Color: "dk1", Align: "l", Figure: execSummarySupportFigure(supportSize)},
	}, baselineInsetPt(tallest, leadSize), padPt)
}

func execSummarySupportCell(support string, size, tallest, padPt float64) *jsonschema.GridCellInput {
	return execSummaryTextCell([]textPara{
		{Content: pptx.ConvertMarkdownEmphasis(support), Size: size, Color: "dk1", Align: "l", Figure: execSummarySupportFigure(size)},
	}, baselineInsetPt(tallest, size), padPt)
}

// execSummaryAscentRatio approximates a font's ascent as a fraction of its
// point size. It only has to be consistent across the cells of one row: the
// inset it produces is the DIFFERENCE between two ascents, so a systematic
// error cancels.
const execSummaryAscentRatio = 0.8

// baselineInsetPt returns how far a cell of size pt must be nudged down to put
// its first baseline on the baseline of the row's tallest text.
func baselineInsetPt(tallest, pt float64) float64 {
	if d := (tallest - pt) * execSummaryAscentRatio; d > 0 {
		return d
	}
	return 0
}

// execSummaryLayout is the measured natural geometry at one type scale.
type execSummaryLayout struct {
	leadSize, supportSize, numSize float64
	bottomSize                     float64   // bottom-line size
	rowPt                          []float64 // natural height per point row
	writtenPt                      []float64 // the writer's own unshrunk height per point row
	bottomPt                       float64   // bottom-line takeaway row height (0 = none)
	rowGapPt                       float64   // gap between grid rows
	padPt                          float64   // top / bottom text margin of the point rows; 0 = the uniform margin
}

func (l execSummaryLayout) rules() int { return len(l.rowPt) - 1 }

func (l execSummaryLayout) rowCount() int {
	c := len(l.rowPt) + l.rules()
	if l.bottomPt > 0 {
		c++
	}
	return c
}

func (l execSummaryLayout) gapsPt() float64 {
	return l.rowGapPt * float64(l.rowCount()-1)
}

// fixedPt is everything that is not a point row: rules, bottom bar, gaps.
func (l execSummaryLayout) fixedPt() float64 {
	return float64(l.rules())*execSummaryRulePt + l.bottomPt + l.gapsPt()
}

func (l execSummaryLayout) natural() float64 {
	t := l.fixedPt()
	for _, h := range l.rowPt {
		t += h
	}
	return t
}

// writtenNatural is the height the rows need by the writer's own measure
// alone: past it, the grid squeezes rows until text is stored shrunk.
func (l execSummaryLayout) writtenNatural() float64 {
	t := l.fixedPt()
	for _, h := range l.writtenPt {
		t += h
	}
	return t
}

// measureExecSummary measures every row at the given lead / support sizes.
func measureExecSummary(ctx ExpandContext, vals *ExecSummaryValues, cols []float64, numbered bool, leadSize, supportSize, areaW, rowGapPt float64, emphasis string, bottomSize, padPt float64) execSummaryLayout {
	trim := rowPadTrimPt(padPt)
	usableW := areaW - ctx.Gap(execSummaryColGapPt)*float64(len(cols)-1)
	colW := func(i int) float64 { return usableW * cols[i] / 100 }
	leadCol := 0
	if numbered {
		leadCol = 1
	}
	// supportCol is -1 for a leads-only summary: the lead spans the width.
	supportCol := leadCol + 1
	if supportCol >= len(cols) {
		supportCol = -1
	}
	stacked := execSummaryStacked(vals)
	lay := execSummaryLayout{
		leadSize:    leadSize,
		bottomSize:  bottomSize,
		supportSize: supportSize,
		numSize:     execSummaryMarkerSize(leadSize),
		rowPt:       make([]float64, len(vals.Points)),
		rowGapPt:    rowGapPt,
		writtenPt:   make([]float64, len(vals.Points)),
		padPt:       padPt,
	}
	tallest := leadSize
	if numbered {
		tallest = lay.numSize
	}
	for i, p := range vals.Points {
		// A baseline nudge adds to the cell's top margin (execSummaryTextCell).
		leadParas := []sizedPara{{text: p.Lead, sizePt: leadSize, bold: true}}
		if stacked {
			leadParas[0].spaceAfterPt = execSummaryStackGapPt
			leadParas = append(leadParas, sizedPara{text: p.Support, sizePt: supportSize})
		}
		h := sizedBlockHeightPt(ctx, leadParas, colW(leadCol)) + baselineInsetPt(tallest, leadSize) - trim
		// The row is never below what the writer needs to store each cell
		// unshrunk at its real column width, baseline nudge included
		// (go-slide-creator-k3eb3).
		written := writtenFitHeightPt(ctx.themeFonts(), execSummaryLeadCellFor(p, stacked, leadSize, supportSize, tallest, "dk2", padPt).Shape.Text, colW(leadCol), 0)
		if supportCol >= 0 {
			h = math.Max(h, sizedBlockHeightPt(ctx, []sizedPara{{text: p.Support, sizePt: supportSize}}, colW(supportCol))+baselineInsetPt(tallest, supportSize)-trim)
			written = math.Max(written, writtenFitHeightPt(ctx.themeFonts(), execSummarySupportCell(p.Support, supportSize, tallest, padPt).Shape.Text, colW(supportCol), 0))
		}
		if numbered {
			h = math.Max(h, lay.numSize*contentLineHeight+2*defaultShapeInsetTBPt-trim)
			written = math.Max(written, writtenFitHeightPt(ctx.themeFonts(), execSummaryNumberCell(strconv.Itoa(i+1), lay.numSize, "dk1", padPt).Shape.Text, colW(0), 0))
		}
		lay.writtenPt[i] = written
		lay.rowPt[i] = math.Ceil(math.Max(h, written))
	}
	if strings.TrimSpace(vals.BottomLine) != "" {
		lay.bottomPt = TakeawayRowHeightPt(ctx, execSummaryTakeaway(vals.BottomLine, "", emphasis, bottomSize, leadSize), areaW, rowGapPt)
	}
	return lay
}

// execSummaryLeadsOneLine reports whether every lead sets on one line at size
// in its column. The tightened grow steps only take a larger lead that does
// not wrap: a wrapped bold lead can leave a one-word last line.
func execSummaryLeadsOneLine(ctx ExpandContext, vals *ExecSummaryValues, cols []float64, numbered bool, size, areaW float64) bool {
	leadCol := 0
	if numbered {
		leadCol = 1
	}
	w := (areaW - ctx.Gap(execSummaryColGapPt)*float64(len(cols)-1)) * cols[leadCol] / 100
	for _, p := range vals.Points {
		if sizedBlockHeightPt(ctx, []sizedPara{{text: p.Lead, sizePt: size, bold: true}}, w) > size*contentLineHeight*1.5+2*defaultShapeInsetTBPt {
			return false
		}
	}
	return true
}
