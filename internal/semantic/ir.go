package semantic

// This file defines the semantic compiler's intermediate representation (IR):
// a normalized, planned view of a DeckSpec produced before the raw
// internal/deckinput.PresentationInput is emitted. The IR is the single place
// where deck rhythm, per-slide density, and visual-family policy are applied,
// so the later semantic-to-raw compiler phase (and the explain scaffold) read
// decisions from one source of truth rather than re-deriving them.
//
// Normalize is intentionally tolerant: an unknown or malformed slide kind
// yields a passthrough SlideIR rather than an error, so Explain works even on
// specs that still carry validation findings. The raw-pointer entries in the
// SourceMap are left empty here; the compiler populates them as it emits the
// PresentationInput in a later phase.

import (
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// NarrativeRole names the role a slide plays in the deck's narrative arc. It is
// derived from the slide kind and biases rhythm and emphasis decisions.
type NarrativeRole string

const (
	// RoleOpening is the deck's opening (title) slide.
	RoleOpening NarrativeRole = "opening"
	// RoleTransition is a section divider between content groups.
	RoleTransition NarrativeRole = "transition"
	// RoleSummary is a high-level summary of the deck's messages.
	RoleSummary NarrativeRole = "summary"
	// RoleEvidence presents supporting data (KPIs, charts).
	RoleEvidence NarrativeRole = "evidence"
	// RoleAnalysis interprets or contrasts evidence (comparison, process).
	RoleAnalysis NarrativeRole = "analysis"
	// RolePlan lays out a forward-looking plan (roadmap).
	RolePlan NarrativeRole = "plan"
	// RoleRecommendation frames a decision and its recommendation.
	RoleRecommendation NarrativeRole = "recommendation"
	// RoleClosing is the deck's closing slide.
	RoleClosing NarrativeRole = "closing"
	// RolePassthrough is an unrecognized or raw escape-hatch slide whose role is
	// not modeled by the compiler.
	RolePassthrough NarrativeRole = "passthrough"
)

// VisualFamily names the broad visual treatment a slide will receive. It drives
// monotony detection in the deck-level RhythmPlan.
type VisualFamily string

const (
	// FamilyStructural is title/section/closing chrome with minimal content.
	FamilyStructural VisualFamily = "structural"
	// FamilyText is prose- or bullet-dominated content.
	FamilyText VisualFamily = "text"
	// FamilyKPI is a big-number KPI treatment.
	FamilyKPI VisualFamily = "kpi"
	// FamilyChart is a chart-led treatment.
	FamilyChart VisualFamily = "chart"
	// FamilyComparison is a side-by-side comparison treatment.
	FamilyComparison VisualFamily = "comparison"
	// FamilyProcess is a sequential process/flow treatment.
	FamilyProcess VisualFamily = "process"
	// FamilyTimeline is a phased roadmap/timeline treatment.
	FamilyTimeline VisualFamily = "timeline"
	// FamilyTable is a native table. FamilyCards is a grid of cards (the team
	// grid) and FamilyList a stack of numbered rows (the next-steps closer).
	// None of the three counts as text: two tables, a team grid and the
	// closer must not read as "4 consecutive text slides" when no two of them
	// look alike (go-slide-creator-th6o9).
	FamilyTable VisualFamily = "table"
	FamilyCards VisualFamily = "cards"
	FamilyList  VisualFamily = "list"
	// FamilyPillars is a row of parallel pillars, FamilyMatrix a two-axis grid
	// (a risk heatmap, a 2x2) and FamilyOptions a scored option matrix. Each
	// looks like none of the others and unlike a side-by-side comparison, so a
	// run of them is not "N consecutive comparison slides"
	// (go-slide-creator-jbu6e).
	FamilyPillars VisualFamily = "pillars"
	FamilyMatrix  VisualFamily = "matrix"
	FamilyOptions VisualFamily = "options"
	// FamilyRaw is an unmodeled raw/passthrough slide.
	FamilyRaw VisualFamily = "raw"
)

// Density estimates how much content a slide carries, which informs pattern
// selection and overflow risk in later phases.
type Density string

const (
	// DensityLight is sparse content (structural chrome, a single statistic).
	DensityLight Density = "light"
	// DensityMedium is a typical content slide.
	DensityMedium Density = "medium"
	// DensityHeavy is a dense slide at risk of overflow.
	DensityHeavy Density = "heavy"
)

// VisualPlan captures the planned visual treatment of a single slide: its
// family, estimated density, and the selected named pattern and/or layout. A
// structural slide carries an empty Pattern and a non-empty Layout; a
// pattern-driven content slide carries both.
type VisualPlan struct {
	Family  VisualFamily `json:"family"`
	Density Density      `json:"density"`
	// Pattern is the selected named pattern (see internal/patterns), or "" when
	// the slide is rendered from a layout alone.
	Pattern string `json:"pattern,omitempty"`
	// Layout is the selected json2pptx slide_type / layout tag.
	Layout string `json:"layout,omitempty"`
	// Alternatives is a small deterministic set of supported compositions with
	// capacity reasons. It lets callers choose deliberately without invoking an
	// unconstrained layout optimizer.
	Alternatives []CompositionCandidate `json:"alternatives,omitempty"`
}

type CompositionCandidate struct {
	Pattern string `json:"pattern,omitempty"`
	Layout  string `json:"layout"`
	Reason  string `json:"reason"`
}

// SlideIR is the normalized, planned view of one semantic slide.
type SlideIR struct {
	// SourceIndex is the slide's index in the expanded semantic slide stream.
	SourceIndex  int    `json:"source_index"`
	SourcePath   string `json:"source_path,omitempty"`
	SectionTitle string `json:"section_title,omitempty"`
	// Appendix marks back matter: an appendix divider and the slides after it
	// (or a structure section with appendix: true). The deck-rhythm runs skip
	// these slides (go-slide-creator-khzni).
	Appendix bool `json:"appendix,omitempty"`
	// Kind is the semantic slide kind.
	Kind SlideKind `json:"kind"`
	// Title is the slide title extracted from the payload (may be empty).
	Title string `json:"title,omitempty"`
	// Takeaway is the slide's one-line takeaway (or insight), if present.
	Takeaway string `json:"takeaway,omitempty"`
	// Role is the slide's narrative role.
	Role NarrativeRole `json:"role"`
	// Visual is the planned visual treatment.
	Visual VisualPlan `json:"visual"`
	// Body is the carried kind-specific payload, retained for the compiler.
	Body map[string]any `json:"-"`
	// Override is the author's pattern / layout override when this payload
	// compiles to it; the compiler is held to it (go-slide-creator-vj549).
	Override slides.Composition `json:"-"`
	// overrideDeclined is set when the author asked for one of the kind's
	// compositions that this payload cannot take: the plan keeps the
	// compiler's own choice and validation reports the override.
	overrideDeclined bool
}

// RhythmPlan summarizes deck-level rhythm: how slides distribute across visual
// families and densities. It backs monotony/imbalance detection without
// re-walking the slides.
type RhythmPlan struct {
	// SlideCount is the total number of slides.
	SlideCount int `json:"slide_count"`
	// Families counts slides per visual family.
	Families map[VisualFamily]int `json:"families"`
	// EvidenceFamilies counts data-bearing evidence slides by visual family.
	EvidenceFamilies map[VisualFamily]int `json:"evidence_families"`
	// DistinctFamilyCount excludes structural and raw chrome/passthrough slides.
	DistinctFamilyCount int `json:"distinct_family_count"`
	// EvidenceFamilyCount is the number of distinct data-bearing visual families.
	EvidenceFamilyCount int `json:"evidence_family_count"`
	// Densities counts slides per density bucket.
	Densities map[Density]int `json:"densities"`
}

// DeckIR is the compiler intermediate representation for a whole deck: the
// normalized meta, the planned slides, the deck-level rhythm summary, and the
// raw↔semantic SourceMap that later phases populate.
type DeckIR struct {
	Title     string    `json:"title,omitempty"`
	Subtitle  string    `json:"subtitle,omitempty"`
	Archetype Archetype `json:"archetype,omitempty"`
	Template  string    `json:"template,omitempty"`
	Audience  string    `json:"audience,omitempty"`
	Author    string    `json:"author,omitempty"`
	Date      string    `json:"date,omitempty"`
	// Source is the deck-level default source line (go-slide-creator-mp2p4).
	Source string `json:"source,omitempty"`
	// Chrome, ViewingMode and AccentStrategy are deck-level passthroughs to the
	// raw model (go-slide-creator-zmjs).
	Chrome      *ChromeSpec `json:"chrome,omitempty"`
	ViewingMode string      `json:"viewing_mode,omitempty"`
	Language    string      `json:"language,omitempty"`
	TypeScale   string      `json:"type_scale,omitempty"`
	DesignMode  string      `json:"design_mode,omitempty"`
	ChartOutput string      `json:"chart_output,omitempty"`
	// AllowPlaceholderText is meta.allow_placeholder_text.
	AllowPlaceholderText bool   `json:"allow_placeholder_text,omitempty"`
	AccentStrategy       string `json:"accent_strategy,omitempty"`
	// NavigatorOff records meta.navigator: false, which turns the derived
	// framework navigator off for the deck (go-slide-creator-4sud6).
	NavigatorOff bool `json:"navigator_off,omitempty"`
	// navigators caches planNavigators, keyed by slide SourceIndex.
	navigators map[int]*deckinput.NavigatorInput
	// ArchetypeTemplate is the template a deck defaults to when nothing pins one
	// (DefaultTemplateFor): the operator's configured default, else the
	// archetype's preference when this install has it; empty when neither. It is the lowest-priority
	// template source: the spec's own Template wins, then a caller default, then
	// this. Carried on the IR so compile and explain resolve it identically.
	ArchetypeTemplate string `json:"archetype_template,omitempty"`
	// Executive is true when the deck's archetype expects a synthesis/decision
	// slide; it drives the rhythm synthesis rule.
	Executive bool `json:"executive,omitempty"`
	// LayoutMap is the agent's kind-to-layout mapping (meta.layout_map).
	LayoutMap []LayoutMapEntry `json:"layout_map,omitempty"`
	// Waivers are the storyline findings the deck waives (meta.waivers).
	Waivers []FindingWaiver `json:"waivers,omitempty"`
	// Slides are the normalized, planned slides in source order.
	Slides []SlideIR `json:"slides"`
	// Rhythm is the deck-level rhythm summary.
	Rhythm RhythmPlan `json:"rhythm"`
	// LayoutCoverage records required canonical layouts, their slide assignments,
	// and any constraints the authored narrative could not satisfy safely.
	LayoutCoverage LayoutCoverage `json:"layout_coverage"`
	// SourceMap maps generated raw JSON pointers back to semantic paths. It is
	// empty until the compiler emits PresentationInput in a later phase.
	SourceMap *SourceMap `json:"-"`
}

// kindPlan is the per-kind planning template applied during normalization. The
// pattern selector may inspect the slide payload (e.g. KPI count) to choose a
// concrete named pattern; a nil selector means the kind is layout-only.
type kindPlan struct {
	role    NarrativeRole
	family  VisualFamily
	density Density
	layout  string
	pattern func(body map[string]any) string
}

// kindPlanRegistry maps each registered slide kind to its base plan. Unknown
// kinds fall back to passthroughPlan.
var kindPlanRegistry = map[SlideKind]kindPlan{
	KindTitle: {role: RoleOpening, family: FamilyStructural, density: DensityLight, layout: "title"},
	KindSection: {role: RoleTransition, family: FamilyStructural, density: DensityLight, layout: "section", pattern: func(body map[string]any) string {
		if show, _ := body["show_chapters"].(bool); show {
			return "agenda"
		}
		return ""
	}},
	KindExecutiveSummary: {
		role: RoleSummary, family: FamilyText, density: DensityMedium, layout: "blank-title",
		pattern: execSummaryPattern,
	},
	KindKPISnapshot: {
		role: RoleEvidence, family: FamilyKPI, density: DensityMedium, layout: "blank-title",
		pattern: kpiPattern,
	},
	KindChartInsight: {
		role: RoleEvidence, family: FamilyChart, density: DensityMedium, layout: "blank-title",
		pattern: chartInsightPattern,
	},
	KindComparison: {
		role: RoleAnalysis, family: FamilyComparison, density: DensityMedium, layout: "blank-title",
		pattern: comparisonPattern,
	},
	KindOptionMatrix: {
		role: RoleRecommendation, family: FamilyOptions, density: DensityHeavy, layout: "blank-title",
		pattern: optionMatrixPattern,
	},
	KindTable: {
		// A native table, not a pattern: the renderer builds it from the
		// template's own table style, so the plan advertises the layout only
		// (explain/compile parity). It rides in a one-cell grid on blank-title
		// so its title matches every other content kind (go-slide-creator-ngbnf).
		role: RoleEvidence, family: FamilyTable, density: DensityHeavy, layout: "blank-title",
	},
	KindArchitecture: {
		role: RoleAnalysis, family: FamilyProcess, density: DensityMedium, layout: "blank-title",
		pattern: architecturePattern,
	},
	KindCycle: {
		// A loop is a process that returns to its start: the process family,
		// so a cycle after a process slide reads as the same treatment twice.
		role: RoleAnalysis, family: FamilyProcess, density: DensityMedium, layout: "blank-title",
		pattern: slides.CyclePattern,
	},
	KindTeam: {
		role: RoleEvidence, family: FamilyCards, density: DensityMedium, layout: "blank-title",
		pattern: teamPattern,
	},
	KindAgenda: {
		// An agenda is navigation, not argument — the same structural family as
		// a section divider, and it transitions the deck rather than carrying
		// evidence.
		role: RoleTransition, family: FamilyStructural, density: DensityLight, layout: "blank-title",
		pattern: agendaPattern,
	},
	KindQuote: {
		role: RoleEvidence, family: FamilyText, density: DensityLight, layout: "blank-title",
		pattern: quotePattern,
	},
	KindBridge: {
		role: RoleEvidence, family: FamilyChart, density: DensityMedium, layout: "blank-title",
		pattern: slides.BridgePattern,
	},
	KindPillars: {
		role: RoleAnalysis, family: FamilyPillars, density: DensityMedium, layout: "blank-title",
		pattern: slides.PillarsPattern,
	},
	KindOrg: {role: RoleAnalysis, family: FamilyProcess, density: DensityMedium, layout: "blank-title",
		pattern: func(body map[string]any) string {
			if slides.OrgFits(body) {
				return "org-chart"
			}
			return ""
		}},
	KindStat: {
		// One number is the lightest slide in the deck and it is there to make a
		// point, not to lay out evidence in parts. It shares the big-number
		// family with kpi_snapshot, so monotony detection sees a stat beside a
		// KPI grid for what it is: the same treatment twice.
		role: RoleEvidence, family: FamilyKPI, density: DensityLight, layout: "blank-title",
		pattern: statPattern,
	},
	KindTimeline: {
		// Dated milestones are the timeline family, the same as a roadmap — so a
		// timeline next to a roadmap reads as two of the same slide, which it is.
		role: RolePlan, family: FamilyTimeline, density: DensityMedium, layout: "blank-title",
		pattern: timelinePattern,
	},
	KindMatrix2x2: {
		// A 2x2 sorts options against two axes: the matrix family, with the
		// risk heatmap.
		role: RoleAnalysis, family: FamilyMatrix, density: DensityMedium, layout: "blank-title",
		pattern: matrixPattern,
	},
	KindRiskHeatmap: {
		// Risks sorted against two axes: the matrix family, like the 2x2.
		role: RoleAnalysis, family: FamilyMatrix, density: DensityMedium, layout: "blank-title",
		pattern: slides.RiskHeatmapPattern,
	},
	KindFramework: {
		// A framework lays its parts out side by side to be read against each
		// other, which is the comparison family, and it is always dense.
		role: RoleAnalysis, family: FamilyComparison, density: DensityHeavy, layout: "blank-title",
		pattern: frameworkPattern,
	},
	KindImageCase: {
		// A case study is evidence told as a story, and the picture makes it the
		// lightest slide in a run of analysis.
		role: RoleEvidence, family: FamilyText, density: DensityMedium, layout: "blank-title",
		pattern: imageCasePattern,
	},
	KindProcess: {
		role: RoleAnalysis, family: FamilyProcess, density: DensityMedium, layout: "blank-title",
		pattern: processPattern,
	},
	KindRoadmap: {
		role: RolePlan, family: FamilyTimeline, density: DensityMedium, layout: "blank-title",
		pattern: func(map[string]any) string { return "phase-roadmap" },
	},
	KindDecision: {
		// The ask is the slide a board deck exists for, so its options take a
		// numbered visual when they fit one; outside that the plan advertises a
		// layout only, which is the content slide compile emits
		// (go-slide-creator-4ndv).
		role: RoleRecommendation, family: FamilyText, density: DensityMedium, layout: "blank-title",
		pattern: decisionPattern,
	},
	KindNextSteps: {
		// The consulting closer: it ends the deck (closing role) but carries
		// actions and asks, so it is content rather than structure: numbered
		// action rows, which look like no prose slide.
		role: RoleClosing, family: FamilyList, density: DensityMedium, layout: "blank-title",
		pattern: slides.NextStepsPattern,
	},
	KindPlainList: {role: RoleEvidence, family: FamilyList, density: DensityMedium, layout: "blank-title", pattern: plainListPattern},
	KindClosing:   {role: RoleClosing, family: FamilyStructural, density: DensityLight, layout: "closing"},
	KindRegions: {
		// Several visuals argue one claim together: evidence, and always dense.
		// The family is the main region's (normalizeSlide), so a chart-led
		// regions slide beside a chart_insight reads as two charts.
		role: RoleEvidence, family: FamilyChart, density: DensityHeavy, layout: "blank-title",
	},
	KindRawJSON2pptx: passthroughPlan,
	KindStencil:      passthroughPlan,
	// A layout page is counted by what its boxes hold (see normalizeSlide),
	// not as one raw family; the layout itself is the author's.
	KindLayoutPage:   {role: RolePassthrough, family: FamilyText, density: DensityMedium, layout: ""},
	KindBigStatement: {role: RoleEvidence, family: FamilyText, density: DensityLight, layout: "blank-title", pattern: slides.BigStatementPattern},
	KindPhotoGrid:    {role: RoleEvidence, family: FamilyCards, density: DensityMedium, layout: "blank-title"},
	KindPanelBars:    {role: RoleEvidence, family: FamilyChart, density: DensityHeavy, layout: "blank-title"},
}

// passthroughPlan is the fallback for unknown or raw escape-hatch slides.
var passthroughPlan = kindPlan{role: RolePassthrough, family: FamilyRaw, density: DensityMedium, layout: ""}

// comparisonPattern advertises the visual the payload will actually compile to
// — comparison-2col for a balanced pair, stylish-panels or card-grid for 3–5
// columns — and "" when it degrades to a content slide, so the explain
// projection never over-promises a visual the renderer will not emit
// (explain/compile parity for degraded/over-cap inputs).
func comparisonPattern(body map[string]any) string {
	return slides.ComparisonPattern(body)
}

// execSummaryPattern advertises exec-summary only when the payload will actually
// compile to it (3–5 points within the pattern's char budgets); otherwise it
// returns "" so the explain projection matches compile's bullet fallback rather
// than promising a visual the renderer will not emit (go-slide-creator-ku6t).
func execSummaryPattern(body map[string]any) string {
	if slides.ExecSummaryPatternFeasible(body) {
		return "exec-summary"
	}
	return ""
}

// plainListPattern advertises the list's drawn pattern (exec-summary rows or
// cards, metric-list for figure-led items) only when it will draw as a designed
// list (3-6 items, one with support, inside the budgets).
func plainListPattern(body map[string]any) string {
	return slides.PlainListPattern(body)
}

// architecturePattern advertises arch-stack only when the payload will actually
// compile to it (3–6 tiers inside the pattern's text budgets); otherwise it
// returns "" so the explain projection matches compile's bullet fallback
// (go-slide-creator-162os).
func architecturePattern(body map[string]any) string {
	if slides.ArchitecturePatternFeasible(body) {
		return "arch-stack"
	}
	return ""
}

// optionMatrixPattern advertises table-highlight only when the payload will
// actually compile to it (a 2–6 × 2–6 matrix whose scores read on the chosen
// scale); otherwise it returns "" so the explain projection matches compile's
// scored-bullet fallback (go-slide-creator-6o1r).
func optionMatrixPattern(body map[string]any) string {
	if slides.OptionMatrixPatternFeasible(body) {
		return "table-highlight"
	}
	return ""
}

// chartInsightPattern advertises chart-insights-split only when the payload will
// actually compile to it (1–6 usable insight bullets); otherwise it returns ""
// so the explain projection matches compile's content fallback rather than
// over-promising a chart+insights visual the renderer will not emit
// (explain/compile parity for over-cap inputs).
func chartInsightPattern(body map[string]any) string {
	if slides.ChartInsightPatternFeasible(body) {
		return "chart-insights-split"
	}
	return ""
}

// teamPattern advertises team-bios only when the roster will compile to it
// (go-slide-creator-13lj).
func teamPattern(body map[string]any) string {
	return slides.TeamPattern(body)
}

// statPattern advertises stat-hero only when the number and its words fit the
// pattern's budgets (go-slide-creator-2hkc).
func statPattern(body map[string]any) string {
	return slides.StatPattern(body)
}

// timelinePattern advertises timeline-horizontal only when the milestones will
// actually compile to it (go-slide-creator-wrsb).
func timelinePattern(body map[string]any) string {
	return slides.TimelinePattern(body)
}

// matrixPattern advertises matrix-2x2 only when the payload will actually
// compile to it (go-slide-creator-ykjh).
func matrixPattern(body map[string]any) string {
	return slides.MatrixPattern(body)
}

// frameworkPattern advertises bmc-canvas for a complete Business Model Canvas.
// SWOT and the five forces are native diagrams rather than patterns, so they
// advertise a layout only — which is what compile emits (go-slide-creator-anzx).
func frameworkPattern(body map[string]any) string {
	return slides.FrameworkPattern(body)
}

// imageCasePattern advertises image-text-split only when the payload will
// actually compile to it (go-slide-creator-q31s).
func imageCasePattern(body map[string]any) string {
	return slides.ImageCasePattern(body)
}

// decisionPattern advertises the numbered visual the options will actually
// compile to, or "" for the content slide (go-slide-creator-4ndv).
func decisionPattern(body map[string]any) string {
	return slides.DecisionPattern(body)
}

// processPattern advertises the visual the steps will actually compile to: the
// numbered strip when they carry descriptions, the flow diagram when they
// branch or are bare labels (go-slide-creator-61up).
func processPattern(body map[string]any) string {
	return slides.ProcessPattern(body)
}

// agendaPattern advertises the agenda pattern the payload will actually
// compile to — the numbered list, the subtitled rows, or none when it degrades
// to bullets (go-slide-creator-3rvk).
func agendaPattern(body map[string]any) string {
	return slides.AgendaPattern(body)
}

func quotePattern(body map[string]any) string {
	if slides.QuoteOverBudget(body) != "" {
		return ""
	}
	switch slides.UsableQuoteCount(body) {
	case 1:
		return "pull-quote"
	case 3, 4, 5, 6, 7, 8:
		return "quote-cluster"
	default:
		return ""
	}
}

// kpiPattern advertises the kpi-Nup pattern the payload will actually compile
// to. It never reports kpi-Nup from the declared count alone: a metric that
// overflows the compact cards compiles to bullets, and the plan must say so
// (go-slide-creator-5ok4).
func kpiPattern(body map[string]any) string {
	return slides.KPIPattern(body)
}

// Normalize converts a DeckSpec into a planned DeckIR, applying the per-kind
// rhythm/visual plan, computing the deck-level RhythmPlan, and attaching an
// empty SourceMap for the compiler to populate. A nil spec yields an empty IR
// with an initialized (empty) SourceMap and rhythm, so callers can always
// Explain the result safely.
func Normalize(spec *DeckSpec) *DeckIR {
	ir := &DeckIR{SourceMap: NewSourceMap(), Rhythm: newRhythmPlan()}
	if spec == nil {
		return ir
	}
	ir.Title = spec.Meta.Title
	ir.Subtitle = spec.Meta.Subtitle
	ir.Archetype = spec.Meta.Archetype
	ir.Template = spec.Meta.Template
	ir.Audience = spec.Meta.Audience
	ir.Author = spec.Meta.Author
	ir.Date = spec.Meta.Date
	ir.Source = spec.Meta.Source
	ir.Chrome = spec.Meta.Chrome
	ir.ViewingMode = spec.Meta.ViewingMode
	ir.Language = spec.Meta.Language
	ir.TypeScale = spec.Meta.TypeScale
	ir.DesignMode = spec.Meta.DesignMode
	ir.ChartOutput = spec.Meta.ChartOutput
	ir.AllowPlaceholderText = spec.Meta.AllowPlaceholderText
	ir.NavigatorOff = spec.Meta.Navigator != nil && !*spec.Meta.Navigator
	ir.AccentStrategy = spec.Meta.AccentStrategy
	ir.Waivers = append([]FindingWaiver(nil), spec.Meta.Waivers...)
	ir.LayoutMap = slices.Clone(spec.Meta.LayoutMap)

	defaults := DefaultsFor(spec.Meta.Archetype)
	defaultTemplate := DefaultTemplateFor(spec.Meta.Archetype)
	ir.ArchetypeTemplate = defaultTemplate
	ir.Executive = defaults.Executive

	sources := expandedSlides(spec)
	ir.Slides = make([]SlideIR, 0, len(sources))
	for i, source := range sources {
		planned := normalizeSlide(i, source.Slide)
		planned.SourcePath = source.SourcePath
		planned.SectionTitle = source.SectionTitle
		ir.Slides = append(ir.Slides, planned)
	}
	markBackMatter(ir.Slides)
	ir.Rhythm = computeRhythm(ir.Slides)
	ir.LayoutCoverage = applyRequiredLayoutCoverage(ir.Slides, spec.Meta.RequiredLayouts)
	return ir
}

type LayoutAssignment struct {
	Layout     string `json:"layout"`
	SlideIndex int    `json:"slide_index"`
	SourcePath string `json:"source_path,omitempty"`
}

type LayoutCoverage struct {
	Requested []string           `json:"requested"`
	Assigned  []LayoutAssignment `json:"assigned"`
	Missing   []string           `json:"missing"`
}

// normalizeSlide plans a single slide from its semantic spec.
func normalizeSlide(index int, slide SlideSpec) SlideIR {
	plan, ok := kindPlanRegistry[slide.Kind]
	if !ok {
		plan = passthroughPlan
	}

	pattern := ""
	if plan.pattern != nil {
		pattern = plan.pattern(slide.Body)
	}
	// An over-cap (or insight-less) chart_insight compiles to the native
	// fallback slide rather than the blank-title pattern canvas; plan that
	// layout so explain reports the slide_type compile actually emits.
	if slide.Kind == KindChartInsight && pattern == "" {
		plan.layout = slides.ChartInsightFallbackSlideType(slide.Body)
	}
	if slide.Kind == KindPillars && pattern == "" {
		plan.layout = "content"
	}
	if slide.Kind == KindTable && !slides.TableFeasible(slide.Body) {
		plan.layout = "content"
	}
	if slide.Kind == KindOrg && !slides.OrgFits(slide.Body) {
		plan.layout = "content"
	}
	if slide.Kind == KindRegions {
		plan.family = regionsFamily(slide.Body)
	}
	if slide.Kind == KindLayoutPage {
		plan.family, plan.layout = layoutPageFamily(slide.Body), slide.String("layout")
	}
	alternatives := compositionCandidates(slide.Kind, pattern)
	ir := SlideIR{
		SourceIndex: index,
		Kind:        slide.Kind,
		Title:       slide.String("title"),
		Takeaway:    slideTakeaway(slide),
		Role:        plan.role,
		Body:        slide.Body,
	}
	// An override is honoured only when the payload actually compiles to it.
	// The compiler re-derives its own choice from the body, so the plan
	// must not take a listed composition on trust (explain would promise
	// layout content or process-flow while the deck rendered the numbered
	// strip; go-slide-creator-vj549).
	if want, ok := requestedComposition(slide, alternatives, pattern); ok {
		if compilesTo(ir, want) {
			pattern, plan.layout = want.Pattern, want.Layout
			ir.Override = want
		} else {
			ir.overrideDeclined = true
		}
	}
	if slide.Kind == KindOrg && !slides.OrgFits(slide.Body) {
		plan.layout = "content"
	}
	ir.Visual = VisualPlan{
		Family:       plan.family,
		Density:      measuredDensity(slide, plan.density),
		Pattern:      pattern,
		Layout:       plan.layout,
		Alternatives: alternatives,
	}
	return ir
}

// sparseTableCells is the most cells (header included) a table can hold and
// still read as a light exhibit: a four-column table of four rows is read at a
// glance and must not be counted as a dense slide.
const sparseTableCells = 20

// Reading-load bounds below which a regions or option_matrix slide is read at
// a glance (go-slide-creator-3o5om): the words an audience must read, counted
// over every string the body carries.
const (
	sparseRegionsWords      = 70
	sparseOptionMatrixCells = 12
	sparseOptionMatrixWords = 80
)

// readingLoadWords counts the words in every string value of a body: the
// measured reading load of an exhibit.
func readingLoadWords(v any) int {
	switch t := v.(type) {
	case string:
		return len(strings.Fields(t))
	case []any:
		n := 0
		for _, e := range t {
			n += readingLoadWords(e)
		}
		return n
	case map[string]any:
		n := 0
		for k, e := range t {
			if k == "alt" || k == "kind" || k == "type" {
				continue
			}
			n += readingLoadWords(e)
		}
		return n
	}
	return 0
}

// measuredDensity refines a kind's nominal density by what the slide actually
// holds. A table counts as heavy by kind, but a small one is a medium slide, so
// three sparse financial exhibits followed by their recommendation are not
// reported as a dense run the author is told to reorder
// (go-slide-creator-3o5om). A table without rows keeps its nominal density.
func measuredDensity(slide SlideSpec, nominal Density) Density {
	if nominal != DensityHeavy {
		return nominal
	}
	switch slide.Kind {
	case KindRegions:
		if len(slides.RegionList(slide.Body)) > 0 && readingLoadWords(slide.Body) <= sparseRegionsWords {
			return DensityMedium
		}
		return nominal
	case KindOptionMatrix:
		opts, _ := slide.Body["options"].([]any)
		crit, _ := slide.Body["criteria"].([]any)
		if len(opts) > 0 && len(crit) > 0 && len(opts)*len(crit) <= sparseOptionMatrixCells && readingLoadWords(slide.Body) <= sparseOptionMatrixWords {
			return DensityMedium
		}
		return nominal
	case KindTable:
	default:
		return nominal
	}
	rows, _ := slide.Body["rows"].([]any)
	if len(rows) == 0 {
		return nominal
	}
	cols, _ := slide.Body["columns"].([]any)
	if len(cols) == 0 {
		return nominal
	}
	if (len(rows)+1)*len(cols) <= sparseTableCells {
		return DensityMedium
	}
	return nominal
}

// requestedComposition resolves the slide's pattern / layout override against
// the kind's candidates. A pattern names its candidate outright; a layout
// names its layout-only candidate, or — for a layout the kind's visuals share,
// such as blank-title — keeps the planner's own pattern on that layout. ok is
// false when there is no override or the kind does not list it (validation
// reports that case).
func requestedComposition(slide SlideSpec, alternatives []CompositionCandidate, planned string) (slides.Composition, bool) {
	if requested := slide.String("pattern"); requested != "" {
		for _, c := range alternatives {
			if c.Pattern == requested {
				return slides.Composition{Pattern: c.Pattern, Layout: c.Layout}, true
			}
		}
	}
	requested := slide.String("layout")
	if requested == "" {
		return slides.Composition{}, false
	}
	listed := false
	for _, c := range alternatives {
		if c.Layout != requested {
			continue
		}
		if c.Pattern == "" {
			return slides.Composition{Layout: requested}, true
		}
		listed = true
	}
	if listed {
		return slides.Composition{Pattern: planned, Layout: requested}, true
	}
	return slides.Composition{}, false
}

// compilesTo reports whether the slide compiles to the composition when the
// compiler is asked for it.
func compilesTo(slide SlideIR, want slides.Composition) bool {
	got, ok := trialComposition(slide, want)
	return ok && got == want
}

// trialComposition compiles the slide with the override and returns the
// composition that comes out; ok is false when it does not compile at all.
func trialComposition(slide SlideIR, want slides.Composition) (slides.Composition, bool) {
	compiled, _, err := compileSlide(slide.Kind, slides.Input{
		Title:    slide.Title,
		Takeaway: slide.Takeaway,
		Pattern:  want.Pattern,
		Layout:   want.Layout,
		Body:     slide.Body,
		Override: want,
	})
	if err != nil || compiled == nil {
		return slides.Composition{}, false
	}
	return compiledComposition(compiled), true
}

// compiledComposition is the pattern / layout a compiled slide actually takes.
// A slide with no pinned layout is matched by its slide type, which is how a
// content fallback names itself.
func compiledComposition(s *deckinput.SlideInput) slides.Composition {
	var c slides.Composition
	if s.Pattern != nil {
		c.Pattern = s.Pattern.Name
	}
	c.Layout = s.LayoutID
	if c.Layout == "" {
		c.Layout = s.SlideType
	}
	return c
}

// SlideAlternatives returns the compositions a slide of this kind can be asked
// for: the pattern the planner would choose plus the alternatives it would
// accept as a `pattern` / `layout` override. Validation and list_slide_kinds
// read it so the allowed set is the same one normalizeSlide matches against
// (go-slide-creator-u5az).
func SlideAlternatives(kind SlideKind, body map[string]any) []CompositionCandidate {
	plan, ok := kindPlanRegistry[kind]
	if !ok {
		plan = passthroughPlan
	}
	pattern := ""
	if plan.pattern != nil {
		pattern = plan.pattern(body)
	}
	return compositionCandidates(kind, pattern)
}

// compositionCandidates lists the compositions a kind's optional pattern /
// layout override accepts. validateCompositionOverride reads this list to
// decide whether an override is honourable, so everything in it must be
// something THIS kind compiles to: a cross-kind suggestion here validates clean
// and then silently does nothing, which is the bug the override reporting
// exists to prevent. Those suggestions belong in the kind's summary
// (go-slide-creator-4fr1).
func compositionCandidates(kind SlideKind, selected string) []CompositionCandidate {
	if spec := kindSpecs[kind]; spec.candidates != nil {
		return spec.candidates(selected)
	}
	return nil
}

// slideTakeaway extracts the slide's one-line takeaway, falling back to the
// chart insight (chart_insight slides carry their takeaway as "insight").
func slideTakeaway(slide SlideSpec) string {
	if t := slide.String("takeaway"); t != "" {
		return t
	}
	return slide.String("insight")
}

// newRhythmPlan returns an empty, initialized RhythmPlan.
func newRhythmPlan() RhythmPlan {
	return RhythmPlan{
		Families:         map[VisualFamily]int{},
		EvidenceFamilies: map[VisualFamily]int{},
		Densities:        map[Density]int{},
	}
}

// computeRhythm tallies visual families and densities across the planned slides.
// markBackMatter sets Appendix on an appendix divider (appendix: true, or a
// title such as Appendix / Backup / Annex) and every slide after it up to the
// next ordinary divider.
func markBackMatter(slides []SlideIR) {
	probes := make([]types.BackMatterProbe, len(slides))
	for i := range slides {
		s := &slides[i]
		if s.Kind == KindSection {
			appendix, _ := s.Body["appendix"].(bool)
			probes[i] = types.BackMatterProbe{Divider: true, AppendixDivider: appendix || types.IsAppendixSectionTitle(s.Title)}
			continue
		}
		probes[i] = types.BackMatterProbe{Crumb: s.SectionTitle}
	}
	for i, back := range types.BackMatterMask(probes) {
		slides[i].Appendix = back
	}
}

func computeRhythm(slides []SlideIR) RhythmPlan {
	r := newRhythmPlan()
	r.SlideCount = len(slides)
	for _, s := range slides {
		r.Families[s.Visual.Family]++
		r.Densities[s.Visual.Density]++
		if isDataBearingEvidence(s) {
			r.EvidenceFamilies[s.Visual.Family]++
		}
	}
	for family := range r.Families {
		if family != FamilyStructural && family != FamilyRaw {
			r.DistinctFamilyCount++
		}
	}
	r.EvidenceFamilyCount = len(r.EvidenceFamilies)
	return r
}

func isDataBearingEvidence(slide SlideIR) bool {
	switch slide.Kind {
	case KindChartInsight, KindKPISnapshot, KindTable, KindBridge:
		return true
	case KindStat:
		return bodyString(slide.Body, "source") != ""
	case KindRegions:
		return regionsCarryData(slide.Body)
	default:
		return false
	}
}
