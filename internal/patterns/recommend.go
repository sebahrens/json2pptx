package patterns

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// isKPIPattern identifies all parametric kpi-Nup pattern names.
var isKPIPattern = func() map[string]bool {
	m := make(map[string]bool, len(kpiVariants))
	for _, cfg := range kpiVariants {
		m[kpiNupName(cfg.Count)] = true
	}
	return m
}()

// IsKPINupPattern reports whether name is a parametric kpi-Nup pattern
// (kpi-2up through kpi-6up; not kpi-inline).
func IsKPINupPattern(name string) bool { return isKPIPattern[name] }

// kpiNupBaseScore is the recommender's base score for the kpi-Nup rule of
// each count; counts 3 and 4 are the common cases.
var kpiNupBaseScore = map[int]float64{2: 0.85, 3: 0.90, 4: 0.90, 5: 0.85, 6: 0.80}

// kpiNupRules is one exact-count rule per kpi-Nup variant.
func kpiNupRules() []rule {
	out := make([]rule, 0, len(kpiVariants))
	for _, cfg := range kpiVariants {
		n := cfg.Count
		itemMin := n
		if n == 2 {
			itemMin = 1 // a lone metric still reads as a 2-up
		}
		out = append(out, rule{
			pattern:      kpiNupName(n),
			keywords:     []string{"kpi", "metric", "number", "stats", "statistic", "scorecard", "dashboard"},
			baseScore:    kpiNupBaseScore[n],
			rationale:    fmt.Sprintf("Best for exactly %d big-number KPIs with short captions", n),
			itemMin:      itemMin,
			itemMax:      n,
			needsMetrics: true,
		})
	}
	return out
}

// ContentHints carries optional structured hints about the content the agent
// wants to place on a slide. These refine keyword-based scoring.
type ContentHints struct {
	ItemCount   int    `json:"item_count,omitempty"`
	HasChart    bool   `json:"has_chart,omitempty"`
	HasMetrics  bool   `json:"has_metrics,omitempty"`
	Columns     int    `json:"columns,omitempty"`
	DensityHint string `json:"density_hint,omitempty"` // "low", "medium", "high" — prefer patterns matching this density class
	// Audience is internal scoring context. VisualHints exposes the public JSON
	// field; deck planning passes it separately so audience words never enter
	// the intent keyword matcher.
	Audience string `json:"-"`
}

// RecommendOptions carries diversity and context parameters for Recommend.
//
// When Candidates is non-empty, the recommender scores only those names against
// intent and hints, returning all of them ranked (no threshold cutoff, no
// truncation, no near-misses, no diversity-bonus injection). This lets agents
// rank an explicit shortlist instead of querying the full registry.
type RecommendOptions struct {
	RecentPatterns []string `json:"recent_patterns,omitempty"` // patterns used on preceding slides
	PreferVariety  bool     `json:"prefer_variety,omitempty"`  // apply recency decay penalty
	SlideIndex     int      `json:"slide_index,omitempty"`     // Deprecated: accepted for compatibility. Ranking uses RecentPatterns.
	Candidates     []string `json:"candidates,omitempty"`      // explicit shortlist to rank; bypasses threshold and truncation when set
}

// Candidate is a single recommendation result.
type Candidate struct {
	PatternName    string  `json:"pattern_name"`
	Score          float64 `json:"score"`
	Rationale      string  `json:"rationale"`
	ConfidenceBand string  `json:"confidence_band,omitempty"` // high, medium, low
	DiversityBonus bool    `json:"diversity_bonus,omitempty"` // true if boosted for variety
	Fallback       bool    `json:"-"`                         // internal: generic fallback is not a semantic match
}

// NearMiss describes a candidate that nearly qualified but was edged out.
type NearMiss struct {
	PatternName string  `json:"pattern_name"`
	Score       float64 `json:"score"`
	WouldTipIf  string  `json:"would_tip_if"`
}

// ComposeSuggestion suggests a compose envelope pairing multiple patterns.
type ComposeSuggestion struct {
	Direction string   `json:"direction"`
	Patterns  []string `json:"patterns"`
	Rationale string   `json:"rationale"`
}

// RecommendResult is the output of Recommend.
type RecommendResult struct {
	Candidates              []Candidate         `json:"candidates"`
	UnsupportedVisual       string              `json:"unsupported_visual,omitempty"`
	ComposeSuggestions      []ComposeSuggestion `json:"compose_suggestions,omitempty"`
	QueryUnderstood         string              `json:"query_understood_as"`
	NearMisses              []NearMiss          `json:"near_misses,omitempty"`
	DisambiguatingQuestions []string            `json:"disambiguating_questions,omitempty"`
	// BeyondPatterns names a chart or diagram that scores competitively with
	// the top pattern. recommend_pattern cannot return it — its universe is the
	// named-pattern registry — so it says where the answer lives instead
	// (go-slide-creator-m2u2).
	BeyondPatterns *BeyondPatterns `json:"beyond_patterns,omitempty"`
	// NextToolCall points at recommend_visual when BeyondPatterns is set.
	NextToolCall *ToolCallSuggestion `json:"next_tool_call,omitempty"`
}

// rule maps keywords and content hints to a pattern with a base confidence.
type rule struct {
	pattern      string
	keywords     []string // any keyword match activates the rule
	baseScore    float64
	rationale    string
	itemMin      int // 0 = no constraint
	itemMax      int // 0 = no constraint
	needsCols    int // 0 = no constraint
	needsMetrics bool
}

