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
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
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
// is the takeaway treatment: bold text, no bar, no outline and no tinted fill,
// on the table's left edge — the edge the row rules start on
// (go-slide-creator-le9d0, -cpqzp). Owner and date columns are dropped when no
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
	nextStepsOwnerPct      = 22.0
	nextStepsDatePct       = 15.0
	nextStepsOwnerMaxPct   = 30.0
	nextStepsDateMaxPct    = 34.0
	nextStepsMinFillFrac   = 0.72
	nextStepsHeaderAlpha   = 60.0
	// nextStepsOwnerAlpha sets the owner a shade under the action text: a
	// column of its own, so its smaller step is a role of its own too.
	nextStepsOwnerAlpha = 85.0
	nextStepsNumberFont = "+mj-lt"
	// nextStepsNumeralEm is the width allowed for a two-digit index, in ems.
	nextStepsNumeralEm    = 1.5
	nextStepsHeaderSizePt = tokens.TypeScaleSubheadPt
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
	return "Closing next-steps slide: 2-6 numbered action rows (action / owner / date) separated by rules, plus an optional 'Decisions requested' band in bold text"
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
}

// NextStepsValues holds the action rows and the decisions requested.
type NextStepsValues struct {
	Actions   []NextStepsAction `json:"actions"`
	Decisions []string          `json:"decisions,omitempty"`
	// DecisionsLabel names the block of decision cards (default "Decisions
	// requested"); ActionsLabel the header of the action table (default
	// "Action", "Next actions" beside cards). An empty label hides the header
	// (go-slide-creator-8n3ai).
	DecisionsLabel *string `json:"decisions_label,omitempty"`
	ActionsLabel   *string `json:"actions_label,omitempty"`
	// DecisionDetails is one supporting line per decision, by position.
	DecisionDetails []string `json:"decision_details,omitempty"`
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
	// TakeawayEmphasis "band" draws the decision cards as dark neutral bands
	// instead of the 5% tint ("bar", the default).
	TakeawayEmphasis string `json:"takeaway_emphasis,omitempty"`
	// Zones "side" sets decisions and actions in two zones side by side
	// (next_steps_zones.go); omit or "stacked" for one column.
	Zones string `json:"zones,omitempty"`
	// zoneCardMaxPt caps the decision cards' title size in a zone built by
	// expandZones, so the cards stay within a step of the action table beside
	// them; not part of the schema.
	zoneCardMaxPt float64
}

