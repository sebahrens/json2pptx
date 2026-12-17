package patterns

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/svggen"
)

// VisualCategory classifies the recommended visual approach.
type VisualCategory string

const (
	VisualCategoryPlaceholder VisualCategory = "placeholder_layout"
	VisualCategoryPattern     VisualCategory = "named_pattern"
	VisualCategoryChart       VisualCategory = "chart"
	VisualCategoryDiagram     VisualCategory = "diagram"
	VisualCategoryShapeGrid   VisualCategory = "raw_shape_grid"
	// VisualCategoryCompose signals that the slide is best authored as a
	// compose envelope combining two or more sibling patterns (e.g.,
	// stylish-panels + pull-quote, kpi-3up + process-flow). Compose candidates
	// always carry placement.composable_with populated from the high-affinity
	// pattern pair that triggered the suggestion.
	VisualCategoryCompose VisualCategory = "compose"
	// VisualCategoryKind is a DeckSpec slide kind recommended in its own
	// right, with no single pattern / chart / diagram behind it: the regions
	// kind for a same-slide request of 2–3 different views. Candidates of the
	// other categories name their DeckSpec kind in deckspec instead.
	VisualCategoryKind VisualCategory = "deckspec_kind"
)

// PlacementGuidance describes how to author and place a recommended candidate.
// It helps the agent choose the correct authoring path without guessing.
type PlacementGuidance struct {
	// PreferredPlacement is the recommended placement context: "placeholder", "shape_grid", or "either".
	PreferredPlacement string `json:"preferred_placement"`
	// HostStrategy describes how to host this visual: "placeholder_content", "grid_cell", "pattern_expansion", or "standalone_slide".
	HostStrategy string `json:"host_strategy"`
	// GridEmbeddable indicates whether this candidate can be placed inside a shape_grid cell.
	GridEmbeddable bool `json:"grid_embeddable"`
	// RenderPipeline is the render strategy in the preferred placement: "native_ooxml", "svg", or "template_driven".
	RenderPipeline string `json:"render_pipeline"`
	// ComposableWith lists categories or patterns this candidate composes with on a single slide.
	ComposableWith []string `json:"composable_with,omitempty"`
}

// Template-support status values. They classify how well a candidate fits a
// specific template once template context is supplied.
const (
	// TemplateSupportSupported means the template natively covers the layout /
	// capability the candidate needs and no capacity concern was detected.
	TemplateSupportSupported = "supported"
	// TemplateSupportRisky means the candidate is producible but only via a
	// synthesized/derived layout, or it brushes against a capacity / content-zone
	// constraint. The reasons explain the caveat.
	TemplateSupportRisky = "risky"
	// TemplateSupportUnsupported means the candidate requires a canonical or
	// derivable layout the template cannot provide. The reasons name what is
	// missing.
	TemplateSupportUnsupported = "unsupported"
)

// TemplateSupport reports how well a visual candidate fits a specific template.
// It is populated by the engine (internal/generator) when the recommend_visual
// caller supplies template context; it is nil for template-agnostic results.
type TemplateSupport struct {
	// Status is one of "supported", "risky", or "unsupported".
	Status string `json:"status"`
	// Reasons explain the status: which layouts cover the candidate, what is
	// synthesized, which capacity / content-zone constraint applies, or what is
	// absent. Always carries at least one entry.
	Reasons []string `json:"reasons,omitempty"`
	// RequiredLayout names the canonical layout or derivable capability the
	// candidate needs (e.g. "Title Slide", "Two Content", "full-image",
	// "grid base"). It is a feasibility label, not a value to copy into
	// semantic meta.required_layouts or raw slide.layout_id.
	// Empty for candidates with no specific layout requirement.
	RequiredLayout string `json:"required_layout,omitempty"`
}

// VisualCandidate is a scored recommendation across all visual types.
type VisualCandidate struct {
	Category       VisualCategory `json:"category"`
	Name           string         `json:"name"`
	Score          float64        `json:"score"`
	Rationale      string         `json:"rationale"`
	ConfidenceBand string         `json:"confidence_band"`
	DiversityBonus bool           `json:"diversity_bonus,omitempty"`
	// SegmentFit exposes the selected pattern's placement constraints before
	// an agent copies its isolated example into a narrower segment.
	SegmentFit *SegmentFit `json:"segment_fit,omitempty"`
	// Placement provides authoring guidance for the agent. Populated by the MCP layer
	// from capability truth; nil when returned from the pure scoring function.
	Placement *PlacementGuidance `json:"placement,omitempty"`
	// TemplateSupport reports template-specific feasibility. Populated by the
	// engine when the caller supplies template context; nil for
	// template-agnostic results.
	TemplateSupport *TemplateSupport `json:"template_support,omitempty"`
	Example         *VisualExample   `json:"example,omitempty"`
	// DiffersBy is one line saying what sets this candidate apart from the
	// candidate it nearly ties with (scores within 0.02): which of the two can
	// do what. Empty when no other candidate is that close.
	DiffersBy string `json:"differs_by,omitempty"`
	// DeckSpec is the DeckSpec slide kind that compiles to this visual, when
	// one does: the kind, its fields and where the copy-ready example sits in
	// NextToolCall. Populated by the MCP layer; nil when no kind reaches the
	// visual (DataContract.Form is then "raw_json2pptx").
	DeckSpec *VisualDeckSpecForm `json:"deckspec,omitempty"`
	// AlsoAs cross-references the other forms of the same visual (the diagram
	// behind a pattern, the pattern behind a diagram, the kind over either)
	// with the field differences between them.
	AlsoAs []VisualFormRef `json:"also_as,omitempty"`
	// DataContract is the data shape of the candidate as NextToolCall authors
	// it: the fields of the DeckSpec kind, the values of a raw pattern, or the
	// data keys of a raw chart / diagram, and where they sit in the spec.
	// Populated by the MCP layer for every candidate it can render.
	DataContract *VisualDataContract `json:"data_contract,omitempty"`
	// NextToolCall is a runnable call that renders this candidate on the
	// default MCP profile: render_deck_spec with a complete DeckSpec — one
	// slide of the candidate's DeckSpec kind, or one raw_json2pptx slide when
	// no kind compiles to it — carrying sample content. Populated by the MCP
	// layer.
	NextToolCall *ToolCallSuggestion `json:"next_tool_call,omitempty"`
	// Composition is the region layout of a compose candidate: direction,
	// per-region size_pct shares and nested envelopes. Set on every compose
	// candidate; the MCP layer fills each region's segment_path and
	// data_contract and builds next_tool_call from it.
	Composition *VisualComposition `json:"composition,omitempty"`

	// intentCompound marks, in shortlist mode, the intent's own same-slide
	// composition until rankShortlistCompound scores it.
	intentCompound bool
	// placementConflict retains a planning question after ranking/filtering.
	placementConflict bool
}

// VisualDataContract is the data shape of a candidate as its runnable spec
// authors it, plus where that data sits in the spec. For a chart / diagram it
// is the entry get_data_format_hints serves; for a named pattern the keys of
// its values with their item counts and character budgets; for a DeckSpec
// kind the kind's payload fields.
type VisualDataContract struct {
	// Form says what the keys belong to: "deckspec_kind" (fields of the kind
	// slide at field_path) or "raw_json2pptx" (no kind compiles to this
	// visual; the keys are pattern values or chart / diagram data inside a raw
	// slide). Empty on a compose region's contract.
	Form         string   `json:"form,omitempty"`
	RequiredKeys []string `json:"required_keys"`
	OptionalKeys []string `json:"optional_keys,omitempty"`
	// Limits lists the item counts and character budgets of the keys that
	// have one, by path below field_path ("lanes", "lanes[].steps[].label").
	Limits      []VisualFieldLimit `json:"limits,omitempty"`
	Description string             `json:"description"`
	// FieldPath is the path of the data object inside next_tool_call's
	// args_template.spec (e.g. slides[0].slide.content[1].diagram_value.data).
	FieldPath string `json:"field_path"`
}

