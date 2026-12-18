package semantic

import (
	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// kindSpec is one slide kind's behaviour: how it compiles, which per-kind
// rules validate it, and which compositions its pattern / layout override
// accepts. It sits beside slideKindRegistry (the kind's documentation) so
// adding a kind is one row here, not an edit to three switches. A nil field
// means the kind has none: no compiler falls back to the generic content
// compiler, no validator adds no rules, no candidates list none.
type kindSpec struct {
	compile    func(slides.Input) (*deckinput.SlideInput, []slides.SourceLink, error)
	validate   func(path string, slide SlideSpec, s *semDiags)
	candidates func(selected string) []CompositionCandidate
}

// kindSpecs is filled in init rather than at declaration: compileSlide reads
// it and some candidates compile slides, which a package-level initializer
// would report as an initialization cycle.
var kindSpecs = map[SlideKind]kindSpec{}

// visualCandidate is a pattern candidate on the title canvas.
func visualCandidate(pattern, reason string) CompositionCandidate {
	return CompositionCandidate{Pattern: pattern, Layout: "blank-title", Reason: reason}
}

// structuralCandidates is the single candidate of a structural kind: the
// template's own chrome, with no visual to choose.
func structuralCandidates(kind SlideKind) func(string) []CompositionCandidate {
	return func(string) []CompositionCandidate {
		return []CompositionCandidate{{Layout: string(kind), Reason: "the template's own " + string(kind) + " layout"}}
	}
}

func init() {
	kindSpecs = map[SlideKind]kindSpec{
		KindTitle: {
			compile:    slides.CompileTitle,
			candidates: structuralCandidates(KindTitle),
		},
		KindSection: {
			compile:    slides.CompileSection,
			candidates: structuralCandidates(KindSection),
		},
		KindExecutiveSummary: {
			compile:  slides.CompileExecutiveSummary,
			validate: validateExecutiveSummary,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("exec-summary", "3-5 lead-in statements, each with one supporting sentence"),
					{Layout: "content", Reason: "native bullets preserve more or fewer points, or longer ones"},
				}
			},
		},
		KindKPISnapshot: {
			compile:  slides.CompileKPISnapshot,
			validate: validateKPISnapshot,
			candidates: func(selected string) []CompositionCandidate {
				return []CompositionCandidate{visualCandidate(selected, "compact visual for 2-6 readable metrics"), {Layout: "content", Reason: "native bullets preserve out-of-range or long metrics"}}
			},
		},
		KindChartInsight: {
			compile:  slides.CompileChartInsight,
			validate: validateChartInsight,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{visualCandidate("chart-insights-split", "chart with up to 6 insights"), {Layout: "two-column", Reason: "native chart and full insight list when density exceeds the pattern"}}
			},
		},
		KindComparison: {
			compile:  slides.CompileComparison,
			validate: validateComparison,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("comparison-2col", "balanced two-column comparison"),
					visualCandidate("stylish-panels", "3-5 columns, each a titled panel with its own bullets"),
					visualCandidate("card-grid", "2-12 columns as titled cards when panels do not fit (7 arranged as 4 + 3)"),
					{Layout: "content", Reason: "native bullets preserve more than twelve columns, or columns too long for cards"},
				}
			},
		},
		KindOptionMatrix: {
			compile:  slides.CompileOptionMatrix,
			validate: validateOptionMatrix,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("table-highlight", "2-6 options scored against 2-6 criteria"),
					{Layout: "content", Reason: "native bullets preserve a matrix outside those bounds"},
				}
			},
		},
		KindTable: {
			compile:  slides.CompileTable,
			validate: validateTable,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					{Layout: "blank-title", Reason: "a native table in the template's own table style, under the same title as every other content kind"},
					{Layout: "content", Reason: "bullets preserve rows without a header row"},
				}
			},
		},
		KindArchitecture: {
			compile:  slides.CompileArchitecture,
			validate: budgetValidator(architectureBudget),
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("arch-stack", "3-6 tiers with up to 3 cross-cutting rails"),
					{Layout: "content", Reason: "native bullets preserve a stack outside the pattern's tier count or text budgets"},
				}
			},
		},
		KindCycle: {
			compile:  slides.CompileCycle,
			validate: validateCycle,
		},
		KindAgenda: {
			compile:  slides.CompileAgenda,
			validate: validateAgenda,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("agenda", "2-10 sections as a numbered list"),
					visualCandidate("agenda-with-images", "3-6 sections, each with a subtitle, as rows"),
					{Layout: "content", Reason: "native numbered bullets preserve an agenda outside those counts"},
				}
			},
		},
		KindQuote: {
			compile:  slides.CompileQuote,
			validate: validateQuote,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("pull-quote", "one attributed quotation"),
					visualCandidate("quote-cluster", "2–8 attributed stakeholder quotations"),
					{Layout: "content", Reason: "bullets preserve two quotes or copy outside the patterns' bounds"},
				}
			},
		},
		KindTeam: {
			compile:  slides.CompileTeam,
			validate: validateTeam,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("team-bios", "1-8 people as cards with a photo badge, role and short bio"),
					{Layout: "content", Reason: "native bullets preserve a larger roster or longer bios"},
				}
			},
		},
		KindStat: {
			compile:  slides.CompileStat,
			validate: validateStat,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("stat-hero", "one oversized number with a label, context and source"),
					{Layout: "content", Reason: "a content slide preserves a number or label past the hero's text budgets"},
				}
			},
		},
		KindTimeline: {
			compile:  slides.CompileTimeline,
			validate: budgetValidator(timelineBudget),
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("timeline-horizontal", "3-10 dated milestones on one line"),
					{Layout: "content", Reason: "a dated bullet list preserves more or fewer milestones"},
				}
			},
		},
		KindMatrix2x2: {
			compile:  slides.CompileMatrix,
			validate: budgetValidator(matrixBudget),
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("matrix-2x2", "four quadrants against two named axes"),
					{Layout: "content", Reason: "native bullets preserve a half-filled matrix or unnamed axes"},
				}
			},
		},
		KindRiskHeatmap: {
			compile:  slides.CompileRiskHeatmap,
			validate: validateRiskHeatmap,
		},
		KindFramework: {
			compile:  slides.CompileFramework,
			validate: budgetValidator(frameworkBudget),
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("bmc-canvas", "the 9-cell Business Model Canvas (framework: bmc)"),
					visualCandidate("labeled-rows", "your own 2–6 named parts, each with a one-line description (framework: parts)"),
					{Layout: "blank-title", Reason: "a native swot or five-forces diagram (framework: swot / porters_five_forces)"},
					{Layout: "content", Reason: "grouped bullets preserve a framework missing one of its parts"},
				}
			},
		},
		KindImageCase: {
			compile:  slides.CompileImageCase,
			validate: validateImageCase,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("image-text-split", "a picture beside the story, with up to 3 result metrics"),
					{Layout: "content", Reason: "a content slide preserves a longer story than the column holds"},
				}
			},
		},
		KindProcess: {
			compile:  slides.CompileProcess,
			validate: validateProcess,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("numbered-step-strip", "3-6 steps that each carry a description, as numbered rows"),
					visualCandidate("process-flow", "3-8 bare or branching steps as a flow diagram"),
					visualCandidate("swimlane", "2-8 steps that each name a lane (the actor), as swimlane bands"),
					visualCandidate("process-flow-compact", "3-6 short labels (averaging under 40 characters) as a shallow flow band under the title"),
					{Layout: "content", Reason: "native bullets preserve shorter or longer processes"},
				}
			},
		},
		KindRoadmap: {
			compile:  slides.CompileRoadmap,
			validate: validateRoadmap,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{visualCandidate("phase-roadmap", "3-6 phases"), {Layout: "content", Reason: "native bullets preserve dense roadmaps"}}
			},
		},
		KindDecision: {
			compile:  slides.CompileDecision,
			validate: validateDecision,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("numbered-step-strip", "3-6 options as numbered boxes, the recommendation in the callout band"),
					visualCandidate("card-grid", "2 or 7-12 options, each with a detail, as cards (7 arranged as 4 + 3)"),
					{Layout: "content", Reason: "the recommendation as a lead-in, then the options as bullets"},
				}
			},
		},
		KindNextSteps: {
			compile:  slides.CompileNextSteps,
			validate: validateNextSteps,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("next-steps", "2-6 actions with owner and date, plus up to 3 decisions requested"),
					{Layout: "content", Reason: "bullets preserve more actions or longer copy"},
				}
			},
		},
		KindPlainList: {
			compile:  slides.CompilePlainList,
			validate: validatePlainList,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("exec-summary", "3-5 items, each a bold lead with a support line, in numbered ruled rows"),
					{Layout: "content", Reason: "native bullets at body size: a bold lead over its support line"},
				}
			},
		},
		KindClosing: {
			compile:    slides.CompileClosing,
			validate:   validateClosing,
			candidates: structuralCandidates(KindClosing),
		},
		KindStencil: {
			compile: slides.CompileStencil,
		},
		KindLayoutPage: {
			compile:  slides.CompileLayoutPage,
			validate: validateLayoutPage,
		},
		KindBigStatement: {
			compile:  slides.CompileBigStatement,
			validate: validateBigStatement,
			candidates: func(selected string) []CompositionCandidate {
				if selected != "" {
					return []CompositionCandidate{visualCandidate(selected, "one large sentence over its context line, with an optional picture")}
				}
				return []CompositionCandidate{{Layout: "blank-title", Reason: "one large sentence set in a plain block"}}
			},
		},
		KindPhotoGrid: {
			compile:  slides.CompilePhotoGrid,
			validate: validatePhotoGrid,
			candidates: func(string) []CompositionCandidate {
				return []CompositionCandidate{{Layout: "blank-title", Reason: "2-4 pictures, each over a heading and a short line"}}
			},
		},
		KindPanelBars: {
			compile:  slides.CompilePanelBars,
			validate: validatePanelBars,
			candidates: func(string) []CompositionCandidate {
				return []CompositionCandidate{{Layout: "blank-title", Reason: "panels over shared rows, one measure per panel, a delta pill under each"}}
			},
		},
		KindRawJSON2pptx: {
			compile: slides.CompileRaw,
			// The escape hatch carries a verbatim raw slide; validate it structurally
			// so an invalid payload fails fast here instead of compiling to an empty
			// slide. See validateRawEscapeHatch.
			validate: func(path string, slide SlideSpec, s *semDiags) { validateRawEscapeHatch(path, slide.Body, s) },
		},
		KindBridge: {
			compile:  slides.CompileBridge,
			validate: validateBridge,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{
					visualCandidate("waterfall-bridge", "3–10 ordered additive components with totals and deltas"),
					{Layout: "content", Reason: "bullets preserve a walk outside the visual's count or text budgets"},
				}
			},
		},
		KindPillars: {
			compile:  slides.CompilePillars,
			validate: validatePillars,
			candidates: func(selected string) []CompositionCandidate {
				candidates := []CompositionCandidate{}
				if selected != "" {
					candidates = append(candidates, visualCandidate(selected, "3–12 pillars within the selected visual's text budgets"))
				}
				return append(candidates, CompositionCandidate{Layout: "content", Reason: "bullets preserve an over-budget or partly framed strategy"})
			},
		},
		KindOrg: {
			compile:  slides.CompileOrg,
			validate: validateOrg,
			candidates: func(_ string) []CompositionCandidate {
				return []CompositionCandidate{visualCandidate("org-chart", "up to sixteen named nodes across up to five reporting levels, one or more roots"), {Layout: "content", Reason: "an indented list preserves a larger hierarchy"}}
			},
		},
		KindRegions: {
			compile:  slides.CompileRegions,
			validate: validateRegions,
			candidates: func(string) []CompositionCandidate {
				// The arrangement field is the composition choice; there is no
				// pattern or layout override.
				return []CompositionCandidate{{Layout: "blank-title", Reason: "2–3 typed regions in one shape grid under the slide title, arranged by the arrangement field"}}
			},
		},
	}
	// Consulting visuals share one compiler, validator and candidate list,
	// parameterised by the pattern each kind draws.
	for kind, name := range consultingVisualKinds {
		kindSpecs[kind] = kindSpec{
			compile: func(in slides.Input) (*deckinput.SlideInput, []slides.SourceLink, error) {
				return slides.CompileConsultingVisual(in, name, consultingVisualValues(kind, in.Body))
			},
			validate: func(path string, slide SlideSpec, s *semDiags) { validateConsultingVisual(path, slide, s) },
			candidates: func(string) []CompositionCandidate {
				return []CompositionCandidate{{Pattern: name, Layout: slides.ConsultingVisualLayout(name), Reason: "Native measured consulting visual, with no text-only fallback."}}
			},
		}
	}
}