// decisionLed reports the decision-led composition.
func (o *NextStepsOverrides) decisionLed() bool {
	return o != nil && o.Lead == nextStepsLeadDecisions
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
			"decisions_label":  StringSchema(nextStepsLabelMax).WithDescription("Label over the decision cards (default \"Decisions requested\"); an empty string hides it"),
			"actions_label":    StringSchema(nextStepsLabelMax).WithDescription("Header of the action table (default \"Action\", \"Next actions\" beside decision cards); an empty string hides it"),
		},
		[]string{"actions"},
	).WithAdditionalProperties(false)

	overridesSchema := ObjectSchema(
		map[string]*Schema{
			"accent":            StringSchema(0).WithDescription("Accent scheme color for the numerals and the band rule (default accent1)").WithDefault("accent1"),
			"semantic_accent":   semanticAccentSchema(),
			"lead":              EnumSchema("actions", nextStepsLeadDecisions).WithDescription("decisions: the decision cards (title, optional supporting line) come first and the action table follows; omit for the table first"),
			"action_size":       NumberSchema(12, 24).WithDescription("Action and decision text size in points, held instead of the default ladder (decisions default to 18pt or more, actions to 14); with action_size set, owner and date are 2pt smaller, never under 12"),
			"zones":             nextStepsZonesSchema(),
			"takeaway_emphasis": EnumSchema(TakeawayEmphasisBar, TakeawayEmphasisBand).WithDescription("Decision card style: omit for the default, which bar names (5% neutral tint behind dk1 text); band is a dark neutral card"),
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
			if z := ovr.Zones; z != "" && z != nextStepsZonesStack && z != nextStepsZonesSide {
				errs = append(errs, &ValidationError{
					Pattern: name, Path: "overrides.zones", Code: "invalid_enum",
					Message: fmt.Sprintf("%s: overrides.zones must be stacked or side (omit for stacked); got %q", name, z),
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
	if vals.DecisionsLabel != nil {
		checkText(&errs, name, "decisions_label", *vals.DecisionsLabel, nextStepsLabelMax, textOptional)
	}
	if vals.ActionsLabel != nil {
		checkText(&errs, name, "actions_label", *vals.ActionsLabel, nextStepsLabelMax, textOptional)
	}
	checkMaxItems(&errs, name, "decision_details", nextStepsMaxDecisions, len(vals.DecisionDetails), "")
	for i, d := range vals.DecisionDetails {
		checkText(&errs, name, fmt.Sprintf("decision_details[%d]", i), d, nextStepsDetailMax, textOptional)
	}
	if coErr := validateCellOverrideKeys(name, cellOverrides, rowCount, "(index = action)"); coErr != nil {
		errs = append(errs, coErr)
	}
	return errors.Join(errs...)
}

// nextStepsDecision is one requested decision: the statement and, when the
// author wrote one, its supporting line.
type nextStepsDecision struct{ title, detail string }

// nextStepsDecisions returns the decisions the slide draws, in order.
func nextStepsDecisions(vals *NextStepsValues) []nextStepsDecision {
	var out []nextStepsDecision
	for i, d := range vals.Decisions {
		title := strings.TrimSpace(d)
		if title == "" {
			continue
		}
		dec := nextStepsDecision{title: title}
		if i < len(vals.DecisionDetails) {
			dec.detail = strings.TrimSpace(vals.DecisionDetails[i])
		}
		out = append(out, dec)
	}
	return out
}

// nextStepsLabelOf resolves a visible header: nil is the default, an empty
// string hides it (go-slide-creator-8n3ai).
func nextStepsLabelOf(label *string, def string) string {
	if label == nil {
		return def
	}
	return strings.TrimSpace(*label)
}

// nextStepsActionsHeader is the header over the action column: "Action" for a
// table alone, "Next actions" under or over a block of decision cards.
func nextStepsActionsHeader(vals *NextStepsValues, withCards bool) string {
	def := "Action"
	if withCards {
		def = nextStepsActionsLabel
	}
	return nextStepsLabelOf(vals.ActionsLabel, def)
}

// nextStepsScale is one type step of the whole slide: the action table's
// numeral / action / meta sizes and the decision cards' title and detail.
type nextStepsScale struct {
	number, action, meta float64
	card, detail         float64
}

// nextStepsCardSteps are the decision card title sizes, largest first: the
// decisions are what the room is asked to act on, so they are set at 18pt or
// more (go-slide-creator-8n3ai); the last step is the legacy 14pt a list too
// tall for the area falls back to. With no table beside them the cards take
// the larger steps and the area is theirs to fill.
func nextStepsCardSteps(withTable bool) []float64 {
	if withTable {
		return []float64{20, scaleLeadPt, scaleSubheadPt}
	}
	return []float64{scaleDisplayPt, 24, 20, scaleLeadPt, scaleSubheadPt}
}

// nextStepsTableSteps is the action table ladder: numeral / action / meta.
var nextStepsTableSteps = nextStepsScales

// nextStepsCompactSteps is the ladder of a deck that keeps its type compact: no
// step sets the owner and date at the action's size. A column of its own reads
// a step under the actions, so it is one role in both scales and the grown deck
// (18pt actions over 14pt owners) steps up each role together.
var nextStepsCompactSteps = nextStepsScales[1:]

// nextStepsRoomySteps are the table steps tried before the ladder when the
// deck grows type: the actions at 18pt with 14pt owner / date when the area
// has the room (go-slide-creator-8n3ai: a closing list left at 14pt over a
// half-empty slide). Under decision cards they pair with 20pt+ card titles
// only, so the decisions stay the larger type.
var nextStepsRoomySteps = [][3]float64{{scaleLeadPt, scaleLeadPt, scaleSubheadPt}}

// nextStepsLeadFigure reports a card title size between the 18pt and display
// steps, which the render keeps only when the run is marked a figure.
func nextStepsLeadFigure(size float64) bool { return size > scaleLeadPt && size < scaleDisplayPt }

// Card geometry, in points.
const (
	nextStepsCardGapPt  = 6.0
	nextStepsCardPadPt  = 6.0
	nextStepsCardTint   = 5.0
	nextStepsLabelRowPt = 22.0
	// nextStepsCardsFillFrac / nextStepsCardsStretch let decision cards with no
	// table beside them take the area: up to this share of it, each card up to
	// this multiple of its natural height.
	nextStepsCardsFillFrac = 0.88
	nextStepsCardsStretch  = 3.0
)

// nextStepsLayout is the measured geometry at one type scale.
type nextStepsLayout struct {
	cols                                    []float64
	hasOwner, hasDate                       bool
	numberSize, actionSize, metaSize        float64
	cardSize, detailSize                    float64
	headerPt                                float64 // table header row; 0 = none
	rowPt                                   []float64
	cardPt                                  []float64 // one height per decision card
	cardLabelPt                             float64   // label row over the cards; 0 = none
	tableLabel                              string
	blockGapPt                              float64 // air between the two blocks
	rowGapPt                                float64 // nextStepsRowGapPt on the template grid
	padPt                                   float64 // top / bottom text margin of every table cell; 0 = the uniform margin
	cardsFirst                              bool
	numberCol, actionCol, ownerCol, dateCol int
}

func (l nextStepsLayout) tableNatural() float64 {
	if len(l.rowPt) == 0 {
		return 0
	}
	n := len(l.rowPt)
	h := l.headerPt + float64(n)*nextStepsRulePt
	for _, r := range l.rowPt {
		h += r
	}
	rows := 1 + 2*n
	if l.headerPt == 0 {
		rows--
	}
	return h + float64(rows-1)*l.rowGapPt
}

func (l nextStepsLayout) cardsNatural() float64 {
	n := len(l.cardPt)
	if n == 0 {
		return 0
	}
	h := l.cardLabelPt
	rows := n + n - 1
	if l.cardLabelPt > 0 {
		rows++
	}
	for _, c := range l.cardPt {
		h += c
	}
	return h + float64(n-1)*nextStepsCardGapPt + float64(rows-1)*l.rowGapPt
}

func (l nextStepsLayout) natural() float64 {
	t, c := l.tableNatural(), l.cardsNatural()
	if t > 0 && c > 0 {
		return t + c + l.blockGapPt + l.rowGapPt*2
	}
	return t + c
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

// nextStepsDatesHoldLine reports whether every date figure ("Dec 2026") sets on
// one line in its column at the layout's meta size; a longer date ("Q3 2027 to
// Q2 2028") wraps at its spaces and the row is sized for it.
func nextStepsDatesHoldLine(ctx ExpandContext, vals *NextStepsValues, lay nextStepsLayout) bool {
	if !lay.hasDate {
		return true
	}
	areaW, _ := sizingAreaPt(ctx)
	for _, a := range vals.Actions {
		if isFigureLabel(a.Date) && !labelHoldsLine(ctx.themeFonts(), nextStepsDateCell(a.Date, lay.metaSize, 0).Shape.Text, areaW*lay.cols[lay.dateCol]/100) {
			return false
		}
	}
	return true
}

// nextStepsScalesFor lists the scales to try, in order of preference.
func nextStepsScalesFor(ctx ExpandContext, vals *NextStepsValues, ovr *NextStepsOverrides) []nextStepsScale {
	hasTable, hasCards := len(vals.Actions) > 0, len(nextStepsDecisions(vals)) > 0
	if ovr.ActionSize > 0 {
		meta := math.Max(scaleBodyPt, ovr.ActionSize-2)
		return []nextStepsScale{{number: nextStepsScales[0][0], action: ovr.ActionSize, meta: meta, card: ovr.ActionSize, detail: meta}}
	}
	var out []nextStepsScale
	if !hasCards {
		if ctx.growsType() {
			out = append(out, nextStepsScale{scaleDisplayPt, scaleLeadPt, scaleLeadPt, 0, 0})
		}
		ladder := nextStepsTableSteps
		if !ctx.growsType() {
			ladder = nextStepsCompactSteps
		}
		for _, st := range ladder {
			out = append(out, nextStepsScale{st[0], st[1], st[2], 0, 0})
		}
		return out
	}
	cards := nextStepsCardSteps(hasTable)
	if !ctx.growsType() {
		// A compact deck keeps the ladder for the cards too, but never below
		// the 18pt the decisions are set at unless nothing else fits.
		cards = []float64{scaleLeadPt, scaleSubheadPt}
	}
	if !hasTable {
		for _, c := range cards {
			if ovr.zoneCardMaxPt > 0 && c > ovr.zoneCardMaxPt {
				continue
			}
			out = append(out, nextStepsScale{number: c + 8, card: c, detail: scaleSubheadPt})
		}
		return out
	}
	for _, c := range cards {
		table, first := nextStepsTableSteps, 0
		if !ctx.growsType() {
			table = nextStepsCompactSteps
		}
		if ctx.growsType() && c >= 20 {
			table = append(append([][3]float64{}, nextStepsRoomySteps...), table...)
			first = len(nextStepsRoomySteps)
		}
		for ti, st := range table {
			// Sibling blocks stay at related sizes: a decision card is never
			// more than a third larger than the action text beside it.
			if c > st[1]*nextStepsMaxSiblingRatio {
				continue
			}
			ti -= first
			// The larger cards pair with the larger table only; a 14pt card is
			// the last resort and takes the whole ladder.
			if c >= scaleLeadPt && ti > 0 && c > scaleLeadPt {
				continue
			}
			out = append(out, nextStepsScale{st[0], st[1], st[2], c, scaleSubheadPt})
		}
	}
	return out
}

// nextStepsMaxSiblingRatio bounds the decision card type over the action text
// of the table beside it.
const nextStepsMaxSiblingRatio = 1.35

func layoutNextSteps(ctx ExpandContext, vals *NextStepsValues, ovr *NextStepsOverrides) nextStepsLayout {
	_, areaH := sizingAreaPt(ctx)
	scales := nextStepsScalesFor(ctx, vals, ovr)
	pads := append([]float64{0}, rowPadStepsPt...)
	// The air gives way before the type does: each scale is tried at the
	// uniform margin and then at the tightened ones. A date is a figure label
	// that must not break, so the first pass takes only a scale whose dates sit
	// on one line; the second, a scale that merely fits.
	for _, datesOnOneLine := range []bool{true, false} {
		for _, sc := range scales {
			for _, pad := range pads {
				for _, gap := range []float64{ctx.Gap(nextStepsBandGapPt), ctx.Gap(nextStepsMinBandGapPt)} {
					lay := measureNextSteps(ctx, vals, ovr, sc, pad, gap)
					if lay.natural() > areaH {
						continue
					}
					if sc.number >= scaleDisplayPt && !nextStepsMetaHoldsLine(ctx, vals, lay) {
						continue
					}
					if datesOnOneLine && !nextStepsDatesHoldLine(ctx, vals, lay) {
						continue
					}
					if pad > 0 && len(lay.rowPt) > 0 && len(lay.cardPt) == 0 {
						spreadRowSlack(lay.rowPt, lay.natural(), areaH)
					}
					return lay
				}
			}
		}
	}
	return tightestNextSteps(ctx, vals, ovr, scales[len(scales)-1])
}

// tightestNextSteps is the least the list gives way to: the smallest scale at
// the tightest margin, its rows touching at their rules. What does not fit
// here is refused.
func tightestNextSteps(ctx ExpandContext, vals *NextStepsValues, ovr *NextStepsOverrides, sc nextStepsScale) nextStepsLayout {
	lay := measureNextSteps(ctx, vals, ovr, sc, rowPadStepsPt[len(rowPadStepsPt)-1], ctx.Gap(nextStepsMinBandGapPt))
	lay.rowGapPt = 0.1 // 0 would read as the default gap
	return lay
}

// nextStepsLeastHeightPt is the height the list needs at its smallest type
// and tightest rows: what a refusal reports.
func nextStepsLeastHeightPt(ctx ExpandContext, vals *NextStepsValues, ovr *NextStepsOverrides) float64 {
	scales := nextStepsScalesFor(ctx, vals, ovr)
	return tightestNextSteps(ctx, vals, ovr, scales[len(scales)-1]).natural()
}

// nextStepsCardCells builds a decision card's two cells: the numeral and the
// statement (with its supporting line). fill is the card's tint.
func nextStepsCardCells(i int, d nextStepsDecision, sc nextStepsScale, fill json.RawMessage, numInk, textInk, detailInk string) (num, text *jsonschema.GridCellInput) {
	pad := nextStepsCardPadPt
	numText := textBox{
		Paragraphs: []textPara{{Content: strconv.Itoa(i + 1), Size: math.Max(sc.card+8, 22), Bold: true, Color: numInk, Align: "ctr"}},
		Align:      "ctr", VerticalAlign: "ctr", InsetTop: &pad, InsetBottom: &pad,
	}.json()
	num = &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: fill, Line: noFill, Text: numText, TypeScale: "compact"}}
	paras := []textPara{{Content: pptx.ConvertMarkdownEmphasis(d.title), Size: sc.card, Bold: true, Color: textInk, Align: "l", Figure: nextStepsLeadFigure(sc.card)}}
	if d.detail != "" {
		paras[0].SpaceAfter = 3
		paras = append(paras, textPara{Content: pptx.ConvertMarkdownEmphasis(d.detail), Size: sc.detail, Color: detailInk, Align: "l"})
	}
	left := TakeawayTextInsetPt
	body := textBox{Paragraphs: paras, Align: "l", VerticalAlign: "ctr", InsetLeft: &left, InsetTop: &pad, InsetBottom: &pad}.json()
	text = &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: fill, Line: noFill, Text: body, TypeScale: "compact"}}
	return num, text
}

func measureNextSteps(ctx ExpandContext, vals *NextStepsValues, ovr *NextStepsOverrides, sc nextStepsScale, padPt, blockGapPt float64) nextStepsLayout {
	areaW, _ := sizingAreaPt(ctx)
	trim := rowPadTrimPt(padPt)
	decisions := nextStepsDecisions(vals)
	lay := nextStepsLayout{padPt: padPt, numberSize: sc.number, actionSize: sc.action, metaSize: sc.meta, cardSize: sc.card, detailSize: sc.detail,
		blockGapPt: blockGapPt, rowGapPt: ctx.Gap(nextStepsRowGapPt), ownerCol: -1, dateCol: -1, cardsFirst: ovr.decisionLed() && len(decisions) > 0}
	var owners, dates []string
	for _, a := range vals.Actions {
		lay.hasOwner = lay.hasOwner || strings.TrimSpace(a.Owner) != ""
		lay.hasDate = lay.hasDate || strings.TrimSpace(a.Date) != ""
		owners, dates = append(owners, a.Owner), append(dates, a.Date)
	}
	numeral := math.Max(sc.number, math.Max(sc.card+8, 22)*boolFloat(len(decisions) > 0))
	numberPct := nextStepsNumberColPct(ctx, areaW, numeral, len(vals.Actions), sc.number, padPt)
	actionPct := 100 - numberPct
	lay.cols = []float64{numberPct}
	lay.numberCol, lay.actionCol = 0, 1
	ownerPct, datePct := nextStepsOwnerPct, nextStepsDatePct
	if lay.hasOwner {
		ownerPct = nextStepsMetaColPct(ctx, areaW, nextStepsOwnerPct, nextStepsOwnerMaxPct, owners, func(s string) *jsonschema.GridCellInput { return nextStepsOwnerCell(s, sc.meta, padPt) })
		actionPct -= ownerPct
	}
	if lay.hasDate {
		datePct = nextStepsMetaColPct(ctx, areaW, nextStepsDatePct, nextStepsDateMaxPct, figureLabels(dates), func(s string) *jsonschema.GridCellInput { return nextStepsDateCell(s, sc.meta, padPt) })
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
	rowNeed := func(cell *jsonschema.GridCellInput, widthPt float64) float64 {
		return labelRowNeedPt(ctx.themeFonts(), cell.Shape.Text, widthPt, writtenFitHeightPt(ctx.themeFonts(), cell.Shape.Text, widthPt, 0))
	}

	if len(vals.Actions) > 0 {
		lay.tableLabel = nextStepsActionsHeader(vals, len(decisions) > 0)
		if lay.tableLabel != "" || lay.hasOwner || lay.hasDate {
			lay.headerPt = math.Ceil(math.Max(nextStepsHeaderSizePt*contentLineHeight+2*defaultShapeInsetTBPt-trim,
				writtenFitHeightPt(ctx.themeFonts(), nextStepsHeaderCell("Action", 100, padPt).Shape.Text, areaW*actionPct/100, 0)))
		}
		numberRow := sc.number*contentLineHeight + 2*defaultShapeInsetTBPt - trim
		for i, a := range vals.Actions {
			h := math.Max(numberRow, writtenFitHeightPt(ctx.themeFonts(), nextStepsNumberCell(i, sc.number, "dk1", padPt).Shape.Text, areaW*numberPct/100, 0))
			h = math.Max(h, sizedBlockHeightPt(ctx, nextStepsActionSized(a, sc.action, sc.meta), areaW*actionPct/100)-trim)
			h = math.Max(h, rowNeed(nextStepsActionCell(a, sc.action, sc.meta, padPt), areaW*actionPct/100))
			if lay.hasOwner {
				h = math.Max(h, sizedBlockHeightPt(ctx, []sizedPara{{text: a.Owner, sizePt: sc.meta}}, areaW*ownerPct/100)-trim)
				h = math.Max(h, rowNeed(nextStepsOwnerCell(a.Owner, sc.meta, padPt), areaW*ownerPct/100))
			}
			if lay.hasDate {
				h = math.Max(h, sizedBlockHeightPt(ctx, []sizedPara{{text: a.Date, sizePt: sc.meta}}, areaW*datePct/100)-trim)
				h = math.Max(h, rowNeed(nextStepsDateCell(a.Date, sc.meta, padPt), areaW*datePct/100))
			}
			lay.rowPt = append(lay.rowPt, math.Ceil(h))
		}
	}
	if len(decisions) > 0 {
		if nextStepsLabelOf(vals.DecisionsLabel, nextStepsDefaultLabel) != "" {
			lay.cardLabelPt = nextStepsLabelRowPt
		}
		textW := areaW * (100 - numberPct) / 100
		for i, d := range decisions {
			num, text := nextStepsCardCells(i, d, sc, noFill, "dk1", "dk1", "dk1")
			h := math.Max(writtenFitHeightPt(ctx.themeFonts(), text.Shape.Text, textW, 0), writtenFitHeightPt(ctx.themeFonts(), num.Shape.Text, areaW*numberPct/100, 0))
			paras := []sizedPara{{text: d.title, sizePt: sc.card, bold: true}}
			if d.detail != "" {
				paras[0].spaceAfterPt = 3
				paras = append(paras, sizedPara{text: d.detail, sizePt: sc.detail})
			}
			h = math.Max(h, sizedBlockHeightPt(ctx, paras, textW)-2*defaultShapeInsetTBPt+2*nextStepsCardPadPt)
			lay.cardPt = append(lay.cardPt, math.Ceil(h))
		}
	}
	return lay
}

func boolFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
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
	// wordPct is the share that keeps every word of every label whole: a label
	// that cannot sit on one line in maxPct still wraps at its spaces, so its
	// column is at least as wide as its longest word ("committe/e" otherwise).
	wordPct := basePct
	for _, label := range labels {
		if strings.TrimSpace(label) == "" || areaW <= 0 {
			continue
		}
		for _, word := range strings.Fields(label) {
			wt := cell(word).Shape.Text
			// labelHoldsLine measures with the margins the writer would leave,
			// and the writer narrows both margins of a box its word does not
			// fit: the owner then started left of its header
			// (go-slide-creator-lhfc0). The column holds the word at full margins.
			for wordPct < maxPct && (!labelHoldsLine(ctx.themeFonts(), wt, areaW*wordPct/100) || !wordKeepsMargins(ctx.themeFonts(), wt, areaW*wordPct/100)) {
				wordPct++
			}
		}
	}
	for _, label := range labels {
		if strings.TrimSpace(label) == "" || areaW <= 0 {
			continue
		}
		text := cell(label).Shape.Text
		for !labelHoldsLine(ctx.themeFonts(), text, areaW*pct/100) {
			if pct++; pct > maxPct {
				return wordPct
			}
		}
	}
	return math.Max(pct, wordPct)
}

// wordKeepsMargins reports whether the writer keeps text's side margins in a
// shape widthPt wide, i.e. its widest word fits without them being narrowed.
func wordKeepsMargins(fonts pptx.ThemeFonts, text json.RawMessage, widthPt float64) bool {
	tb, err := shapegrid.ResolveTextInput(text)
	if err != nil || tb == nil {
		return true
	}
	tb.ThemeFonts = fonts
	if tb.Insets == [4]int64{} {
		tb.Insets = pptx.ShapeTextInsets()
	}
	in := pptx.EffectiveTextInsets(tb, pptx.RectEmu{CX: int64(widthPt * types.EMUPerPoint), CY: int64(widthPt * types.EMUPerPoint)})
	return in[0] >= tb.Insets[0]
}

// nextStepsNumberColPct is the share of the table the index column takes. A
// two-digit index that wraps reads as two rows, and the column loses some of
// its share to the gutters beside it, so it is sized for a wide serif figure
// pair and then widened until the widest index sits on one line in the
// template's own heading face (go-slide-creator-c5bqa: "03" broke on
// atlas-multimaster). numeral is the largest numeral the column carries.
func nextStepsNumberColPct(ctx ExpandContext, areaW, numeral float64, rows int, size, padPt float64) float64 {
	const maxPct = 20.0
	pct := math.Min(maxPct, math.Max(5, math.Ceil((numeral*nextStepsNumeralEm+2*defaultShapeInsetLRPt)/areaW*100)))
	for i := 0; i < rows; i++ {
		text := nextStepsNumberCell(i, size, "dk1", padPt).Shape.Text
		for pct < maxPct && !labelHoldsLine(ctx.themeFonts(), text, areaW*pct/100-2*SubGridInsetPt) {
			pct++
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

// nextStepsActionCell is the action text.
func nextStepsActionCell(a NextStepsAction, size, _, padPt float64) *jsonschema.GridCellInput {
	return nextStepsTextCell("ctr", padPt, textPara{Content: pptx.ConvertMarkdownEmphasis(a.Action), Size: size, Color: "dk1"})
}

// nextStepsActionSized is the action cell's paragraphs for the height model.
func nextStepsActionSized(a NextStepsAction, size, _ float64) []sizedPara {
	return []sizedPara{{text: a.Action, sizePt: size}}
}

func nextStepsOwnerCell(owner string, size, padPt float64) *jsonschema.GridCellInput {
	return nextStepsTextCell("ctr", padPt, textPara{Content: owner, Size: size, Color: "dk1", Alpha: nextStepsOwnerAlpha})
}

func nextStepsDateCell(date string, size, padPt float64) *jsonschema.GridCellInput {
	return nextStepsTextCell("ctr", padPt, textPara{Content: date, Size: size, Bold: true, Color: "dk1"})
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
	// The pattern sizes every row cell from one scale (nextStepsScale) and the
	// column widths from those sizes, so the cells hold their written size
	// instead of each growing on its own (go-slide-creator-qx832).
	return &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{
		Geometry:  "rect",
		TypeScale: "compact",
		Fill:      noFill,
		Line:      noFill,
		Text:      text,
	}}
}

// nextStepsBuild is the state Expand threads through the row builders.
type nextStepsBuild struct {
	ctx           ExpandContext
	vals          *NextStepsValues
	ovr           *NextStepsOverrides
	lay           nextStepsLayout
	cellOverrides map[int]any
	decisions     []nextStepsDecision
	accent        string
	nCols         int
	headerAlpha   float64
	numberInk     string
	rows          []jsonschema.GridRowInput
	itemRow       []bool
}

func (b *nextStepsBuild) add(r jsonschema.GridRowInput, item bool) {
	b.rows = append(b.rows, r)
	b.itemRow = append(b.itemRow, item)
}

func (b *nextStepsBuild) rule() jsonschema.GridRowInput {
	return jsonschema.GridRowInput{
		MinHeight: nextStepsRulePt, MaxHeight: nextStepsRulePt,
		Cells: []*jsonschema.GridCellInput{{
			ColSpan: b.nCols,
			Shape:   &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: fillTone{Color: "dk1", Alpha: 30}.fillJSON(), Line: noFill},
		}},
	}
}

func (b *nextStepsBuild) spacer(pt float64) jsonschema.GridRowInput {
	return jsonschema.GridRowInput{MinHeight: pt, MaxHeight: pt, Cells: []*jsonschema.GridCellInput{{ColSpan: b.nCols}}}
}

func (b *nextStepsBuild) header(label string) *jsonschema.GridCellInput {
	return nextStepsHeaderCell(label, b.headerAlpha, b.lay.padPt)
}

func (b *nextStepsBuild) tableBlock() {
	lay, vals := b.lay, b.vals
	if len(vals.Actions) == 0 {
		return
	}
	if lay.headerPt > 0 {
		cells := []*jsonschema.GridCellInput{{}, b.header(lay.tableLabel)}
		if lay.hasOwner {
			cells = append(cells, b.header("Owner"))
		}
		if lay.hasDate {
			cells = append(cells, b.header("Date"))
		}
		b.add(jsonschema.GridRowInput{MinHeight: lay.headerPt, MaxHeight: lay.headerPt, Cells: cells}, false)
	}
	for i, a := range vals.Actions {
		b.add(b.rule(), false)
		cells := []*jsonschema.GridCellInput{
			nextStepsNumberCell(i, lay.numberSize, b.numberInk, lay.padPt),
			nextStepsActionCell(NextStepsAction{Action: a.Action}, lay.actionSize, lay.metaSize, lay.padPt),
		}
		if !lay.cardsFirst || len(b.decisions) == 0 {
			applyCellOverride(cells[1], b.cellOverrides, i, b.accent)
		}
		if lay.hasOwner {
			cells = append(cells, nextStepsOwnerCell(a.Owner, lay.metaSize, lay.padPt))
		}
		if lay.hasDate {
			cells = append(cells, nextStepsDateCell(a.Date, lay.metaSize, lay.padPt))
		}
		b.add(jsonschema.GridRowInput{MinHeight: lay.rowPt[i], MaxHeight: lay.rowPt[i], Cells: cells}, true)
	}
}

func (b *nextStepsBuild) cardsBlock() {
	lay := b.lay
	if len(b.decisions) == 0 {
		return
	}
	fill, numInk, textInk := fillTone{Color: "dk1", Alpha: nextStepsCardTint}.fillJSON(), b.numberInk, "dk1"
	if b.ovr.TakeawayEmphasis == TakeawayEmphasisBand {
		fill, textInk = TakeawayBandTone(b.ctx)
		numInk = textInk
	}
	if lay.cardLabelPt > 0 {
		label := nextStepsLabelOf(b.vals.DecisionsLabel, nextStepsDefaultLabel)
		cell := nextStepsTextCell("b", 0, textPara{Content: label, Size: nextStepsHeaderSizePt, Bold: true, Color: "dk1", Alpha: b.headerAlpha})
		cell.ColSpan = b.nCols
		b.add(jsonschema.GridRowInput{MinHeight: lay.cardLabelPt, MaxHeight: lay.cardLabelPt, Cells: []*jsonschema.GridCellInput{cell}}, false)
	}
	sc := nextStepsScale{card: lay.cardSize, detail: lay.detailSize}
	for i, d := range b.decisions {
		if i > 0 {
			b.add(b.spacer(nextStepsCardGapPt), false)
		}
		num, text := nextStepsCardCells(i, d, sc, fill, numInk, textInk, textInk)
		text.ColSpan = b.nCols - 1
		if lay.cardsFirst {
			applyCellOverride(text, b.cellOverrides, i, b.accent)
		}
		b.add(jsonschema.GridRowInput{MinHeight: lay.cardPt[i], MaxHeight: lay.cardPt[i], Cells: []*jsonschema.GridCellInput{num, text}}, true)
	}
}

// grid assembles the built rows, stretching the item rows to fill the area
// when the layout fits it.
func (b *nextStepsBuild) grid() *jsonschema.ShapeGridInput {
	colsJSON, _ := json.Marshal(b.lay.cols)
	grid := &jsonschema.ShapeGridInput{
		Columns:       json.RawMessage(colsJSON),
		ColGap:        0.1,
		RowGap:        b.lay.rowGapPt,
		Rows:          b.rows,
		VerticalAlign: GridVerticalAlignDefault,
	}
	if _, areaH := sizingAreaPt(b.ctx); b.lay.natural() <= areaH {
		fill := nextStepsMinFillFrac
		if len(b.vals.Actions) == 0 {
			// Decision cards alone are the slide: they fill the area from the
			// top instead of standing in a centred strip (go-slide-creator-8n3ai).
			fill, grid.VerticalAlign = nextStepsCardsFillFrac, "top"
		}
		elasticCappedRows(grid, fill, func(i int) bool { return b.itemRow[i] })
		if len(b.vals.Actions) == 0 {
			for i := range grid.Rows {
				if grid.Rows[i].Grow > 0 {
					grid.Rows[i].GrowMax = math.Round(grid.Rows[i].MaxHeight*nextStepsCardsStretch*10) / 10
				}
			}
		}
	}
	return grid
}

func (n *nextSteps) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	vals, ovr, err := expandTypedNonNil[NextStepsValues, NextStepsOverrides]("next-steps", values, overrides)
	if err != nil {
		return nil, err
	}
	if grid := compactNextSteps(ctx, vals, ovr, cellOverrides); grid != nil {
		return grid, nil
	}
	if ovr.sidesZones() && len(vals.Actions) > 0 && len(nextStepsDecisions(vals)) > 0 {
		if grid, ok := n.expandZones(ctx, vals, ovr, cellOverrides); ok {
			return grid, nil
		}
	}
	accent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	lay := layoutNextSteps(ctx, vals, ovr)
	b := &nextStepsBuild{
		ctx: ctx, vals: vals, ovr: ovr, lay: lay, cellOverrides: cellOverrides,
		decisions:   nextStepsDecisions(vals),
		accent:      accent,
		nCols:       len(lay.cols),
		headerAlpha: readableDimAlpha(ctx, "dk1", nextStepsHeaderAlpha, 4.5),
		numberInk:   accentInkOnLight(ctx, accent, 3.0),
	}
	first, second := b.tableBlock, b.cardsBlock
	if lay.cardsFirst {
		first, second = b.cardsBlock, b.tableBlock
	}
	first()
	if len(b.rows) > 0 && len(vals.Actions) > 0 && len(b.decisions) > 0 {
		b.add(b.spacer(lay.blockGapPt), false)
	}
	second()
	return b.grid(), nil
}

// PostExpandWarnings reports a slide the rows cannot fit even at the smaller
// type scale.
func (n *nextSteps) PostExpandWarnings(ctx ExpandContext, values, overrides any) []string {
	v := asPtr[NextStepsValues](values)
	if v == nil {
		return nil
	}
	ovr := overridesOrZero[NextStepsOverrides](overrides)
	if len(v.Actions) == 0 && len(nextStepsDecisions(v)) == 0 {
		return nil
	}
	if compactNextSteps(ctx, v, ovr, nil) != nil {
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