// Contract forms: what a data contract's keys belong to.
const (
	ContractFormKind = "deckspec_kind"
	ContractFormRaw  = "raw_json2pptx"
)

// VisualFieldLimit is the item-count range of a list field or the character
// budget of a text field in a candidate's data contract.
type VisualFieldLimit struct {
	// Path is the field below the contract's field_path; "[]" marks the items
	// of a list.
	Path     string `json:"path"`
	MinItems int    `json:"min_items,omitempty"`
	MaxItems int    `json:"max_items,omitempty"`
	MaxChars int    `json:"max_chars,omitempty"`
}

// VisualDeckSpecForm is the DeckSpec form of a candidate: the slide kind that
// compiles to it and the kind's fields. The copy-ready example is the slide
// at ExamplePath in next_tool_call, which validates as it stands.
type VisualDeckSpecForm struct {
	Kind string `json:"kind"`
	// Fields lists the kind's payload keys under their canonical names.
	Fields VisualKindFields `json:"fields"`
	// Aliases maps each accepted alternative key to the canonical field it
	// stands for; write the canonical name.
	Aliases map[string]string `json:"aliases,omitempty"`
	// ExamplePath is where the example slide of this kind sits in the
	// candidate (next_tool_call.args_template.spec.slides[0]).
	ExamplePath string `json:"example_path"`
	// DiffersFromRaw says where the kind's field names differ from the raw
	// pattern / chart / diagram form of the same visual.
	DiffersFromRaw string `json:"differs_from_raw,omitempty"`
}

// VisualKindFields are a DeckSpec kind's required and optional payload keys.
type VisualKindFields struct {
	Required []string `json:"required"`
	Optional []string `json:"optional,omitempty"`
}

// VisualFormRef names another form of the same visual.
type VisualFormRef struct {
	// Form is "kind" (DeckSpec slide kind), "pattern", "diagram" or "chart".
	Form string `json:"form"`
	Name string `json:"name"`
	// Differs says what that form takes or does differently.
	Differs string `json:"differs,omitempty"`
}

// VisualExample connects a recommendation to compact template-specific visual
// evidence. MetadataOnly is explicit when no renderer-produced preview exists.
type VisualExample struct {
	TemplateHash string `json:"template_hash"`
	// PreviewPNGPath is the layout thumbnail of a placeholder candidate. A
	// rendered picture of any candidate comes from preview:true, as an image.
	PreviewPNGPath string `json:"preview_png_path,omitempty"`
	Capacity       string `json:"capacity,omitempty"`
	Renderer       string `json:"renderer,omitempty"`
	MetadataOnly   bool   `json:"metadata_only"`
	// LayoutID is the template layout the candidate renders on (the matching
	// layout for placeholder candidates, the One Content layout otherwise).
	LayoutID string `json:"layout_id,omitempty"`
	// LayoutPreviewPNGPath is the shipped thumbnail of LayoutID
	// (templates/previews/<template>/<layoutID>.png), when one exists.
	LayoutPreviewPNGPath string `json:"layout_preview_png_path,omitempty"`
}

// VisualPreview is one rendered preview image of a kind's example or of a
// candidate's runnable recipe, or the reason there is none.
type VisualPreview struct {
	// Name is the kind or candidate the image shows.
	Name string `json:"name"`
	// Template is the template the image was rendered on.
	Template string `json:"template,omitempty"`
	// ImageContentIndex is the position of the image block in the tool
	// result's content array (content[0] is the JSON text).
	ImageContentIndex int    `json:"image_content_index,omitempty"`
	ContentHash       string `json:"content_hash,omitempty"`
	// Error says why no image was rendered (render toolchain missing, or the
	// recipe was refused); the rest of the response is unaffected.
	Error string `json:"error,omitempty"`
}

// VisualHints extends ContentHints with data-shape information for chart/diagram routing.
type VisualHints struct {
	ContentHints
	DataPoints  int    `json:"data_points,omitempty"`  // number of data points (for chart routing)
	SeriesCount int    `json:"series_count,omitempty"` // number of data series
	Audience    string `json:"audience,omitempty"`     // e.g. "executive", "technical", "investor"
}

// RecommendVisualResult is the output of RecommendVisual.
type RecommendVisualResult struct {
	Candidates              []VisualCandidate `json:"candidates"`
	UnsupportedVisual       string            `json:"unsupported_visual,omitempty"`
	QueryUnderstood         string            `json:"query_understood_as"`
	DisambiguatingQuestions []string          `json:"disambiguating_questions,omitempty"`

	// Previews lists the images a preview:true call returned, one per leading
	// candidate: its next_tool_call rendered (go-slide-creator-ueopl).
	Previews []VisualPreview `json:"previews,omitempty"`
	// PreviewCall is the call that returns those images, on a response that
	// was asked for none.
	PreviewCall *ToolCallSuggestion `json:"preview_call,omitempty"`

	// ResponseFingerprint is a sha256 hex digest of the canonical JSON of this
	// response with the field zeroed. Agents may use it as a cache key. The
	// MCP handler sets this; callers using RecommendVisual directly may leave
	// it empty.
	ResponseFingerprint string `json:"response_fingerprint,omitempty"`
}

// chartRule maps intent keywords to a chart type with scoring.
type chartRule struct {
	chartType         string
	keywords          []string
	baseScore         float64
	rationale         string
	needsMultiSeries  bool
	needsSingleSeries bool
}

// diagramRule maps intent keywords to a diagram type with scoring.
type diagramRule struct {
	diagramType string
	keywords    []string
	baseScore   float64
	rationale   string
}

// placeholderRule maps intent keywords to a slide type with scoring.
type placeholderRule struct {
	slideType string
	keywords  []string
	baseScore float64
	rationale string
}

