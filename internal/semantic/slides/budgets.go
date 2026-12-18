package slides

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// Budget is one authored field's fixed text budget: the limit the compiler and
// validation hold the field to before the slide degrades or is refused. It is
// the same on every template; the budgets that depend on the template (title,
// takeaway) are measured by the caller (go-slide-creator-iubjb).
type Budget struct {
	// Field is the payload path under the slide; "[]" marks a list entry
	// ("options[].label") and "+" joins fields that share one budget.
	Field string
	// MaxChars is the most characters the field holds, 0 when it has none.
	MaxChars int
	// MinItems / MaxItems bound a list field, 0 when unbounded.
	MinItems, MaxItems int
	// Note says when the budget applies, for a kind with more than one visual
	// or a budget that tightens with the item count: MaxChars is then the most
	// the field ever holds and the note states the tighter lengths, which are
	// the ones a finding quotes for a slide that has them.
	Note string
}

// kpiLabelMax is the kpi-Nup caption's schema maxLength (kpi_common.go): a
// caption wraps in its card and the row grows, up to this many characters.
const kpiLabelMax = patterns.KPILabelMax

// chartInsightTitleMax is the chart_insight insights_title limit: the label
// above the insight bullets (the chart-insights-split pattern's own maxLength).
const chartInsightTitleMax = 40

// Pillar text budgets: the strategy house's, which hold on every visual (the
// panels hold more: 80, 8 items, 200).
const (
	pillarPanelTitleMax  = 80
	pillarPanelBodyMax   = 8
	pillarPanelBulletMax = 200
	pillarHouseTitleMax  = 60
	pillarHouseBodyMax   = 5
)