// rules is the curated recommendation table. Order does not matter — all
// rules are evaluated and the top candidates are returned.
var rules = slices.Concat(kpiNupRules(), []rule{
	// Also match KPIs without explicit item count
	{
		pattern:   "kpi-3up",
		keywords:  []string{"kpi", "metric", "scorecard"},
		baseScore: 0.75,
		rationale: "3-up KPI layout; specify item_count for better ranking",
	},
	{
		pattern:   "kpi-4up",
		keywords:  []string{"kpi", "metric", "scorecard"},
		baseScore: 0.70,
		rationale: "4-up KPI layout; specify item_count for better ranking",
	},

	// KPI inline — compact horizontal bar for supporting context
	{
		pattern:      "kpi-inline",
		keywords:     []string{"kpi", "metric", "number", "stats", "statistic", "scorecard", "dashboard", "inline", "compact", "supporting"},
		baseScore:    0.80,
		rationale:    "Compact horizontal KPI bar (2-6 metrics) for supporting context, not hero content",
		itemMin:      2,
		itemMax:      6,
		needsMetrics: true,
	},
	{
		pattern:   "kpi-inline",
		keywords:  []string{"kpi inline", "compact kpi", "small kpi", "supporting metric"},
		baseScore: 0.85,
		rationale: "Inline KPI bar for supporting metrics alongside other content",
	},

	// Comparison
	{
		pattern:   "comparison-2col",
		keywords:  []string{"compare", "comparison", "versus", "vs", "pros", "cons", "pro/con", "advantages", "disadvantages", "tradeoff", "trade-off"},
		baseScore: 0.85,
		rationale: "Two-column comparison with optional headers, ideal for pros/cons or A vs B",
		needsCols: 2,
	},
	{
		pattern:   "comparison-2col",
		keywords:  []string{"compare", "comparison", "versus", "vs", "pros", "cons"},
		baseScore: 0.80,
		rationale: "Two-column comparison layout",
	},
	{
		pattern:   "comparison-2col",
		keywords:  []string{"risks and mitigations", "risk and mitigation", "risk mitigation"},
		baseScore: 0.78,
		rationale: "Pair each risk with its mitigation in two aligned columns",
	},
	{
		pattern:   "comparison-2col",
		keywords:  []string{"from-to rows", "from-to shifts", "row-mapped", "arrow per row", "one arrow per row"},
		baseScore: 0.88,
		rationale: "Row-mapped from → to shifts: comparison-2col with overrides.connectors draws an accent connector badge per row in a centre gutter",
	},

	// BMC
	{
		pattern:   "bmc-canvas",
		keywords:  []string{"bmc", "business model canvas", "osterwalder", "value proposition", "key partners", "key activities", "key resources", "customer segments", "revenue streams", "cost structure", "channels", "customer relationships"},
		baseScore: 0.95,
		rationale: "Purpose-built 9-block Business Model Canvas layout",
		itemMin:   9,
		itemMax:   9,
	},

	// Matrix
	{
		pattern:   "matrix-2x2",
		keywords:  []string{"matrix", "quadrant", "2x2", "positioning", "four quadrant", "eisenhower", "priority matrix", "impact effort", "magic quadrant", "bcg"},
		baseScore: 0.90,
		rationale: "2×2 quadrant matrix with axis labels, ideal for positioning and prioritization",
	},

	// Icon row — features, capabilities, pillars
	{
		pattern:   "icon-row",
		keywords:  []string{"icon", "feature", "pillar", "capability", "benefit", "value", "service", "offering", "step"},
		baseScore: 0.85,
		rationale: "Horizontal row of icon + caption pairs, good for 3-6 features or capabilities",
		itemMin:   2,
		itemMax:   8,
	},
	{
		pattern:   "icon-row",
		keywords:  []string{"icon", "feature", "pillar", "capability", "capabilities", "benefit"},
		baseScore: 0.70,
		rationale: "Icon + caption row for features or capabilities",
	},

	// Card grid — general-purpose grid of titled cards
	{
		pattern:   "card-grid",
		keywords:  []string{"pricing tier", "pricing plan", "subscription tier", "subscription plan", "plans and pricing"},
		baseScore: 0.88,
		rationale: "Pricing plans or subscription tiers as parallel titled cards",
	},
	{
		pattern:   "card-grid",
		keywords:  []string{"card", "grid", "cards", "tiles", "tile", "panel", "category", "team", "department"},
		baseScore: 0.80,
		rationale: "N×M grid of titled cards, flexible for any content that fits a card layout",
	},
	{
		pattern:   "card-grid",
		keywords:  []string{"overview", "summary", "categories"},
		baseScore: 0.60,
		rationale: "Card grid can organize categories or summary items",
	},
	{
		pattern:   "card-grid",
		keywords:  []string{"risks and mitigations", "risk and mitigation", "risk mitigation"},
		baseScore: 0.86,
		rationale: "One card per risk with its mitigation kept together",
	},
	{
		pattern:   "card-grid",
		keywords:  []string{"strategic priorities", "strategy priorities", "key priorities"},
		baseScore: 0.82,
		rationale: "Parallel priority cards when each priority has a short description",
	},

	// Timeline
	{
		pattern:   "timeline-horizontal",
		keywords:  []string{"timeline", "milestone", "chronological", "history", "evolution", "journey", "schedule"},
		baseScore: 0.90,
		rationale: "Linear horizontal timeline with stops, ideal for roadmaps and milestones",
	},

	// Pyramid
	{
		pattern:   "pyramid",
		keywords:  []string{"pyramid", "hierarchy", "layer", "maslow", "tiered", "funnel", "levels"},
		baseScore: 0.90,
		rationale: "Stacked trapezoid pyramid for hierarchies or layered models",
		itemMin:   3,
		itemMax:   5,
	},
	{
		pattern:   "pyramid",
		keywords:  []string{"pyramid", "hierarchy", "tiered"},
		baseScore: 0.75,
		rationale: "Pyramid hierarchy; specify item_count for better ranking",
	},

	// Concentric rings — the onion / layers-of-influence model
	{
		pattern:   "concentric-rings",
		keywords:  []string{"onion model", "onion diagram", "onion", "concentric", "nested layers", "nested circles", "nested rings", "layers of influence", "circles of influence", "spheres of influence", "core adjacent ecosystem", "core to ecosystem", "stacked venn"},
		baseScore: 0.93,
		rationale: "3-5 nested rings with the core innermost and every layer labelled on a side ladder",
		itemMin:   3,
		itemMax:   5,
	},
	{
		pattern:   "concentric-rings",
		keywords:  []string{"core and adjacent", "adjacent", "ecosystem", "inner circle", "outer ring", "must-have should-have could-have", "moscow"},
		baseScore: 0.72,
		rationale: "Concentric rings when the levels contain one another (core, adjacent, ecosystem)",
		itemMin:   3,
		itemMax:   5,
	},

	// Before/After
	{
		pattern:   "before-after",
		keywords:  []string{"before", "after", "current state", "future state", "from-to", "as-is", "to-be"},
		baseScore: 0.90,
		rationale: "Two-column before/after with transition chevron, ideal for state transformations",
		needsCols: 2,
	},
	{
		pattern:   "before-after",
		keywords:  []string{"before", "after"},
		baseScore: 0.80,
		rationale: "Before/after comparison layout",
	},

	// Before/After compact
	{
		pattern:   "before-after-compact",
		keywords:  []string{"before", "after", "compact", "brief", "small", "supporting"},
		baseScore: 0.80,
		rationale: "Compact before/after at ~60% height for brief transformations alongside other content",
		needsCols: 2,
	},
	{
		pattern:   "before-after-compact",
		keywords:  []string{"compact before", "small before", "brief transformation"},
		baseScore: 0.85,
		rationale: "Height-capped before/after for supporting context",
	},

	// State-shift hub — numbered today/future stage pairs around a central hub
	{
		pattern:   "state-shift-hub",
		keywords:  []string{"today vs future", "today vs. future", "today versus future", "today vs tomorrow", "current vs target", "current vs. target", "current versus target", "current vs target state", "state shift", "state-shift", "shift from today", "agentic state", "from-to shifts", "from-to stages"},
		baseScore: 0.92,
		rationale: "Central hub circle with 3-6 numbered today/future stage pairs orbiting it (left = today, right = future)",
		itemMin:   3,
		itemMax:   6,
	},
	{
		pattern:   "state-shift-hub",
		keywords:  []string{"from-to", "today", "target state", "future state", "shifts"},
		baseScore: 0.74,
		rationale: "State-shift hub when a today-vs-future contrast breaks into 3-6 numbered stage pairs",
		itemMin:   3,
		itemMax:   6,
	},

	// Cycle figure eight — two coupled loops on one path of 4-8 phases
	{
		pattern:   "cycle-figure-eight",
		keywords:  []string{"figure eight", "figure-eight", "figure of eight", "infinity loop", "infinity symbol", "devops loop", "devops", "build and run", "build-run", "two coupled", "coupled loops", "coupled cycles", "double loop", "two loops", "dual loop"},
		baseScore: 0.95,
		rationale: "Figure-eight loop: two coupled lobes on one continuous path of 4-8 numbered phases, labels in a column either side; needs the slide's width",
		itemMin:   4,
		itemMax:   8,
	},
	{
		pattern:   "cycle-figure-eight",
		keywords:  []string{"two cycles", "interlocking loops", "interlocking cycles", "linked loops", "linked cycles", "loops feed each other", "plan and deliver loop", "learn and scale loop"},
		baseScore: 0.86,
		rationale: "Figure-eight loop when two cycles hand over to each other at one crossing",
		itemMin:   4,
		itemMax:   8,
	},

	// Cycle ring — a closed ring of 4-8 phases
	{
		pattern:   "cycle-ring",
		keywords:  []string{"cycle", "pdca", "plan-do-check-act", "plan do check act", "continuous improvement", "lifecycle", "life cycle", "operating rhythm", "flywheel", "virtuous circle", "closed loop", "feedback loop", "recurring loop"},
		baseScore: 0.92,
		rationale: "Closed ring of 4-8 phase segments with numbered badges and outside labels for a cycle that repeats",
		itemMin:   4,
		itemMax:   8,
	},
	{
		pattern:   "cycle-ring",
		keywords:  []string{"cyclical", "recurring", "rhythm", "cadence", "loop back", "repeats", "iterative"},
		baseScore: 0.76,
		rationale: "Cycle ring when the phases recur and the last one leads back to the first",
		itemMin:   4,
		itemMax:   8,
	},

	// Radial hub — one central idea with 4-8 unordered spokes to satellites
	{
		pattern:   "radial-hub",
		keywords:  []string{"hub and spoke", "hub-and-spoke", "hub & spoke", "radial hub", "stakeholder map", "ecosystem map", "ecosystem around", "around the platform", "around the core", "around the hub", "capabilities around", "partners around", "everything connects to", "central platform with"},
		baseScore: 0.93,
		rationale: "Central hub circle with 4-8 spokes to labelled satellites: peers that all relate to one idea, with no order among them",
		itemMin:   4,
		itemMax:   8,
	},
	{
		pattern:   "radial-hub",
		keywords:  []string{"hub", "spokes", "ecosystem", "stakeholders", "orbit", "revolves around", "at the centre", "at the center", "central platform"},
		baseScore: 0.76,
		rationale: "Radial hub when 4-8 unordered items all relate to one central idea (use cycle-ring when they follow one another)",
		itemMin:   4,
		itemMax:   8,
	},

	// Cycle nodes — a closed loop of discrete steps joined by arrows
	{
		pattern:   "cycle-nodes",
		keywords:  []string{"sense decide act", "observe orient decide act", "ooda", "learning loop", "innovation loop", "improvement loop", "loop of steps", "cycle of steps", "discrete steps in a loop", "numbered circles"},
		baseScore: 0.90,
		rationale: "3-8 numbered circles on a ring joined by curved arrows: a loop of discrete steps that returns to its start, labels outside",
		itemMin:   3,
		itemMax:   8,
	},
	{
		pattern:   "cycle-nodes",
		keywords:  []string{"loop", "plan do check act", "feedback loop", "iterate"},
		baseScore: 0.70,
		rationale: "Cycle nodes when a sequence of 3-8 steps returns to its start",
		itemMin:   3,
		itemMax:   8,
	},

	// Cycle intake — linear steps that feed a recurring loop
	{
		pattern:   "cycle-intake",
		keywords:  []string{"onboarding then recurring", "intake into the cycle", "intake into the loop", "pipeline feeding the loop", "feeding the loop", "feeds the loop", "feeds the cycle", "acquire then retain loop", "then the recurring", "linear intake", "cycle with intake", "loop with intake", "intake then loop", "onboarding then the cycle", "loop fed by", "cycle fed by", "onboarding intake", "intake steps", "intake step"},
		baseScore: 0.94,
		rationale: "1-3 linear intake arrows feeding a recurring loop of 3-8 numbered phases: one-off steps lead into a cycle that then repeats",
		itemMin:   3,
		itemMax:   8,
	},
	{
		pattern:   "cycle-intake",
		keywords:  []string{"intake", "onboarding then", "then recurring", "entry into the cycle", "leads into a loop"},
		baseScore: 0.68,
		rationale: "Cycle intake when a short linear lead-in feeds a loop of 3-8 phases",
		itemMin:   3,
		itemMax:   8,
	},

	// Process flow
	{
		pattern:   "process-flow",
		keywords:  []string{"process", "flow", "workflow", "decision", "flowchart", "procedure", "step-by-step", "pipeline"},
		baseScore: 0.90,
		rationale: "Left-to-right process flow with steps and decision diamonds",
		itemMin:   3,
		itemMax:   8,
	},
	{
		pattern:   "process-flow",
		keywords:  []string{"process", "workflow", "flowchart"},
		baseScore: 0.75,
		rationale: "Process flow diagram",
	},

	// Process flow compact
	{
		pattern:   "process-flow-compact",
		keywords:  []string{"process", "flow", "workflow", "compact", "small", "supporting", "brief"},
		baseScore: 0.80,
		rationale: "Compact process flow at ~35% height for short-label steps alongside other content",
		itemMin:   3,
		itemMax:   8,
	},
	{
		pattern:   "process-flow-compact",
		keywords:  []string{"compact process", "small flow", "supporting process"},
		baseScore: 0.85,
		rationale: "Height-capped process flow for supporting context",
	},

	// Numbered step strip — ordered steps WITHOUT decision branching, with an
	// optional per-step detail zone. Routes ordered-steps & ToC away from
	// process-flow (which implies a flowchart with decision diamonds).
	{
		pattern:   "numbered-step-strip",
		keywords:  []string{"numbered steps", "ordered steps", "process steps", "step strip", "key steps", "stages", "how it works", "three steps", "four steps", "five steps", "phases without dates", "our approach", "the process in steps"},
		baseScore: 0.93,
		rationale: "Ordered numbered steps (3-7; chevron 3-6) without decision diamonds, with an optional per-step detail zone (chevron / stacked-box / toc styles)",
		itemMin:   3,
		itemMax:   7,
	},
	{
		pattern:   "numbered-step-strip",
		keywords:  []string{"table of contents", "toc", "agenda with detail", "annotated agenda", "numbered list with descriptions"},
		baseScore: 0.82,
		rationale: "High-polish numbered table-of-contents (toc style) with optional per-item descriptions",
		itemMin:   3,
		itemMax:   7,
	},
	{
		// Ordered-steps intent family (J2P-RECO-006): selection logic, criteria
		// steps, approval paths, and decision thresholds are ordered lists, not
		// branching flowcharts. They fire numbered-step-strip and — via
		// applyOrderedStepsRouting — demote process-flow when no branching/actor
		// term is present.
		pattern:   "numbered-step-strip",
		keywords:  []string{"selection process", "selection logic", "selection criteria", "step selection", "criteria steps", "ranked criteria", "approval path", "approval steps", "approval process", "decision thresholds", "decision criteria"},
		baseScore: 0.90,
		rationale: "Ordered selection / criteria / approval steps without branching — a numbered strip, not a decision-diamond flowchart",
		itemMin:   3,
		itemMax:   7,
	},
	{
		// A plain "N-step process" / procedure / sequence (go-slide-creator-tu35a):
		// RULES.md reserves a full-slide process-flow for a sequence that
		// branches, so a straight sequence is a numbered strip. Scored below
		// process-flow's base so a flow with decision points keeps process-flow
		// on top; processFlowDemotion drops process-flow under it otherwise.
		pattern:   "numbered-step-strip",
		keywords:  []string{"process", "steps", "step", "procedure", "sequence", "onboarding"},
		baseScore: 0.80,
		rationale: "A straight sequence of 3-7 steps with no decision points is a numbered strip; keep process-flow for a flow that branches",
		itemMin:   3,
		itemMax:   7,
	},

	// Process grid 2-row — double-track processes with two parallel rows sharing N columns
	{
		pattern:   "process-grid-2row",
		keywords:  []string{"parallel process", "parallel tracks", "two-track process", "double-track", "design and production", "strategy and execution", "two parallel workstreams", "paired process"},
		baseScore: 0.92,
		rationale: "Two parallel process lanes: a row label pointing into N interlocking phase chevrons per row (3-6 columns)",
		itemMin:   3,
		itemMax:   6,
	},
	{
		pattern:   "process-grid-2row",
		keywords:  []string{"parallel", "two tracks", "double track", "paired phases", "twin process"},
		baseScore: 0.72,
		rationale: "Two-row process grid when two workstreams share the same phase columns",
	},

	// Value chain — Porter-style horizontal sequence with descriptions
	{
		pattern:   "value-chain",
		keywords:  []string{"value chain", "porter", "supply chain", "operations chain", "primary activities", "support activities"},
		baseScore: 0.92,
		rationale: "Porter-style value chain with 4-10 equal-width step columns (label + description) and arrow connectors",
		itemMin:   4,
		itemMax:   10,
	},
	{
		pattern: "value-chain",
		// Refined-consulting bias (J2P-STYLE-008): an operational sequence with
		// per-step descriptions is a value-chain, above card-grid's 0.80 fallback.
		keywords:  []string{"value chain", "supply chain", "operations chain"},
		baseScore: 0.82,
		rationale: "Value-chain pattern for left-to-right operational sequences with per-step descriptions",
	},

	// Risk heat map — named risks on a likelihood × impact grid
	// (go-slide-creator-ec74l).
	{
		pattern:   "risk-heatmap",
		keywords:  []string{"risk heat map", "risk heatmap", "risk matrix", "heat map of risks", "likelihood x impact", "likelihood and impact", "likelihood vs impact", "likelihood by impact", "probability and impact", "probability x impact", "impact and likelihood", "top risks by likelihood"},
		baseScore: 0.94,
		rationale: riskHeatmapRationale,
	},

	// Capability heatmap — activities under 3-8 functions, coloured by tier
	{
		pattern:   "capability-heatmap",
		keywords:  []string{"capability heatmap", "capability heat map", "capability map", "automation heatmap", "automation potential", "automation potential by function", "ai potential by function", "ai potential", "heatmap by function", "activity heatmap", "value chain matrix", "function heatmap"},
		baseScore: 0.92,
		rationale: "Function columns with pointed headers over activity cells filled by rating tier (2-4 levels), with a tier legend",
		itemMin:   3,
		itemMax:   8,
	},
	{
		pattern: "capability-heatmap",
		// A bare "heatmap" usually means a numeric intensity chart; the
		// pattern sits just under recommend_visual's heatmap diagram (0.88)
		// and above card-grid's 0.80 fallback.
		keywords:  []string{"heatmap", "heat map", "by function", "capability assessment"},
		baseScore: 0.82,
		rationale: "Capability-heatmap when activities grouped by function are rated on a short scale and colour carries the rating",
	},

	// Framework grid — labelled dimension rows of titled lever cards
	{
		pattern:   "framework-grid",
		keywords:  []string{"framework grid", "change management framework", "levers by dimension", "levers per dimension", "people process technology", "people, process, technology", "operating model framework", "dimension rows", "transformation framework"},
		baseScore: 0.92,
		rationale: "Framework grid: 2-6 labelled dimension rows, each with 1-4 titled lever cards",
		itemMin:   2,
		itemMax:   6,
	},
	{
		pattern:   "framework-grid",
		keywords:  []string{"framework", "levers", "building blocks", "dimensions"},
		baseScore: 0.80,
		rationale: "Framework-grid when a framework groups short titled levers under named dimension rows",
	},

	// Waterfall bridge — P&L walk / cost-driver decomposition
	{
		pattern:   "waterfall-bridge",
		keywords:  []string{"waterfall", "bridge chart", "p&l walk", "pl walk", "p and l walk", "cost bridge", "cost driver bridge", "gap to target", "variance bridge", "ebitda bridge", "revenue bridge", "margin walk"},
		baseScore: 0.92,
		rationale: "Waterfall / bridge bar chart showing how components sum to a total, with floating delta bars and auto-computed subtotals (3-10 columns)",
		itemMin:   3,
		itemMax:   10,
	},
	{
		pattern:   "waterfall-bridge",
		keywords:  []string{"waterfall", "bridge", "components", "decomposition", "drivers"},
		baseScore: 0.74,
		rationale: "Waterfall-bridge when content reconciles a start total to an end total via positive/negative components",
	},

	// Driver tree — hierarchical metric decomposition with root → branches → leaves
	{
		pattern:   "driver-tree",
		keywords:  []string{"driver tree", "value driver tree", "cost driver tree", "metric decomposition", "value decomposition", "kpi tree", "kpi decomposition", "benefit decomposition", "revenue tree", "cost tree", "net benefits tree"},
		baseScore: 0.92,
		rationale: "Hierarchical driver tree: root metric → 2-4 branches → 1-4 leaf items each, with optional per-branch annotations and connector lines",
		itemMin:   2,
		itemMax:   4,
	},
	{
		pattern: "driver-tree",
		// Refined-consulting bias (J2P-STYLE-008): value/cost decomposition is a
		// driver-tree, not a card-grid. Lifted above card-grid's 0.80 fallback.
		keywords:  []string{"driver", "drivers", "value driver", "value drivers", "cost driver", "cost drivers", "decompose", "decomposition", "breakdown", "contributors"},
		baseScore: 0.82,
		rationale: "Driver-tree when content reads as 'metric X = sum of branch metrics, each backed by 1-4 leaf items', preferred over card-grid for value/cost decomposition",
	},

	// Horizontal bar with callouts — ranked horizontal bars with per-bar insight
	{
		pattern:   "horizontal-bar-with-callouts",
		keywords:  []string{"ranked horizontal", "horizontal bars", "vendor scoring", "vendor scorecard", "weighted scorecard", "weighted scoring", "weighted criteria", "opportunity sizing", "driver list", "ranked drivers", "ranked vendors", "bar with insight", "bars with callouts", "per-bar callout", "per-bar insight", "share of effort", "bars sized by share", "proportional bars", "stepped bars", "share bars", "split of effort"},
		baseScore: 0.92,
		rationale: "Ranked horizontal bars (3-8) with one accent-anchored insight callout per bar — the refined consulting layout for weighted scorecards and ranked comparisons",
		itemMin:   3,
		itemMax:   8,
	},
	{
		pattern: "horizontal-bar-with-callouts",
		// Refined-consulting bias (J2P-STYLE-008): weighted/ranked scoring intents
		// belong on this polished layout, not a generic card-grid. baseScore is
		// lifted above card-grid's 0.80 fallback so generic "cards"/"ranking"
		// wording still routes to bar-with-callouts.
		keywords:  []string{"ranked", "vendor", "opportunity", "driver", "scorecard", "ranking", "weighted", "rated", "rating", "scored", "bars"},
		baseScore: 0.82,
		rationale: "Horizontal bar comparison pattern with per-item insights, preferred over card-grid for ranked or weighted-scoring content",
	},
	{
		// A share split that needs a label and a line of meaning per segment
		// (10 / 20 / 70): below the pie and donut charts, which stay first for
		// the bare question (go-slide-creator-kqxee).
		pattern:   "horizontal-bar-with-callouts",
		keywords:  []string{"share by segment", "share per segment", "split by segment"},
		baseScore: 0.6,
		rationale: "Bars sized by each segment's share, one labelled callout per bar, when every segment needs a line of meaning",
		itemMin:   3,
		itemMax:   8,
	},

	// Journey maturity model — N-stage horizontal maturity ladder with current-state marker
	{
		pattern:   "journey-maturity-model",
		keywords:  []string{"maturity model", "maturity ladder", "maturity stages", "maturity progression", "capability maturity", "digital maturity", "transformation maturity"},
		baseScore: 0.92,
		rationale: "Horizontal maturity ladder with 3-6 named stages, per-stage description, and a 'where we are' marker for the current state",
		itemMin:   3,
		itemMax:   6,
	},
	{
		pattern: "journey-maturity-model",
		// Refined-consulting bias (J2P-STYLE-008): staged maturity/progression
		// belongs on the maturity ladder, above card-grid's 0.80 fallback.
		keywords:  []string{"customer journey", "transformation journey", "maturity assessment", "maturity curve", "maturity stage", "capability progression", "stage progression", "where we are", "current state"},
		baseScore: 0.82,
		rationale: "Maturity-journey ladder when content describes ordered stages with descriptions and highlights a single present state",
		itemMin:   3,
		itemMax:   6,
	},

	// Swimlane
	{
		pattern:   "swimlane",
		keywords:  []string{"swimlane", "swim lane", "cross-functional", "raci", "handoff", "handover", "actors", "responsibility"},
		baseScore: 0.90,
		rationale: "Horizontal swimlane diagram with actors and process steps per lane",
	},
	{
		pattern:   "swimlane",
		keywords:  []string{"swimlane", "cross-functional"},
		baseScore: 0.75,
		rationale: "Cross-functional swimlane process diagram",
	},

	// Roadmap phased
	{
		pattern:   "roadmap-phased",
		keywords:  []string{"phased", "release plan", "workstream", "multi-phase", "gantt"},
		baseScore: 0.92,
		rationale: "Phased roadmap with workstreams across time periods, ideal for quarterly planning",
	},
	{
		pattern:   "roadmap-phased",
		keywords:  []string{"roadmap phased", "phased roadmap", "quarterly roadmap"},
		baseScore: 0.85,
		rationale: "Multi-phase roadmap with workstreams",
	},

	// Phase roadmap — single-track phases with timeline bar, dates, descriptions
	{
		pattern:   "phase-roadmap",
		keywords:  []string{"phase roadmap", "phased plan", "program phases", "delivery phases", "project phases", "implementation phases", "rollout phases", "phase plan"},
		baseScore: 0.92,
		rationale: "Single-track phased roadmap with timeline bar, date ranges, per-phase descriptions, and optional milestones",
		itemMin:   3,
		itemMax:   6,
	},
	{
		pattern: "phase-roadmap",
		// Refined-consulting bias (J2P-STYLE-008): a described phase plan is a
		// phase-roadmap, above card-grid's 0.80 fallback.
		keywords:  []string{"phases", "milestone", "milestones", "active phase", "current phase", "phase timeline", "phase callouts"},
		baseScore: 0.82,
		rationale: "Phase-roadmap when content names project phases with dates and short descriptions; supports a highlighted active phase and per-phase milestone callouts",
		itemMin:   3,
		itemMax:   6,
	},
	{
		pattern:   "phase-roadmap",
		keywords:  []string{"in-parallel workstreams", "in parallel workstreams", "workstreams in parallel", "cross-cutting workstreams", "parallel_tracks"},
		baseScore: 0.90,
		rationale: "Phased roadmap whose cross-cutting workstreams run in parallel under the phases: phase-roadmap parallel_tracks draws full-width \"In parallel\" bars",
		itemMin:   3,
		itemMax:   6,
	},

	// Architecture stack
	{
		pattern:   "arch-stack",
		keywords:  []string{"architecture", "stack", "layer", "infrastructure", "tech stack", "platform"},
		baseScore: 0.90,
		rationale: "Architecture stack diagram with labeled tiers and optional cross-cutting side rails",
	},
	{
		pattern:   "arch-stack",
		keywords:  []string{"architecture", "stack"},
		baseScore: 0.75,
		rationale: "Layered architecture stack diagram",
	},

	// Stat hero — single big number emphasis
	{
		pattern:      "stat-hero",
		keywords:     []string{"hero", "big number", "headline", "stats", "statistic", "metric", "single metric", "tam", "revenue", "total", "highlight"},
		baseScore:    0.90,
		rationale:    "Full-bleed single oversized number with one-line context, for maximum emphasis",
		itemMax:      1,
		needsMetrics: true,
	},
	{
		pattern:   "stat-hero",
		keywords:  []string{"hero", "emphasis", "single", "highlight", "one number"},
		baseScore: 0.75,
		rationale: "Single-stat hero slide for maximum visual impact",
	},

	// Hero detail — hero stat + supporting details
	{
		pattern:      "hero-detail",
		keywords:     []string{"hero detail", "hero breakdown", "big number detail", "stat detail", "hero supporting", "headline detail"},
		baseScore:    0.90,
		rationale:    "Hero statistic at top with 2-4 supporting detail cards below — ideal for presenting a key metric with context",
		itemMin:      2,
		itemMax:      4,
		needsMetrics: true,
	},
	{
		pattern:   "hero-detail",
		keywords:  []string{"hero", "detail", "breakdown", "supporting", "context"},
		baseScore: 0.70,
		rationale: "Big hero metric with supporting detail cards for breakdown context",
	},

	// Pull quote — testimonial or emphasis quote
	{
		pattern:   "pull-quote",
		keywords:  []string{"quote", "testimonial", "pull-quote", "pullquote", "citation", "endorsement", "customer voice", "executive quote"},
		baseScore: 0.92,
		rationale: "Italic quote block with attribution, ideal for testimonials or key takeaways",
	},
	{
		pattern:   "pull-quote",
		keywords:  []string{"quote", "testimonial"},
		baseScore: 0.80,
		rationale: "Pull-quote block with attribution line",
	},

	// Agenda — table of contents
	{
		pattern:   "agenda",
		keywords:  []string{"agenda", "table of contents", "toc", "outline", "sections", "chapter list"},
		baseScore: 0.92,
		rationale: "Numbered section list for agenda or table-of-contents slides",
		itemMin:   2,
		itemMax:   10,
	},
	{
		pattern:   "agenda",
		keywords:  []string{"agenda", "table of contents", "toc"},
		baseScore: 0.80,
		rationale: "Agenda slide with numbered sections",
	},

	// Agenda with images — agenda rows with image/quote previews
	{
		pattern:   "agenda-with-images",
		keywords:  []string{"agenda with images", "agenda with photos", "visual agenda", "agenda preview", "illustrated agenda", "agenda with thumbnails"},
		baseScore: 0.92,
		rationale: "Numbered agenda rows with title/subtitle and image (or quote) placeholders alongside each section",
		itemMin:   3,
		itemMax:   6,
	},
	{
		pattern:   "agenda-with-images",
		keywords:  []string{"agenda", "table of contents", "section overview"},
		baseScore: 0.74,
		rationale: "Agenda-with-images when each section needs a visual preview alongside the title",
		itemMin:   3,
		itemMax:   6,
	},

	// Team bios — photo placeholder + name/role/bio cards (1-8 members)
	{
		pattern:   "team-bios",
		keywords:  []string{"team", "our people", "our team", "team page", "team bios", "team biographies", "team profiles", "team introductions", "meet the team", "leadership team", "advisors", "engagement team"},
		baseScore: 0.92,
		rationale: "Team / 'Our People' card grid with photo placeholder above name + role + short bio, up to 4 cards per row",
		itemMin:   1,
		itemMax:   8,
	},
	{
		pattern:   "team-bios",
		keywords:  []string{"team", "people", "bios", "profiles", "leadership"},
		baseScore: 0.75,
		rationale: "Team-bios when the slide introduces named people with roles and short biographies",
		itemMin:   1,
		itemMax:   8,
	},

	// Dual org ladder — two parallel org columns for joint-venture team slides
	{
		pattern:   "dual-org-ladder",
		keywords:  []string{"dual org", "dual-org", "joint venture", "joint-venture", "client and consultant", "client and consulting", "client/consultant", "two org", "two-org", "paired teams", "paired org", "two organisations", "two organizations"},
		baseScore: 0.92,
		rationale: "Two parallel org columns with paired role cards and an org-name header above each column",
		itemMin:   2,
		itemMax:   6,
	},
	{
		pattern:   "dual-org-ladder",
		keywords:  []string{"engagement team", "team pairs", "client team", "joint team", "partner team"},
		baseScore: 0.78,
		rationale: "Dual-org-ladder when two organisations share an engagement and matched roles align horizontally",
		itemMin:   2,
		itemMax:   6,
	},

	// Contact directory — grouped rows of headshot + name + title (≤24 people)
	{
		pattern:   "contact-directory",
		keywords:  []string{"contacts", "key contacts", "contact list", "contact directory", "directory", "who to call", "who to contact", "points of contact", "point of contact", "regional contacts", "office contacts", "people directory"},
		baseScore: 0.93,
		rationale: "Key-contacts directory: groups (regions / practices) with rows of circular headshots, names and titles — no bios",
		itemMin:   1,
		itemMax:   24,
	},

	// Text sidebar — narrative intro page with one key-message panel
	{
		pattern:   "text-sidebar",
		keywords:  []string{"introduction", "intro page", "intro slide", "foreword", "preface", "key message sidebar", "sidebar message", "narrative intro", "introductory text", "context page", "letter from"},
		baseScore: 0.93,
		rationale: "Prose introduction (heading, 1–4 paragraphs, optional bullets) beside a sidebar panel stating one large key message",
	},
	{
		pattern:   "text-sidebar",
		keywords:  []string{"paragraphs", "prose", "narrative", "sidebar", "overview text"},
		baseScore: 0.76,
		rationale: "text-sidebar when a slide is mostly running text with one message worth pulling out",
	},

	// Quote cluster — 2-8 attributed stakeholder quotes
	{
		pattern:   "quote-cluster",
		keywords:  []string{"voice of customer", "voice of the customer", "voc", "stakeholder quotes", "customer quotes", "user quotes", "quote cluster", "quote wall", "stakeholder voices", "research quotes", "interview quotes", "what customers said"},
		baseScore: 0.92,
		rationale: "Paired columns for two, or a cluster of up to eight attributed stakeholder quotes",
		itemMin:   3,
		itemMax:   8,
	},
	{
		pattern:   "quote-cluster",
		keywords:  []string{"quotes", "testimonials", "stakeholders"},
		baseScore: 0.78,
		rationale: "Quote-cluster when multiple attributed quotes need to share a slide",
		itemMin:   3,
		itemMax:   8,
	},

	// Stylish panels — pillars, capabilities, workstreams
	{
		pattern:   "stylish-panels",
		keywords:  []string{"pillar", "capability", "workstream", "service", "department", "panel", "stylish", "strategic priorities", "strategy priorities", "key priorities"},
		baseScore: 0.85,
		rationale: "Accent-banded panels with ribbon headers, ideal for 3-5 pillars, capabilities, or workstreams with bullet details",
		itemMin:   3,
		itemMax:   5,
	},
	{
		pattern: "stylish-panels",
		// Refined-consulting bias (J2P-STYLE-008): pillar/capability bullets
		// belong on stylish-panels, above card-grid's 0.80 fallback.
		keywords:  []string{"pillar", "pillar bullets", "capability", "capabilities with bullets", "workstream", "panel"},
		baseScore: 0.82,
		rationale: "Stylish panel layout for titled content blocks with bullet lists, preferred over card-grid for pillar / capability bullets",
	},

	// Strategy house — objective banner + pillars + foundation
	{
		pattern:   "strategy-house",
		keywords:  []string{"strategy house", "house diagram", "strategic house", "pillars and foundation", "objective and pillars", "temple diagram", "mckinsey house"},
		baseScore: 0.92,
		rationale: "Strategy house framework with an objective banner, 3-6 pillars, and a foundation row of enablers",
		itemMin:   3,
		itemMax:   5,
	},
	{
		pattern: "strategy-house",
		// Refined-consulting bias (J2P-STYLE-008): governance/strategy pillars
		// belong on a strategy-house, above card-grid's 0.80 fallback.
		keywords:  []string{"strategy", "foundation", "objective", "pillar", "pillars", "house"},
		baseScore: 0.82,
		rationale: "Strategy-house pattern when content has an objective above pillars above a foundation",
		itemMin:   3,
		itemMax:   5,
	},
	{
		pattern:   "strategy-house",
		keywords:  []string{"strategic priorities", "strategy priorities"},
		baseScore: 0.76,
		rationale: "Use a strategy house if the priorities share an objective and a foundation",
		itemMin:   3,
		itemMax:   5,
	},

	// chart-insights-split — chart on the left, narrative bullets on the right
	{
		pattern:   "chart-insights-split",
		keywords:  []string{"chart with insights", "chart and takeaways", "data with narrative", "chart commentary", "data and interpretation", "chart annotated", "chart explained"},
		baseScore: 0.92,
		rationale: "Chart paired with 2–6 narrative takeaway bullets on the same slide",
		itemMin:   2,
		itemMax:   6,
	},
	{
		pattern:      "chart-insights-split",
		keywords:     []string{"insight", "insights", "interpretation", "key takeaways", "commentary", "what this shows"},
		baseScore:    0.74,
		rationale:    "chart-insights-split when a chart is paired with narrative takeaways",
		itemMin:      2,
		itemMax:      6,
		needsMetrics: true,
	},

	// SCQA executive summary — 4-row Situation/Complication/Questions/Answer
	{
		pattern:   "scqa-summary",
		keywords:  []string{"scqa", "situation complication", "executive summary", "problem framing", "minto", "pyramid principle", "mckinsey summary"},
		baseScore: 0.92,
		rationale: "Four-row Situation / Complication / Questions / Answer executive summary",
	},
	{
		pattern:   "scqa-summary",
		keywords:  []string{"summary", "framing", "situation", "complication", "question", "answer", "narrative arc"},
		baseScore: 0.74,
		rationale: "SCQA pattern when the slide opens with situation/complication and resolves with questions/answer",
	},

	// table-highlight — options × criteria evaluation matrix (Harvey balls / RAG)
	{
		pattern:   "table-highlight",
		keywords:  []string{"harvey ball", "harvey balls", "evaluation matrix", "options vs criteria", "options against criteria", "option evaluation", "decision matrix", "scoring matrix", "criteria matrix", "rag status", "rag table", "red amber green", "vendor evaluation", "vendor assessment", "options assessment"},
		baseScore: 0.93,
		rationale: "Options × criteria matrix scored with Harvey balls, RAG dots or short values, with the recommended option highlighted",
		itemMin:   2,
		itemMax:   6,
	},
	{
		pattern:   "table-highlight",
		keywords:  []string{"evaluate options", "assess options", "criteria", "shortlist", "scorecard", "status by workstream"},
		baseScore: 0.8,
		rationale: "table-highlight when several options are rated on shared criteria (not a two-option prose comparison)",
		itemMin:   2,
		itemMax:   6,
	},
	{
		pattern:   "table-highlight",
		keywords:  []string{"risks and mitigations", "risk and mitigation", "risk mitigation"},
		baseScore: 0.72,
		rationale: "Risk matrix when risks also have comparable severity or status scores",
		itemMin:   2,
		itemMax:   6,
	},
	// A status board — risk appetite, RAG results by domain, controls tested
	// with exceptions — is rows rated on a status scale with the breached /
	// red rows highlighted: the option_matrix kind with scale rag
	// (go-slide-creator-ux1fl).
	{
		pattern:   "table-highlight",
		keywords:  statusBoardKeywords,
		baseScore: 0.94,
		rationale: statusBoardRationale,
		itemMin:   2,
		itemMax:   6,
	},
	{
		pattern:   "table-highlight",
		keywords:  []string{"status", "rag", "amber", "limit", "limits", "threshold", "thresholds", "exceptions", "rating", "ratings", "breach", "breaches"},
		baseScore: 0.78,
		rationale: "table-highlight when each row carries a status, rating or limit beside its figures (rag scale: red / amber / green)",
		itemMin:   2,
		itemMax:   6,
	},

	// image-text-split — one photo beside a narrative column (case study)
	{
		pattern:   "image-text-split",
		keywords:  []string{"case study", "customer story", "photo and text", "image and text", "image beside text", "picture with text", "site visit", "product spotlight", "photo with bullets", "image with bullets", "success story"},
		baseScore: 0.92,
		rationale: "One image (photo / screenshot) beside a heading, short narrative and optional result metrics",
	},
	// A picture with callouts pointing at parts of it: the DeckSpec image_case
	// kind compiles to this pattern and anchors its callouts on the picture
	// (go-slide-creator-n3j96).
	{
		pattern:   "image-text-split",
		keywords:  []string{"screenshot with callout", "screenshot callout", "callouts on a screenshot", "callouts on the screenshot", "annotated screenshot", "annotate a screenshot", "annotate the screenshot", "annotated image", "annotated photo", "image with callout", "picture with callout", "photo with callout", "callouts pointing", "labelled screenshot", "labeled screenshot"},
		baseScore: 0.95,
		rationale: "A screenshot or photo with callouts pointing at parts of it: image_case callouts [{label, x, y}] are anchored on the picture and stay on their point under any crop or template",
	},
	{
		pattern:   "image-text-split",
		keywords:  []string{"photo", "image", "picture", "screenshot", "spotlight", "showcase"},
		baseScore: 0.76,
		rationale: "image-text-split when a single visual needs a short narrative next to it",
	},

	// metric-list — vertical stack of 3-7 big values with a label each
	{
		pattern:   "metric-list",
		keywords:  []string{"metric list", "metrics list", "stat stack", "stats stack", "stacked stats", "stacked metrics", "by the numbers", "numbers list", "list of numbers", "proof points", "metric column", "stat column", "number stack"},
		baseScore: 0.93,
		rationale: "Vertical stack of 3–7 big accent values, each with a one-line label and optional detail, optionally closed by a callout banner",
		itemMin:   3,
		itemMax:   7,
	},
	{
		pattern:      "metric-list",
		keywords:     []string{"metrics", "stats", "statistics", "numbers", "figures", "data points"},
		baseScore:    0.72,
		rationale:    "metric-list when several numbers each need a label and a line of context, read top to bottom rather than as side-by-side cards",
		itemMin:      5,
		itemMax:      7,
		needsMetrics: true,
	},

	// next-steps — closing action rows (action / owner / date) + decisions band
	{
		pattern:   "next-steps",
		keywords:  []string{"next steps", "next-steps", "action plan", "actions and owners", "owners and dates", "action owner date", "decisions requested", "decisions required", "the ask", "way forward", "closing slide", "call to action"},
		baseScore: 0.93,
		rationale: "Closing slide: 2–6 numbered actions with owner and date, plus a 'Decisions requested' band — the closer a consulting deck ends on instead of 'Thank you'",
		itemMin:   2,
		itemMax:   6,
	},

	// labeled-rows — keyword label block beside body text, 2-6 rows
	{
		pattern:   "labeled-rows",
		keywords:  []string{"why what how", "why / what / how", "why-what-how", "labeled rows", "labelled rows", "row labels", "label rows", "keyword rows", "labeled list", "labelled list", "adopt adapt", "label and description rows", "rows with labels"},
		baseScore: 0.93,
		rationale: "2–6 rows, each a keyword label block (WHY / WHAT / HOW, Smarter / Faster / Leaner) beside 1–4 lines of body text",
		itemMin:   2,
		itemMax:   6,
	},
	{
		pattern:   "labeled-rows",
		keywords:  []string{"themes", "benefits", "dimensions"},
		baseScore: 0.70,
		rationale: "labeled-rows when each theme is a short keyword followed by a sentence or two of explanation",
		itemMin:   2,
		itemMax:   6,
	},
	// One finding / issue / observation on its own structured slide: each
	// part (what we found, why it matters, the action, owner, due date) is a
	// labelled row (go-slide-creator-ux1fl).
	{
		pattern:   "labeled-rows",
		keywords:  singleFindingKeywords,
		baseScore: 0.94,
		rationale: singleFindingRationale,
		itemMin:   2,
		itemMax:   6,
	},
	{
		pattern:   "labeled-rows",
		keywords:  []string{"finding", "observation", "observations", "implication", "implications", "root cause", "due date", "agreed action", "agreed actions", "recommendation"},
		baseScore: 0.74,
		rationale: "labeled-rows when a finding or observation is laid out as labelled parts (finding / implication / action / owner) rather than bullets",
		itemMin:   2,
		itemMax:   6,
	},

	// exec-summary — 3-5 bold lead-in statements with support (answer-first)
	{
		pattern:   "exec-summary",
		keywords:  []string{"key messages", "key message", "lead-in", "lead-ins", "lead in statements", "bold statements", "headline messages", "answer first", "answer-first", "summary of findings", "key findings summary", "top findings"},
		baseScore: 0.93,
		rationale: "Executive summary as 3–5 bold lead-in conclusions, each with one supporting sentence",
		itemMin:   3,
		itemMax:   5,
	},
	{
		pattern:   "exec-summary",
		keywords:  []string{"key findings", "main points", "conclusions", "main messages", "summary points"},
		baseScore: 0.78,
		rationale: "exec-summary when a summary slide states several conclusions with brief evidence (not an SCQA arc)",
		itemMin:   3,
		itemMax:   5,
	},
})