var chartRules = []chartRule{
	// Trend / time-series
	{chartType: "line", keywords: []string{"trend", "time series", "over time", "monthly", "quarterly", "yearly", "growth", "decline", "trajectory", "evolves", "evolution"}, baseScore: 0.90, rationale: "Line chart for showing trends over time"},
	{chartType: "area", keywords: []string{"area", "cumulative", "volume over time", "stacked area"}, baseScore: 0.85, rationale: "Area chart for cumulative or volume trends"},
	{chartType: "small_multiples", keywords: []string{"small multiples", "small multiple", "facet", "faceted", "panel per", "one chart per", "per region trend", "trend by region", "trends by segment"}, baseScore: 0.91, rationale: "Small multiples: one line panel per series on a shared y scale, so each trend reads alone and magnitudes still compare", needsMultiSeries: true},
	{chartType: "stacked_area", keywords: []string{"stacked area", "composition over time", "mix over time"}, baseScore: 0.88, rationale: "Stacked area for showing composition changes over time"},

	// Comparison
	{chartType: "bar", keywords: []string{"bar", "compare", "comparison", "rank", "ranking", "revenue", "sales", "budget"}, baseScore: 0.85, rationale: "Bar chart for comparing categories"},
	{chartType: "grouped_bar", keywords: []string{"grouped", "side by side", "multi-series comparison"}, baseScore: 0.88, rationale: "Grouped bar chart for multi-series category comparison", needsMultiSeries: true},
	{chartType: "stacked_bar", keywords: []string{"stacked", "composition", "breakdown", "proportion"}, baseScore: 0.85, rationale: "Stacked bar chart for showing part-to-whole within categories"},

	// Distribution / proportion
	{chartType: "pie", keywords: []string{"pie", "share", "distribution", "market share", "allocation", "split"}, baseScore: 0.85, rationale: "Pie chart for showing proportions of a whole", needsSingleSeries: true},
	{chartType: "donut", keywords: []string{"donut", "ring", "share", "distribution"}, baseScore: 0.82, rationale: "Donut chart for proportions with center annotation", needsSingleSeries: true},
	{chartType: "treemap", keywords: []string{"treemap", "hierarchical proportion", "nested proportion"}, baseScore: 0.85, rationale: "Treemap for hierarchical part-to-whole visualization"},

	// Correlation / scatter
	{chartType: "scatter", keywords: []string{"scatter", "correlation", "relationship", "xy", "plot", "regression"}, baseScore: 0.90, rationale: "Scatter plot for showing correlations between two variables"},
	{chartType: "bubble", keywords: []string{"bubble", "three variable", "3d scatter", "size and position"}, baseScore: 0.88, rationale: "Bubble chart for three-variable relationships"},

	// Specialized
	{chartType: "radar", keywords: []string{"radar", "spider", "capability", "competency", "multi-dimension", "assessment"}, baseScore: 0.90, rationale: "Radar/spider chart for multi-dimensional comparison"},
	{chartType: "waterfall", keywords: []string{"waterfall", "bridge", "variance", "change breakdown", "incremental", "moved from", "reconcile", "walk", "drivers"}, baseScore: 0.92, rationale: "Waterfall chart for showing incremental changes"},
	{chartType: "funnel", keywords: []string{"funnel", "conversion", "pipeline", "attrition", "drop-off"}, baseScore: 0.92, rationale: "Funnel chart for conversion pipeline visualization"},
	{chartType: "gauge", keywords: []string{"gauge", "meter", "speedometer", "target", "threshold", "progress toward"}, baseScore: 0.90, rationale: "Gauge for single-value progress or target tracking"},
}

var diagramRules = []diagramRule{
	{diagramType: "timeline", keywords: []string{"timeline", "milestone", "chronological", "history", "evolution"}, baseScore: 0.90, rationale: "Timeline diagram for chronological events"},
	{diagramType: "process_flow", keywords: []string{"process", "flow", "workflow", "decision", "flowchart", "procedure", "pipeline"}, baseScore: 0.90, rationale: "Process flow diagram with steps and decisions"},
	{diagramType: "pyramid", keywords: []string{"pyramid", "hierarchy", "maslow", "tiered", "levels"}, baseScore: 0.90, rationale: "Pyramid diagram for hierarchical structures"},
	{diagramType: "venn", keywords: []string{"venn", "overlap", "intersection", "shared", "common ground"}, baseScore: 0.92, rationale: "Venn diagram for showing overlapping concepts"},
	{diagramType: "swot", keywords: []string{"swot", "strengths", "weaknesses", "opportunities", "threats"}, baseScore: 0.95, rationale: "SWOT analysis diagram"},
	{diagramType: "org_chart", keywords: []string{"org chart", "organization", "reporting structure", "hierarchy chart", "team structure"}, baseScore: 0.92, rationale: "Organizational chart for reporting structures"},
	{diagramType: "gantt", keywords: []string{"gantt", "project plan", "schedule", "task timeline", "project timeline"}, baseScore: 0.92, rationale: "Gantt chart for project scheduling"},
	{diagramType: "matrix_2x2", keywords: []string{"matrix", "quadrant", "2x2", "positioning", "priority matrix", "impact effort"}, baseScore: 0.90, rationale: "2x2 matrix for positioning and prioritization"},
	{diagramType: "porters_five_forces", keywords: []string{"porter", "five forces", "competitive", "industry analysis"}, baseScore: 0.95, rationale: "Porter's Five Forces competitive analysis"},
	{diagramType: "house_diagram", keywords: []string{"house", "temple", "pillars", "foundation", "strategic house"}, baseScore: 0.90, rationale: "House/temple diagram for strategic frameworks"},
	{diagramType: "business_model_canvas", keywords: []string{"business model canvas", "bmc", "osterwalder", "lean canvas"}, baseScore: 0.95, rationale: "Business Model Canvas for business design"},
	{diagramType: "value_chain", keywords: []string{"value chain", "porter value", "primary activities", "support activities"}, baseScore: 0.92, rationale: "Value chain analysis diagram"},
	{diagramType: "fishbone", keywords: []string{"fishbone", "ishikawa", "cause and effect", "root cause", "cause effect"}, baseScore: 0.92, rationale: "Fishbone/Ishikawa diagram for root cause analysis"},
	{diagramType: "pestel", keywords: []string{"pestel", "pest", "political", "economic", "social", "technological", "environmental", "legal"}, baseScore: 0.92, rationale: "PESTEL analysis framework"},
	{diagramType: "heatmap", keywords: []string{"heatmap", "heat map", "intensity", "density map"}, baseScore: 0.88, rationale: "Heatmap for visualizing intensity across two dimensions"},
	{diagramType: "nine_box_talent", keywords: []string{"9 box", "nine box", "talent grid", "performance potential"}, baseScore: 0.92, rationale: "9-box talent grid for performance vs. potential"},
	{diagramType: "kpi_dashboard", keywords: []string{"kpi dashboard", "metrics dashboard", "dashboard layout"}, baseScore: 0.88, rationale: "KPI dashboard layout for multiple metrics"},
	{diagramType: "panel_layout", keywords: []string{"panel", "panels", "info panel", "multi-panel"}, baseScore: 0.85, rationale: "Panel layout for organized information display"},
	{diagramType: "icon_columns", keywords: []string{"icon column", "feature column", "vertical icons"}, baseScore: 0.85, rationale: "Icon columns for vertical feature display"},
	{diagramType: "icon_rows", keywords: []string{"icon row", "feature row", "horizontal icons"}, baseScore: 0.85, rationale: "Icon rows for horizontal feature display"},
	{diagramType: "stat_cards", keywords: []string{"stat card", "metric card", "number card"}, baseScore: 0.85, rationale: "Stat cards for metric display"},
}

var placeholderRules = []placeholderRule{
	{slideType: "title", keywords: []string{"title slide", "opening slide", "cover", "intro slide", "welcome"}, baseScore: 0.95, rationale: "Title slide — use a standard placeholder layout for the opening"},
	{slideType: "section", keywords: []string{"section", "divider", "chapter", "section break", "transition"}, baseScore: 0.92, rationale: "Section divider slide for separating deck sections"},
	{slideType: "content", keywords: []string{"bullet", "text", "talking points", "key points", "summary", "overview", "agenda"}, baseScore: 0.85, rationale: "Standard content slide with title and bullets"},
	{slideType: "two-column", keywords: []string{"two column", "side by side", "left right", "dual", "split layout"}, baseScore: 0.88, rationale: "Two-column layout for side-by-side content"},
	{slideType: "image", keywords: []string{"image", "photo", "picture", "screenshot", "visual"}, baseScore: 0.88, rationale: "Image-focused slide layout"},
	{slideType: "blank", keywords: []string{"blank", "empty", "free form", "custom layout"}, baseScore: 0.80, rationale: "Blank slide for fully custom content"},
	// go-slide-creator-biw2e / -deb2h: financials, P&L, pricing tiers and
	// segment splits are tables in a consulting deck — not bullets, not a
	// chart_insight. Without a table candidate "financial table of P&L" falls
	// through to raw_shape_grid at 0.30.
	{slideType: "table", keywords: []string{"table", "tabular", "p&l", "profit and loss", "income statement", "balance sheet", "financials", "financial statement", "price list", "rate card", "segment split", "line items", "risk register"}, baseScore: 0.90, rationale: "Native PowerPoint table (content type table / DeckSpec kind table): exact figures in rows and columns, with totals_row for a totals / subtotals row, column_alignments for right-aligned numbers and the units in the header or caption"},
}

