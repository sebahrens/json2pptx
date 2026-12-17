package semantic

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

const (
	KindStakeholderMap   SlideKind = "stakeholder_map"
	KindVenn             SlideKind = "venn"
	KindFishbone         SlideKind = "fishbone"
	KindPESTEL           SlideKind = "pestel"
	KindNineBoxTalent    SlideKind = "nine_box_talent"
	KindHeatmap          SlideKind = "heatmap"
	KindValueChain       SlideKind = "value_chain"
	KindPyramid          SlideKind = "pyramid"
	KindBulletChart      SlideKind = "bullet_chart"
	KindImageHero        SlideKind = "image_hero"
	KindRACI             SlideKind = "raci"
	KindStatusBoard      SlideKind = "status_board"
	KindProse2Col        SlideKind = "prose_2col"
	KindIPOFlow          SlideKind = "ipo_flow"
	KindThreeHorizons    SlideKind = "three_horizons"
	KindSources          SlideKind = "sources"
	KindChecklist        SlideKind = "checklist"
	KindTimelineVertical SlideKind = "timeline_vertical"
	KindSpectrum         SlideKind = "spectrum"
	KindIssueTree        SlideKind = "issue_tree"
	KindDecisionTree     SlideKind = "decision_tree"
	KindMaturity         SlideKind = "maturity"
	// The drawn exhibits of go-slide-creator-kqxee: a staircase of stages, an
	// iceberg, stacked blocks with an arrow, bars sized by share.
	KindMaturityStages SlideKind = "maturity_stages"
	KindIceberg        SlideKind = "iceberg"
	KindLayerFlow      SlideKind = "layer_flow"
	KindShareBars      SlideKind = "share_bars"
)

var consultingVisualKinds = map[SlideKind]string{KindStakeholderMap: "stakeholder-map", KindVenn: "venn-framework", KindFishbone: "fishbone-framework", KindPESTEL: "pestel-framework", KindNineBoxTalent: "talent-nine-box", KindHeatmap: "numeric-heatmap", KindValueChain: "value-chain", KindPyramid: "pyramid", KindBulletChart: "progress-list", KindImageHero: "image-hero", KindRACI: "raci-matrix", KindStatusBoard: "status-board", KindProse2Col: "prose-2col", KindIPOFlow: "ipo-flow", KindThreeHorizons: "three-horizons", KindSources: "sources-list", KindChecklist: "checklist", KindTimelineVertical: "timeline-vertical", KindSpectrum: "spectrum", KindIssueTree: "issue-tree", KindDecisionTree: "decision-tree", KindMaturity: "maturity-ladder", KindMaturityStages: "journey-maturity-model", KindIceberg: "iceberg", KindLayerFlow: "layer-flow", KindShareBars: "horizontal-bar-with-callouts"}