// Recommend scores all rules against the given intent and content hints,
// returning up to maxCandidates results. If no candidate scores above 0.5,
// an empty candidates list is returned.
//
// opts may be nil. When opts.PreferVariety is true, patterns appearing in
// opts.RecentPatterns receive a decay penalty (each occurrence reduces the
// score by 0.15, cumulative) and a diversity bonus candidate (the strongest
// unused pattern) is injected if one exists.
func Recommend(reg *Registry, intent string, hints *ContentHints, maxCandidates int, opts ...*RecommendOptions) RecommendResult {
	if maxCandidates <= 0 {
		maxCandidates = 3
	}
	if hints == nil {
		hints = &ContentHints{}
	}
	var options *RecommendOptions
	if len(opts) > 0 && opts[0] != nil {
		options = opts[0]
	}

	intentLower, numberFree := stripNumberFree(strings.ToLower(intent))
	if unsupported := unsupportedVisualIntent(intentLower); unsupported != "" {
		return RecommendResult{
			Candidates:        []Candidate{},
			QueryUnderstood:   summarizeIntent(intentLower, hints) + ". " + unsupportedVisualRecipe(unsupported),
			UnsupportedVisual: unsupported,
		}
	}

	// Build recency count map.
	recencyCount := make(map[string]int)
	if options != nil {
		for _, p := range options.RecentPatterns {
			recencyCount[p]++
		}
	}

	applyVariety := options != nil && options.PreferVariety && len(recencyCount) > 0

	// Explicit-candidates mode: rank only the supplied shortlist with no
	// threshold cutoff, no truncation, no near-misses, no diversity injection.
	if options != nil && len(options.Candidates) > 0 {
		return recommendOnlyCandidates(reg, intentLower, hints, options.Candidates, recencyCount, applyVariety)
	}

	// Score and deduplicate rules.
	flat := scoreAndDedup(intentLower, hints)
	if numberFree {
		for i := range flat {
			if isNumberLedPattern(flat[i].rule.pattern) {
				flat[i].score = max(0, flat[i].score-numberFreePenalty)
			}
		}
	}

	// Apply recency decay penalty when variety is requested.
	if applyVariety {
		applyRecencyDecay(flat, recencyCount)
	}

	// Apply density-class preference when the caller provides a density hint.
	if hints.DensityHint != "" && reg != nil {
		applyDensityPreference(flat, reg, hints.DensityHint)
	}

	// Sort by score descending.
	sort.Slice(flat, func(i, j int) bool {
		if flat[i].score != flat[j].score {
			return flat[i].score > flat[j].score
		}
		return flat[i].rule.pattern < flat[j].rule.pattern
	})

	// Collect near misses before truncation.
	nearMisses := collectNearMisses(flat, hints)

	// Find diversity bonus candidate.
	var diversityCandidate *scored
	if applyVariety {
		diversityCandidate = findDiversityCandidate(flat, recencyCount)
	}

	// Truncate and filter.
	if len(flat) > maxCandidates {
		flat = flat[:maxCandidates]
	}

	result := RecommendResult{
		QueryUnderstood: summarizeIntent(intentLower, hints),
	}
	for _, c := range flat {
		if c.score < 0.5 {
			continue
		}
		result.Candidates = append(result.Candidates, Candidate{
			PatternName:    c.rule.pattern,
			Score:          math.Round(c.score*100) / 100,
			Rationale:      c.rule.rationale,
			ConfidenceBand: confidenceBand(c.score),
			DiversityBonus: c.diversityBonus,
		})
	}

	// Inject diversity bonus if not already present.
	injectDiversityBonus(&result, diversityCandidate)
	if len(result.Candidates) == 0 {
		result.Candidates = append(result.Candidates, fallbackCandidate(reg, hints, recencyCount, applyVariety))
	}

	if len(nearMisses) > 2 {
		nearMisses = nearMisses[:2]
	}
	result.NearMisses = nearMisses
	result.DisambiguatingQuestions = suggestDisambiguatingQuestions(hints, intentLower, result.Candidates)

	// Suggest compose pairings for compound intents.
	result.ComposeSuggestions = suggestCompose(intentLower, hints)

	// A chart or diagram may be the real answer, and this tool cannot return
	// one. Say so rather than reporting high confidence in a pattern.
	applyBeyondPatterns(&result, reg, intent, hints, opts...)

	return result
}