// RecommendVisual scores all visual categories against the given intent and hints,
// returning up to maxCandidates results ranked by score. This is the unified
// replacement for recommend_pattern — it routes to placeholder layouts, named
// patterns, charts, diagrams, or raw shape_grid as appropriate.
func RecommendVisual(reg *Registry, intent string, hints *VisualHints, maxCandidates int, opts ...*RecommendOptions) RecommendVisualResult {
	if maxCandidates <= 0 {
		maxCandidates = 5
	}
	if hints == nil {
		hints = &VisualHints{}
	}
	hints = withAudienceContext(hints)
	var options *RecommendOptions
	if len(opts) > 0 && opts[0] != nil {
		options = opts[0]
	}

	intentLower, numberFree := stripNumberFree(strings.ToLower(intent))
	if unsupported := unsupportedVisualIntent(intentLower); unsupported != "" {
		return RecommendVisualResult{
			Candidates:        []VisualCandidate{},
			QueryUnderstood:   summarizeVisualIntent(intentLower, hints) + ". " + unsupportedVisualRecipe(unsupported),
			UnsupportedVisual: unsupported,
		}
	}

	// Build recency count map for variety penalty on patterns.
	var recencyCount map[string]int
	if options != nil && options.PreferVariety && len(options.RecentPatterns) > 0 {
		recencyCount = make(map[string]int, len(options.RecentPatterns))
		for _, p := range options.RecentPatterns {
			recencyCount[p]++
		}
	}

	all := scoreVisualUniverse(reg, intentLower, hints, recencyCount)
	if numberFree {
		penaliseNumberLed(all)
	}

	// Explicit-candidates mode: rank only the supplied shortlist across all
	// visual categories with no threshold cutoff and no truncation.
	if options != nil && len(options.Candidates) > 0 {
		names := make([]string, len(options.Candidates))
		for i, n := range options.Candidates {
			// "bar_chart" and "bar" are one chart type (go-slide-creator-7sqof).
			names[i] = canonicalCandidateName(reg, n)
		}
		return recommendVisualOnlyCandidates(reg, intentLower, hints, names, recencyCount, all)
	}
	applyVisualRecencyDecay(all, intentLower, recencyCount)

	// Sort by score descending.
	sort.Slice(all, func(i, j int) bool {
		if all[i].Score != all[j].Score {
			return all[i].Score > all[j].Score
		}
		return all[i].Name < all[j].Name
	})

	filtered := truncateVisualCandidates(all, maxCandidates)
	if len(filtered) == 0 {
		filtered = fallbackVisualCandidates(reg, intentLower, hints)
		applyVisualRecencyDecay(filtered, intentLower, recencyCount)
	}

	result := RecommendVisualResult{
		Candidates:      filtered,
		QueryUnderstood: summarizeVisualIntent(intentLower, hints),
	}

	result.DisambiguatingQuestions = patternPlacementQuestions(suggestVisualQuestions(hints, intentLower, filtered), filtered)
	AnnotateDiffersBy(reg, result.Candidates)

	return result
}

// applyVisualRecencyDecay runs after intent routing, whose score floors could
// otherwise cancel the variety penalty. An outright visual request takes
// precedence over the deck's variety preference.
func applyVisualRecencyDecay(candidates []VisualCandidate, intentLower string, recencyCount map[string]int) {
	if len(recencyCount) == 0 {
		return
	}
	motifs := recentMotifs(recencyCount)
	words := intentWords(intentLower)
	for i := range candidates {
		c := &candidates[i]
		if c.Category != VisualCategoryPattern {
			continue
		}
		if penalty := patternRecencyPenalty(c.Name, recencyCount, motifs); penalty > 0 && !namedOutright(*c, words) {
			c.Score = roundScore(max(0, c.Score-penalty))
			c.ConfidenceBand = confidenceBand(c.Score)
		}
	}
}

// withAudienceContext keeps the audience as structured scoring context, never
// as keyword text. The caller's hints are copied, not modified.
func withAudienceContext(hints *VisualHints) *VisualHints {
	resolved := *hints
	if hints.Audience != "" {
		resolved.ContentHints.Audience = hints.Audience
	}
	return &resolved
}

// penaliseNumberLed lowers the score of a chart or a figure-led pattern when
// the intent has no figures to show: it has nothing to draw.
func penaliseNumberLed(all []VisualCandidate) {
	for i := range all {
		if all[i].Category == VisualCategoryChart || (all[i].Category == VisualCategoryPattern && isNumberLedPattern(all[i].Name)) {
			all[i].Score = roundScore(max(0, all[i].Score-numberFreePenalty))
		}
	}
}

// truncateVisualCandidates keeps the first limit candidates scoring 0.5 or more.
func truncateVisualCandidates(all []VisualCandidate, limit int) []VisualCandidate {
	var filtered []VisualCandidate
	for _, c := range all {
		if c.Score < 0.5 {
			continue
		}
		filtered = append(filtered, c)
		if len(filtered) >= limit {
			break
		}
	}
	return filtered
}

// fallbackVisualCandidates is the answer when nothing scored above threshold:
// an intent that states a count of things (three forces, eight categories)
// gets the pattern fallback the pattern recommender gives it; only an intent
// with no stated structure reaches raw_shape_grid (go-slide-creator-izxmp).
func fallbackVisualCandidates(reg *Registry, intentLower string, hints *VisualHints) []VisualCandidate {
	if n := statedItemCount(intentLower, hints); n >= 2 && n <= 12 {
		fb := fallbackCandidate(reg, &ContentHints{ItemCount: n}, nil, false)
		return []VisualCandidate{{Category: VisualCategoryPattern, Name: fb.PatternName, Score: fb.Score, Rationale: fb.Rationale, ConfidenceBand: confidenceLow}}
	}
	return []VisualCandidate{{
		Category:       VisualCategoryShapeGrid,
		Name:           "raw_shape_grid",
		Score:          0.30,
		Rationale:      "No specific visual type matched this intent. Consider using shape_grid directly to build a custom layout, or try rephrasing with more specific keywords.",
		ConfidenceBand: "low",
	}}
}