func init() {
	for kind, name := range consultingVisualKinds {
		registerConsultingVisualKind(kind, name)
	}
}
func registerConsultingVisualKind(kind SlideKind, name string) {
	p, ok := patterns.Default().Get(name)
	if !ok {
		panic("missing consulting pattern " + name)
	}
	values := p.Schema().Property("values")
	fields := universalFields()
	fields["title"] = strField("Slide claim.")
	fields["takeaway"] = strField("One-line conclusion.")
	shapes := map[string]shapeKind{"title": shapeString, "takeaway": shapeString}
	for key, property := range values.Properties() {
		raw, _ := json.Marshal(property)
		var schema map[string]any
		_ = json.Unmarshal(raw, &schema)
		fieldSchema := schema
		fields[key] = payloadField{typ: string(property.TypeName()), schema: func() map[string]any { return fieldSchema }, desc: property.Description()}
		switch property.TypeName() {
		case patterns.TypeArray:
			shapes[key] = shapeArray
		case patterns.TypeObject:
			shapes[key] = shapeObject
		case patterns.TypeBoolean:
			shapes[key] = shapeBoolean
		case patterns.TypeNumber, patterns.TypeInteger:
			shapes[key] = shapeNumber
		default:
			shapes[key] = shapeString
		}
	}
	if kind == KindImageHero {
		// image takes a path or URL string wherever the picture kinds do
		// (go-slide-creator-czhzi); consultingVisualValues turns it into the
		// pattern's {path|url} object.
		shapes["image"] = shapeStringOrObject
		if f, ok := fields["image"]; ok {
			f.desc = "The picture: a path or url string, or {path|url, alt}. " + f.desc
			fields["image"] = f
		}
	}
	kindPayloadFields[kind] = fields
	kindFieldShapes[kind] = shapes
	slideKindRegistry[kind] = KindInfo{Kind: kind, Summary: p.Description(), RequiredFields: append([]string{"title"}, values.RequiredNames()...), TypicalFields: []string{"takeaway"}}
	plan := consultingVisualPlan(kind)
	plan.layout = slides.ConsultingVisualLayout(name)
	plan.pattern = func(map[string]any) string { return name }
	kindPlanRegistry[kind] = plan
	patternReach[name] = kind
	// The action title is the slide's point; an example takeaway that only
	// restated it taught agents to end every slide in the same line
	// (go-slide-creator-7m8fu).
	example := map[string]any{"kind": string(kind), "title": consultingVisualTitle(kind)}
	exemplar, hasExemplar := p.(interface{ ExemplarValues() any })
	if !hasExemplar {
		panic("consulting pattern requires an exemplar: " + name)
	}
	raw, _ := json.Marshal(exemplar.ExemplarValues())
	var vals map[string]any
	_ = json.Unmarshal(raw, &vals)
	for key, value := range vals {
		example[key] = value
	}
	// A figure-led example carries its source, as the slide it models must
	// (go-slide-creator-qjk6z).
	if kind == KindBulletChart || kind == KindHeatmap {
		example["source"] = "FY26 management accounts"
	}
	// The exemplar is the minimal shape; the example an agent copies models a
	// slide that fills its page (go-slide-creator-qjk6z).
	switch kind {
	case KindIssueTree, KindDecisionTree:
		example["nodes"] = fillingTreeNodes(kind)
	case KindPyramid:
		example["tiers"] = []any{"Strategy: the few choices that decide where we compete", "Tactics: the plays that turn those choices into dated programmes", "Operations: teams, systems and cadence that run every programme", "Execution: weekly delivery against dated, owned commitments", "Measurement: KPIs that show where the plan slips and when to adjust"}
	case KindPESTEL:
		example["political"] = []any{"The T+1 mandate fixes the deadline for every clearer", "Regulators now expect one named accountable executive"}
		example["economic"] = []any{"Higher rates raise the cost of funding unsettled trades", "Settlement fails now carry a daily penalty"}
		example["social"] = []any{"Clients expect same-day confirmation of every trade", "Operations staff are scarce in the main hubs"}
		example["technological"] = []any{"Shared ledgers cut the reconciliation steps by half", "Legacy systems miss the shorter cycle"}
		example["environmental"] = []any{"Investors now ask for the footprint of the data centres", "Cloud migration lowers the energy used per trade"}
		example["legal"] = []any{"New reporting rules apply from the first day of wave 2", "Cross-border custody contracts need rewriting"}
		example["takeaway"] = "Regulation and technology move first; the market follows within a year."
	case KindMaturityStages:
		example["stages"] = []any{
			map[string]any{"metric": "~40%", "label": "No action yet", "description": "Companies that have not started and lack the capability to execute."},
			map[string]any{"metric": "~50%", "label": "Piloting", "description": "Companies running a few focused pilots to test the value.", "current": true},
			map[string]any{"metric": "~10%", "label": "Scaling", "description": "Companies scaling one or more applications across functions."},
		}
	case KindShareBars:
		example["unit"] = "%"
		example["source"] = "Illustrative effort split"
		example["highlight"] = []any{"People"}
		example["bars"] = []any{
			map[string]any{"label": "Algorithms", "value": 10.0, "callout": "Build the models and the science behind them."},
			map[string]any{"label": "Technology", "value": 20.0, "callout": "Deploy the stack and feed it the right data."},
			map[string]any{"label": "People", "value": 70.0, "callout": "Drive the change management that makes it stick."},
		}
	case KindSpectrum:
		example["markers"] = []any{
			map[string]any{"label": "Today", "position": 0.15}, map[string]any{"label": "Hubs", "position": 0.4},
			map[string]any{"label": "Target", "position": 0.7}, map[string]any{"label": "Peers", "position": 0.9},
		}
		example["takeaway"] = "Moving to the target means delegating pricing and hiring to the regions."
	}
	kindExamples[kind] = example
}
func consultingVisualValues(kind SlideKind, body map[string]any) map[string]any {
	p, ok := patterns.Default().Get(consultingVisualKinds[kind])
	if !ok {
		return nil
	}
	values := map[string]any{}
	for key := range p.Schema().Property("values").Properties() {
		if v, set := body[key]; set {
			values[key] = v
		}
	}
	if kind == KindRACI {
		values = raciWithDashMarks(values)
	}
	if _, set := body["unit"]; kind == KindShareBars && !set {
		// Shares are percentages: a bar labelled 62 with no unit read as a
		// score (BENCH friction); an explicit unit, even "", is kept.
		values["unit"] = "%"
	}
	if kind == KindImageHero {
		if img, ok := values["image"].(string); ok {
			img = strings.TrimSpace(img)
			ref := map[string]any{"path": img}
			if lower := strings.ToLower(img); strings.HasPrefix(lower, "http:") || strings.HasPrefix(lower, "https:") {
				ref = map[string]any{"url": img}
			}
			values["image"] = ref
		}
	}
	return values
}