// unsupportedVisualIntent identifies a requested diagram with no renderer or
// registered pattern. A generic flow match must not stand in for a Sankey.
func unsupportedVisualIntent(intentLower string) string {
	for _, word := range strings.FieldsFunc(intentLower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}) {
		if word == "sankey" {
			return "sankey"
		}
	}
	return ""
}

// fallbackCandidate gives an underspecified but supported request a starting
// layout rather than an empty answer. It is intentionally low-confidence:
// item count and density alone cannot establish the content's structure.
func fallbackCandidate(reg *Registry, hints *ContentHints, recencyCount map[string]int, preferVariety bool) Candidate {
	name := "card-grid"
	reason := "Flexible titled cards for an unspecified set of items; clarify the content structure for a stronger match"
	switch {
	case hints.HasMetrics && hints.ItemCount == 1:
		name, reason = "stat-hero", "One numeric item can be a hero statistic; clarify the metric and context"
	case hints.ItemCount == 2:
		name, reason = "comparison-2col", "Two items can be shown side by side; clarify whether they are alternatives"
	case hints.ItemCount >= 3 && hints.ItemCount <= 5 && hints.DensityHint == "high":
		name, reason = "stylish-panels", "Detailed items can use titled panels; clarify whether each has supporting bullets"
	}
	if reg != nil {
		if _, ok := reg.Get(name); !ok {
			name = "card-grid"
			reason = "Flexible titled cards for an unspecified set of items; clarify the content structure for a stronger match"
		}
	}
	if preferVariety && recencyCount[name] > 0 {
		for _, alternative := range []string{"stylish-panels", "comparison-2col", "card-grid"} {
			if recencyCount[alternative] > 0 || alternative == name {
				continue
			}
			if hints.ItemCount > 0 {
				if alternative == "stylish-panels" && (hints.ItemCount < 3 || hints.ItemCount > 5) {
					continue
				}
				if alternative == "comparison-2col" && hints.ItemCount != 2 {
					continue
				}
			}
			if reg != nil {
				if _, ok := reg.Get(alternative); !ok {
					continue
				}
			}
			name = alternative
			reason = "Low-confidence alternative to a recently repeated layout; clarify the content structure"
			break
		}
	}
	return Candidate{PatternName: name, Score: 0.5, Rationale: reason, ConfidenceBand: confidenceLow, Fallback: true}
}