// recommendVisualOnlyCandidates ranks an explicit list of candidate names
// across all visual categories. Threshold cutoff and truncation are skipped —
// every supplied name is returned. The category for each name is resolved
// from the catalogs (placeholder rules, pattern registry, chart capabilities,
// diagram capabilities); names not found anywhere are returned with category
// raw_shape_grid and score 0, with a rationale noting the miss.
func scoreVisualShortlistFallback(reg *Registry, intentLower string, hints *VisualHints, names []string, recencyCount map[string]int) RecommendVisualResult {
	placeholderByType := make(map[string]placeholderRule, len(placeholderRules))
	for _, r := range placeholderRules {
		placeholderByType[r.slideType] = r
	}
	chartByType := make(map[string]chartRule, len(chartRules))
	for _, r := range chartRules {
		chartByType[r.chartType] = r
	}
	diagramByType := make(map[string]diagramRule, len(diagramRules))
	for _, r := range diagramRules {
		diagramByType[r.diagramType] = r
	}
	readyCharts := make(map[string]bool)
	for _, c := range svggen.ChartCapabilities() {
		if c.Status == "ready" {
			readyCharts[c.Type] = true
		}
	}
	readyDiagrams := make(map[string]bool)
	for _, d := range svggen.DiagramCapabilitiesReady() {
		readyDiagrams[d.Type] = true
	}

	// scoreLeaf scores one constituent of a compose name in its own
	// category: "chart:pyramid"-style tokens never resolve to the pattern.
	scoreLeaf := func(l composeLeaf) VisualCandidate {
		switch l.category {
		case VisualCategoryChart:
			if cr, ok := chartByType[l.name]; ok {
				return VisualCandidate{Category: l.category, Name: l.name, Score: roundScore(scoreChartRule(cr, intentLower, hints))}
			}
		case VisualCategoryDiagram:
			if dr, ok := diagramByType[l.name]; ok {
				return VisualCandidate{Category: l.category, Name: l.name, Score: roundScore(scoreKeywords(dr.keywords, intentLower, dr.baseScore))}
			}
		default:
			leaf := []VisualCandidate{scoreVisualCandidate(reg, intentLower, hints, l.name,
				placeholderByType, chartByType, diagramByType, readyCharts, readyDiagrams)}
			applyVisualRecencyDecay(leaf, intentLower, recencyCount)
			return leaf[0]
		}
		return VisualCandidate{Category: l.category, Name: l.name}
	}

	out := make([]VisualCandidate, 0, len(names))
	for _, name := range names {
		if strings.HasPrefix(name, "compose:") {
			// Own emitted compose names resolve to the same candidate normal
			// mode returns (go-slide-creator-cny8c).
			out = append(out, scoreComposeShortlistCandidate(reg, intentLower, hints, name, scoreLeaf))
			continue
		}
		if name == RegionsKindName {
			out = append(out, scoreRegionsShortlistCandidate(reg, intentLower, hints))
			continue
		}
		out = append(out, scoreVisualCandidate(reg, intentLower, hints, name,
			placeholderByType, chartByType, diagramByType, readyCharts, readyDiagrams))
	}
	preferNativeLabelledMatrix(out, intentLower)
	applyChartHint(out, hints, intentLower)
	out = applyConsultingShortlistRouting(out, intentLower, hints)
	if processFlowDemotion(intentLower, &hints.ContentHints) {
		// The same ordered-steps demotion the open ranking applies to the
		// flowchart diagram (the pattern family is demoted in scoreAndDedup).
		for i := range out {
			if out[i].Category == VisualCategoryDiagram && out[i].Name == "process_flow" {
				out[i].Score = roundScore(math.Max(0, out[i].Score-processFlowDemotionPenalty))
				out[i].ConfidenceBand = confidenceBand(out[i].Score)
			}
		}
	}
	applyLiteralNameRouting(out, intentLower)
	applyTwinCueRouting(out, intentLower)
	out = rankShortlistCompound(out)
	out = applyPatternPlacementGuidance(reg, intentLower, hints, out, true)

	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Name < out[j].Name
	})

	AnnotateDiffersBy(reg, out)
	return RecommendVisualResult{
		Candidates:              out,
		QueryUnderstood:         summarizeVisualIntent(intentLower, hints),
		DisambiguatingQuestions: patternPlacementQuestions(suggestVisualQuestions(hints, intentLower, out), out),
	}
}

// preferNativeLabelledMatrix steers qualitative, named-quadrant work to the
// editable PowerPoint pattern. The SVG diagram remains available for actual
// numeric x/y scatter plots, where moving points would distort the evidence.
func preferNativeLabelledMatrix(candidates []VisualCandidate, intent string) {
	matrix := strings.Contains(intent, "matrix") || strings.Contains(intent, "quadrant") || strings.Contains(intent, "2x2")
	labelled := strings.Contains(intent, "labelled") || strings.Contains(intent, "labeled") ||
		strings.Contains(intent, "named") || strings.Contains(intent, "initiative") ||
		strings.Contains(intent, "quadrant labels")
	scatter := strings.Contains(intent, "scatter") || strings.Contains(intent, "coordinates") ||
		strings.Contains(intent, "x/y") || strings.Contains(intent, "plot points")
	if !matrix || !labelled || scatter {
		return
	}
	for i := range candidates {
		c := &candidates[i]
		switch {
		case c.Category == VisualCategoryPattern && c.Name == "matrix-2x2":
			c.Score = roundScore(math.Min(1, c.Score+0.12))
			c.Rationale += "; native editable quadrant labels keep named items clear of points"
		case c.Category == VisualCategoryDiagram && c.Name == "matrix_2x2":
			c.Score = roundScore(math.Max(0, c.Score-0.12))
			c.Rationale += "; use for numeric x/y positions, not a labelled quadrant list"
		default:
			continue
		}
		c.ConfidenceBand = confidenceBand(c.Score)
	}
}

// scoreVisualCandidate resolves a single candidate name to its category and
// score. It returns a VisualCandidate even when the name matches no rule —
// the caller chose this name and is owed a ranked entry.
func scoreVisualCandidate( //nolint:gocognit // one scoring term per candidate trait
	reg *Registry, intentLower string, hints *VisualHints, name string,
	placeholderByType map[string]placeholderRule,
	chartByType map[string]chartRule,
	diagramByType map[string]diagramRule,
	readyCharts, readyDiagrams map[string]bool,
) VisualCandidate {
	// 1. Placeholder layouts.
	if pr, ok := placeholderByType[name]; ok {
		s := scoreKeywords(pr.keywords, intentLower, pr.baseScore)
		return VisualCandidate{
			Category:       VisualCategoryPlaceholder,
			Name:           name,
			Score:          roundScore(s),
			Rationale:      pr.rationale,
			ConfidenceBand: confidenceBand(s),
		}
	}

	// 2. Named patterns in the registry.
	if reg != nil {
		if _, ok := reg.Get(name); ok {
			var (
				bestRule  rule
				bestScore float64
				haveRule  bool
			)
			for i := range rules {
				if rules[i].pattern != name {
					continue
				}
				s := scoreRule(rules[i], intentLower, &hints.ContentHints)
				if !haveRule || s > bestScore {
					bestRule = rules[i]
					bestScore = s
					haveRule = true
				}
			}
			rationale := "Named pattern from the catalog (no scoring rule matched intent keywords)."
			if haveRule {
				rationale = bestRule.rationale
			}
			// Apply density adjustments inline.
			if hints.DensityHint != "" && reg != nil {
				if pat, ok := reg.Get(name); ok {
					patDensity := pat.Taxonomy().DensityClass
					switch {
					case patDensity == hints.DensityHint:
						bestScore += 0.10
					case densityDistance(patDensity, hints.DensityHint) > 1:
						bestScore -= 0.15
					default:
						bestScore -= 0.05
					}
				}
				if bestScore > 1.0 {
					bestScore = 1.0
				}
				if bestScore < 0 {
					bestScore = 0
				}
			}
			bestScore = adjustVisualPatternScore(name, bestScore, hints)
			return VisualCandidate{
				Category:       VisualCategoryPattern,
				Name:           name,
				Score:          roundScore(bestScore),
				Rationale:      rationale,
				ConfidenceBand: confidenceBand(bestScore),
			}
		}
	}

	// 3. Chart types (ready ones only — non-ready charts can't render).
	if readyCharts[name] {
		if cr, ok := chartByType[name]; ok {
			s := scoreChartRule(cr, intentLower, hints)
			return VisualCandidate{
				Category:       VisualCategoryChart,
				Name:           name,
				Score:          roundScore(s),
				Rationale:      cr.rationale,
				ConfidenceBand: confidenceBand(s),
			}
		}
	}

	// 4. Diagram types (ready ones only).
	if readyDiagrams[name] {
		if dr, ok := diagramByType[name]; ok {
			s := scoreKeywords(dr.keywords, intentLower, dr.baseScore)
			return VisualCandidate{
				Category:       VisualCategoryDiagram,
				Name:           name,
				Score:          roundScore(s),
				Rationale:      dr.rationale,
				ConfidenceBand: confidenceBand(s),
			}
		}
	}

	// 5. Raw shape_grid escape hatch.
	if name == "raw_shape_grid" {
		return VisualCandidate{
			Category:       VisualCategoryShapeGrid,
			Name:           name,
			Score:          0.30,
			Rationale:      "Raw shape_grid for fully custom layouts.",
			ConfidenceBand: confidenceBand(0.30),
		}
	}

	// 6. Unknown candidate — still returned, with rationale noting the miss.
	return VisualCandidate{
		Category:       VisualCategoryShapeGrid,
		Name:           name,
		Score:          0,
		Rationale:      "Unknown candidate name; not found in placeholder, pattern, chart, or diagram catalogs.",
		ConfidenceBand: confidenceBand(0),
	}
}