// raciWithDashMarks reads an en or em dash score as the empty no-role mark: the
// matrix draws a blank cell as an en dash, so an agent that writes what it sees
// must not be rejected for it. The caller's body is left untouched.
func raciWithDashMarks(values map[string]any) map[string]any {
	rows, _ := values["activities"].([]any)
	if rows == nil {
		return values
	}
	out := make([]any, len(rows))
	for i, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			out[i] = raw
			continue
		}
		cells, _ := row["scores"].([]any)
		fixed := make([]any, len(cells))
		for j, c := range cells {
			fixed[j] = c
			if s, _ := c.(string); s == "–" || s == "—" {
				fixed[j] = ""
			}
		}
		nr := make(map[string]any, len(row))
		for k, v := range row {
			nr[k] = v
		}
		nr["scores"] = fixed
		out[i] = nr
	}
	nv := make(map[string]any, len(values))
	for k, v := range values {
		nv[k] = v
	}
	nv["activities"] = out
	return nv
}

func validateConsultingVisual(path string, slide SlideSpec, s *semDiags) bool {
	name, known := consultingVisualKinds[slide.Kind]
	if !known {
		return false
	}
	p, _ := patterns.Default().Get(name)
	raw, _ := json.Marshal(consultingVisualValues(slide.Kind, slide.Body))
	values := p.NewValues()
	if err := json.Unmarshal(raw, values); err != nil {
		s.hard(path, diagnostics.CodeSemanticFieldType, err.Error())
		return true
	}
	if err := p.Validate(values, nil, nil); err != nil {
		s.hard(path, diagnostics.CodeSemanticFieldType, fmt.Sprintf("%s: %v", name, err))
		return true
	}
	if slide.Kind == KindRACI {
		warnRACIUnaccountable(path, slide.Body, s)
	}
	return true
}

func consultingVisualPlan(kind SlideKind) kindPlan {
	p := kindPlan{role: RoleAnalysis, family: FamilyComparison, density: DensityMedium}
	switch kind {
	case KindImageHero:
		p.role = RoleOpening
		p.family = FamilyStructural
		p.density = DensityLight
	case KindRACI, KindStatusBoard:
		p.family = FamilyTable
		p.role = RoleEvidence
	case KindSources:
		p.family = FamilyList
		p.role = RoleEvidence
		p.density = DensityHeavy
	case KindChecklist:
		p.family = FamilyList
		p.role = RolePlan
	case KindProse2Col:
		p.family = FamilyText
	case KindIPOFlow, KindIssueTree, KindDecisionTree, KindValueChain:
		p.family = FamilyProcess
	case KindThreeHorizons, KindTimelineVertical:
		p.family = FamilyTimeline
		p.role = RolePlan
	case KindBulletChart:
		p.family = FamilyChart
		p.role = RoleEvidence
	case KindHeatmap:
		p.family = FamilyChart
		p.role = RoleEvidence
	}
	return p
}