// kindBudgets is the fixed budget table, keyed by slide kind. Every number is
// the constant the compiler enforces, so the catalogue cannot drift from it;
// TestKindBudgetsAgreeWithSchemaAndFindings holds the schema descriptions and
// the findings to the same numbers.
var kindBudgets = map[string][]Budget{
	"executive_summary": {
		{Field: "points", MinItems: execSummaryMinPoints, MaxItems: execSummaryMaxPoints},
		{Field: "points[].lead", MaxChars: patterns.ExecSummaryLeadMax, Note: "3 points, or 4 without a bottom line; 57 with 4 points and a bottom line, 52 with 5 points"},
		{Field: "points[].support", MaxChars: patterns.ExecSummarySupportMax, Note: "3 points and no bottom line; 193 beside a bottom line (182 when it is over 40 characters), 128 with 4 points (65 with a bottom line), 60 with 5 points"},
		{Field: "bottom_line", MaxChars: patterns.ExecSummaryBottomLineMax, Note: "3 points; 102 with 4 or 5 points"},
	},
	"kpi_snapshot": {
		{Field: "kpis", MinItems: 2, MaxItems: 6},
		{Field: "kpis[].value", MaxChars: 16, Note: fmt.Sprintf("2–3 KPIs with measured fit at ≥18pt; 4–6 KPIs cap values at 12 chars; on one line a value holds about %d digits with 5 KPIs and %d with 6 on the narrowest shipped template (measured per template)", patterns.KPICardsValueFiveMax, patterns.KPICardsValueSixMax)},
		{Field: "kpis[].label", MaxChars: kpiLabelMax},
		{Field: "kpis[].delta", MaxChars: patterns.KPIDeltaMax},
		{Field: "kpis[].comparator", MaxChars: patterns.KPIComparatorMax},
	},
	"chart_insight": {
		{Field: "insights", MinItems: 1, MaxItems: ChartInsightMaxInsights},
		{Field: "insights_title", MaxChars: chartInsightTitleMax, Note: "the label above the insight bullets"},
	},
	"option_matrix": {
		{Field: "criteria", MinItems: optionMatrixMinCriteria, MaxItems: optionMatrixMaxCriteria},
		{Field: "options", MinItems: optionMatrixMinOptions, MaxItems: optionMatrixMaxOptions},
		{Field: "options[].detail", MaxChars: patterns.TableHighlightDetailLimit(optionMatrixMinOptions, optionMatrixMinCriteria), Note: "up to 4 options × 4 criteria; 60 in a denser matrix"},
		{Field: "highlight_label", MaxChars: optionMatrixLabelMax},
		{Field: "corner_label", MaxChars: optionMatrixLabelMax},
	},
	"architecture": {
		{Field: "tiers", MinItems: archStackMinTiers, MaxItems: archStackMaxTiers},
		{Field: "tiers[].label", MaxChars: archStackLabelMax},
		{Field: "tiers[].description", MaxChars: archStackDescMax, Note: "200 with 3–4 tiers, about 40 with 5, none with 6 (label only); every tier holds the same budget"},
		{Field: "rails", MaxItems: archStackMaxRails},
		{Field: "rails[]", MaxChars: archStackRailMax},
	},
	"org": {
		{Field: "nodes", MaxItems: orgMaxNodes, Note: "up to 5 levels and 8 direct reports per node; a bigger tree degrades to an indented list"},
		{Field: "nodes[].name", MaxChars: orgLabelMax, Note: "80 with up to 5 leaf nodes, 60 with 6, 50 with 7, 40 with 8; over it the tree degrades to an indented list"},
		{Field: "nodes[].title", MaxChars: orgLabelMax, Note: "same limit as the name"},
	},
	"pillars": {
		{Field: "pillars", MinItems: 3, MaxItems: 5, Note: "6–12 render as cards with tighter text"},
		{Field: "pillars[].title", MaxChars: pillarHouseTitleMax, Note: "80 in panels"},
		{Field: "pillars[].body", MaxItems: pillarHouseBodyMax, Note: "an array of strings, never one string; each item ≤120 chars; panels hold 8 items of 200 and need at least one"},
		{Field: "objective", MaxChars: houseBandMaxChars, Note: "strategy house; the beam holds the same"},
	},
	"agenda": {
		{Field: "sections", MinItems: agendaMinItems, MaxItems: agendaMaxItems},
		{Field: "sections[].title", MaxChars: agendaItemMax},
		{Field: "sections[].subtitle", MaxChars: agendaSubtitleMax, Note: "120 in the numbered list; a longer one uses agenda-with-images rows (3–6 sections, title ≤80)"},
	},
	"bridge": {
		{Field: "columns", MinItems: bridgeMinColumns, MaxItems: bridgeMaxColumns},
		{Field: "columns[].label", MaxChars: bridgeLabelMax, Note: "up to 5 columns; the column narrows with the count, so about 26 characters fit with 7 columns and 14 with 10 (BODY_TOO_LONG quotes the measured fit)"},
		{Field: "unit", MaxChars: bridgeUnitMax},
		{Field: "caption", MaxChars: bridgeCaptionMax},
	},
	"team": {
		{Field: "members", MinItems: 1, MaxItems: teamMaxMembers},
		{Field: "members[].name", MaxChars: teamNameMax},
		{Field: "members[].role", MaxChars: teamRoleMax},
		{Field: "members[].bio", MaxChars: teamBioMax},
	},
	"stat": {
		{Field: "value", MaxChars: statValueMax},
		{Field: "unit", MaxChars: statUnitMax},
		{Field: "label", MaxChars: statLabelMax},
		{Field: "context", MaxChars: statContextMax},
		{Field: "source", MaxChars: statSourceMax},
		{Field: "label+context+source", MaxChars: patterns.StatHeroStackBudget, Note: "combined: the stack beneath the number"},
	},
	"timeline": {
		{Field: "milestones", MinItems: timelineMinStops, MaxItems: timelineMaxStops, Note: "up to 14 when any has an end_date or phase (a gantt)"},
		{Field: "milestones[].phase", MaxChars: timelinePhaseMax},
		{Field: "milestones[].label", MaxChars: timelineLabelMax},
		{Field: "milestones[].date", MaxChars: timelineDateMax},
		{Field: "milestones[].body", MaxChars: timelineBodyMax},
	},
	"matrix_2x2": {
		{Field: "quadrants", MinItems: 4, MaxItems: 4},
		{Field: "quadrants[].header", MaxChars: matrixHeaderMax},
		{Field: "quadrants[].body", MaxChars: matrixBodyMax},
		{Field: "quadrants[].items", MaxItems: matrixItemsMax, Note: "each item up to 40 characters"},
		{Field: "x_axis", MaxChars: matrixXAxisMax},
		{Field: "y_axis", MaxChars: matrixYAxisMax},
		{Field: "x_low", MaxChars: matrixAxisEndMax},
		{Field: "x_high", MaxChars: matrixAxisEndMax},
		{Field: "y_low", MaxChars: matrixAxisEndMax},
		{Field: "y_high", MaxChars: matrixAxisEndMax},
	},
	"framework": {
		{Field: "sections.<part>", MaxItems: frameworkSectionItemsMax},
		{Field: "sections.<part>[]", MaxChars: frameworkItemMax},
	},
	"image_case": {
		{Field: "eyebrow", MaxChars: imageCaseEyebrowMax},
		{Field: "heading", MaxChars: imageCaseHeadingMax},
		{Field: "body", MaxChars: imageCaseBodyMax},
		{Field: "bullets", MaxItems: imageCaseMaxBullets},
		{Field: "bullets[]", MaxChars: imageCaseBulletMax},
		{Field: "metrics", MaxItems: imageCaseMaxMetrics},
		{Field: "metrics[].value", MaxChars: imageCaseMetricValueMax},
		{Field: "metrics[].label", MaxChars: imageCaseMetricLabelMax},
		{Field: "caption", MaxChars: imageCaseCaptionMax},
		{Field: "image_label", MaxChars: imageCaseLabelMax},
		{Field: "callouts", MaxItems: ImageCaseMaxCallouts},
		{Field: "callouts[].label", MaxChars: ImageCaseCalloutLabelMax},
	},
	"roadmap": {
		{Field: "phases", MinItems: roadmapMinPhases, MaxItems: roadmapMaxPhases},
		{Field: "phases[].name", MaxChars: patterns.PhaseRoadmapNameMax, Note: "31 with 6 phases"},
		{Field: "phases[].date_label", MaxChars: patterns.PhaseRoadmapDateLabelMax, Note: "30 with 3 phases, 28 with 4, 21 with 5, 16 with 6"},
		{Field: "phases[].description", MaxChars: patterns.PhaseRoadmapDescriptionMax, Note: "together with the phase's items, which render as bullets under it; 142 with 5 phases, 107 with 6"},
		{Field: "phases[].milestone", MaxChars: patterns.PhaseRoadmapMilestoneMax, Note: fmt.Sprintf("readable: about %d with 3 phases, %d with 4, %d with 5, %d with 6", patterns.PhaseRoadmapMilestoneBudget(3), patterns.PhaseRoadmapMilestoneBudget(4), patterns.PhaseRoadmapMilestoneBudget(5), patterns.PhaseRoadmapMilestoneBudget(6))},
		{Field: "parallel_tracks", MaxItems: patterns.PhaseRoadmapMaxTracks},
		{Field: "parallel_tracks[]", MaxChars: patterns.PhaseRoadmapTrackMax},
		{Field: "parallel_label", MaxChars: patterns.PhaseRoadmapLabelMax},
	},
	"cycle": {
		{Field: "phases", MinItems: 3, MaxItems: 8, Note: "nodes and intake; ring, figure_eight and radial hold 4–8, concentric 3–5"},
		{Field: "intake", MinItems: 1, MaxItems: 3, Note: "style intake"},
		{Field: "intake[].label", MaxChars: 24, Note: "its description holds 60"},
		{Field: "phases[].label", MaxChars: 28, Note: "ring and nodes; 26 on figure_eight and radial, 24 on concentric"},
		{Field: "phases[].description", MaxChars: 90, Note: "ring; 70 on nodes, intake and concentric, 60 on figure_eight (40 once a loop holds four phases) and radial; intake: about 30 with 2 steps and 6 phases, 22 with 3"},
		{Field: "center", MaxChars: 24, Note: "its sublabel holds 32"},
	},
	"process": {
		{Field: "steps", MinItems: processStripMin, MaxItems: processStripMax, Note: "numbered rows (steps with a description); the flow diagram takes 3–8 bare labels"},
		{Field: "steps[].label", MaxChars: processStripLabelMax, Note: "numbered rows; a flow box holds 80 for label and description together (7–8 steps are on two rows)"},
		{Field: "steps[].description", MaxChars: processStripBodyMax, Note: "numbered rows"},
	},
	"decision": {
		{Field: "options", MinItems: decisionMinSteps, MaxItems: decisionMaxSteps, Note: "numbered boxes; 2 or 7–12 options, each with a detail, become cards"},
		{Field: "options[].label", MaxChars: decisionLabelMax, Note: "numbered boxes; a card holds 80"},
		{Field: "options[].detail", MaxChars: decisionDetailMax, Note: "numbered boxes; a card holds 300 in a pair, 160 in a grid of 7–12"},
	},
	"next_steps": {
		{Field: "actions", MaxItems: 6, Note: "2–6 when actions lead. Optional (0–6) when decisions lead."},
		{Field: "actions[].action", MaxChars: patterns.NextStepsActionMax},
		{Field: "actions[].owner", MaxChars: patterns.NextStepsOwnerMax},
		{Field: "actions[].date", MaxChars: patterns.NextStepsDateMax},
		{Field: "decisions", MaxItems: 5, Note: "1–5 when decisions lead. Set lead to decisions or actions to choose. By default, decisions lead when present with at most one action, when they match or outnumber the actions, or when there are more than three decisions."},
		{Field: "decisions[]", MaxChars: patterns.NextStepsDecisionMax},
	},
}

// Budgets returns the fixed text budgets of a slide kind, or nil when the kind
// states none.
func Budgets(kind string) []Budget {
	return append([]Budget(nil), kindBudgets[kind]...)
}