func adjustVisualPatternScore(name string, score float64, hints *VisualHints) float64 {
	if name == "stat-hero" && (hints.DataPoints > 1 || hints.SeriesCount > 1) {
		return math.Max(0, score-0.30)
	}
	return score
}

// A chart hint prioritizes matching chart candidates without inventing a chart
// type when no chart keyword matched. It applies to normal and shortlist mode.
func applyChartHint(candidates []VisualCandidate, hints *VisualHints, intentLower string) {
	if !hints.HasChart {
		return
	}
	hasMatch := false
	for _, candidate := range candidates {
		if candidate.Category == VisualCategoryChart && candidate.Score > 0 && !chartOverloaded(candidate.Name, hints, intentLower) {
			hasMatch = true
			break
		}
	}
	if !hasMatch {
		return
	}
	for i := range candidates {
		candidate := &candidates[i]
		if candidate.Score <= 0 {
			continue
		}
		if candidate.Category == VisualCategoryChart && !chartOverloaded(candidate.Name, hints, intentLower) {
			candidate.Score = roundScore(math.Min(1, candidate.Score+0.10))
			candidate.Rationale += "; chart data is already available"
		} else if candidate.Category != VisualCategoryChart {
			candidate.Score = roundScore(math.Max(0, candidate.Score-0.10))
		}
		candidate.ConfidenceBand = confidenceBand(candidate.Score)
	}
}

// pieMaxRecommendedSlices is the most categories recommend_visual still ranks
// a pie / donut for; past it a sorted bar chart reads better
// (go-slide-creator-ihlsr).
const pieMaxRecommendedSlices = 5

func chartOverloaded(name string, hints *VisualHints, intentLower string) bool {
	return ((name == "pie" || name == "donut") && (hints.DataPoints > pieMaxRecommendedSlices || hints.SeriesCount > 1)) ||
		// A gauge shows one value against a target; a series, a timeline or a
		// tiered structure ("target architecture") is not that
		// (go-slide-creator-ux1fl).
		(name == "gauge" && (hints.DataPoints > 1 || hints.SeriesCount > 1 || hasTimeSeriesIntent(intentLower) || intentIsTieredStructure(intentWords(intentLower))))
}

// scorePlaceholders evaluates placeholder layout rules.
func scorePlaceholders(intentLower string) []VisualCandidate {
	var candidates []VisualCandidate
	for _, r := range placeholderRules {
		score := scoreKeywords(r.keywords, intentLower, r.baseScore)
		if score < 0.3 {
			continue
		}
		candidates = append(candidates, VisualCandidate{
			Category:       VisualCategoryPlaceholder,
			Name:           r.slideType,
			Score:          roundScore(score),
			Rationale:      r.rationale,
			ConfidenceBand: confidenceBand(score),
		})
	}
	return dedupByName(candidates)
}

// scorePatterns evaluates named pattern rules, reusing the existing scoring logic.
func scorePatterns(reg *Registry, intentLower string, hints *ContentHints) []VisualCandidate {
	flat := scoreAndDedup(intentLower, hints)

	// Apply density-class preference when the caller provides a density hint.
	if hints != nil && hints.DensityHint != "" && reg != nil {
		applyDensityPreference(flat, reg, hints.DensityHint)
	}

	var candidates []VisualCandidate
	for _, c := range flat {
		if c.score < 0.3 {
			continue
		}
		// Verify pattern actually exists in registry.
		if reg != nil {
			if _, ok := reg.Get(c.rule.pattern); !ok {
				continue
			}
		}
		candidates = append(candidates, VisualCandidate{
			Category:       VisualCategoryPattern,
			Name:           c.rule.pattern,
			Score:          roundScore(c.score),
			Rationale:      c.rule.rationale,
			ConfidenceBand: confidenceBand(c.score),
			DiversityBonus: c.diversityBonus,
		})
	}
	return candidates
}

// applyDensityPreference boosts patterns whose DensityClass matches the hint
// and penalizes those that diverge.
func applyDensityPreference(flat []scored, reg *Registry, densityHint string) {
	for i := range flat {
		pat, ok := reg.Get(flat[i].rule.pattern)
		if !ok {
			continue
		}
		patDensity := pat.Taxonomy().DensityClass
		if patDensity == densityHint {
			flat[i].score += 0.10
		} else if densityDistance(patDensity, densityHint) > 1 {
			// Two steps away (low vs high): larger penalty
			flat[i].score -= 0.15
		} else {
			// One step away: small penalty
			flat[i].score -= 0.05
		}
		if flat[i].score > 1.0 {
			flat[i].score = 1.0
		}
		if flat[i].score < 0.0 {
			flat[i].score = 0.0
		}
	}
}

// densityDistance returns the ordinal distance between two density classes.
func densityDistance(a, b string) int {
	ord := map[string]int{"low": 0, "medium": 1, "high": 2}
	va, oka := ord[a]
	vb, okb := ord[b]
	if !oka || !okb {
		return 0
	}
	d := va - vb
	if d < 0 {
		return -d
	}
	return d
}

// scoreCharts evaluates chart type rules.
func scoreCharts(intentLower string, hints *VisualHints) []VisualCandidate {
	// Build a set of ready chart types for validation.
	readyCharts := make(map[string]bool)
	for _, c := range svggen.ChartCapabilities() {
		if c.Status == "ready" {
			readyCharts[c.Type] = true
		}
	}

	var candidates []VisualCandidate
	for _, r := range chartRules {
		if !readyCharts[r.chartType] {
			continue
		}
		score := scoreChartRule(r, intentLower, hints)
		if score < 0.3 {
			continue
		}
		candidates = append(candidates, VisualCandidate{
			Category:       VisualCategoryChart,
			Name:           r.chartType,
			Score:          roundScore(score),
			Rationale:      r.rationale,
			ConfidenceBand: confidenceBand(score),
		})
	}
	return dedupByName(candidates)
}