func consultingVisualTitle(kind SlideKind) string {
	titles := map[SlideKind]string{KindRACI: "Every activity has one accountable owner", KindStatusBoard: "Delivery is at risk across all six workstreams", KindProse2Col: "Capacity must grow before market entry", KindIPOFlow: "Three stages turn evidence into action", KindThreeHorizons: "Growth requires three investment horizons", KindSources: "Ten sources support the decision", KindChecklist: "Approval remains the final blocker", KindTimelineVertical: "Four milestones lead to scale", KindSpectrum: "The target shifts decision rights outward", KindIssueTree: "Two hypotheses explain delivery gaps", KindDecisionTree: "Two branches define the next decision", KindImageHero: "A platform supports the next stage", KindBulletChart: "Six KPIs remain below target", KindVenn: "Customer needs overlap our strengths", KindFishbone: "Two causes drive delivery delays", KindPESTEL: "Six forces shape the market outlook", KindNineBoxTalent: "Two teams have high growth potential", KindHeatmap: "The south leads in both quarters", KindValueChain: "Five activities build customer value", KindPyramid: "Five levels connect strategy to delivery", KindStakeholderMap: "Three stakeholders need distinct actions", KindMaturity: "Two capabilities must reach level four soon", KindMaturityStages: "Half of companies are still piloting while few\u00a0scale", KindIceberg: "Visible results rest on a larger hidden part", KindLayerFlow: "Support functions lead into the core", KindShareBars: "People account for 70% of the effort"}
	return titles[kind]
}

// fillingTreeNodes is the issue_tree / decision_tree example: a root, two
// branches and two leaves under each, so the tree fills its page.
func fillingTreeNodes(kind SlideKind) []any {
	n := func(id, label, parent, edge, status string) any {
		m := map[string]any{"id": id, "label": label}
		if parent != "" {
			m["parent"], m["status"] = parent, status
		}
		if edge != "" {
			m["edge"] = edge
		}
		return m
	}
	if kind == KindDecisionTree {
		return []any{
			n("root", "Which market do we enter first?", "", "", ""),
			n("eu", "Enter Europe through a partner", "root", "Partner", "open"),
			n("us", "Build a direct sales team in the US", "root", "Direct", "confirmed"),
			n("eu1", "Payback in 14 months, lower risk", "eu", "", "open"),
			n("eu2", "Margin shared with the partner", "eu", "", "open"),
			n("us1", "Payback in 22 months, higher control", "us", "", "confirmed"),
			n("us2", "Needs twelve hires before launch", "us", "", "open"),
		}
	}
	return []any{
		n("root", "Why is delivery slipping against the plan?", "", "", ""),
		n("demand", "Demand outran the committed capacity", "root", "Market", "open"),
		n("delivery", "Delivery practices add avoidable delay", "root", "Execution", "confirmed"),
		n("d1", "Enterprise orders doubled since Q1", "demand", "", "open"),
		n("d2", "Onboarding queue grew to nine weeks", "demand", "", "confirmed"),
		n("e1", "Hand-offs between three teams per release", "delivery", "", "confirmed"),
		n("e2", "Manual regression testing before every release", "delivery", "", "open"),
	}
}

// warnRACIUnaccountable reports each activity with no accountable party. That is
// a finding about the organisation, not a spec error, so it is a warning and the
// row is drawn as given with no invented owner (go-slide-creator-dr0vw).
func warnRACIUnaccountable(path string, body map[string]any, s *semDiags) {
	rows, _ := body["activities"].([]any)
	for i, raw := range rows {
		row, _ := raw.(map[string]any)
		cells, _ := row["scores"].([]any)
		var scores []string
		for _, c := range cells {
			str, _ := c.(string)
			scores = append(scores, str)
		}
		if len(scores) > 0 && patterns.RACIAccountableCount(scores) == 0 {
			s.advisory(fmt.Sprintf("%s.activities[%d].scores", path, i), diagnostics.CodeSemanticDensity,
				"no accountable party (A or R/A) for this activity; drawn as given. Name an owner or keep the gap as a finding.")
		}
	}
}