// recommendOnlyCandidates ranks an explicit list of pattern names against the
// intent/hints. Threshold cutoff, truncation, near-miss collection, and
// diversity-bonus injection are skipped — every supplied name is returned.
//
// Names that match no rule are still returned with score 0 and a
// rationale noting the absence; this lets agents see "you asked for X but it
// has no scoring rule" rather than silently dropping the candidate.
func recommendOnlyCandidates(reg *Registry, intentLower string, hints *ContentHints, names []string, recencyCount map[string]int, applyVariety bool) RecommendResult {
	flat := make([]scored, 0, len(names))
	for _, name := range names {
		var (
			bestRule  rule
			bestScore float64
			haveRule  bool
		)
		for i := range rules {
			r := rules[i]
			if r.pattern != name {
				continue
			}
			s := scoreRule(r, intentLower, hints)
			if !haveRule || s > bestScore {
				bestRule = r
				bestScore = s
				haveRule = true
			}
		}
		if !haveRule {
			flat = append(flat, scored{
				rule: rule{
					pattern:   name,
					rationale: "No scoring rule registered for this pattern name; returned because it was supplied as an explicit candidate.",
				},
				score: 0,
			})
			continue
		}
		flat = append(flat, scored{rule: bestRule, score: bestScore})
	}

	if applyVariety {
		applyRecencyDecay(flat, recencyCount)
	}
	if hints.DensityHint != "" && reg != nil {
		applyDensityPreference(flat, reg, hints.DensityHint)
	}

	sort.Slice(flat, func(i, j int) bool {
		if flat[i].score != flat[j].score {
			return flat[i].score > flat[j].score
		}
		return flat[i].rule.pattern < flat[j].rule.pattern
	})

	result := RecommendResult{
		QueryUnderstood: summarizeIntent(intentLower, hints),
	}
	for _, c := range flat {
		result.Candidates = append(result.Candidates, Candidate{
			PatternName:    c.rule.pattern,
			Score:          math.Round(c.score*100) / 100,
			Rationale:      c.rule.rationale,
			ConfidenceBand: confidenceBand(c.score),
			DiversityBonus: c.diversityBonus,
		})
	}
	return result
}