func scoreChartRule(r chartRule, intentLower string, hints *VisualHints) float64 {
	if r.chartType == "funnel" {
		words := intentWords(intentLower)
		sequential := false
		for _, cue := range []string{"funnel", "pipeline", "stage", "stages", "drop-off", "drop off"} {
			if intentContainsPhrase(words, intentWords(cue)) {
				sequential = true
				break
			}
		}
		if !sequential {
			return 0
		} // Attrition and conversion alone are metric names, not stages.
	}
	score := scoreKeywords(r.keywords, intentLower, r.baseScore)
	if score == 0 {
		return 0
	}
	if r.needsMultiSeries && hints.SeriesCount > 1 {
		score += 0.05
	}
	if r.needsSingleSeries && hints.SeriesCount > 1 {
		score -= 0.2
	}
	if (r.chartType == "pie" || r.chartType == "donut") && hints.DataPoints > pieMaxRecommendedSlices {
		score -= 0.45 // overloaded slice labels: drop from normal recommendations
	}
	if r.chartType == "pie" && hints.DataPoints > 0 && hints.DataPoints <= 6 && intentContainsPhrase(intentWords(intentLower), []string{"allocation"}) {
		score += 0.06
	}
	if r.chartType == "gauge" && chartOverloaded(r.chartType, hints, intentLower) {
		score -= 0.55 // one-value gauge cannot represent a series or timeline
	}
	if r.chartType == "line" && hints.DataPoints >= 6 {
		score += 0.05
	}
	if chartOverloaded(r.chartType, hints, intentLower) {
		score = math.Min(score, 0.49)
	}
	return math.Max(0, math.Min(1, score))
}

func hasTimeSeriesIntent(intentLower string) bool {
	words := intentWords(intentLower)
	for _, temporal := range []string{"monthly", "month", "quarterly", "quarters", "yearly", "years", "trend", "time series"} {
		if intentContainsPhrase(words, intentWords(temporal)) {
			return true
		}
	}
	return false
}

// scoreDiagrams evaluates diagram type rules.
func scoreDiagrams(intentLower string) []VisualCandidate {
	// Build a set of ready diagram types for validation.
	readyDiagrams := make(map[string]bool)
	for _, d := range svggen.DiagramCapabilitiesReady() {
		readyDiagrams[d.Type] = true
	}

	var candidates []VisualCandidate
	for _, r := range diagramRules {
		if !readyDiagrams[r.diagramType] {
			continue
		}
		text := intentLower
		if r.diagramType == "venn" {
			text = vennIntentText(intentLower)
		}
		score := scoreKeywords(r.keywords, text, r.baseScore)
		if score < 0.3 {
			continue
		}
		candidates = append(candidates, VisualCandidate{
			Category:       VisualCategoryDiagram,
			Name:           r.diagramType,
			Score:          roundScore(score),
			Rationale:      r.rationale,
			ConfidenceBand: confidenceBand(score),
		})
	}
	return dedupByName(candidates)
}

// scoreKeywords computes a score based on keyword matches against intent.
func scoreKeywords(keywords []string, intentLower string, baseScore float64) float64 {
	matchCount, longest := matchIntentKeywords(keywords, intentLower)
	if matchCount == 0 {
		return 0
	}
	score := baseScore + keywordSpecificityBonus(longest)
	if matchCount > 1 {
		score += 0.05 * float64(min(matchCount-1, 3))
	}
	return math.Min(score, 1)
}

// dedupByName keeps the highest-scoring candidate for each name.
func dedupByName(candidates []VisualCandidate) []VisualCandidate {
	best := make(map[string]VisualCandidate)
	for _, c := range candidates {
		if prev, ok := best[c.Name]; !ok || c.Score > prev.Score {
			best[c.Name] = c
		}
	}
	result := make([]VisualCandidate, 0, len(best))
	for _, c := range best {
		result = append(result, c)
	}
	return result
}

func roundScore(s float64) float64 {
	return math.Round(s*100) / 100
}

// summarizeVisualIntent creates a human-readable echo of how the query was parsed.
func summarizeVisualIntent(intent string, hints *VisualHints) string {
	base := summarizeIntent(intent, &hints.ContentHints)
	var sb strings.Builder
	sb.WriteString(base)
	if hints.DataPoints > 0 {
		fmt.Fprintf(&sb, ", data_points=%d", hints.DataPoints)
	}
	if hints.SeriesCount > 0 {
		fmt.Fprintf(&sb, ", series_count=%d", hints.SeriesCount)
	}
	if hints.Audience != "" {
		fmt.Fprintf(&sb, ", audience=%q", hints.Audience)
	}
	return sb.String()
}

// composeIntentKeywords lists intent fragments that signal the agent is asking
// for a single slide that combines multiple visual elements. A match boosts
// the compose envelope candidate so agents discover the feature without
// reading the raw input schema.
var composeIntentKeywords = []string{
	"side by side", "side-by-side", "alongside", "next to",
	"combine", "combined", "composition", "composed",
	"compose", "merge", "split layout",
	"with chart", "with diagram", "with kpi", "with quote", "with sparkline",
	"kpi and chart", "kpi + chart", "panels and quote",
	"two patterns", "multi-pattern", "multi pattern",
	"hybrid layout", "hybrid slide",
	"one slide showing both", "both on one slide",
}

// composeNameFor returns the canonical compose-candidate name for the given
// (left, right) sibling pair. The pair is sorted so "stylish-panels +
// pull-quote" and "pull-quote + stylish-panels" produce the same name and
// thus dedupe in the final ranking.
func composeNameFor(left, right string) string {
	if left == right {
		return "compose:" + left
	}
	a, b := left, right
	if a > b {
		a, b = b, a
	}
	return "compose:" + a + "+" + b
}

