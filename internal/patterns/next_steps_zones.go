package patterns

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// Side-by-side zones (overrides.zones "side", W23FILL2 decision F).
//
// A closing slide that asks for decisions AND lists actions is two things the
// room reads separately: what it is asked to decide and what happens after.
// Stacked, both shrink to fit one column and the lower block runs down to the
// footer; side by side each gets half the width and the full height, so each
// keeps its own type step. The decisions stand on the left as numbered cards,
// the actions on the right as the ruled table. A zone never sets its text
// under nextStepsZoneMinPt; when it would, the slide keeps the stacked layout.
const (
	nextStepsZonesSide  = "side"
	nextStepsZonesStack = "stacked"
	// nextStepsZoneMinPt is the smallest action, decision and meta text a zone
	// may set.
	nextStepsZoneMinPt = scaleSubheadPt
	// nextStepsZoneCardMaxPt is the largest decision title beside an action
	// table: a card set at 28pt over a 14pt table reads as two slides.
	nextStepsZoneCardMaxPt = 24.0
	// nextStepsZoneGapPt is the gutter between the two zones.
	nextStepsZoneGapPt = 28.0
	// nextStepsZoneDecisionPct is the decisions' share of the width: statements
	// run longer than action rows, which carry a date or an owner column.
	nextStepsZoneDecisionPct = 48.0
)

// sidesZones reports whether the overrides ask for the side-by-side layout.
func (o *NextStepsOverrides) sidesZones() bool {
	return o != nil && o.Zones == nextStepsZonesSide
}

// zoneContext is ctx narrowed to a zone widthPt wide and as tall as the area.
func zoneContext(ctx ExpandContext, widthPt, heightPt float64) ExpandContext {
	z := ctx
	z.LayoutBounds = LayoutBounds{Width: int64(widthPt * 12700), Height: int64(heightPt * 12700)}
	return z
}

// zoneFits reports whether a zone's layout holds its content in the area at
// the zone's minimum text size.
func zoneFits(lay nextStepsLayout, areaH float64) bool {
	if lay.natural() > areaH {
		return false
	}
	if len(lay.rowPt) > 0 && (lay.actionSize < nextStepsZoneMinPt || lay.metaSize < nextStepsZoneMinPt && (lay.hasOwner || lay.hasDate)) {
		return false
	}
	return len(lay.cardPt) == 0 || lay.cardSize >= nextStepsZoneMinPt
}

// expandZones lays the decisions and the actions out as two zones, or reports
// false when a zone cannot hold its content at its minimum size.
func (n *nextSteps) expandZones(ctx ExpandContext, vals *NextStepsValues, ovr *NextStepsOverrides, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, bool) {
	areaW, areaH := sizingAreaPt(ctx)
	gap := ctx.Gap(nextStepsZoneGapPt)
	inner := areaW - gap
	leftW := math.Floor(inner * nextStepsZoneDecisionPct / 100)
	rightW := inner - leftW

	decisions := &NextStepsValues{Decisions: vals.Decisions, DecisionDetails: vals.DecisionDetails, DecisionsLabel: vals.DecisionsLabel}
	actions := &NextStepsValues{Actions: vals.Actions, ActionsLabel: vals.ActionsLabel}
	cardOvr := *ovr
	cardOvr.Zones, cardOvr.Lead, cardOvr.zoneCardMaxPt = "", nextStepsLeadDecisions, nextStepsZoneCardMaxPt
	tableOvr := *ovr
	tableOvr.Zones, tableOvr.Lead = "", ""

	leftCtx, rightCtx := zoneContext(ctx, leftW, areaH), zoneContext(ctx, rightW, areaH)
	tableLay := layoutNextSteps(rightCtx, actions, &tableOvr)
	if !zoneFits(tableLay, areaH) {
		return nil, false
	}
	// The two zones are siblings read together, so the decisions are set from
	// the table's scale: never more than nextStepsMaxSiblingRatio over its
	// action text (go-slide-creator-qx832).
	for _, step := range []float64{nextStepsZoneCardMaxPt, 20, scaleLeadPt, scaleSubheadPt} {
		if step <= tableLay.actionSize*nextStepsMaxSiblingRatio {
			cardOvr.zoneCardMaxPt = math.Min(cardOvr.zoneCardMaxPt, step)
			break
		}
	}
	if !zoneFits(layoutNextSteps(leftCtx, decisions, &cardOvr), areaH) {
		return nil, false
	}
	var tableCellOvr map[int]any
	if !ovr.decisionLed() {
		tableCellOvr = cellOverrides
	}
	var cardCellOvr map[int]any
	if ovr.decisionLed() {
		cardCellOvr = cellOverrides
	}
	left, errL := n.Expand(leftCtx, decisions, &cardOvr, cardCellOvr)
	right, errR := n.Expand(rightCtx, actions, &tableOvr, tableCellOvr)
	if errL != nil || errR != nil {
		return nil, false
	}
	left.VerticalAlign, right.VerticalAlign = "top", "top"
	cols, _ := json.Marshal([]float64{nextStepsZoneDecisionPct, 100 - nextStepsZoneDecisionPct})
	return &jsonschema.ShapeGridInput{
		Columns:       json.RawMessage(cols),
		ColGap:        gap,
		Rows:          []jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{{Grid: left}, {Grid: right}}}},
		VerticalAlign: "top",
	}, true
}

// zonesSchema is the overrides.zones enum.
func nextStepsZonesSchema() *Schema {
	return EnumSchema(nextStepsZonesStack, nextStepsZonesSide).WithDescription(fmt.Sprintf("%s: decisions and actions in one column, one under the other (default). %s: two zones side by side, the decision cards left and the action table right, each at 14pt or more; falls back to stacked when a zone cannot hold its content", nextStepsZonesStack, nextStepsZonesSide))
}