// scored is a candidate with its computed score.
type scored struct {
	rule           rule
	score          float64
	preDecayScore  float64
	diversityBonus bool
}

// scoreAndDedup evaluates all rules and returns the best-scoring entry per pattern.
func scoreAndDedup(intentLower string, hints *ContentHints) []scored {
	seen := make(map[string]float64)
	var candidates []scored

	for _, r := range rules {
		score := scoreRule(r, intentLower, hints)
		if score < 0.3 {
			continue
		}
		if prev, ok := seen[r.pattern]; ok && prev >= score {
			continue
		}
		seen[r.pattern] = score
		candidates = append(candidates, scored{rule: r, score: score})
	}

	best := make(map[string]scored)
	for _, c := range candidates {
		if prev, ok := best[c.rule.pattern]; !ok || c.score > prev.score {
			best[c.rule.pattern] = c
		}
	}

	flat := make([]scored, 0, len(best))
	for _, c := range best {
		flat = append(flat, c)
	}

	// Route ordered-steps / ToC intents away from process-flow.
	applyOrderedStepsRouting(flat, intentLower, hints)

	return flat
}

// orderedStepsIntentKeywords signal an ordered list of steps or a
// table-of-contents — content that belongs on numbered-step-strip / agenda /
// value-chain / phase-roadmap, NOT on a process-flow flowchart. A match (with
// no competing flowchart term) demotes the process-flow family.
var orderedStepsIntentKeywords = []string{
	"ordered steps", "ordered step", "numbered steps", "numbered step",
	"process steps",
	"step selection", "selection process", "selection logic", "selection criteria",
	"criteria steps", "ranked criteria", "approval path", "approval steps",
	"approval process", "decision thresholds", "decision criteria",
	"table of contents", "agenda",
}