// scoreCompose returns compose-envelope candidates. Two signals fire:
//
//  1. The intent contains an explicit "combine these two things" keyword
//     (composeIntentKeywords). In that case the highest-scoring compatible
//     pattern candidates are paired into a compose suggestion.
//  2. The highest-scoring compatible pair declares compose-affinity via
//     PatternTaxonomy.ComposesWith. This surfaces compose even when the user
//     did not name it, because the underlying patterns are known sibling-
//     compatible (e.g., stylish-panels ↔ pull-quote).
//
// Each compose candidate carries placement.composable_with populated with the
// pair of sibling pattern names so agents have the exact names to plug into a
// ComposeInput envelope without a second discovery call.
func scoreCompose(reg *Registry, intentLower string, patternCandidates []VisualCandidate) []VisualCandidate {
	if reg == nil || len(patternCandidates) < 2 {
		return nil
	}

	// Scoring starts from a map-backed universe, so callers need not arrive in
	// score order. Sort a private copy before the first-compatible-pair scan;
	// names break ties deterministically without mutating caller candidates.
	patternCandidates = append([]VisualCandidate(nil), patternCandidates...)
	sort.Slice(patternCandidates, func(i, j int) bool {
		if patternCandidates[i].Score != patternCandidates[j].Score {
			return patternCandidates[i].Score > patternCandidates[j].Score
		}
		return patternCandidates[i].Name < patternCandidates[j].Name
	})

	// Detect explicit compose intent.
	explicitIntent := false
	for _, kw := range composeIntentKeywords {
		if strings.Contains(intentLower, kw) {
			explicitIntent = true
			break
		}
	}

	// Find the highest-scoring compatible pair.
	// patternCandidates is now in scored order; iterate to find
	// the first pair where either declares the other in its ComposesWith axis.
	type pairCand struct {
		left, right string
		score       float64
	}
	var bestPair *pairCand

	for i := 0; i < len(patternCandidates); i++ {
		pi, ok := reg.Get(patternCandidates[i].Name)
		if !ok {
			continue
		}
		ciWith := pi.Taxonomy().ComposesWith
		for j := i + 1; j < len(patternCandidates); j++ {
			pj, ok := reg.Get(patternCandidates[j].Name)
			if !ok {
				continue
			}
			if !slices.Contains(ciWith, patternCandidates[j].Name) {
				// Either side may declare affinity, matching pairAffinity and
				// caller-only shortlist scoring.
				if !slices.Contains(pj.Taxonomy().ComposesWith, patternCandidates[i].Name) {
					continue
				}
			}
			// Average the two scores so the compose candidate sits between
			// its constituent patterns (compose is an additional option, not
			// a replacement for the individual recommendations).
			combined := (patternCandidates[i].Score + patternCandidates[j].Score) / 2
			if bestPair == nil || combined > bestPair.score {
				bestPair = &pairCand{
					left:  patternCandidates[i].Name,
					right: patternCandidates[j].Name,
					score: combined,
				}
			}
			// Stop on the first pair for each i — the candidates are already
			// score-ordered so the next j only ties or loses.
			break
		}
	}

	if bestPair == nil {
		return nil
	}

	// Boost the score when the user explicitly asked for a composed layout.
	score := bestPair.score
	rationale := fmt.Sprintf(
		"Compose envelope combining %q and %q — the pair declares compose-affinity in its taxonomy.",
		bestPair.left, bestPair.right,
	)
	if explicitIntent {
		score += 0.10
		rationale = fmt.Sprintf(
			"Compose envelope combining %q and %q — the intent requests a multi-pattern layout and the pair declares compose-affinity.",
			bestPair.left, bestPair.right,
		)
	}
	if score > 1.0 {
		score = 1.0
	}

	return []VisualCandidate{{
		Category:       VisualCategoryCompose,
		Name:           composeNameFor(bestPair.left, bestPair.right),
		Score:          roundScore(score),
		Rationale:      rationale,
		ConfidenceBand: confidenceBand(score),
		Placement: &PlacementGuidance{
			PreferredPlacement: "placeholder",
			HostStrategy:       "pattern_expansion",
			GridEmbeddable:     false,
			RenderPipeline:     "native_ooxml",
			ComposableWith:     []string{bestPair.left, bestPair.right},
		},
		Composition: pairComposition(reg, bestPair.left, bestPair.right, intentLower),
	}}
}

// suggestVisualQuestions returns clarifying questions to refine the recommendation.
func suggestVisualQuestions(hints *VisualHints, intent string, candidates []VisualCandidate) []string {
	var qs []string

	// Check if multiple categories are competing.
	if len(candidates) >= 2 {
		cat1, cat2 := candidates[0].Category, candidates[1].Category
		gap := candidates[0].Score - candidates[1].Score
		if cat1 != cat2 && gap < 0.1 {
			qs = append(qs, "Should this slide show data (chart/diagram) or structured text (pattern/layout)?")
		}
	}

	if hints.ItemCount == 0 {
		qs = append(qs, "How many items will this slide contain?")
	}

	// Data-oriented questions.
	hasDataKeywords := false
	for _, kw := range []string{"chart", "graph", "data", "trend", "compare", "metric"} {
		if strings.Contains(intent, kw) {
			hasDataKeywords = true
			break
		}
	}
	if hasDataKeywords && hints.DataPoints == 0 {
		qs = append(qs, "How many data points or categories are in the dataset?")
	}
	if hasDataKeywords && hints.SeriesCount == 0 {
		qs = append(qs, "Is this a single series or multiple series comparison?")
	}

	if len(qs) > 3 {
		qs = qs[:3]
	}
	return qs
}

// scoreVisualUniverse applies the same contextual ranking before either open
// truncation or caller shortlist filtering.
func scoreVisualUniverse(reg *Registry, intentLower string, hints *VisualHints, recencyCount map[string]int) []VisualCandidate {
	var all []VisualCandidate

	// 1. Score placeholder layouts.
	all = append(all, scorePlaceholders(intentLower)...)

	// 2. Score named patterns (reuse existing Recommend logic).
	patternCandidates := scorePatterns(reg, intentLower, &hints.ContentHints)
	for i := range patternCandidates {
		patternCandidates[i].Score = roundScore(adjustVisualPatternScore(patternCandidates[i].Name, patternCandidates[i].Score, hints))
		patternCandidates[i].ConfidenceBand = confidenceBand(patternCandidates[i].Score)
	}
	all = append(all, patternCandidates...)

	// 3. Score chart types.
	all = append(all, scoreCharts(intentLower, hints)...)

	// 4. Score diagram types.
	all = append(all, scoreDiagrams(intentLower)...)
	preferNativeLabelledMatrix(all, intentLower)

	// 5. Score compose envelopes — emitted when the intent suggests combining
	// multiple patterns on one slide OR when the top pattern candidates have
	// declared compose-affinity (PatternTaxonomy.ComposesWith).
	applyVisualRecencyDecay(patternCandidates, intentLower, recencyCount)
	all = append(all, scoreCompose(reg, intentLower, patternCandidates)...)
	applyChartHint(all, hints, intentLower)
	all = applyConsultingIntentRouting(all, intentLower, hints)

	// Route ordered-steps / ToC intents away from the process_flow diagram. The
	// process-flow *pattern* is already demoted inside scoreAndDedup; here we
	// apply the same demotion to the flowchart diagram so a short numbered list
	// doesn't surface a decision-diamond diagram as the top visual.
	if processFlowDemotion(intentLower, &hints.ContentHints) {
		for i := range all {
			if all[i].Category == VisualCategoryDiagram && all[i].Name == "process_flow" {
				all[i].Score = roundScore(math.Max(0, all[i].Score-processFlowDemotionPenalty))
			}
		}
	}

	// 6. A visual the intent names outright outranks incidental keyword
	// matches, and an ability only one form of a visual has breaks the tie
	// between its forms (go-slide-creator-bdvhj).
	applyLiteralNameRouting(all, intentLower)
	applyTwinCueRouting(all, intentLower)

	// 7. An explicit same-slide request for several different views (a chart
	// left, a KPI upper-right, a timeline lower-right) is one heterogeneous
	// composition, ranked above every partial view (go-slide-creator-lp0o8).
	all = scoreCompoundCompose(reg, intentLower, hints, all)
	all = scorePairedSplit(intentLower, hints, all)
	all = applyPatternPlacementGuidance(reg, intentLower, hints, all, false)

	return all
}

// A shortlist is a projection of the already-scored universe. Only caller-only
// candidates (including explicit compositions and zero-keyword alternatives)
// need the fallback scorer, since the open model does not emit them.
func recommendVisualOnlyCandidates(reg *Registry, intentLower string, hints *VisualHints, names []string, recencyCount map[string]int, universe []VisualCandidate) RecommendVisualResult {
	model := map[string]VisualCandidate{}
	for _, candidate := range universe {
		if _, exists := model[candidate.Name]; !exists {
			model[candidate.Name] = candidate
		}
	}
	out := make([]VisualCandidate, 0, len(names))
	var missing []string
	for _, name := range names {
		if candidate, ok := model[name]; ok {
			out = append(out, candidate)
		} else {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		fallback := scoreVisualShortlistFallback(reg, intentLower, hints, missing, recencyCount)
		out = append(out, fallback.Candidates...)
	}
	applyVisualRecencyDecay(out, intentLower, recencyCount)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Name < out[j].Name
	})
	AnnotateDiffersBy(reg, out)
	return RecommendVisualResult{Candidates: out, QueryUnderstood: summarizeVisualIntent(intentLower, hints), DisambiguatingQuestions: patternPlacementQuestions(suggestVisualQuestions(hints, intentLower, out), out)}
}
