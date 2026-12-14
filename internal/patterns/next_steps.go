package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/tokens"
)

// ---------------------------------------------------------------------------
// next-steps pattern — the closing slide a consulting deck ends on: numbered
// action rows (action · owner · date) and a "Decisions requested" band.
// ---------------------------------------------------------------------------
//
// Layout (go-slide-creator-7lzdh, design review C6):
//
//        Action                                   Owner        Date
//   ─────────────────────────────────────────────────────────────────
//   01   Confirm the pilot scope with the COO     J. Smith     15 Oct
//   ─────────────────────────────────────────────────────────────────
//   02   Stand up the data workstream             A. Lee       Nov
//
//   ▌ Decisions requested
//   ▌ • Approve the €2.4M phase-1 budget
//
// A partner replaces "Thank you" with this. The rows share the agenda's rule
// language (serif accent numerals, 0.5pt rules, no tiles). The decisions band
// is the takeaway treatment: a left accent rule, bold text, no outline and no
// tinted fill. The rule stands flush on the table's left edge — the edge the
// row rules start on — and the band text starts TakeawayTextInsetPt to its
// right (go-slide-creator-le9d0). Owner and date columns are dropped when no
// action carries one.

func init() {
	Default().Register(&nextSteps{})
}

type nextSteps struct{}

// Pattern budgets.
const (
	nextStepsMinActions    = 2
	nextStepsMaxActions    = 6
	nextStepsMaxDecisions  = 5
	nextStepsActionMax     = 90
	nextStepsOwnerMax      = 40
	nextStepsDateMax       = 20
	nextStepsDecisionMax   = 200
	nextStepsDetailMax     = 160
	nextStepsLeadDecisions = "decisions"
	nextStepsActionsLabel  = "Next actions"
	nextStepsLabelMax      = 40
	nextStepsDefaultLabel  = "Decisions requested"
	nextStepsRulePt        = 0.5
	nextStepsRowGapPt      = 2.0
	nextStepsBandGapPt     = 14.0
	nextStepsMinBandGapPt  = 6.0
	nextStepsBandPadPt     = 4.0 // extra top / bottom air inside the filled band
	nextStepsBandBarPt     = TakeawayBarPt
	nextStepsOwnerPct      = 22.0
	nextStepsDatePct       = 15.0
	nextStepsOwnerMaxPct   = 30.0
	nextStepsDateMaxPct    = 20.0
	nextStepsMinFillFrac   = 0.55
	nextStepsHeaderAlpha   = 60.0
	nextStepsNumberFont    = "+mj-lt"
	nextStepsHeaderSizePt  = tokens.TypeScaleBodyPt
	nextStepsBandLabelSize = sizeLabelPt
)

// nextStepsScales steps numeral / action / meta sizes down only when the
// rows do not fit the content area: 18 / 14 / 14pt, then 18 / 14 / 12pt, then
// 14 / 12 / 12pt. The last step sets the actions and decisions at the 12pt
// floor: the pattern picks a readable size itself rather than handing the
// writer rows it can only fit by autofit shrink (go-slide-creator-k3eb3).
// The padding inside the rows gives way before the type does (layoutNextSteps).
//
// Every size is a scale step (go-slide-creator-vmdfm).
var nextStepsScales = [][3]float64{{scaleLeadPt, scaleSubheadPt, scaleSubheadPt}, {scaleLeadPt, scaleSubheadPt, scaleBodyPt}, {scaleSubheadPt, scaleBodyPt, scaleBodyPt}}

func (n *nextSteps) Name() string { return "next-steps" }
func (n *nextSteps) Description() string {
	return "Closing next-steps slide: 2-6 numbered action rows (action / owner / date) separated by rules, plus an optional 'Decisions requested' band with a left accent rule"
}
func (n *nextSteps) UseWhen() string {
	return "The deck's closing slide: what happens next, who owns each action and by when, and the decisions the audience is asked to take; use it instead of a 'Thank you' closer"
}
func (n *nextSteps) NotWhen() string {
	return "The steps are a process to explain rather than actions to assign (use numbered-step-strip or process-flow), the plan is a dated multi-phase schedule (use phase-roadmap), or the slide weighs options rather than assigning actions (use table-highlight / the decision kind)"
}
func (n *nextSteps) Version() int      { return 1 }
func (n *nextSteps) CellsHint() string { return "2-6 (actions) + 0-3 decisions" }
func (n *nextSteps) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:      "narrative",
		NarrativeRole: []string{"conclude"},
		PairsWith:     []string{"exec-summary", "phase-roadmap", "table-highlight"},
		DensityClass:  "medium",
		AccentWeight:  "subtle",
	}
}

func (n *nextSteps) SupportsInlineMarkdown() bool { return true }