// flowchartIntentKeywords keep process-flow in play: they imply genuine
// branching, decision gateways, loops, or actor handoffs that a flat numbered
// strip cannot express. When any is present, the ordered-steps demotion is
// skipped so cross-functional / branching flows still route to
// process-flow / swimlane. Note: bare "decision" is intentionally absent —
// only an explicit decision *diamond* / *point* / *gateway* qualifies, so
// "decision thresholds" still demotes.
var flowchartIntentKeywords = []string{
	"flowchart", "flow chart", "branch", "branching", "yes/no", "yes / no",
	"decision diamond", "decision point", "decision gateway", "gateway",
	"loop", "handoff", "handover", "workflow",
	"swimlane", "swim lane", "cross-functional", "cross functional", "raci",
}

// processFlowDemotionPenalty is subtracted from process-flow-family candidates
// when an ordered-steps / ToC intent is detected with no branching signal.
const processFlowDemotionPenalty = 0.35

// processFlowDemotion reports whether process-flow-family candidates should be
// demoted for this intent. It returns true when the content reads as an ordered
// list of steps / a table of contents (or a sparse low-density 3–6 item count)
// AND carries no branching, decision-gateway, or actor-handoff signal.
func processFlowDemotion(intentLower string, hints *ContentHints) bool {
	for _, kw := range flowchartIntentKeywords {
		if strings.Contains(intentLower, kw) {
			return false
		}
	}
	for _, kw := range orderedStepsIntentKeywords {
		if strings.Contains(intentLower, kw) {
			return true
		}
	}
	// A straight sequence — a process, procedure or N steps with no decision
	// language — is a numbered strip, never a flowchart (RULES.md "sparse
	// single-row flow"; go-slide-creator-tu35a).
	if straightSequenceIntent(intentLower) {
		return true
	}
	// Sparse single-row signal: a low-density 3–6 item count with no branching
	// term is a short numbered list, not a flowchart.
	if hints != nil && hints.DensityHint == "low" && hints.ItemCount >= 3 && hints.ItemCount <= 6 {
		return true
	}
	return false
}

// sequenceIntentWords (stemmed) name an ordered sequence of steps.
var sequenceIntentWords = []string{"process", "step", "procedure", "sequence", "stage"}

// decisionIntentPrefixes mark words that imply a branch, a gate or a
// conditional path — the only content that earns a process-flow.
var decisionIntentPrefixes = []string{"decision", "decid", "approv", "reject", "escalat", "exception", "condition", "branch"}

// decisionIntentWords are whole words that imply a conditional path.
var decisionIntentWords = []string{"if", "else", "otherwise", "whether", "yes", "no"}

// straightSequenceIntent reports whether the intent names a sequence of steps
// and carries no decision, approval or conditional language.
func straightSequenceIntent(intentLower string) bool {
	words := intentWords(intentLower)
	sequence := false
	for _, w := range words {
		for _, p := range decisionIntentPrefixes {
			if strings.HasPrefix(w, p) {
				return false
			}
		}
		for _, d := range decisionIntentWords {
			if w == d {
				return false
			}
		}
		stem := stemIntentWord(w)
		for _, s := range sequenceIntentWords {
			if stem == s {
				sequence = true
			}
		}
	}
	return sequence
}

// applyOrderedStepsRouting demotes process-flow / process-flow-compact when the
// intent reads as ordered steps or a table of contents with no branching or
// actor-handoff signal. Such content belongs on numbered-step-strip / agenda,
// which imply no decision diamonds.
func applyOrderedStepsRouting(flat []scored, intentLower string, hints *ContentHints) {
	if !processFlowDemotion(intentLower, hints) {
		return
	}
	for i := range flat {
		switch flat[i].rule.pattern {
		case "process-flow", "process-flow-compact":
			flat[i].score -= processFlowDemotionPenalty
			if flat[i].score < 0 {
				flat[i].score = 0
			}
		}
	}
}

// applyRecencyDecay penalizes patterns that appear in the recency map.
func applyRecencyDecay(flat []scored, recencyCount map[string]int) {
	motifs := recentMotifs(recencyCount)
	for i := range flat {
		flat[i].preDecayScore = flat[i].score
		flat[i].score = math.Max(0, flat[i].score-patternRecencyPenalty(flat[i].rule.pattern, recencyCount, motifs))
	}
}

func patternRecencyPenalty(name string, recencyCount map[string]int, motifs map[Motif]int) float64 {
	penalty := 0.15 * float64(recencyCount[name])
	// Counts and compact variants of one look do not provide visual variety.
	// Distinctive diagrams/charts keep their own identity.
	if motif := PatternMotif(name); !motif.Distinctive() {
		penalty += 0.10 * float64(min(motifs[motif], 3))
	}
	return penalty
}

func recentMotifs(recent map[string]int) map[Motif]int {
	counts := map[Motif]int{}
	for name, n := range recent {
		if motif := PatternMotif(name); motif.Valid() {
			counts[motif] += n
		}
	}
	return counts
}

// collectNearMisses finds patterns scoring between 0.35 and 0.5.
func collectNearMisses(flat []scored, hints *ContentHints) []NearMiss {
	var nearMisses []NearMiss
	for _, c := range flat {
		if c.score >= 0.35 && c.score < 0.5 {
			nearMisses = append(nearMisses, NearMiss{
				PatternName: c.rule.pattern,
				Score:       math.Round(c.score*100) / 100,
				WouldTipIf:  inferWouldTipIf(c.rule, hints),
			})
		}
	}
	return nearMisses
}

// findDiversityCandidate returns the highest-scoring pattern not in recencyCount.
func findDiversityCandidate(flat []scored, recencyCount map[string]int) *scored {
	motifs := recentMotifs(recencyCount)
	for i := range flat {
		motif := PatternMotif(flat[i].rule.pattern)
		fresh := motif.Distinctive() || motifs[motif] == 0
		if _, used := recencyCount[flat[i].rule.pattern]; !used && fresh && flat[i].score >= 0.5 {
			c := flat[i]
			c.diversityBonus = true
			return &c
		}
	}
	return nil
}

// injectDiversityBonus adds the diversity candidate if not already in results.
func injectDiversityBonus(result *RecommendResult, dc *scored) {
	if dc == nil {
		return
	}
	for _, c := range result.Candidates {
		if c.PatternName == dc.rule.pattern {
			return
		}
	}
	result.Candidates = append(result.Candidates, Candidate{
		PatternName:    dc.rule.pattern,
		Score:          math.Round(dc.score*100) / 100,
		Rationale:      dc.rule.rationale + " (diversity bonus: unused in recent slides)",
		ConfidenceBand: confidenceBand(dc.score),
		DiversityBonus: true,
	})
}

// Confidence bands a recommendation can report.
const (
	confidenceHigh   = "high"
	confidenceMedium = "medium"
	confidenceLow    = "low"
)

// confidenceBand classifies a score into high/medium/low.
func confidenceBand(score float64) string {
	switch {
	case score >= 0.85:
		return confidenceHigh
	case score >= 0.65:
		return confidenceMedium
	default:
		return confidenceLow
	}
}

// inferWouldTipIf describes what change would push a near-miss over the threshold.
func inferWouldTipIf(r rule, hints *ContentHints) string {
	if r.needsMetrics && !hints.HasMetrics {
		return "provide has_metrics=true in content_hints"
	}
	if r.needsCols > 0 && hints.Columns == 0 {
		return fmt.Sprintf("provide columns=%d in content_hints", r.needsCols)
	}
	if r.itemMin > 0 && hints.ItemCount == 0 {
		return fmt.Sprintf("provide item_count (this pattern works best with %d-%d items)", r.itemMin, r.itemMax)
	}
	return "rephrase intent with more specific keywords"
}

// suggestDisambiguatingQuestions returns questions the agent could answer to
// refine the recommendation.
func suggestDisambiguatingQuestions(hints *ContentHints, intent string, candidates []Candidate) []string {
	var qs []string

	if hints.ItemCount == 0 {
		qs = append(qs, "How many items will this slide contain?")
	}
	if !hints.HasMetrics {
		// Only ask if metrics-oriented patterns are plausible.
		for _, kw := range []string{"kpi", "metric", "number", "stat", "dashboard"} {
			if strings.Contains(intent, kw) {
				qs = append(qs, "Does this slide contain numeric metrics or KPIs?")
				break
			}
		}
	}
	if !hints.HasChart {
		for _, kw := range []string{"chart", "graph", "visualization", "trend"} {
			if strings.Contains(intent, kw) {
				qs = append(qs, "Does this slide include a chart or graph?")
				break
			}
		}
	}

	// If there are multiple close candidates, suggest clarifying.
	if len(candidates) >= 2 {
		gap := candidates[0].Score - candidates[1].Score
		if gap < 0.1 {
			qs = append(qs, fmt.Sprintf("Did you mean more of a %s or a %s layout?",
				candidates[0].PatternName, candidates[1].PatternName))
		}
	}

	if len(qs) > 3 {
		qs = qs[:3]
	}
	return qs
}

// scoreRule computes a 0–1 score for a single rule against the intent and hints.
func scoreRule(r rule, intentLower string, hints *ContentHints) float64 {
	matchCount, longest := matchIntentKeywords(r.keywords, intentLower)
	if matchCount == 0 {
		return 0
	}

	score := r.baseScore + keywordSpecificityBonus(longest)

	// Bonus for multiple keyword hits.
	if matchCount > 1 {
		score += 0.05 * float64(min(matchCount-1, 3))
	}

	// Item count matching.
	if hints.ItemCount > 0 {
		if r.itemMin > 0 && hints.ItemCount < r.itemMin {
			score -= 0.3
		}
		if r.itemMax > 0 && hints.ItemCount > r.itemMax {
			score -= 0.3
		}
		// Exact match within range — bonus.
		if r.itemMin > 0 && r.itemMax > 0 && hints.ItemCount >= r.itemMin && hints.ItemCount <= r.itemMax {
			score += 0.05
		}
	}

	// Column hint.
	if hints.Columns > 0 && r.needsCols > 0 {
		if hints.Columns == r.needsCols {
			score += 0.05
		} else {
			score -= 0.15
		}
	}

	// Metrics hint.
	if hints.HasMetrics && r.needsMetrics {
		score += 0.05
	}
	score += scoreRuleContextBonus(r.pattern, intentLower, hints)

	// Clamp.
	if score > 1.0 {
		score = 1.0
	}
	if score < 0.0 {
		score = 0.0
	}

	return score
}

func scoreRuleContextBonus(pattern, intentLower string, hints *ContentHints) float64 {
	audience := intentWords(hints.Audience)
	bonus := 0.0
	if intentContainsPhrase(audience, []string{"board"}) || intentContainsPhrase(audience, []string{"executive"}) || intentContainsPhrase(audience, []string{"investor"}) {
		if pattern == "exec-summary" || pattern == "stat-hero" {
			bonus += 0.12
		}
	}
	if intentContainsPhrase(audience, []string{"engineering"}) || intentContainsPhrase(audience, []string{"technical"}) {
		if pattern == "arch-stack" {
			bonus += 0.12
		}
	}
	switch pattern {
	case "stat-hero":
		if hints.ItemCount == 1 {
			bonus += 0.06
		}
		bonus -= incidentalKeywordPenalty(pattern, intentLower)
	case "bmc-canvas":
		bonus -= incidentalKeywordPenalty(pattern, intentLower)
	case "table-highlight":
		words := intentWords(intentLower)
		if intentContainsPhrase(words, []string{"options"}) && intentContainsPhrase(words, []string{"criteria"}) {
			bonus += 0.15
		}
	case "arch-stack":
		if intentContainsPhrase(intentWords(intentLower), []string{"architecture"}) {
			bonus += 0.11
		}
	case "exec-summary":
		// One key message in a sidebar is text-sidebar's layout, not a list
		// of 3-5 lead-ins.
		if intentContainsPhrase(intentWords(intentLower), []string{"sidebar"}) {
			bonus -= 0.15
		}
	case "text-sidebar":
		// "key message sidebar" also hits exec-summary's "key message"; the
		// sidebar is what names this layout. An introduction OF people is a
		// team slide, not a prose page.
		words := intentWords(intentLower)
		if intentContainsPhrase(words, []string{"sidebar"}) {
			bonus += 0.08
		}
		if intentContainsPhrase(words, []string{"team"}) || intentContainsPhrase(words, []string{"people"}) || intentContainsPhrase(words, []string{"contacts"}) {
			bonus -= 0.2
		}
	}
	return bonus
}

// incidentalKeywordPenalty is what a pattern loses when the intent matched it
// only through a word that does not ask for it (go-slide-creator-bdvhj).
func incidentalKeywordPenalty(pattern, intentLower string) float64 {
	switch pattern {
	case "stat-hero":
		// "one highlighted step" highlights a step, not a number: the word
		// alone does not ask for a hero statistic.
		if n, _ := matchIntentKeywords(statHeroNumberKeywords, intentLower); n == 0 {
			return 0.40
		}
	case "bmc-canvas":
		// One block name ("two customer segments") is ordinary business
		// vocabulary; the canvas needs its own name or several of its blocks.
		named, _ := matchIntentKeywords([]string{"bmc", "business model", "canvas", "osterwalder"}, intentLower)
		blocks, _ := matchIntentKeywords(bmcBlockKeywords, intentLower)
		if named == 0 && blocks < 2 {
			return 0.45
		}
	}
	return 0
}

// statHeroNumberKeywords are the stat-hero keywords that speak of a number;
// "highlight" and "emphasis" alone do not.
var statHeroNumberKeywords = []string{"hero", "big number", "headline", "stats", "statistic", "metric", "single metric", "tam", "revenue", "total", "single", "one number", "number", "figure", "kpi"}

// bmcBlockKeywords are the Business Model Canvas block names the bmc-canvas
// rule matches on.
var bmcBlockKeywords = []string{"value proposition", "key partners", "key activities", "key resources", "customer segments", "revenue streams", "cost structure", "channels", "customer relationships"}

// SuggestSwap finds registered patterns whose item-count constraints accept
// itemCount, excluding currentPattern. It returns swap suggestions sorted by
// specificity (patterns with tighter itemMin/itemMax first). This is the
// "reverse recommender" used by validators to attach swap_pattern fixes.
func SuggestSwap(reg *Registry, currentPattern string, itemCount int, hasMetrics bool) []SwapSuggestion {
	if reg == nil || itemCount <= 0 {
		return nil
	}

	type candidate struct {
		pattern     string
		rationale   string
		specificity int // smaller range → more specific
	}

	seen := make(map[string]candidate)

	for _, r := range rules {
		if r.pattern == currentPattern {
			continue
		}
		// Must be registered.
		if _, ok := reg.Get(r.pattern); !ok {
			continue
		}
		// Only consider rules that have item-count constraints — unconstrained
		// rules are too broad for reverse-recommendation.
		if r.itemMin == 0 && r.itemMax == 0 {
			continue
		}
		// Must accept this item count.
		if r.itemMin > 0 && itemCount < r.itemMin {
			continue
		}
		if r.itemMax > 0 && itemCount > r.itemMax {
			continue
		}
		// If needsMetrics and user has no metrics, skip.
		if r.needsMetrics && !hasMetrics {
			continue
		}
		// Specificity: tighter range = better match.
		spec := 1000 // unconstrained
		if r.itemMin > 0 && r.itemMax > 0 {
			spec = r.itemMax - r.itemMin
		} else if r.itemMax > 0 {
			spec = r.itemMax
		} else if r.itemMin > 0 {
			spec = 100 - r.itemMin
		}

		// Keep the most specific rule per pattern.
		if prev, ok := seen[r.pattern]; ok && prev.specificity <= spec {
			continue
		}
		seen[r.pattern] = candidate{
			pattern:     r.pattern,
			rationale:   r.rationale,
			specificity: spec,
		}
	}

	// Sort by specificity ascending (most specific first).
	flat := make([]candidate, 0, len(seen))
	for _, c := range seen {
		flat = append(flat, c)
	}
	sort.Slice(flat, func(i, j int) bool {
		if flat[i].specificity != flat[j].specificity {
			return flat[i].specificity < flat[j].specificity
		}
		return flat[i].pattern < flat[j].pattern
	})

	// Build suggestions with field mapping hints.
	out := make([]SwapSuggestion, len(flat))
	for i, c := range flat {
		out[i] = SwapSuggestion{
			From:         currentPattern,
			To:           c.pattern,
			Rationale:    c.rationale,
			FieldMapping: fieldMappingHint(currentPattern, c.pattern),
		}
	}
	return out
}

// fieldMappingHint returns a best-effort mapping from the source pattern's
// fields to the target pattern's fields. Returns nil when the patterns share
// the same schema shape (e.g. both use cells[].header/body).
func fieldMappingHint(from, to string) map[string]string {
	// KPI ↔ KPI: identical schema.
	kpiPatterns := isKPIPattern
	if kpiPatterns[from] && kpiPatterns[to] {
		return nil // same schema
	}

	// Card-grid → BMC: cells are compatible (both header+body).
	cardLike := map[string]bool{"card-grid": true, "bmc-canvas": true}
	if cardLike[from] && cardLike[to] {
		return map[string]string{
			"cells[].header": "cells[].header",
			"cells[].body":   "cells[].body",
		}
	}

	// Card-grid/BMC → KPI: header→small, body→(drop), need big.
	if cardLike[from] && kpiPatterns[to] {
		return map[string]string{
			"cells[].header": "values[].small",
			"(new)":          "values[].big (required, provide metric value)",
		}
	}

	// KPI → card-grid/BMC: big→header, small→body.
	if kpiPatterns[from] && cardLike[to] {
		return map[string]string{
			"values[].big":   "cells[].header",
			"values[].small": "cells[].body",
		}
	}

	return nil
}

// composeRule maps compound intent keywords to compose suggestions.
type composeRule struct {
	keywords  []string
	direction string
	patterns  []string
	rationale string
}

var composeRules = []composeRule{
	{
		keywords:  []string{"hero", "kpi", "metrics"},
		direction: "vertical",
		patterns:  []string{"stat-hero", "kpi-3up"},
		rationale: "Hero number on top with supporting KPIs below — strong for investor decks",
	},
	{
		keywords:  []string{"hero", "detail", "breakdown"},
		direction: "vertical",
		patterns:  []string{"stat-hero", "icon-row"},
		rationale: "Lead with a hero metric, support with feature icons",
	},
	{
		keywords:  []string{"compare", "metrics", "side"},
		direction: "horizontal",
		patterns:  []string{"stat-hero", "stat-hero"},
		rationale: "Two hero stats side by side for direct comparison",
	},
	{
		keywords:  []string{"quote", "metrics", "evidence"},
		direction: "vertical",
		patterns:  []string{"pull-quote", "kpi-3up"},
		rationale: "Customer voice above supporting data — testimonial with evidence",
	},
	{
		keywords:  []string{"process", "kpi"},
		direction: "vertical",
		patterns:  []string{"process-flow", "kpi-3up"},
		rationale: "Show the process then its measurable outcomes",
	},
}

// suggestCompose returns compose suggestions when the intent matches compound
// patterns. Returns nil if no compound intent is detected.
func suggestCompose(intentLower string, _ *ContentHints) []ComposeSuggestion {
	var suggestions []ComposeSuggestion
	for _, cr := range composeRules {
		matchCount := 0
		for _, kw := range cr.keywords {
			if strings.Contains(intentLower, kw) {
				matchCount++
			}
		}
		// Require at least 2 keyword hits for compose suggestions
		if matchCount >= 2 {
			suggestions = append(suggestions, ComposeSuggestion{
				Direction: cr.direction,
				Patterns:  cr.patterns,
				Rationale: cr.rationale,
			})
		}
	}
	if len(suggestions) > 2 {
		suggestions = suggestions[:2]
	}
	return suggestions
}

// summarizeIntent creates a human-readable echo of how the query was parsed.
func summarizeIntent(intent string, hints *ContentHints) string {
	var sb strings.Builder
	sb.WriteString("intent=\"")
	sb.WriteString(intent)
	sb.WriteString("\"")
	if hints.ItemCount > 0 {
		fmt.Fprintf(&sb, ", item_count=%d", hints.ItemCount)
	}
	if hints.HasMetrics {
		sb.WriteString(", has_metrics=true")
	}
	if hints.HasChart {
		sb.WriteString(", has_chart=true")
	}
	if hints.Columns > 0 {
		fmt.Fprintf(&sb, ", columns=%d", hints.Columns)
	}
	return sb.String()
}