func (n *nextSteps) ExemplarValues() any {
	return &NextStepsValues{
		Actions: []NextStepsAction{
			{Action: "Confirm pilot scope and success metrics with the COO", Owner: "J. Smith", Date: "15 Oct"},
			{Action: "Stand up the data workstream and secure access", Owner: "A. Lee", Date: "31 Oct"},
			{Action: "Present the phase-1 business case to the board", Owner: "CFO office", Date: "Nov board"},
		},
		Decisions: []string{"Approve the €2.4M phase-1 budget", "Nominate an executive sponsor for the pilot"},
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// NextStepsAction is one action row.
type NextStepsAction struct {
	Action string `json:"action"`
	Owner  string `json:"owner,omitempty"`
	Date   string `json:"date,omitempty"`
	// detail is the supporting line of a decision drawn as a row (lead
	// "decisions"); it never comes from the values JSON.
	detail string
	// led marks a decision row: its title is set bold, supporting line or not.
	led bool
}

// NextStepsValues holds the action rows and the decisions requested.
type NextStepsValues struct {
	Actions        []NextStepsAction `json:"actions"`
	Decisions      []string          `json:"decisions,omitempty"`
	DecisionsLabel string            `json:"decisions_label,omitempty"`
	// DecisionDetails is one supporting line per decision, by position; only
	// the decision-led composition draws it.
	DecisionDetails []string `json:"decision_details,omitempty"`
	// decisionLed marks the values nextStepsRoles swapped: the decisions are
	// the rows and the actions the band.
	decisionLed bool
	// decisionHeader is the authored decisions_label: the column header of the
	// decision rows when decision-led.
	decisionHeader string
}

// NextStepsOverrides are the pattern-level knobs.
type NextStepsOverrides struct {
	Accent         string  `json:"accent,omitempty"`
	SemanticAccent string  `json:"semantic_accent,omitempty"`
	ActionSize     float64 `json:"action_size,omitempty"`
	// Lead "decisions" makes the decisions the numbered rows (a title and an
	// optional supporting line each) and the actions, if any, a band beneath
	// (go-slide-creator-v1yc5). Omit for the actions-led slide.
	Lead string `json:"lead,omitempty"`
	// TakeawayEmphasis "band" draws the decisions as a dark neutral band
	// instead of the flush accent rule beside dk1 text ("bar", the default).
	TakeawayEmphasis string `json:"takeaway_emphasis,omitempty"`
}

// barBand reports the bar look of the decisions band: the default.
func (o *NextStepsOverrides) barBand() bool {
	return o == nil || o.TakeawayEmphasis != TakeawayEmphasisBand
}

// decisionLed reports the decision-led composition.
func (o *NextStepsOverrides) decisionLed() bool {
	return o != nil && o.Lead == nextStepsLeadDecisions
}

// nextStepsRoles returns the values the layout draws. Actions-led values are
// returned as they are. Decision-led values swap the roles: each decision
// becomes a numbered row (title, optional supporting line, no owner or date),
// and the actions become the band's bullets under "Next actions".
func nextStepsRoles(vals *NextStepsValues, ovr *NextStepsOverrides) *NextStepsValues {
	if !ovr.decisionLed() {
		return vals
	}
	eff := &NextStepsValues{decisionLed: true, DecisionsLabel: nextStepsActionsLabel, decisionHeader: strings.TrimSpace(vals.DecisionsLabel)}
	for i, d := range nonEmptyStrings(vals.Decisions) {
		row := NextStepsAction{Action: d, led: true}
		if i < len(vals.DecisionDetails) {
			row.detail = strings.TrimSpace(vals.DecisionDetails[i])
		}
		eff.Actions = append(eff.Actions, row)
	}
	for _, a := range vals.Actions {
		line := strings.TrimSpace(a.Action)
		if meta := strings.Join(nonEmptyStrings([]string{a.Owner, a.Date}), ", "); meta != "" {
			line += " — " + meta
		}
		if line != "" {
			eff.Decisions = append(eff.Decisions, line)
		}
	}
	return eff
}

func (n *nextSteps) NewValues() any       { return &NextStepsValues{} }
func (n *nextSteps) NewOverrides() any    { return &NextStepsOverrides{} }
func (n *nextSteps) NewCellOverride() any { return &CellOverride{} }

func (n *nextSteps) Schema() *Schema {
	actionSchema := ObjectSchema(
		map[string]*Schema{
			"action": StringSchema(nextStepsActionMax).WithDescription("What will be done, as an imperative (≤90 chars): \"Confirm pilot scope with the COO\""),
			"owner":  StringSchema(nextStepsOwnerMax).WithDescription("Who owns it (≤40 chars); the owner column is dropped when no action has one"),
			"date":   StringSchema(nextStepsDateMax).WithDescription("When it is due (≤20 chars): \"15 Oct\", \"Q1 2027\"; the date column is dropped when no action has one"),
		},
		[]string{"action"},
	).WithAdditionalProperties(false)

	valuesSchema := ObjectSchema(
		map[string]*Schema{
			"actions":          ArraySchema(actionSchema, 0, nextStepsMaxActions).WithDescription("2-6 actions, in the order they happen (0-6 with overrides.lead decisions)"),
			"decisions":        ArraySchema(StringSchema(nextStepsDecisionMax).WithDescription("One decision the audience is asked to take (≤200 chars)"), 0, nextStepsMaxDecisions).WithDescription("0-5 decisions requested, rendered in a band under the actions with a left accent rule (no outline, no fill); with overrides.lead decisions they are the numbered rows"),
			"decision_details": ArraySchema(StringSchema(nextStepsDetailMax).WithDescription("Supporting line of the decision at the same index (≤160 chars)"), 0, nextStepsMaxDecisions).WithDescription("Only drawn with overrides.lead decisions"),
			"decisions_label":  StringSchema(nextStepsLabelMax).WithDescription("Band label (default \"Decisions requested\"); decision-led: header of the decision rows"),
		},
		[]string{"actions"},
	).WithAdditionalProperties(false)

	overridesSchema := ObjectSchema(
		map[string]*Schema{
			"accent":            StringSchema(0).WithDescription("Accent scheme color for the numerals and the band rule (default accent1)").WithDefault("accent1"),
			"semantic_accent":   semanticAccentSchema(),
			"lead":              EnumSchema("actions", nextStepsLeadDecisions).WithDescription("decisions: the requested decisions are the numbered rows (title and supporting line, no owner or date) and the actions a band beneath; omit for the actions-led slide"),
			"action_size":       NumberSchema(12, 24).WithDescription("Action and decision text size in points, held instead of the default ladder (default 14, stepping to 12 only when the list does not fit even with tightened rows); with action_size set, owner and date are 2pt smaller, never under 12"),
			"takeaway_emphasis": EnumSchema(TakeawayEmphasisBar, TakeawayEmphasisBand).WithDescription("Decisions band style: omit for the default, which bar names (flush 3pt accent rule beside dk1 text, no fill); band is a dark neutral band"),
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
	}).WithDescription("Next steps: 2-6 numbered action rows (action / owner / date) separated by rules, plus an optional 'Decisions requested' band")
}

func (n *nextSteps) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(n, overrides, n.validate(values, overrides, cellOverrides))
}

func (n *nextSteps) validate(values, overrides any, cellOverrides map[int]any) error {
	vals, err := valuesAs[NextStepsValues]("next-steps", values)
	if err != nil {
		return err
	}
	const name = "next-steps"
	var errs []error
	if overrides != nil {
		ovr, ok := overrides.(*NextStepsOverrides)
		if !ok {
			errs = append(errs, errWrongType[NextStepsOverrides]("next-steps", "overrides", overrides))
		} else {
			checkNonZeroRange(&errs, name, "overrides.action_size", ovr.ActionSize, 12, 24)
			if l := ovr.Lead; l != "" && l != "actions" && l != nextStepsLeadDecisions {
				errs = append(errs, &ValidationError{
					Pattern: name, Path: "overrides.lead", Code: "invalid_enum",
					Message: fmt.Sprintf("%s: overrides.lead must be actions or decisions (omit for actions); got %q", name, l),
				})
			}
			if e := ovr.TakeawayEmphasis; e != TakeawayEmphasisNone && e != TakeawayEmphasisBar && e != TakeawayEmphasisBand {
				errs = append(errs, &ValidationError{
					Pattern: name, Path: "overrides.takeaway_emphasis", Code: "invalid_enum",
					Message: fmt.Sprintf("%s: overrides.takeaway_emphasis must be bar or band (omit for the default bar); got %q", name, e),
				})
			}
		}
	}
	led := false
	rowCount := len(vals.Actions)
	if o, ok := overrides.(*NextStepsOverrides); ok {
		led = o.decisionLed()
	}
	if led {
		rowCount = len(nonEmptyStrings(vals.Decisions))
	}
	minActions := nextStepsMinActions
	if led {
		// Decision-led: the decisions are the rows, the actions are optional.
		minActions = 0
		checkMinItems(&errs, name, "decisions", 1, len(nonEmptyStrings(vals.Decisions)), "(hint: overrides.lead decisions draws the decisions as the rows)")
	}
	checkItemRange(&errs, name, "actions", len(vals.Actions), minActions, nextStepsMaxActions, "(hint: a single action belongs in the takeaway of the previous slide)", "(hint: keep the six that need an owner now; move the rest to an appendix roadmap)")
	for i, a := range vals.Actions {
		checkTextFields(&errs, name, "actions", i, []textField{
			{"action", a.Action, nextStepsActionMax, true},
			{"owner", a.Owner, nextStepsOwnerMax, false},
			{"date", a.Date, nextStepsDateMax, false},
		})
	}
	checkMaxItems(&errs, name, "decisions", nextStepsMaxDecisions, len(vals.Decisions), "(hint: ask for the decisions that block the first action)")
	for i, d := range vals.Decisions {
		path := fmt.Sprintf("decisions[%d]", i)
		checkText(&errs, name, path, d, nextStepsDecisionMax, textRequiredTrimmed)
	}
	checkText(&errs, name, "decisions_label", vals.DecisionsLabel, nextStepsLabelMax, textOptional)
	checkMaxItems(&errs, name, "decision_details", nextStepsMaxDecisions, len(vals.DecisionDetails), "")
	for i, d := range vals.DecisionDetails {
		checkText(&errs, name, fmt.Sprintf("decision_details[%d]", i), d, nextStepsDetailMax, textOptional)
	}
	if coErr := validateCellOverrideKeys(name, cellOverrides, rowCount, "(index = action)"); coErr != nil {
		errs = append(errs, coErr)
	}
	return errors.Join(errs...)
}

// nextStepsGrowScale is the step above the ladder: 18pt actions under a 28pt
// numeral. A list takes it (go-slide-creator-byh7s) when the rows then fit the
// area and the deck's type scale allows growth (compact keeps the ladder);
// the owner and date column take the action's 18pt step as well.
func nextStepsGrowScale(ctx ExpandContext) [3]float64 {
	// The owner and date take the action's step: they are set at the action's
	// size on the ladder below, so a growing scale grows them with it, and one
	// column of 14pt beside 18pt actions read as a different role
	// (go-slide-creator-jbugk).
	return [3]float64{scaleDisplayPt, scaleLeadPt, scaleLeadPt}
}

// nextStepsLayout is the measured geometry at one type scale.
type nextStepsLayout struct {
	cols                                    []float64
	hasOwner, hasDate                       bool
	numberSize, actionSize, metaSize        float64
	headerPt                                float64
	rowPt                                   []float64
	bandPt                                  float64 // 0 = no decisions band
	bandGapPt                               float64 // space above the band
	rowGapPt                                float64 // nextStepsRowGapPt on the template grid
	padPt                                   float64 // top / bottom text margin of every cell; 0 = the uniform margin
	decisionSize                            float64
	numberCol, actionCol, ownerCol, dateCol int
	// barPct is the width of the leading rule column the decisions band's
	// accent rule fills; the numeral cells span it. It is 0 without a band
	// and under overrides.takeaway_emphasis "band", which is one filled shape
	// (go-slide-creator-3a1rm).
	barPct float64
}

func (l nextStepsLayout) natural() float64 {
	n := len(l.rowPt)
	h := l.headerPt + float64(n)*nextStepsRulePt
	rows := 1 + 2*n
	for _, r := range l.rowPt {
		h += r
	}
	if l.bandPt > 0 {
		h += l.bandGapPt + l.bandPt
		rows += 2
	}
	return h + float64(rows-1)*l.rowGapPt
}

// nextStepsMetaHoldsLine reports whether every owner and date sets on one line
// in its column at the layout's meta size: the grown step is not taken for a
// label that would wrap in a column sized for the ladder's smaller type.
func nextStepsMetaHoldsLine(ctx ExpandContext, vals *NextStepsValues, lay nextStepsLayout) bool {
	areaW, _ := sizingAreaPt(ctx)
	for _, a := range vals.Actions {
		if lay.hasOwner && !labelHoldsLine(ctx.themeFonts(), nextStepsOwnerCell(a.Owner, lay.metaSize, 0).Shape.Text, areaW*lay.cols[lay.ownerCol]/100) {
			return false
		}
		if lay.hasDate && !labelHoldsLine(ctx.themeFonts(), nextStepsDateCell(a.Date, lay.metaSize, 0).Shape.Text, areaW*lay.cols[lay.dateCol]/100) {
			return false
		}
	}
	return true
}

// nextStepsGrown is the list at the deck's grown type step when it fits the
// area and every owner and date still sets on one line. The air gives way
// before the type does: the grown step is retried with the space above the
// decisions band closed up and then with the tightened row margins, as the
// ladder does (go-slide-creator-jbugk).
func nextStepsGrown(ctx ExpandContext, vals *NextStepsValues, ovr *NextStepsOverrides, areaH float64) (nextStepsLayout, bool) {
	gs := nextStepsGrowScale(ctx)
	if grown := measureNextSteps(ctx, vals, gs[0], gs[1], gs[2], 0, ovr.barBand()); grown.natural() <= areaH && nextStepsMetaHoldsLine(ctx, vals, grown) {
		return grown, true
	}
	for _, padPt := range append([]float64{0}, rowPadStepsPt...) {
		grown := measureNextSteps(ctx, vals, gs[0], gs[1], gs[2], padPt, ovr.barBand())
		if grown.bandPt > 0 {
			grown.bandGapPt = ctx.Gap(nextStepsMinBandGapPt)
		}
		if grown.natural() <= areaH && nextStepsMetaHoldsLine(ctx, vals, grown) {
			if padPt > 0 {
				spreadRowSlack(grown.rowPt, grown.natural(), areaH)
			}
			return grown, true
		}
	}
	return nextStepsLayout{}, false
}

func layoutNextSteps(ctx ExpandContext, vals *NextStepsValues, ovr *NextStepsOverrides) nextStepsLayout {
	_, areaH := sizingAreaPt(ctx)
	scales := nextStepsScales
	if ovr.ActionSize > 0 {
		scales = [][3]float64{{scales[0][0], ovr.ActionSize, math.Max(scaleBodyPt, ovr.ActionSize-2)}}
	} else if ctx.growsType() {
		if grown, ok := nextStepsGrown(ctx, vals, ovr, areaH); ok {
			return grown
		}
	}
	fit := func(sc [3]float64, padPt float64) (nextStepsLayout, bool) {
		lay := measureNextSteps(ctx, vals, sc[0], sc[1], sc[2], padPt, ovr.barBand())
		if lay.natural() <= areaH {
			return lay, true
		}
		// Too tall at this step: the space above the band gives way before
		// the type steps down.
		if lay.bandPt > 0 {
			lay.bandGapPt = ctx.Gap(nextStepsMinBandGapPt)
		}
		return lay, lay.natural() <= areaH
	}
	// The padding inside the rows gives way before the type steps down, as a
	// consultant sets a longer table: each type step is tried at the uniform
	// text margin and then at the first tightened margins, and the tightest
	// margin is kept for a list that fits no other way
	// (go-slide-creator-vg73u, -yqlxf). A list that fits at the uniform margin
	// never takes a padding step.
	var over nextStepsLayout
	tight := rowPadStepsPt[len(rowPadStepsPt)-1]
	for i, sc := range scales {
		lay, ok := fit(sc, 0)
		if ok {
			return lay
		}
		// A list that overflows everywhere keeps the larger step: the writer
		// shrinks it either way and a smaller start only ends smaller.
		if i < len(scales)-1 || len(scales) < 3 {
			over = lay
		}
		for _, padPt := range rowPadStepsPt[:len(rowPadStepsPt)-1] {
			if lay, ok := fit(sc, padPt); ok {
				spreadRowSlack(lay.rowPt, lay.natural(), areaH)
				return lay
			}
		}
	}
	for _, sc := range scales {
		if lay, ok := fit(sc, tight); ok {
			spreadRowSlack(lay.rowPt, lay.natural(), areaH)
			return lay
		}
	}
	return over
}

// nextStepsLeastHeightPt is the height the list needs at its smallest type
// and tightest rows: what a refusal reports.
func nextStepsLeastHeightPt(ctx ExpandContext, vals *NextStepsValues, ovr *NextStepsOverrides) float64 {
	sc := nextStepsScales[len(nextStepsScales)-1]
	if ovr.ActionSize > 0 {
		sc = [3]float64{nextStepsScales[0][0], ovr.ActionSize, math.Max(scaleBodyPt, ovr.ActionSize-2)}
	}
	lay := measureNextSteps(ctx, vals, sc[0], sc[1], sc[2], rowPadStepsPt[len(rowPadStepsPt)-1], ovr.barBand())
	if lay.bandPt > 0 {
		lay.bandGapPt = ctx.Gap(nextStepsMinBandGapPt)
	}
	return lay.natural()
}

func measureNextSteps(ctx ExpandContext, vals *NextStepsValues, numberSize, actionSize, metaSize, padPt float64, barBand bool) nextStepsLayout {
	areaW, _ := sizingAreaPt(ctx)
	trim := rowPadTrimPt(padPt)
	lay := nextStepsLayout{padPt: padPt, numberSize: numberSize, actionSize: actionSize, metaSize: metaSize, decisionSize: actionSize, bandGapPt: ctx.Gap(nextStepsBandGapPt), rowGapPt: ctx.Gap(nextStepsRowGapPt),
		ownerCol: -1, dateCol: -1}
	var owners, dates []string
	for _, a := range vals.Actions {
		lay.hasOwner = lay.hasOwner || strings.TrimSpace(a.Owner) != ""
		lay.hasDate = lay.hasDate || strings.TrimSpace(a.Date) != ""
		owners, dates = append(owners, a.Owner), append(dates, a.Date)
	}
	numberPct := math.Min(15, math.Max(5, math.Ceil((numberSize*1.3+2*defaultShapeInsetLRPt)/areaW*100)))
	actionPct := 100 - numberPct
	lay.cols = []float64{numberPct}
	lay.numberCol, lay.actionCol = 0, 1
	// The owner and date columns hold their longest label on one line with
	// room for a renderer's wider face (nextStepsMetaColPct).
	ownerPct, datePct := nextStepsOwnerPct, nextStepsDatePct
	if lay.hasOwner {
		ownerPct = nextStepsMetaColPct(ctx, areaW, nextStepsOwnerPct, nextStepsOwnerMaxPct, owners, func(s string) *jsonschema.GridCellInput { return nextStepsOwnerCell(s, metaSize, padPt) })
		actionPct -= ownerPct
	}
	if lay.hasDate {
		datePct = nextStepsMetaColPct(ctx, areaW, nextStepsDatePct, nextStepsDateMaxPct, dates, func(s string) *jsonschema.GridCellInput { return nextStepsDateCell(s, metaSize, padPt) })
		actionPct -= datePct
	}
	lay.cols = append(lay.cols, actionPct)
	if lay.hasOwner {
		lay.ownerCol = len(lay.cols)
		lay.cols = append(lay.cols, ownerPct)
	}
	if lay.hasDate {
		lay.dateCol = len(lay.cols)
		lay.cols = append(lay.cols, datePct)
	}
	// rowNeed is the written fit of one row cell at its column width, with
	// the second line a renderer's wider face may wrap a one-line label to
	// (labelRowNeedPt).
	rowNeed := func(cell *jsonschema.GridCellInput, widthPt float64) float64 {
		return labelRowNeedPt(ctx.themeFonts(), cell.Shape.Text, widthPt, writtenFitHeightPt(ctx.themeFonts(), cell.Shape.Text, widthPt, 0))
	}

	// Every row is sized to the written fit of the cells it will hold, at
	// their real column widths: the pattern's own metric model alone let the
	// writer store rows shrunk below the floor (go-slide-creator-k3eb3).
	lay.headerPt = math.Ceil(math.Max(nextStepsHeaderSizePt*contentLineHeight+2*defaultShapeInsetTBPt-trim,
		writtenFitHeightPt(ctx.themeFonts(), nextStepsHeaderCell("Action", 100, padPt).Shape.Text, areaW*actionPct/100, 0)))
	numberRow := numberSize*contentLineHeight + 2*defaultShapeInsetTBPt - trim
	for i, a := range vals.Actions {
		h := math.Max(numberRow, writtenFitHeightPt(ctx.themeFonts(), nextStepsNumberCell(i, numberSize, "dk1", padPt).Shape.Text, areaW*numberPct/100, 0))
		h = math.Max(h, sizedBlockHeightPt(ctx, nextStepsActionSized(a, actionSize, metaSize), areaW*actionPct/100)-trim)
		h = math.Max(h, rowNeed(nextStepsActionCell(a, actionSize, metaSize, padPt), areaW*actionPct/100))
		if lay.hasOwner {
			h = math.Max(h, sizedBlockHeightPt(ctx, []sizedPara{{text: a.Owner, sizePt: metaSize}}, areaW*ownerPct/100)-trim)
			h = math.Max(h, rowNeed(nextStepsOwnerCell(a.Owner, metaSize, padPt), areaW*ownerPct/100))
		}
		if lay.hasDate {
			h = math.Max(h, sizedBlockHeightPt(ctx, []sizedPara{{text: a.Date, sizePt: metaSize}}, areaW*datePct/100)-trim)
			h = math.Max(h, rowNeed(nextStepsDateCell(a.Date, metaSize, padPt), areaW*datePct/100))
		}
		lay.rowPt = append(lay.rowPt, math.Ceil(h))
	}
	if decisions := nonEmptyStrings(vals.Decisions); len(decisions) > 0 {
		paras := []sizedPara{{text: nextStepsLabel(vals), sizePt: nextStepsBandLabelSize, bold: true, spaceAfterPt: 4}}
		for _, d := range decisions {
			paras = append(paras, sizedPara{text: d, sizePt: lay.decisionSize, bold: true, spaceAfterPt: 2, bullet: true})
		}
		band := nextStepsBandCell(vals, lay.decisionSize, "lt1", "lt1", padPt)
		if barBand {
			// The default: the band's rule takes a column of its own at the
			// table's left edge and the text has no fill to pad.
			lay.bandPt = math.Ceil(math.Max(sizedBlockHeightPt(ctx, paras, areaW-nextStepsBandBarPt)-trim,
				writtenFitHeightPt(ctx.themeFonts(), band.Shape.Text, areaW-nextStepsBandBarPt, 0)))
			lay.barPct = math.Round(nextStepsBandBarPt/areaW*10000) / 100
			lay.cols[0] = math.Round((lay.cols[0]-lay.barPct)*100) / 100
			lay.cols = append([]float64{lay.barPct}, lay.cols...)
			return lay
		}
		// overrides.takeaway_emphasis "band" (go-slide-creator-3a1rm): one
		// filled shape the width of the table, so it takes no column of its
		// own.
		lay.bandPt = math.Ceil(math.Max(sizedBlockHeightPt(ctx, paras, areaW)-trim,
			writtenFitHeightPt(ctx.themeFonts(), band.Shape.Text, areaW, 0)) + 2*nextStepsBandPadPt)
	}
	return lay
}

// nextStepsMetaColPct is the share of the table an owner or date column
// takes: basePct, widened in whole points up to maxPct until its longest
// label sits on one line with shapegrid.RenderFaceSlack to spare. "Executive
// committee" filled the 22% owner column of a narrow content area to within a
// few points: a renderer whose face runs wider wraps it in a row one line
// tall and shrinks that cell alone (go-slide-creator-bhoo3). cell builds the
// column's cell for a label, so the line is measured as the row is. A label
// too long for maxPct leaves the column at basePct; its row is sized for the
// wrap.
func nextStepsMetaColPct(ctx ExpandContext, areaW, basePct, maxPct float64, labels []string, cell func(string) *jsonschema.GridCellInput) float64 {
	pct := basePct
	for _, label := range labels {
		if strings.TrimSpace(label) == "" || areaW <= 0 {
			continue
		}
		text := cell(label).Shape.Text
		for !labelHoldsLine(ctx.themeFonts(), text, areaW*pct/100) {
			if pct++; pct > maxPct {
				return basePct
			}
		}
	}
	return pct
}

// The row cells below are shared by measureNextSteps and Expand, so a row is
// sized on exactly the text it is written with.

func nextStepsHeaderCell(label string, alpha, padPt float64) *jsonschema.GridCellInput {
	return nextStepsTextCell("b", padPt, textPara{Content: label, Size: nextStepsHeaderSizePt, Bold: true, Color: "dk1", Alpha: alpha})
}

func nextStepsNumberCell(i int, size float64, ink string, padPt float64) *jsonschema.GridCellInput {
	return nextStepsTextCell("ctr", padPt, textPara{Content: fmt.Sprintf("%02d", i+1), Size: size, Color: ink, Font: nextStepsNumberFont})
}

// nextStepsActionCell is the action text, or for a decision row its bold
// title over the supporting line.
func nextStepsActionCell(a NextStepsAction, size, detailSize, padPt float64) *jsonschema.GridCellInput {
	if a.detail == "" {
		return nextStepsTextCell("ctr", padPt, textPara{Content: pptx.ConvertMarkdownEmphasis(a.Action), Size: size, Bold: a.led, Color: "dk1"})
	}
	return nextStepsTextCell("ctr", padPt,
		textPara{Content: pptx.ConvertMarkdownEmphasis(a.Action), Size: size, Bold: true, Color: "dk1", SpaceAfter: 2},
		textPara{Content: pptx.ConvertMarkdownEmphasis(a.detail), Size: detailSize, Color: "dk1"})
}

// nextStepsActionSized is the action cell's paragraphs for the height model.
func nextStepsActionSized(a NextStepsAction, size, detailSize float64) []sizedPara {
	if a.detail == "" {
		return []sizedPara{{text: a.Action, sizePt: size, bold: a.led}}
	}
	return []sizedPara{{text: a.Action, sizePt: size, bold: true, spaceAfterPt: 2}, {text: a.detail, sizePt: detailSize}}
}

func nextStepsOwnerCell(owner string, size, padPt float64) *jsonschema.GridCellInput {
	return nextStepsTextCell("ctr", padPt, textPara{Content: owner, Size: size, Color: "dk1"})
}

func nextStepsDateCell(date string, size, padPt float64) *jsonschema.GridCellInput {
	return nextStepsTextCell("ctr", padPt, textPara{Content: date, Size: size, Bold: true, Color: "dk1"})
}

// nextStepsBandCell is the "Decisions requested" band text: label + bullets.
func nextStepsBandCell(vals *NextStepsValues, size float64, labelInk, ink string, padPt float64) *jsonschema.GridCellInput {
	paras := []textPara{{Content: nextStepsLabel(vals), Size: nextStepsBandLabelSize, Bold: true, Color: labelInk, SpaceAfter: 4}}
	for _, d := range nonEmptyStrings(vals.Decisions) {
		paras = append(paras, textPara{Content: pptx.ConvertMarkdownEmphasis(d), Size: size, Bold: true, Color: ink, SpaceAfter: 2, Bullet: true})
	}
	cell := nextStepsTextCell("ctr", padPt, paras...)
	cell.Shape.Text = withTextInsetSides(cell.Shape.Text, TakeawayTextInsetPt, "inset_left")
	return cell
}

func nextStepsLabel(vals *NextStepsValues) string {
	if l := strings.TrimSpace(vals.DecisionsLabel); l != "" {
		return l
	}
	return nextStepsDefaultLabel
}

func nonEmptyStrings(in []string) []string {
	var out []string
	for _, s := range in {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// nextStepsTextCell is one unfilled row cell. padPt, when set, is its top and
// bottom text margin (rowPadStepsPt); 0 keeps the uniform margin.
func nextStepsTextCell(vAlign string, padPt float64, paras ...textPara) *jsonschema.GridCellInput {
	for i := range paras {
		paras[i].Align = "l"
	}
	top, bottom := rowPadInsets(padPt, 0)
	text := textBox{Paragraphs: paras, Align: "l", VerticalAlign: vAlign, InsetTop: top, InsetBottom: bottom}.json()
	return &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{
		Geometry: "rect",
		Fill:     noFill,
		Line:     noFill,
		Text:     text,
	}}
}

func (n *nextSteps) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	vals, ovr, err := expandTypedNonNil[NextStepsValues, NextStepsOverrides]("next-steps", values, overrides)
	if err != nil {
		return nil, err
	}
	vals = nextStepsRoles(vals, ovr)
	accent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	lay := layoutNextSteps(ctx, vals, ovr)
	nCols := len(lay.cols)
	ruleFill := fillTone{Color: "dk1", Alpha: 30}.fillJSON()
	rule := func() jsonschema.GridRowInput {
		return jsonschema.GridRowInput{
			MinHeight: nextStepsRulePt, MaxHeight: nextStepsRulePt,
			Cells: []*jsonschema.GridCellInput{{
				ColSpan: nCols,
				Shape:   &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: ruleFill, Line: noFill},
			}},
		}
	}

	// Column headers: small, bold, dk1 at 60% — present but quieter than
	// the rows they label.
	headerAlpha := readableDimAlpha(ctx, "dk1", nextStepsHeaderAlpha, 4.5)
	numberInk := accentInkOnLight(ctx, accent, 3.0)
	header := func(label string) *jsonschema.GridCellInput {
		return nextStepsHeaderCell(label, headerAlpha, lay.padPt)
	}
	// With a decisions band the grid opens on the band rule's column; the
	// first cell of every other row spans it.
	lead := 1
	if lay.barPct > 0 {
		lead = 2
	}
	headerLabel := "Action"
	if vals.decisionLed {
		headerLabel = "Decision"
		// decisions_label names the decision rows here; the band beneath
		// is always "Next actions" (go-slide-creator-z6929).
		if vals.decisionHeader != "" {
			headerLabel = vals.decisionHeader
		}
	}
	headerCells := []*jsonschema.GridCellInput{{ColSpan: lead}, header(headerLabel)}
	if lay.hasOwner {
		headerCells = append(headerCells, header("Owner"))
	}
	if lay.hasDate {
		headerCells = append(headerCells, header("Date"))
	}
	rows := []jsonschema.GridRowInput{{MinHeight: lay.headerPt, MaxHeight: lay.headerPt, Cells: headerCells}}
	itemRow := []bool{false}

	for i, a := range vals.Actions {
		rows = append(rows, rule())
		itemRow = append(itemRow, false)
		cells := []*jsonschema.GridCellInput{
			nextStepsNumberCell(i, lay.numberSize, numberInk, lay.padPt),
			nextStepsActionCell(a, lay.actionSize, lay.metaSize, lay.padPt),
		}
		cells[0].ColSpan = lead
		applyCellOverride(cells[1], cellOverrides, i, accent, "left", 4)
		if lay.hasOwner {
			cells = append(cells, nextStepsOwnerCell(a.Owner, lay.metaSize, lay.padPt))
		}
		if lay.hasDate {
			cells = append(cells, nextStepsDateCell(a.Date, lay.metaSize, lay.padPt))
		}
		rows = append(rows, jsonschema.GridRowInput{MinHeight: lay.rowPt[i], MaxHeight: lay.rowPt[i], Cells: cells})
		itemRow = append(itemRow, true)
	}

	if lay.bandPt > 0 {
		rows = append(rows, jsonschema.GridRowInput{
			MinHeight: lay.bandGapPt, MaxHeight: lay.bandGapPt,
			Cells: []*jsonschema.GridCellInput{{ColSpan: nCols}},
		})
		itemRow = append(itemRow, false)
		// The decisions close the slide in the takeaway's language.
		if lay.barPct > 0 {
			// The default: a flush accent rule, the label in the accent ink
			// and the asks in dk1, no fill.
			band := nextStepsBandCell(vals, lay.decisionSize, accentInkOnLight(ctx, accent, 4.5), "dk1", lay.padPt)
			band.ColSpan = nCols - 1
			accentFill, _ := json.Marshal(accent)
			bar := &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: accentFill, Line: noLine}}
			rows = append(rows, jsonschema.GridRowInput{MinHeight: lay.bandPt, MaxHeight: lay.bandPt, Cells: []*jsonschema.GridCellInput{bar, band}})
		} else {
			// "band": the dark structural neutral, the label and the asks
			// in the ink measured against it.
			fill, ink := TakeawayBandTone(ctx)
			band := nextStepsBandCell(vals, lay.decisionSize, ink, ink, lay.padPt)
			band.ColSpan = nCols
			band.Shape.Fill = fill
			band.Shape.Line = noLine
			band.Shape.TypeScale = peerTextTypeScale
			rows = append(rows, jsonschema.GridRowInput{MinHeight: lay.bandPt, MaxHeight: lay.bandPt, Cells: []*jsonschema.GridCellInput{band}})
		}
		itemRow = append(itemRow, false)
	}

	colsJSON, _ := json.Marshal(lay.cols)
	grid := &jsonschema.ShapeGridInput{
		Columns:       json.RawMessage(colsJSON),
		ColGap:        0.1,
		RowGap:        ctx.Gap(nextStepsRowGapPt),
		Rows:          rows,
		VerticalAlign: GridVerticalAlignDefault,
	}
	if _, areaH := sizingAreaPt(ctx); lay.natural() <= areaH {
		elasticCappedRows(grid, nextStepsMinFillFrac, func(i int) bool { return itemRow[i] })
	}
	return grid, nil
}

// PostExpandWarnings reports a slide the rows cannot fit even at the smaller
// type scale.
func (n *nextSteps) PostExpandWarnings(ctx ExpandContext, values, overrides any) []string {
	v := asPtr[NextStepsValues](values)
	if v == nil {
		return nil
	}
	ovr := overridesOrZero[NextStepsOverrides](overrides)
	v = nextStepsRoles(v, ovr)
	if len(v.Actions) == 0 {
		return nil
	}
	lay := layoutNextSteps(ctx, v, ovr)
	_, areaH := sizingAreaPt(ctx)
	if lay.natural() > areaH+1 {
		need := math.Min(lay.natural(), nextStepsLeastHeightPt(ctx, v, ovr))
		return []string{fmt.Sprintf(
			"%s: next-steps needs %.0fpt at the smallest type scale and its tightest rows but the content area holds about %.0fpt — shorten the actions to one line each, drop to the decisions that block the first action, or use fewer actions",
			ErrCodeBodyTooLong, need, areaH)}
	}
	return nil
}
