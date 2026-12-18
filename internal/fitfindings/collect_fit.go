package fitfindings

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pipeline"
	"github.com/sebahrens/json2pptx/internal/placeholderrole"
	"github.com/sebahrens/json2pptx/internal/policy/inlinemarkup"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textcapacity"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// LayoutBodyFont is the body font a slide on a layout renders in: that of the
// theme of the layout's master (go-slide-creator-m6wue). nil without a theme,
// which measures in no named font.
func LayoutBodyFont(theme *types.ThemeInfo, input *PresentationInput, layouts []types.LayoutMetadata) func(layoutID string) string {
	if theme == nil {
		return nil
	}
	return func(layoutID string) string {
		return ThemeForSlideLayout(theme, input, layouts, layoutID).BodyFont
	}
}

// themeWithDeckOverride is the theme the deck renders in: the template's with
// the deck's theme_override applied, as generation applies it before it
// expands a pattern or checks a colour. validate and validate_input passed
// the template's own theme, so a deck that overrides a colour was predicted
// against the colours it replaces — no contrast_predicted for a swap
// generation then made, and patterns sized in the wrong font
// (go-slide-creator-sw78d). Applying an override twice is the same as once,
// so a caller that already applied it is unaffected.
func themeWithDeckOverride(theme *types.ThemeInfo, input *PresentationInput) *types.ThemeInfo {
	if theme == nil || input == nil || input.ThemeOverride == nil {
		return theme
	}
	overridden, _ := theme.ApplyOverride(input.ThemeOverride.ToThemeOverride())
	return &overridden
}

// DefaultFindingBudget is the per-slide target before optional findings are
// summarised. Refusals and content omissions are always retained. Use
// verbose=true in BudgetFitFindings to bypass the limit.
const DefaultFindingBudget = 5

// CollectFitFindings runs all fit-report detectors (text overflow, placeholder
// overflow, title wraps, footer collision, bounds overflow) and returns sorted
// findings. The result is sorted by ActionRank descending (most severe first),
// then by slide index ascending.
//
// When theme is non-nil, preflight predictors that need theme colors run too:
// currently this gates the contrast_predicted detector. Pass nil to skip
// those (callers that don't have a parsed template theme).
func CollectFitFindings(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, theme *types.ThemeInfo) []patterns.FitFinding {
	theme = themeWithDeckOverride(theme, input)
	// Invisible control characters removed at decode time
	// (INPUT_CONTROL_CHARS_REMOVED, go-slide-creator-7oz3c).
	findings := CollectControlCharFindings(input)
	// A portable body id whose box is too narrow for its text is routed to the
	// placeholder that holds it, as generation does (go-slide-creator-kyo6b).
	input = CopyForNarrowRouting(input)
	findings = append(findings, RouteNarrowBodies(input, layouts, slideWidth, slideHeight)...)
	for i, slide := range input.Slides {
		if finding, ok := DerivedColumnLayoutFinding(slide, i); ok {
			findings = append(findings, finding)
		}
	}
	// Data slides without a source (DATA_WITHOUT_SOURCE). Reads the authored
	// patterns and compose segments, so it runs before expansion replaces them
	// with grids (go-slide-creator-cuszt).
	findings = append(findings, collectDataWithoutSourceFindings(input)...)
	findings = append(findings, CollectComparisonSlideFindings(input)...)
	// Evidence slides without a so-what (takeaway_missing) and the deck-level
	// storyline gaps — no executive summary, a thank-you closer with no next
	// steps. Read from the authored slides for the same reason
	// (go-slide-creator-cti7s, go-slide-creator-kuurd).
	findings = append(findings, collectTakeawayMissingFindings(input)...)
	findings = append(findings, collectStorylineFindings(input)...)
	findings = append(findings, CollectNumberFormatFindings(input)...)
	slideThemes, _ := SlideLayoutThemes(input, layouts, theme)
	statusThemes := func(i int) *types.ThemeInfo {
		if i >= 0 && i < len(slideThemes) {
			return slideThemes[i]
		}
		return theme
	}
	findings = append(findings, CollectStatusColorFindingsFor(input, statusThemes, resolveColorRefToHexMapped)...)
	findings = append(findings, hooks.CollectStencilFindings(input, layouts, theme)...)
	var geometryErrors []patterns.FitFinding
	input, layouts, geometryErrors = WithDerivedFitLayouts(input, layouts, slideWidth, slideHeight, NativeHeadingFont(theme))
	findings = append(findings, geometryErrors...)
	findings = append(findings, collectGutterFindings(input, layouts, slideWidth, slideHeight)...)

	// Expand compose envelopes into ShapeGrid so downstream detectors evaluate
	// against post-merge cell geometry. Without this step, a diagram placed in
	// a horizontally-merged segment would never trip CheckDiagramInNarrowBoundsFinding
	// or aspect-mismatch findings during preflight — the unexpanded slide
	// carries ShapeGrid == nil, so CheckShapeGridStructural is skipped.
	var composeFindings []patterns.FitFinding
	input, composeFindings = ExpandComposeForPreflightWithTheme(input, slideWidth, slideHeight, theme, layouts...)
	findings = append(findings, composeFindings...)

	// Expand slide-level patterns the same way, so every detector below — text
	// capacity, readability, structural geometry, table and chart preflight —
	// measures the cells generation renders. A pattern slide carries no
	// ShapeGrid until generation, so the whole text-density family silently
	// skipped the surface the skill tells agents to author through
	// (go-slide-creator-adur). Paths are rerooted at /slides/N/pattern before
	// the findings are returned.
	// A pattern's own post-expand warnings are findings like any other: validate
	// and generate must not report "no issues" on a deck the pattern itself
	// objected to (go-slide-creator-wn4v). Collected from the unexpanded input,
	// before the grid replaces the pattern below.
	findings = append(findings, CollectPatternPostExpandFindings(input, slideWidth, slideHeight, theme, layouts...)...)

	// The deck as authored: a text policy reads the pattern's values, not the
	// grid they expand to, or it reports one string twice.
	authored := input
	input, patternSlides := ExpandPatternsForFit(input, slideWidth, slideHeight, theme, layouts...)

	// 1. Text-fit findings from existing GenerateFitReport (tables + shape-grid
	// text). Pass the resolved layout geometry so shape_grid cells are measured
	// against the SAME bounds generation renders, matching the structural pass
	// below (go-slide-creator-ur3z).
	for _, tf := range GenerateFitReport(input, layouts, slideWidth, slideHeight) {
		findings = append(findings, ConvertTextFitFinding(tf))
	}

	// 2. Structural findings using template layout data.
	findings = append(findings,
		CollectStructuralFindingsWithTheme(input, layouts, slideWidth, slideHeight, theme)...)
	findings = append(findings, CollectChromeCollisionFindings(input, layouts, slideWidth)...)
	// The left footer line against its slot (CHROME_TRUNCATED).
	findings = append(findings, CollectChromeLineFindingsFor(input, layouts, slideWidth, slideHeight, LayoutBodyFont(theme, input, layouts))...)

	// 2b. Measured title fit (TITLE_OVERFLOW / title_wraps) against the
	// resolved title placeholder and inherited title style.
	titleFindings, measuredTitles := collectTitleFitFindings(input, layouts)
	findings = append(findings, titleFindings...)
	// The injected takeaway is outside shape_grid and placeholder text, so its
	// fixed chrome band needs an explicit measurement before it can ship.
	findings = append(findings, collectTakeawayFitFindings(input, layouts, slideWidth, slideHeight)...)

	// 2c. Readability policy: shape_grid text the renderer would shrink below
	// the viewing_mode floor for its role (TEXT_BELOW_READABLE_MIN).
	findings = append(findings, CollectReadabilityFindingsWithTheme(input, layouts, slideWidth, slideHeight, theme)...)

	// 3. Grid alignment (grid_violation): rendered titles, body content,
	// grid / pattern blocks and takeaway bands against the deck's grid when
	// one is configured (review), else against the template's content frame
	// (info, by default — go-slide-creator-5ms8c).
	findings = append(findings, hooks.ContentFrameFindings(input, layouts, slideWidth, slideHeight)...)

	// 3a. Layout resolution: a template missing the role a slide needs must fail
	// validate, not only generate (go-slide-creator-9svyz).
	findings = append(findings, collectLayoutResolutionFindings(input, layouts)...)
	findings = append(findings, collectLayoutCatalogFindings(input, layouts, slideWidth, slideHeight)...)

	// 3b. Inline markup the renderer does not support. Unsupported tags are
	// passed through to the text run verbatim, so they print as literal
	// XML-ish garbage on the slide (go-slide-creator-510u).
	findings = append(findings, inlinemarkup.Validate(authored)...)

	// 4. Grid occupancy: raw-grid underfill / known-pattern overcrowding.
	findings = append(findings, CollectGridOccupancyFindings(input)...)

	// 4a. Structural smells on authored grids: stacked tables, crushed
	// dividers, hex/scheme fill mixing and accent overload. The detectors
	// existed and were documented, but nothing called them, so the codes
	// could never reach an agent (go-slide-creator-s1uvj.13).
	findings = append(findings, collectStructuralSmellFindings(input)...)

	// 4b. Sparse single-row flow guard: a slide-level process-flow /
	// timeline-horizontal ("dots") whose one row of sparse labels is the slide's
	// only content (SPARSE_SINGLE_ROW_FLOW). Reads slide.Pattern
	// directly, so compose / nested-cell patterns (which have a second zone) are
	// exempt by construction.
	findings = append(findings, CollectSparseSingleRowFlowFindings(input)...)

	// 4c. Pattern-choice & rendering-geometry QA heuristics (J2P-VQA-009):
	// over-tall single-row flow lanes (the cases SPARSE_SINGLE_ROW_FLOW does not
	// cover), decision diamonds with no branch zone, agenda slides drawn as
	// flowcharts, and rotated axis bands that intrude after rotation. Each
	// carries a rendering-vs-pattern-choice class via patterns.FindingClass.
	findings = append(findings, CollectPatternChoiceFindings(input)...)

	// 5. Preflight predictions for render-time-only findings: table_font_scaled,
	// table_rows_truncated, column_width_deficit, text_trimmed,
	// readability_trimmed. These mirror the renderer's scaling/trimming logic
	// without rendering.
	findings = append(findings, collectTablePreflightFindings(input, layouts, slideWidth, slideHeight, LayoutBodyFont(theme, input, layouts))...)
	findings = append(findings, CollectTextAutofitPreflightFindingsAt(input, layouts, slideWidth, slideHeight)...)

	// 6. Contrast prediction (contrast_predicted) — runs only when theme
	// colors are available to resolve scheme references.
	if theme != nil {
		findings = append(findings, CollectContrastPreflightFindingsAt(input, layouts, theme, slideWidth, slideHeight)...)
	}

	// 7. Chart / diagram dry-render findings (chart.tick_thinned,
	// chart.label_clipped, chart.legend_overflow_dropped, etc.) — runs
	// svggen's layout/labeling pass per chart/diagram content item and
	// surfaces render-only findings at validate/preview time, closing the
	// validate → preview → generate feedback loop for visual chart issues.
	findings = append(findings,
		CollectChartDryRenderFindingsForTheme(input, theme, "warn", generator.NewSVGConverter().IsPNGAvailable(), layouts, slideWidth, slideHeight)...)

	// 8. Content lint: headline word count, body word count, bullet nesting
	// depth. Advisory findings that flag verbose / over-nested authoring
	// before render.
	findings = append(findings, collectContentLintFindings(input, measuredTitles)...)
	// 8b. Pattern / content mismatch: a pattern that does not match the shape
	// of the content authored into it (go-slide-creator-h339i). Reads
	// slide.Pattern directly, before expansion erases which pattern was asked
	// for.
	findings = append(findings, CollectPatternMismatchFindings(input)...)
	// 8c. Bundled icon names in diagram panels that do not resolve. The panel
	// renders without its icon while its siblings keep theirs, so the author
	// needs a finding, not a server log line (go-slide-creator-puki).
	findings = append(findings, CollectDiagramIconFindings(input, hooks.ExpandSlidePatternGridDefault)...)
	findings = append(findings, collectBackgroundFindings(input)...)
	findings = append(findings, collectUnknownLayoutBackgroundFindings(input, layouts)...)
	findings = append(findings, CollectNativeImageContrastFindings(input, layouts)...)

	// 9. Accessibility lint: alt text on images / icons sourced from
	// path/url/svg_data, and on charts, diagrams and tables. Bundled icon names
	// are exempt (implicit captions); so are the chart/diagram/table cells of a
	// pattern-expanded grid, which the author cannot annotate.
	findings = append(findings, collectAltTextFindings(input, patternSlides)...)
	// 9a. Placeholder stand-ins (PLACEHOLDER_IMAGE), raised before render too.
	findings = append(findings, CollectPlaceholderImageFindings(authored)...)

	// 9b. Content substance: exemplar copy, titleless slides, near-empty slides
	// and deck monotony — the defect classes the score could not see
	// (go-slide-creator-q7ar).
	findings = append(findings, collectSubstanceFindings(input, layouts...)...)
	findings = append(findings, collectSectionNumberSequenceFindings(input, layouts)...)

	// 10. Deck-level duplicate-title lint: flags content slides that share a
	// title (case-insensitive, whitespace-normalized) so authors don't ship
	// decks where multiple content slides announce the same point. Title and
	// section-divider slides are exempt because cover/closing slides
	// legitimately repeat phrasing.
	findings = append(findings, collectDuplicateTitleFindings(input)...)
	// 10b. Title quality and body balance advisories: topic titles
	// (TITLE_NOT_ACTION) and a few lines stuck to the top of a large body
	// placeholder (SPARSE_PLACEHOLDER) — go-slide-creator-d830i / -u9xfy.
	findings = append(findings, collectTitleNotActionFindings(input, layouts)...)
	findings = append(findings, collectNativeLayoutReviewFindings(input, layouts, slideWidth, slideHeight)...)
	findings = append(findings, CollectUnfilledSlotFindings(input, layouts, slideWidth, slideHeight)...)
	findings = append(findings, collectContinuationUnderfilledFindings(input, layouts, slideWidth, slideHeight, theme)...)
	findings = append(findings, collectSparsePlaceholderFindings(input, layouts, slideHeight)...)
	// 10c. Per-slide text-density ceiling (SLIDE_TEXT_DENSE,
	// go-slide-creator-fle6s).
	findings = append(findings, collectTextDensityFindings(input, layouts)...)

	// 11. Deterministic geometry: TEXT_EXCEEDS_SHAPE / SPARSE_FILL / SLIDE_UNDERUSED.
	findings = append(findings, CollectGeometryFindings(input, layouts, slideWidth, slideHeight, theme)...)

	// Deduplicate findings that share (Code, Path, Action, Message). This guards
	// against the case where a pre-compose detector and the post-compose
	// structural pass both emit the same diagnostic for one cell — the
	// post-compose check on the merged grid should not double-surface.
	findings = DedupFitFindings(findings)
	findings = dropEmptinessEchoesOfContinuation(findings)

	// Canonical findings order: (severity desc, slide_index asc, code asc).
	// See patterns.SortCanonical and docs/FIT_FINDINGS.md "Sort invariant".
	patterns.SortCanonical(findings, slidepath.SlideIndex)

	// Reroot findings emitted against a pattern's expanded grid: the deck has no
	// shape_grid at that index, so the synthetic path would point at nothing.
	if len(patternSlides) > 0 {
		for i := range findings {
			findings[i].Path = rerootPatternPath(findings[i].Path, patternSlides)
			if findings[i].Pattern == "" {
				findings[i].Pattern = patternNameForSlide(input, findings[i].Path)
			}
			findings[i].Fix = PatternCellFix(findings[i].Fix, findings[i].Pattern)
		}
	}

	// Attach next_tool_call to actionable findings, then keep every suggestion
	// callable: under the core profile a suggestion naming a hidden tool (e.g.
	// recommend_pattern) is a dead end (go-slide-creator-mvny).
	patterns.AttachNextToolCalls(findings, slidepath.SlideIndex)
	hooks.RetargetUnadvertisedSuggestions(findings)

	return findings
}

// BudgetFitFindings enforces a per-slide finding budget. Within each slide,
// findings are ranked by severity (ActionRank descending) then actionability
// (findings with a Fix set are ranked above those without). If a slide exceeds
// the budget, only the top findings are kept and a summary finding is appended
// indicating how many were suppressed. Refusals and CONTENT_DROPPED findings
// take priority and are never suppressed, even when they exceed the budget.
//
// When verbose is true the budget is not applied and all findings are returned.
func BudgetFitFindings(findings []patterns.FitFinding, budget int, verbose bool) []patterns.FitFinding {
	findings = CollapseRotatedAccentFindings(findings)
	if verbose || len(findings) == 0 {
		return findings
	}
	if budget <= 0 {
		budget = DefaultFindingBudget
	}

	result := budgetPerSlide(findings, budget, fitBudgetOps[patterns.FitFinding]{
		path:   func(f patterns.FitFinding) string { return f.Path },
		code:   func(f patterns.FitFinding) string { return f.Code },
		action: func(f patterns.FitFinding) string { return f.Action },
		hasFix: func(f patterns.FitFinding) bool { return f.Fix != nil },
		summary: func(si int, suppressed []patterns.FitFinding) patterns.FitFinding {
			return patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path:    suppressedSlidePath(si),
					Code:    "findings_truncated",
					Message: fmt.Sprintf("%d more findings suppressed on this slide; use verbose_fit to see all", len(suppressed)),
					Fix:     truncationSummaryFix(len(suppressed), FindingCodeHistogram(suppressed)),
				},
				Action: "info",
			}
		},
	})

	// The per-slide budget selection groups findings by insertion-order of
	// slide index, which can scramble the global (severity desc, slide asc,
	// code asc) invariant. Re-apply the canonical sort so the post-budget
	// slice still satisfies it.
	patterns.SortCanonical(result, slidepath.SlideIndex)

	return result
}

// fitBudgetOps adapts a finding type to budgetPerSlide.
type fitBudgetOps[T any] struct {
	path, code, action func(T) string
	hasFix             func(T) bool
	// summary builds the findings_truncated finding for a slide's suppressed
	// tail.
	summary func(slideIdx int, suppressed []T) T
}

// budgetPerSlide groups findings by slide in first-seen order, ranks each
// slide's findings (mandatory first, then ActionRank descending, then those
// with a Fix) and keeps max(budget, mandatory) of them, appending a summary
// finding for the rest. Callers re-sort the result into their canonical order.
func budgetPerSlide[T any](findings []T, budget int, ops fitBudgetOps[T]) []T {
	type group struct {
		required int
		items    []T
	}
	order := []int{} // insertion-order slide indices
	bySlide := map[int]*group{}

	for _, f := range findings {
		si := slidepath.SlideIndex(ops.path(f))
		g, ok := bySlide[si]
		if !ok {
			g = &group{}
			bySlide[si] = g
			order = append(order, si)
		}
		g.items = append(g.items, f)
		if mandatoryFitFinding(ops.code(f), ops.action(f)) {
			g.required++
		}
	}

	// Reserve slots for mandatory findings, then rank optional advice by action
	// and whether it includes a fix.
	for _, si := range order {
		g := bySlide[si]
		sort.SliceStable(g.items, func(i, j int) bool {
			a, b := g.items[i], g.items[j]
			mi := mandatoryFitFinding(ops.code(a), ops.action(a))
			mj := mandatoryFitFinding(ops.code(b), ops.action(b))
			if mi != mj {
				return mi
			}
			ri := patterns.ActionRank(ops.action(a))
			rj := patterns.ActionRank(ops.action(b))
			if ri != rj {
				return ri > rj
			}
			fi, fj := ops.hasFix(a), ops.hasFix(b)
			if fi != fj {
				return fi
			}
			return false
		})
	}

	// Apply budget per slide.
	var result []T
	for _, si := range order {
		g := bySlide[si]
		keep := max(budget, g.required)
		if len(g.items) <= keep {
			result = append(result, g.items...)
			continue
		}
		result = append(result, g.items[:keep]...)
		result = append(result, ops.summary(si, g.items[keep:]))
	}
	return result
}

// suppressedSlidePath is the path of a slide's findings_truncated summary.
func suppressedSlidePath(slideIdx int) string {
	if slideIdx < 0 {
		return "/slides/?"
	}
	return slidepath.Slide(slideIdx)
}

// truncationSummaryFix is the fix payload of a findings_truncated summary.
func truncationSummaryFix(suppressed int, topCodes []string) *patterns.FixSuggestion {
	return &patterns.FixSuggestion{
		Kind: "truncation_summary",
		Params: map[string]any{
			"suppressed_count": suppressed,
			"top_codes":        topCodes,
		},
	}
}

// mandatoryFitFinding protects the deck verdict and explicit source omissions
// from being hidden by a response-size budget. Their severity stays unchanged.
func mandatoryFitFinding(code, action string) bool {
	return action == "refuse" || code == patterns.ErrCodeContentDropped
}

// BudgetLocalFindings applies the same per-slide budget as BudgetFitFindings
// but operates on the local fitFinding type used by GenerateFitReport.
func BudgetLocalFindings(findings []fitFinding, budget int, verbose bool) []fitFinding {
	if verbose || len(findings) == 0 {
		return findings
	}
	if budget <= 0 {
		budget = DefaultFindingBudget
	}

	result := budgetPerSlide(findings, budget, fitBudgetOps[fitFinding]{
		path:   func(f fitFinding) string { return f.Path },
		code:   func(f fitFinding) string { return f.Code },
		action: func(f fitFinding) string { return f.Action },
		hasFix: func(f fitFinding) bool { return f.Fix != nil },
		summary: func(si int, suppressed []fitFinding) fitFinding {
			return fitFinding{
				Code:    "findings_truncated",
				Path:    suppressedSlidePath(si),
				Message: fmt.Sprintf("%d more findings suppressed on this slide; use --verbose-fit to see all", len(suppressed)),
				Action:  "info",
				Fix:     truncationSummaryFix(len(suppressed), localFindingCodeHistogram(suppressed)),
			}
		},
	})

	// Mirror CollectFitFindings' canonical post-budget order:
	// (severity desc, slide_index asc, code asc).
	sortLocalFitFindingsCanonical(result)

	return result
}

// sortLocalFitFindingsCanonical sorts the local fitFinding slice into the
// canonical (severity_desc, slide_index_asc, code_asc) order — the local-type
// equivalent of patterns.SortCanonical.
func sortLocalFitFindingsCanonical(findings []fitFinding) {
	if len(findings) <= 1 {
		return
	}
	sort.Slice(findings, func(i, j int) bool {
		ri := patterns.ActionRank(findings[i].Action)
		rj := patterns.ActionRank(findings[j].Action)
		if ri != rj {
			return ri > rj
		}
		si := slidepath.SlideIndex(findings[i].Path)
		sj := slidepath.SlideIndex(findings[j].Path)
		if si != sj {
			return si < sj
		}
		return findings[i].Code < findings[j].Code
	})
}

// ConvertTextFitFinding converts a local fitFinding to patterns.FitFinding.
func ConvertTextFitFinding(tf fitFinding) patterns.FitFinding {
	f := patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path:    tf.Path,
			Code:    tf.Code,
			Message: tf.Message,
			Fix:     tf.Fix,
		},
		Action: tf.Action,
	}
	if tf.RequiredPt > 0 || tf.AllocatedPt > 0 {
		f.Measured = &patterns.Extent{HeightEMU: int64(tf.RequiredPt * types.EMUPerPoint)}
		f.Allowed = &patterns.Extent{HeightEMU: int64(tf.AllocatedPt * types.EMUPerPoint)}
		if tf.AllocatedPt > 0 {
			f.OverflowRatio = tf.RequiredPt / tf.AllocatedPt
		}
	}
	return f
}

// CollectStructuralFindingsWithTheme is collectStructuralFindings with the
// theme the patterns nested in grid cells are expanded with for the
// sparse-layout measure; nil measures them in the fallback font.
func CollectStructuralFindingsWithTheme(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, theme *types.ThemeInfo) []patterns.FitFinding {
	var findings []patterns.FitFinding
	rhythm := resolvedValidRhythmGrid(input, layouts, slideWidth, slideHeight)
	sectionIndices := slideSectionIndices(input.Slides, layouts)

	footerEnabled := footerConfigForInput(input, len(input.Slides)) != nil
	var skipFooterByLayout map[string]bool
	if input.Chrome != nil {
		specs := make([]generator.SlideSpec, len(layouts))
		for i := range layouts {
			specs[i].LayoutID = layouts[i].ID
		}
		applyChromeSkip(specs, input.Chrome, layouts)
		skipFooterByLayout = make(map[string]bool, len(layouts))
		for i := range specs {
			skipFooterByLayout[specs[i].LayoutID] = specs[i].SkipFooter
		}
	}

	for si, slide := range input.Slides {
		layout := findLayoutForSlide(&slide, layouts)

		// Placeholder overflow and title wraps.
		if layout != nil {
			findings = append(findings, CheckPlaceholderFindingsAt(&slide, si, layout, NarrowFloorPt(input.ViewingMode, slideWidth, slideHeight))...)
		}

		// Takeaway / source band: the band stack is derived from the layout's
		// geometry; when it cannot fit, render skips it rather than overlap.
		if f := CheckChromeBandFit(&slide, si, layouts, slideWidth, slideHeight); f != nil {
			findings = append(findings, *f)
		}

		// Shape grid: title/footer collision and bounds overflow. Resolve the
		// SAME layout-aware geometry generation uses (resolveGridGeometry), so
		// virtual-layout slides (no explicit layout_id) are checked too and the
		// resolved cell bounds match render — the gap that let title overlaps
		// slip past preflight (go-slide-creator-s1rd).
		if slide.ShapeGrid != nil {
			geom, _ := patternExpansionGeometry(slide, layouts, slideWidth, slideHeight, rhythm)
			// Footer derivation needs the concrete layout when present, else the
			// virtual base layout the geometry resolved.
			footerLayout := layout
			if footerLayout == nil {
				footerLayout = findLayoutByID(layouts, geom.LayoutID)
			}
			patternName := ""
			if slide.Pattern != nil {
				patternName = slide.Pattern.Name
			}
			findings = append(findings,
				CheckShapeGridStructural(slide.ShapeGrid, si, slideWidth, slideHeight, footerLayout, geom,
					footerEnabled && (footerLayout == nil || !skipFooterByLayout[footerLayout.ID]))...)
			if patternName == "" {
				if f := rawGridSparseFinding(input, slide, si, layouts, slideWidth, slideHeight, theme, rhythm, sectionIndices, geom); f != nil {
					findings = append(findings, *f)
				}
			}
		}
	}

	return findings
}

// rawGridSparseFinding is the sparse_layout finding of a slide's grid, for the
// slides it judges. Sparse layout is the estimate for an author-sized raw
// grid. A named pattern sizes its own cells, and so does every segment of a
// compose envelope and a grid whose cells hold nothing but nested patterns (a
// compose written as a grid): a ring at 60% beside three labelled rows read
// as "27% filled" on a slide that is visibly full. Those slides are measured
// by SLIDE_UNDERUSED and SPARSE_FILL, on resolved ink (go-slide-creator-q7ar,
// -2ym44).
//
// A pattern nested in a cell beside authored cells is measured as generation
// draws it; unexpanded, its cell read as empty. A grid whose nested pattern
// cannot be expanded is not measured.
func rawGridSparseFinding(input *PresentationInput, slide SlideInput, si int, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, theme *types.ThemeInfo, rhythm *resolvedGrid, sectionIndices []int, geom GridGeometry) *patterns.FitFinding {
	if slide.Compose != nil || hasNestedCellPattern(slide.ShapeGrid) && !hasAuthorSizedCell(slide.ShapeGrid, 0) {
		return nil
	}
	sectionIdx := 0
	if si < len(sectionIndices) {
		sectionIdx = sectionIndices[si]
	}
	measured := GridWithNestedPatternsExpanded(slide, si, slidepath.ShapeGrid(si), layouts, slideWidth, slideHeight, theme, rhythm, patterns.AccentStrategy(input.AccentStrategy), sectionIdx)
	if measured == nil {
		return nil
	}
	return DetectSparseLayoutForGrid(measured, geom, si, slideWidth, slideHeight)
}

// CheckChromeBandFit emits chrome_band_no_fit when a slide's takeaway/source
// band stack cannot be placed on its layout (the same layout-derived frame the
// generator emits the band into) without climbing into the title or starving
// the layout's content placeholders. Returns nil when the slide has no
// takeaway/source, no layouts are known, or the band fits.
func CheckChromeBandFit(slide *SlideInput, si int, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) *patterns.FitFinding {
	if (slide.Takeaway == "" && slide.Source == "") || len(layouts) == 0 {
		return nil
	}
	frame := slideChromeFrame(*slide, "", layouts, slideWidth, slideHeight)
	if frame.Fits {
		return nil
	}
	field := "takeaway"
	if slide.Takeaway == "" {
		field = "source"
	}
	f := &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path:    slidepath.SlideField(si, field),
			Code:    patterns.ErrCodeChromeBandNoFit,
			Message: fmt.Sprintf("slide %d: the takeaway/source band does not fit layout %q (it would overlap the title or leave too little room for content); the band is skipped at render", si+1, slide.LayoutID),
		},
		Action: "review",
	}
	// Suggest the template's One Content layout, whose body column the band
	// is designed around, when the slide is not already on it.
	if ref := template.ChromeReferenceLayout(layouts); ref != nil && ref.ID != slide.LayoutID {
		f.Fix = &patterns.FixSuggestion{Kind: "swap_layout", Params: map[string]any{"layout_id": ref.ID}}
	}
	return f
}

// CheckPlaceholderFindings checks a slide's content placeholders for title
// wraps, body overflow, and (for diagram content) intrinsic aspect conflicts.
func CheckPlaceholderFindings(slide *SlideInput, si int, layout *types.LayoutMetadata) []patterns.FitFinding {
	return CheckPlaceholderFindingsAt(slide, si, layout, 0)
}

// CheckPlaceholderFindingsAt is CheckPlaceholderFindings that leaves a text
// generation does not write (a box too narrow for its words at the readable
// floorPt) out of the overflow check; floorPt 0 checks every block.
func CheckPlaceholderFindingsAt(slide *SlideInput, si int, layout *types.LayoutMetadata, floorPt float64) []patterns.FitFinding {
	var findings []patterns.FitFinding
	for ci, content := range slide.Content {
		ph := findPlaceholderByID(content.PlaceholderID, layout.Placeholders)
		if ph == nil || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
			continue
		}

		paragraphs := extractContentParagraphs(&content)
		if len(paragraphs) == 0 {
			continue
		}

		path := slidepath.ContentIndex(si, ci)
		if (ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent) && IsNarrowDropped(ph, paragraphs, floorPt) {
			continue
		}

		// Titles are measured by collectTitleFitFindings (title_measure.go).
		if ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent {
			sizeHPt := effectivePlaceholderFontSizeHPt(&content, ph, len(paragraphs))
			if ph.FontSize > 0 && sizeHPt > ph.FontSize && ContentUsesBodyTypography(&content, ph) {
				// generation steps the raise down to the largest size that holds
				_, policy := generator.BodySizeForDensity(ph.FontSize, len(paragraphs))
				sizeHPt = generator.RaisedBodySize(ph.Bounds.Width, ph.Bounds.Height, ph.FontFamily, paragraphs, ph.FontSize, sizeHPt, policy.MinHPt, ph.LineSpacingPct)
			}
			if f := generator.DetectPlaceholderOverflow(generator.PlaceholderOverflowInput{
				SlideIndex:  si,
				Path:        path,
				Paragraphs:  paragraphs,
				WidthEMU:    ph.Bounds.Width,
				HeightEMU:   ph.Bounds.Height,
				FontSizeHPt: sizeHPt,
				FontName:    ph.FontFamily,
			}); f != nil {
				findings = append(findings, *f)
			}
		}
	}
	return findings
}

// gridContext holds pre-computed layout data for shape grid structural checks.
type gridContext struct {
	gridX, gridY         int64
	FooterY, footerCY    int64
	LayoutDeclaresFooter bool
	footerEnabled        bool
	// titleBottom is the Y of the resolved content zone's title bottom edge
	// (EMU). layoutDeclaresTitle gates the title-collision detector so it only
	// fires when a real title-anchored zone was resolved.
	titleBottom         int64
	layoutDeclaresTitle bool
	slideWidth          int64
	slideHeight         int64
}

// ResolveGridContext extracts footer and grid origin data from a layout. The
// layout may be nil (e.g. a compose-merged grid resolved without template
// layouts); footer/grid-origin defaults are then left in place.
func ResolveGridContext(grid *ShapeGridInput, layout *types.LayoutMetadata, slideWidth, slideHeight int64, footerEnabled bool) gridContext {
	ctx := gridContext{
		gridX:         457200,  // 0.5 inch default
		gridY:         1600200, // ~1.26 inch default (below title)
		footerEnabled: footerEnabled,
		slideWidth:    slideWidth,
		slideHeight:   slideHeight,
	}

	if layout != nil {
		if top, ok := template.FooterTop(layout, slideHeight); ok {
			ctx.FooterY = top
			ctx.footerCY = slideHeight - top
			ctx.LayoutDeclaresFooter = true
		}
		for _, ph := range layout.Placeholders {
			if ph.Type == types.PlaceholderOther && ph.Bounds.Height > 0 && !ctx.LayoutDeclaresFooter {
				ctx.FooterY = ph.Bounds.Y
				ctx.footerCY = ph.Bounds.Height
				ctx.LayoutDeclaresFooter = true
			}
			if ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent {
				ctx.gridX = ph.Bounds.X
				ctx.gridY = ph.Bounds.Y
			}
		}
	}

	if grid.Bounds != nil {
		if grid.Bounds.X > 0 {
			sw := slideWidth
			if sw <= 0 {
				sw = shapegrid.DefaultSlideWidthEMU
			}
			ctx.gridX = int64(float64(sw) * grid.Bounds.X / 100.0)
		}
		if grid.Bounds.Y > 0 {
			sh := slideHeight
			if sh <= 0 {
				sh = shapegrid.DefaultSlideHeightEMU
			}
			ctx.gridY = int64(float64(sh) * grid.Bounds.Y / 100.0)
		}
	}

	return ctx
}

// CheckShapeGridStructural checks shape_grid cells for title collision, footer
// collision, bounds overflow, sparse layout, and approximable non-text visual
// issues using resolved cell positions from shapegrid.Resolve. The grid is
// resolved with the SAME layout-aware geometry (geom) generation uses, so the
// cells evaluated here match render coordinates (go-slide-creator-s1rd).
//
// Non-text grid findings approximable at preflight:
//   - grid_diagram_narrow: complex diagram in a narrow cell (same logic as render-time)
//
// Non-text grid findings that remain render-time-only:
//   - diagram_clamped: requires actual SVG render to know output dimensions
//   - diagram_render_failed: only knowable when rendering is attempted
//   - image file/dimension issues: require filesystem access and image decoding
//   - icon resolution failures: require loading SVG icons from the registry
func CheckShapeGridStructural(grid *ShapeGridInput, slideIdx int, slideWidth, slideHeight int64, layout *types.LayoutMetadata, geom GridGeometry, footerEnabled bool) []patterns.FitFinding {
	if len(grid.Rows) == 0 {
		return nil
	}

	ctx := ResolveGridContext(grid, layout, slideWidth, slideHeight, footerEnabled)

	// Inject the resolved content zone's title edge so checkCellStructural can
	// flag cells that intrude upward into the title chrome (go-slide-creator-s1rd).
	if geom.Zone != nil && geom.Zone.TitleBottom > 0 {
		ctx.titleBottom = geom.Zone.TitleBottom
		ctx.layoutDeclaresTitle = true
	}

	// Explicit full-slide image compositions own the whole canvas, matching
	// resolveGridBounds. Template chrome is not a competing content frame;
	// slide bounds and the separate written text/readability checks still run.
	if FullSlideImageGrid(grid) {
		ctx.layoutDeclaresTitle = false
		ctx.LayoutDeclaresFooter = false
	}

	// Resolve the grid to get authoritative cell bounds, using the SAME
	// layout-aware geometry generation applies (zone clamp / override bounds)
	// so the cells preflight evaluates land where they will render.
	result := resolveGridForStructural(grid, geom.OverrideBounds, geom.Zone, slideWidth, slideHeight)

	var findings []patterns.FitFinding

	if result != nil {
		findings = append(findings, checkGridCellsStructural(grid, result, slideIdx, slideWidth, slideHeight, slidepath.ShapeGrid(slideIdx), ctx, 0)...)
	}

	return findings
}

func checkGridCellsStructural(grid *ShapeGridInput, result *shapegrid.ResolveResult, slideIdx int, slideWidth, slideHeight int64, base string, ctx gridContext, depth int) []patterns.FitFinding {
	var findings []patterns.FitFinding
	for _, rc := range result.Cells {
		if rc.RowIdx < 0 || rc.RowIdx >= len(grid.Rows) {
			continue
		}
		cell := gridCellAtResolved(grid, rc.RowIdx, rc.ColIdx)
		if cell == nil {
			continue
		}
		path := fmt.Sprintf("%s/rows/%d/cells/%d", base, rc.RowIdx, rc.ColIdx)
		// The structural checks are about the cell's rectangle: a cell's
		// layers share it, so the cell is checked once — by its own entry,
		// or by its first layer when it holds only layers.
		ownEntry := cell.Shape != nil || cell.Table != nil || cell.Icon != nil || cell.Image != nil || cell.Diagram != nil
		if rc.Layer && (ownEntry || rc.LayerIdx != firstShapedLayer(cell)) {
			continue
		}
		if ownEntry || rc.Layer {
			findings = append(findings, checkCellStructural(path, slideIdx, rc.CellBounds.X, rc.CellBounds.Y, rc.CellBounds.CX, rc.CellBounds.CY, ctx)...)
		}
		if cell.Diagram != nil {
			findings = append(findings, checkGridDiagramPreflightPath(cell.Diagram, path+"/diagram", rc.CellBounds.CX, rc.CellBounds.CY, rc.Bounds.CX, rc.Bounds.CY, slideWidth)...)
		}
		if rc.Kind == shapegrid.CellKindSubGrid && cell.Grid != nil && depth < maxGeomNestingDepth {
			bounds := pptx.RectEmu{X: rc.Bounds.X + subGridInsetEMU, Y: rc.Bounds.Y + subGridInsetEMU, CX: rc.Bounds.CX - 2*subGridInsetEMU, CY: rc.Bounds.CY - 2*subGridInsetEMU}
			if bounds.CX <= 0 || bounds.CY <= 0 {
				bounds = rc.Bounds
			}
			if sub := resolveGridForStructural(cell.Grid, &bounds, nil, slideWidth, slideHeight, result.SubGridPeers); sub != nil {
				findings = append(findings, checkGridCellsStructural(cell.Grid, sub, slideIdx, slideWidth, slideHeight, path+"/grid", ctx, depth+1)...)
			}
		}
	}
	return findings
}

// firstShapedLayer is the index of the first layer of cell that resolves to a
// shape, or -1.
func firstShapedLayer(cell *GridCellInput) int {
	for i := range cell.Layers {
		if cell.Layers[i].Shape != nil {
			return i
		}
	}
	return -1
}

// checkGridDiagramPreflightPath runs the diagram preflight detectors (narrow cell
// legibility, explicit-spec aspect mismatch, and natural-aspect conflict) for
// one resolved grid cell carrying a diagram. Extracted from
// CheckShapeGridStructural to keep that function's cognitive complexity under
// the gocognit lint threshold.
//
// cellCX/cellCY are the original (pre-fit) cell allocation; renderCX/renderCY are
// the post-fit frame the diagram is sized into. Legibility and conflict checks
// use the render frame (matching render-time findings); the aspect-mismatch check
// receives both so its evidence can separate authoring intent from the fit frame.
func checkGridDiagramPreflightPath(diagram *types.DiagramSpec, diagPath string, cellCX, cellCY, renderCX, renderCY int64, slideWidths ...int64) []patterns.FitFinding {
	if diagram == nil {
		return nil
	}
	var findings []patterns.FitFinding
	if f := generator.CheckDiagramInNarrowBoundsFinding(diagram, renderCX, diagPath, slideWidths...); f != nil {
		findings = append(findings, *f)
	}
	cellBox := types.BoundingBox{Width: cellCX, Height: cellCY}
	renderBox := types.BoundingBox{Width: renderCX, Height: renderCY}
	if f := generator.CheckDiagramAspectMismatchFinding(diagram, cellBox, renderBox, diagPath); f != nil {
		findings = append(findings, *f)
	}
	// Non-chart diagrams only — chart aspect issues come from svggen dry-render.
	return findings
}

// hasAuthorSizedCell reports whether a grid holds a cell whose content the
// author sized: a shape, table, icon, image, diagram, composite or layers,
// at any nesting depth. A cell that holds a nested pattern is sized by the
// pattern.
func hasAuthorSizedCell(grid *ShapeGridInput, depth int) bool {
	if grid == nil || depth > maxGeomNestingDepth {
		return false
	}
	for _, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell == nil {
				continue
			}
			if cell.Shape != nil || cell.Table != nil || cell.Icon != nil || cell.Image != nil ||
				cell.Diagram != nil || cell.Composite != nil || len(cell.Layers) > 0 {
				return true
			}
			if hasAuthorSizedCell(cell.Grid, depth+1) {
				return true
			}
		}
	}
	return false
}

// DetectSparseLayoutForGrid reports an author-sized raw grid whose visible
// content covers under 40% of its bounds. It resolves the grid with the same
// geometry as rendering; bounds are authoritative (never shrink), so content
// may occupy a small fraction of them. A painted card occupies its frame;
// unfilled text uses its wrapped ink height.
//
// Named patterns and compose envelopes are not passed here (see the caller):
// a KPI card is 2.6in tall because the pattern says so, not because its two
// short paragraphs need the room. This estimator measures TEXT height against
// bounds height, so it called a clean three-card KPI slide "6% filled" and,
// once breadth started counting, that false positive blocked a good deck
// (go-slide-creator-q7ar).
func DetectSparseLayoutForGrid(grid *ShapeGridInput, geom GridGeometry, slideIdx int, slideWidth, slideHeight int64) *patterns.FitFinding {
	resolved := resolveGridForStructural(grid, geom.OverrideBounds, geom.Zone, slideWidth, slideHeight)
	bounds := resolveGridBounds(grid, geom.OverrideBounds, geom.Zone, slideWidth, slideHeight)
	if resolved == nil || bounds.CX <= 0 || bounds.CY <= 0 {
		return nil
	}
	contentH := measuredGridContentHeightEMU(grid, resolved, bounds, 0)

	// Count filled slots and grid dimensions for reshape recommendation.
	numCols := InferGridColumns(grid)
	numRows := len(grid.Rows)
	filledSlots := OccupiedGridSlots(grid)

	path := slidepath.ShapeGrid(slideIdx)
	f := generator.DetectSparseLayout(generator.SparseLayoutInput{
		SlideIndex:       slideIdx,
		Path:             path,
		BoundsHeightEMU:  bounds.CY,
		ContentHeightEMU: contentH,
		AreaMeasured:     true,
		FilledSlots:      filledSlots,
		GridRows:         numRows,
		GridCols:         numCols,
	})
	if f != nil {
		// A raw grid has no pattern sizing contract to tighten. Recommend
		// choosing a purpose-sized pattern with the same real content.
		f.Fix = &patterns.FixSuggestion{Kind: "adopt_pattern", Params: map[string]any{
			"filled_pct": f.OverflowRatio, "filled_slots": filledSlots,
			"grid_rows": numRows, "grid_cols": numCols,
		}}
		// The share of the content zone, the one measure the DeckSpec surface states.
		if zone := contentRelativeBoundsBase(geom.OverrideBounds, geom.Zone, slideWidth, slideHeight); zone.CX > 0 && zone.CY > 0 {
			zoneArea := float64(zone.CX) * float64(zone.CY)
			boundsArea := float64(bounds.CX) * float64(bounds.CY)
			f.Fix.Params["content_area_pct"] = math.Round(100 * math.Min(f.OverflowRatio*boundsArea/zoneArea, 1))
			f.Fix.Params["threshold_pct"] = math.Round(100 * 0.40 * boundsArea / zoneArea)
		}
	}
	return f
}

// measuredGridContentHeightEMU is painted area divided by grid width: an
// equivalent height that accounts for both row height and horizontal coverage.
func measuredGridContentHeightEMU(grid *ShapeGridInput, resolved *shapegrid.ResolveResult, bounds pptx.RectEmu, depth int) int64 {
	if resolved == nil || bounds.CX <= 0 || bounds.CY <= 0 {
		return 0
	}
	densities := textcapacity.ForResolvedGrid(resolved)
	// A compose segment expanded from an open-column pattern counts its
	// content-sized slots, as SLIDE_UNDERUSED does (openColumnPatterns).
	slotInk := grid != nil && openColumnPatterns[strings.TrimPrefix(grid.Source, patternSourcePrefix)]
	// A figure drawn from a cell's layers counts once, as the rectangle the
	// figure occupies, not layer by layer (figureCellPatterns).
	paintedArea, figure := figureCellArea(grid, resolved.Cells, bounds)
	for i, cell := range resolved.Cells {
		visible := clippedGridCellBounds(cell.Bounds, bounds)
		if figure && cell.Layer {
			visible = pptx.RectEmu{}
		}
		if visible.CX <= 0 || visible.CY <= 0 {
			continue
		}
		if cell.Kind == shapegrid.CellKindSubGrid && depth < maxGeomNestingDepth {
			if authored := gridCellAtResolved(grid, cell.RowIdx, cell.ColIdx); authored != nil && authored.Grid != nil {
				childBounds := pptx.RectEmu{X: cell.Bounds.X + subGridInsetEMU, Y: cell.Bounds.Y + subGridInsetEMU,
					CX: cell.Bounds.CX - 2*subGridInsetEMU, CY: cell.Bounds.CY - 2*subGridInsetEMU}
				if childBounds.CX <= 0 || childBounds.CY <= 0 {
					childBounds = cell.Bounds
				}
				child := resolveGridForStructural(authored.Grid, &childBounds, nil, 0, 0, resolved.SubGridPeers)
				childH := measuredGridContentHeightEMU(authored.Grid, child, childBounds, depth+1)
				childVisible := clippedGridCellBounds(childBounds, bounds)
				paintedArea += float64(childVisible.CX) * float64(sparseMin64(childVisible.CY, childH))
			}
			continue
		}
		inkH := int64(math.Round(densities[i].RequiredHeightPt * types.EMUPerPoint))
		if cell.Kind != shapegrid.CellKindShape && cell.Kind != shapegrid.CellKindSubGrid || cell.ShapeSpec != nil && sparseVisibleFill(cell.ShapeSpec.Fill) {
			inkH = visible.CY
		}
		if slotInk && cell.Kind == shapegrid.CellKindShape && cell.ShapeSpec != nil && len(cell.ShapeSpec.Text) > 0 {
			inkH = visible.CY
		}
		if cell.IconBounds.CY > inkH {
			inkH = cell.IconBounds.CY
		}
		inkH = sparseMax64(0, sparseMin64(visible.CY, inkH))
		paintedArea += float64(visible.CX) * float64(inkH)
	}
	return int64(math.Round(math.Min(float64(bounds.CY), paintedArea/float64(bounds.CX))))
}

// figureCellArea is the area, inside bounds, of the figures a resolved grid
// draws from the layers of its cells (FigureCellBounds); figure is false, and
// the area 0, for a grid that is not the expansion of a figure pattern.
func figureCellArea(grid *ShapeGridInput, cells []shapegrid.ResolvedCell, bounds pptx.RectEmu) (area float64, figure bool) {
	if grid == nil || !figureCellPatterns[strings.TrimPrefix(grid.Source, patternSourcePrefix)] {
		return 0, false
	}
	for _, r := range FigureCellBounds(cells) {
		visible := clippedGridCellBounds(r, bounds)
		area += float64(visible.CX) * float64(visible.CY)
	}
	return area, true
}

func clippedGridCellBounds(cell, bounds pptx.RectEmu) pptx.RectEmu {
	x1 := sparseMax64(cell.X, bounds.X)
	y1 := sparseMax64(cell.Y, bounds.Y)
	x2 := sparseMin64(cell.X+cell.CX, bounds.X+bounds.CX)
	y2 := sparseMin64(cell.Y+cell.CY, bounds.Y+bounds.CY)
	return pptx.RectEmu{X: x1, Y: y1, CX: sparseMax64(0, x2-x1), CY: sparseMax64(0, y2-y1)}
}

func sparseMin64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func sparseMax64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func sparseVisibleFill(raw json.RawMessage) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var name string
	if json.Unmarshal(raw, &name) == nil {
		return !sparseInvisibleFillName(name)
	}
	var fill struct {
		Color string   `json:"color"`
		Alpha *float64 `json:"alpha"`
	}
	if json.Unmarshal(raw, &fill) != nil || sparseInvisibleFillName(fill.Color) {
		return false
	}
	if fill.Alpha == nil {
		return true
	}
	if *fill.Alpha <= 1 {
		return *fill.Alpha >= 0.2
	}
	return *fill.Alpha >= 20
}

func sparseInvisibleFillName(name string) bool {
	switch strings.ToLower(strings.TrimPrefix(name, "#")) {
	case "", "none", "transparent":
		return true
	}
	return false
}

// checkCellStructural runs bounds overflow and footer collision on one cell.
func checkCellStructural(path string, slideIdx int, x, y, cx, cy int64, ctx gridContext) []patterns.FitFinding {
	var findings []patterns.FitFinding

	if f := generator.DetectSlideBoundsOverflow(generator.BoundsCheckInput{
		SlideIndex:  slideIdx,
		Path:        path,
		X:           x,
		Y:           y,
		CX:          cx,
		CY:          cy,
		SlideWidth:  ctx.slideWidth,
		SlideHeight: ctx.slideHeight,
	}); f != nil {
		findings = append(findings, *f)
	}

	if ctx.layoutDeclaresTitle {
		if f := generator.DetectTitleCollision(generator.TitleCollisionInput{
			SlideIndex:          slideIdx,
			Path:                path,
			ShapeX:              x,
			ShapeY:              y,
			ShapeCX:             cx,
			ShapeCY:             cy,
			TitleBottom:         ctx.titleBottom,
			LayoutDeclaresTitle: true,
			StrictFit:           "warn",
		}); f != nil {
			findings = append(findings, *f)
		}
	}

	if ctx.footerEnabled && ctx.LayoutDeclaresFooter {
		if f := generator.DetectFooterCollision(generator.FooterCollisionInput{
			SlideIndex:           slideIdx,
			Path:                 path,
			ShapeX:               x,
			ShapeY:               y,
			ShapeCX:              cx,
			ShapeCY:              cy,
			FooterY:              ctx.FooterY,
			FooterCY:             ctx.footerCY,
			LayoutDeclaresFooter: true,
			StrictFit:            "warn",
		}); f != nil {
			findings = append(findings, *f)
		}
	}

	return findings
}

func FindContrastPlaceholderByID(id string, layout *types.LayoutMetadata) *types.PlaceholderInfo {
	if layout == nil {
		return nil
	}
	if strings.HasPrefix(id, "idx:") {
		index, err := strconv.Atoi(strings.TrimPrefix(id, "idx:"))
		if err != nil {
			return nil
		}
		for i := range layout.Placeholders {
			if layout.Placeholders[i].Index == index {
				return &layout.Placeholders[i]
			}
		}
		return nil
	}
	if placeholderrole.IsSectionNumberAlias(id) {
		// Match the generator's section-number resolver: a named frame wins
		// even when another shape has an exact alias name.
		for i := range layout.Placeholders {
			if strings.EqualFold(layout.Placeholders[i].ID, "Section Number") {
				return &layout.Placeholders[i]
			}
		}
		for i := range layout.Placeholders {
			if layout.Placeholders[i].Index == 1 && (layout.Placeholders[i].Type == types.PlaceholderBody || layout.Placeholders[i].Type == types.PlaceholderContent) {
				return &layout.Placeholders[i]
			}
		}
	}
	if ph := findPlaceholderByID(id, layout.Placeholders); ph != nil {
		return ph
	}
	if placeholderrole.IsSectionNumberAlias(id) {
		for i := range layout.Placeholders {
			if layout.Placeholders[i].Role == types.PlaceholderRoleSectionNumber {
				return &layout.Placeholders[i]
			}
		}
	}
	return nil
}

// FindingCodeHistogram builds a sorted "code:count" list from suppressed
// patterns.FitFinding items, ordered by count descending.
func FindingCodeHistogram(items []patterns.FitFinding) []string {
	counts := map[string]int{}
	for _, f := range items {
		counts[f.Code]++
	}
	return formatCodeCounts(counts)
}

// localFindingCodeHistogram builds a sorted "code:count" list from suppressed
// fitFinding items, ordered by count descending.
func localFindingCodeHistogram(items []fitFinding) []string {
	counts := map[string]int{}
	for _, f := range items {
		counts[f.Code]++
	}
	return formatCodeCounts(counts)
}

// formatCodeCounts formats a code→count map as a sorted "code:N" string slice,
// ordered by count descending, then code ascending for stability.
func formatCodeCounts(counts map[string]int) []string {
	type codeCount struct {
		code  string
		count int
	}
	pairs := make([]codeCount, 0, len(counts))
	for code, n := range counts {
		pairs = append(pairs, codeCount{code, n})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].count != pairs[j].count {
			return pairs[i].count > pairs[j].count
		}
		return pairs[i].code < pairs[j].code
	})
	result := make([]string, len(pairs))
	for i, p := range pairs {
		result[i] = fmt.Sprintf("%s:%d", p.code, p.count)
	}
	return result
}

// ContrastSwapsToFindings converts generator ContrastSwap records into
// patterns.FitFinding values with action "info" and code "contrast_autofixed".
// A swap on a grid shape is reported at the authored element that produced
// the shape (generator.AttributeGridSwaps) — the path validate predicts it at
// (go-slide-creator-i1x53). An executable fix is offered only when that
// element is a raw grid cell whose authored text names the original color.
func ContrastSwapsToFindings(swaps []generator.ContrastSwap, input *PresentationInput, themeColors []types.ThemeColor, clrMap map[string]string) []patterns.FitFinding {
	return contrastSwapsToFindingsFor(swaps, input, func(int) ([]types.ThemeColor, map[string]string) { return themeColors, clrMap })
}

// contrastSwapsToFindingsFor is ContrastSwapsToFindings with the colours a
// swap's text colour is resolved through taken from the theme of the swap's own
// slide layout (go-slide-creator-m6wue).
func contrastSwapsToFindingsFor(swaps []generator.ContrastSwap, input *PresentationInput, themeOf func(slideIndex int) ([]types.ThemeColor, map[string]string)) []patterns.FitFinding {
	if len(swaps) == 0 {
		return nil
	}
	findings := make([]patterns.FitFinding, 0, len(swaps))
	for _, s := range swaps {
		themeColors, clrMap := themeOf(s.SlideIndex)
		params := map[string]any{
			"original_color":        s.OriginalColor,
			"replacement_color":     s.ReplacedColor,
			"background_color":      s.BackgroundColor,
			"contrast_ratio_before": s.RatioBefore,
			"contrast_ratio_after":  s.RatioAfter,
		}
		// Surface the offending surface so an agent can locate the swap. The
		// owning slide is carried by the finding Path (slide index is derived
		// from it like every other finding); source names the text surface.
		if s.Source != "" {
			params["source"] = s.Source
		}
		// One decision can cover several sibling cells: the colour is chosen
		// once for the group, against its worst fill, so the finding says how
		// many cells it moved rather than repeating itself per shape
		// (go-slide-creator-tnx3e).
		scope := ""
		if s.Cells > 1 {
			params["cells"] = s.Cells
			scope = fmt.Sprintf(" across %d sibling cells", s.Cells)
		}
		findingPath := s.AuthoredPath()
		if input != nil && s.SlideIndex >= 0 && s.SlideIndex < len(input.Slides) &&
			input.Slides[s.SlideIndex].Pattern != nil && input.Slides[s.SlideIndex].ShapeGrid == nil {
			// The deck has no shape_grid at a pattern slide; point at the
			// pattern, as the fit report does for every other finding there
			// (a sibling-group decision, reported at the grid, included).
			findingPath = rerootPatternPath(findingPath, map[int]bool{s.SlideIndex: true})
		}
		var fix *patterns.FixSuggestion
		if path, from, ok := AuthoredContrastSwapCell(s, input, themeColors, clrMap); ok {
			params["from"] = from
			params["to"] = s.ReplacedColor
			params["target"] = "text"
			params["path"] = path
			fix = &patterns.FixSuggestion{Kind: "replace_color", Params: params}
		}
		findings = append(findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path: findingPath,
				Code: "contrast_autofixed",
				Message: fmt.Sprintf(
					"auto-fixed low-contrast text%s on %s: %s → %s (on %s, ratio %.1f → %.1f)",
					scope, s.Source, s.OriginalColor, s.ReplacedColor, s.BackgroundColor,
					s.RatioBefore, s.RatioAfter,
				),
				Fix: fix,
			},
			Action: "info",
		})
		// A swap that still leaves the text below the large-text bar means no
		// theme ink reads on its surface: the text is unreadable, which is a
		// composition fault and not a note about a repair that worked.
		if s.RatioAfter > 0 && s.RatioAfter < unreadableTextRatio {
			findings = append(findings, patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path: findingPath,
					Code: patterns.ErrCodeContrastUnresolved,
					Message: fmt.Sprintf(
						"text on %s still reads at %.1f:1 on %s after the auto-fix (WCAG AA needs 3:1 for large and 4.5:1 for normal text); no theme ink reads on this surface — change its fill or move the text onto a panel",
						s.Source, s.RatioAfter, s.BackgroundColor),
				},
				Action: "review",
			})
		}
	}
	return findings
}

// unreadableTextRatio is the contrast under which text left after the engine's
// own fix counts as unreadable: the large-text bar, the lowest WCAG AA allows.
const unreadableTextRatio = 3.0

// AuthoredContrastSwapCell returns the authored text path and colour a
// replace_color fix can act on: the swap is attributed to one shape of a raw
// shape_grid (not a pattern or compose expansion, where there is no authored
// cell to edit) and that shape's authored text names the colour that was
// replaced. validate offers its fix under the same rule.
func AuthoredContrastSwapCell(s generator.ContrastSwap, input *PresentationInput, themeColors []types.ThemeColor, clrMap map[string]string) (string, string, bool) {
	if input == nil || s.Authored == nil || s.Source != "shape_grid" || s.Cells > 1 || s.SlideIndex < 0 || s.SlideIndex >= len(input.Slides) {
		return "", "", false
	}
	slide := &input.Slides[s.SlideIndex]
	if slide.ShapeGrid == nil || slide.Pattern != nil || slide.Compose != nil {
		return "", "", false
	}
	for _, color := range extractShapeTextColors(s.Authored.Text) {
		resolved, ok := ThemeHexMapped(color.Color, themeColors, clrMap)
		if ok && normalizeColor(resolved.Hex()) == normalizeColor(s.OriginalColor) {
			return s.Authored.Path, color.Color, true
		}
	}
	return "", "", false
}

// patternRecommendedMax maps known patterns to their recommended maximum cell
// count. Patterns not listed here have no overcrowding limit enforced.
//
// The unit is GRID CELLS, not the pattern's items: a pattern that draws each
// item as a stack of cells needs its limit multiplied accordingly.
// timeline-horizontal's dots layout emits three cells per stop (date, dot,
// label), so its entry was 6 — the pattern's own stop maximum, in the wrong
// unit — and every conforming timeline, down to three stops, was reported as
// overcrowded (go-slide-creator-wrsb).
var patternRecommendedMax = map[string]int{
	"card-grid": 12, // the pattern arranges up to twelve cards (4 x 3)
	"icon-row":  5,
	"kpi-3up":   3,
	"kpi-4up":   4,
	// matrix-2x2 is deliberately absent: its shape is fixed at four quadrants by
	// its own validator, and the grid it expands to carries the axis shapes as
	// cells too, so a cell-count limit here can only fire on a conforming 2x2.
	"timeline-horizontal": 30, // 10 stops (the pattern's own maximum) x 3 cells

	"process-flow": 8,
	// A comparison or before/after counts two text cells per row plus the
	// headers: a 5-row one is 12 cells and reads well. The patterns measure
	// their own readable fit (BODY_TOO_LONG), so this only bounds the
	// pattern's row cap (10 rows, 22 cells) (go-slide-creator-jbu6e).
	"comparison-2col": 22,
	"before-after":    22,
}

// CollectGridOccupancyFindings checks authored raw-grid slot underfill and
// known-pattern overcrowding. Expander padding is not missing authored content.
// collectStructuralSmellFindings runs pipeline.DetectStructuralSmells on every
// author-written shape_grid. Pattern and compose expansions are skipped: their
// fills, gaps and accent rotation are the expander's contract (and are
// contrast-guarded there), not a choice the author can act on.
func collectStructuralSmellFindings(input *PresentationInput) []patterns.FitFinding {
	var findings []patterns.FitFinding
	for si, slide := range input.Slides {
		if slide.ShapeGrid == nil || slide.Pattern != nil || slide.Compose != nil {
			continue
		}
		for _, w := range pipeline.DetectStructuralSmells(slide.ShapeGrid, si) {
			action := "review"
			if w.Code == patterns.ErrCodeFilledShapeOutlined {
				action = "info" // advisory: the outline renders as authored
			}
			findings = append(findings, patterns.FitFinding{ValidationError: *w, Action: action})
		}
	}
	return findings
}

// ganttTimelineContentCells returns the content-cell count of a gantt-style
// timeline-horizontal: a label and a bar per stop. Its track is cut into one
// column per date segment so each bar spans the dates it covers; those
// columns are geometry, not content.
func ganttTimelineContentCells(p *PatternInput) (int, bool) {
	if p == nil || p.Name != "timeline-horizontal" || TimelineHorizontalStyle(p.Overrides) != "gantt" {
		return 0, false
	}
	var stops []json.RawMessage
	if json.Unmarshal(p.Values, &stops) != nil {
		return 0, false
	}
	return 2 * len(stops), true
}

// dotsTimelineContentCells returns the content-cell count of a dots-style
// timeline-horizontal: a date, a dot and a label per stop. The spacer and axis
// cells between stops follow the date spacing, not what the author wrote, so a
// four-stop timeline spanning years is not "51 cells"
// (go-slide-creator-d2by2).
func dotsTimelineContentCells(p *PatternInput) (int, bool) {
	if p == nil || p.Name != "timeline-horizontal" || TimelineHorizontalStyle(p.Overrides) != "dots" {
		return 0, false
	}
	var stops []json.RawMessage
	if json.Unmarshal(p.Values, &stops) != nil {
		return 0, false
	}
	return 3 * len(stops), true
}

func CollectGridOccupancyFindings(input *PresentationInput) []patterns.FitFinding {
	var findings []patterns.FitFinding

	for si, slide := range input.Slides {
		grid := slide.ShapeGrid
		if grid == nil || len(grid.Rows) == 0 {
			continue
		}

		// Determine column count.
		numCols := InferGridColumns(grid)

		// Count filled slots.
		totalSlots := len(grid.Rows) * numCols
		filledSlots := OccupiedGridSlots(grid)

		if totalSlots <= 0 {
			continue
		}

		// Determine pattern name.
		patternName := ""
		if slide.Pattern != nil {
			patternName = slide.Pattern.Name
		} else if slide.Compose != nil {
			patternName = "compose"
		}

		path := slidepath.ShapeGrid(si)

		// Pattern expanders use grid slots as an implementation detail: a
		// driver tree can pad rows to align leaves, and a framework can reserve
		// a blank cell intentionally. Only raw grids have an authored slot
		// capacity. Generated grids are assessed by resolved visible ink below.
		if slide.Pattern == nil && slide.Compose == nil {
			if f := generator.DetectPatternUnderfilled(generator.GridOccupancyInput{
				SlideIndex:  si,
				Path:        path,
				PatternName: patternName,
				FilledSlots: filledSlots,
				TotalSlots:  totalSlots,
			}); f != nil {
				findings = append(findings, *f)
			}
		}

		// Check overcrowded (only for known patterns with a recommended max).
		recMax := 0
		if patternName != "" {
			recMax = patternRecommendedMax[patternName]
		}
		if recMax > 0 {
			crowdSlots := patternContentSlots(patternName, slide.Pattern, grid, filledSlots, numCols)
			if f := generator.DetectPatternOvercrowded(generator.GridOccupancyInput{
				SlideIndex:     si,
				Path:           path,
				PatternName:    patternName,
				FilledSlots:    crowdSlots,
				TotalSlots:     totalSlots,
				RecommendedMax: recMax,
			}); f != nil {
				// first/second count grid cells, but repair_slide splits a
				// pattern slide by its values array, reading first as an item
				// index. Omit them so repair halves the list
				// (go-slide-creator-csclk.126).
				if slide.Pattern != nil && f.Fix != nil {
					delete(f.Fix.Params, "first")
					delete(f.Fix.Params, "second")
				}
				findings = append(findings, *f)
			}
		}
	}

	return findings
}

// patternContentSlots counts the cells of an expanded pattern that carry
// content, for the overcrowding check. Structural cells are not content:
// comparison-2col's connector gutter (one badge or spacer per row), a gantt
// timeline's axis segments, and the rule rows / icon rows / spacers of the
// open comparison-2col, icon-row and ragged card-grid layouts.
func patternContentSlots(patternName string, p *PatternInput, grid *ShapeGridInput, filledSlots, numCols int) int {
	slots := filledSlots
	if patternName == "comparison-2col" && numCols == 3 {
		slots -= len(grid.Rows)
	}
	if n, ok := ganttTimelineContentCells(p); ok {
		slots = n
	} else if n, ok := dotsTimelineContentCells(p); ok {
		slots = n
	}
	switch patternName {
	case "comparison-2col", "icon-row", "card-grid":
		slots = min(slots, textGridCells(grid))
	}
	return slots
}

// textGridCells counts the cells of grid that carry text: a text shape, or a
// composite (text over a secondary chart).
func textGridCells(grid *ShapeGridInput) int {
	n := 0
	for _, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell == nil {
				continue
			}
			if cell.Composite != nil || cell.Shape != nil && len(cell.Shape.Text) > 0 {
				n++
			}
			for _, layer := range cell.Layers {
				if layer.Shape != nil && len(layer.Shape.Text) > 0 {
					n++
				}
			}
		}
	}
	return n
}

// OccupiedGridSlots counts column slots, including those covered by a cell's
// col_span. A horizontal compose segment occupies several columns through one
// nested-grid placeholder, so counting only slice entries makes it look sparse.
func OccupiedGridSlots(grid *ShapeGridInput) int {
	if grid == nil {
		return 0
	}
	total := 0
	for _, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell == nil {
				continue
			}
			total += max(1, cell.ColSpan)
		}
	}
	return total
}

// InferGridColumns determines the column count from the grid's Columns field
// or infers from the maximum cells per row.
func InferGridColumns(grid *ShapeGridInput) int {
	if len(grid.Columns) > 0 {
		var n float64
		if err := json.Unmarshal(grid.Columns, &n); err == nil {
			// Out-of-range counts are refused by validation; do not let
			// int(1e308) size anything here (go-slide-creator-4kq5m).
			if count, err := shapegrid.ColumnCount(n); err == nil {
				return count
			}
		}
		var arr []float64
		if err := json.Unmarshal(grid.Columns, &arr); err == nil {
			return len(arr)
		}
	}
	numCols := 0
	for _, row := range grid.Rows {
		if len(row.Cells) > numCols {
			numCols = len(row.Cells)
		}
	}
	return numCols
}

// =============================================================================
// Preflight predictors for render-time-only findings.
// =============================================================================

// collectTablePreflightFindings walks all content-level tables and shape_grid
// embedded tables, predicting render-time scaling/truncation/deficit findings
// using only the JSON content and template-resolved bounds.
func collectTablePreflightFindings(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, bodyFont func(layoutID string) string) []patterns.FitFinding {
	var findings []patterns.FitFinding
	rhythm := resolvedValidRhythmGrid(input, layouts, slideWidth, slideHeight)

	for si, slide := range input.Slides {
		layout := findLayoutForSlide(&slide, layouts)

		// Content-level tables: bounds inherit from the placeholder.
		for ci, content := range slide.Content {
			if content.Type != "table" {
				continue
			}
			table := resolveTableFromContent(&content)
			if table == nil {
				continue
			}
			spec := table.ToTableSpec()
			bounds := tablePlaceholderBounds(content.PlaceholderID, layout)
			pathPrefix := slidepath.ContentIndex(si, ci)
			findings = append(findings, generator.DetectTablePreflight(generator.TablePreflightInput{
				Path:            pathPrefix,
				Headers:         spec.Headers,
				ColumnWidths:    spec.ColumnWidths,
				MinimumFontSize: spec.MinimumFontSize,
				HeaderGroups:    spec.HeaderGroups,
				Rows:            spec.Rows,
				Style:           spec.Style,
				Bounds:          bounds,
				Font:            tablePreflightFont(content.PlaceholderID, layout, bodyFont),
			})...)
		}

		// Shape-grid embedded tables: bounds derived from the grid resolved in
		// the content zone generation lays it out in. Resolving it in the
		// default slide bounds measured a cell taller than the rendered one,
		// so validate passed tables generation then truncated
		// (go-slide-creator-fn2ka).
		if slide.ShapeGrid != nil {
			geom, _ := patternExpansionGeometry(slide, layouts, slideWidth, slideHeight, rhythm)
			if result := resolveGridForStructural(slide.ShapeGrid, geom.OverrideBounds, geom.Zone, slideWidth, slideHeight); result != nil {
				findings = append(findings, CollectGridTablePreflightResolved(slide.ShapeGrid, result, slidepath.ShapeGrid(si), 0)...)
			}
		}
	}

	return findings
}

// tablePreflightFont is the family generation measures a placeholder table in:
// the placeholder's own font unless it is a theme reference, else the body
// font of the layout's theme (slot_router.go), so the prediction wraps cells
// as the renderer does (go-slide-creator-jb5nd). "" measures in the engine
// default, as a deck with no theme does.
func tablePreflightFont(placeholderID string, layout *types.LayoutMetadata, bodyFont func(layoutID string) string) string {
	if layout == nil {
		return ""
	}
	if ph := slideinfer.FindPlaceholderByID(placeholderID, layout.Placeholders); ph != nil && ph.FontFamily != "" && !strings.HasPrefix(ph.FontFamily, "+") {
		return ph.FontFamily
	}
	if bodyFont != nil {
		return bodyFont(layout.ID)
	}
	return ""
}

func CollectGridTablePreflightResolved(grid *ShapeGridInput, result *shapegrid.ResolveResult, base string, depth int) []patterns.FitFinding {
	var findings []patterns.FitFinding
	for _, rc := range result.Cells {
		cell := gridCellAtResolved(grid, rc.RowIdx, rc.ColIdx)
		if cell == nil {
			continue
		}
		// The authored cell (a JSON pointer into the row), as generation
		// reports table_rows_truncated (go-slide-creator-epch2).
		path := authoredGridCellPath(base, grid, rc.RowIdx, rc.ColIdx)
		if rc.Kind == shapegrid.CellKindTable && cell.Table != nil {
			spec := cell.Table.ToTableSpec()
			findings = append(findings, generator.DetectTablePreflight(generator.TablePreflightInput{
				Path:            path + "/table",
				Headers:         spec.Headers,
				ColumnWidths:    spec.ColumnWidths,
				MinimumFontSize: spec.MinimumFontSize,
				HeaderGroups:    spec.HeaderGroups,
				Rows:            spec.Rows,
				Style:           spec.Style,
				Bounds: types.BoundingBox{
					X: rc.Bounds.X, Y: rc.Bounds.Y,
					Width: rc.Bounds.CX, Height: rc.Bounds.CY,
				},
			})...)
		}
		if rc.Kind == shapegrid.CellKindSubGrid && cell.Grid != nil && depth < maxGeomNestingDepth {
			bounds := pptx.RectEmu{X: rc.Bounds.X + subGridInsetEMU, Y: rc.Bounds.Y + subGridInsetEMU, CX: rc.Bounds.CX - 2*subGridInsetEMU, CY: rc.Bounds.CY - 2*subGridInsetEMU}
			if bounds.CX <= 0 || bounds.CY <= 0 {
				bounds = rc.Bounds
			}
			if sub := resolveGridForStructural(cell.Grid, &bounds, nil, 0, 0, result.SubGridPeers); sub != nil {
				findings = append(findings, CollectGridTablePreflightResolved(cell.Grid, sub, path+"/grid", depth+1)...)
			}
		}
	}
	return findings
}

// CollectTextAutofitPreflightFindings walks placeholder content (body /
// content placeholders) and emits text_trimmed / readability_trimmed
// predictions. Title placeholders are excluded — those have their own
// DetectTitleWraps detector.
func CollectTextAutofitPreflightFindings(input *PresentationInput, layouts []types.LayoutMetadata) []patterns.FitFinding {
	return CollectTextAutofitPreflightFindingsAt(input, layouts, 0, 0)
}

// CollectTextAutofitPreflightFindingsAt is CollectTextAutofitPreflightFindings
// for a slide of the given size: the body policy and the readable floor take
// the slide's frame scale (go-slide-creator-cm96b). 0 x 0 is the standard frame.
func CollectTextAutofitPreflightFindingsAt(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) []patterns.FitFinding {
	frame := shapegrid.FrameScaleFor(slideWidth, slideHeight, 0)
	var findings []patterns.FitFinding

	// A slide without an explicit layout_id still lands on a layout — the one
	// the selector picks — and its placeholder text is autofitted against THAT
	// geometry. Keying on layout_id alone meant the whole autofit prediction
	// (text_trimmed, readability_trimmed, TEXT_BELOW_READABLE_MIN) was silent
	// for every deck that lets the engine choose, which is most of them
	// (go-slide-creator-nlrg; go-slide-creator-t64e fixed the same gap for
	// measured titles).
	predicted := predictSlideLayouts(input, layouts)

	for si, slide := range input.Slides {
		layout := predicted[si]
		if layout == nil {
			continue
		}
		for ci, content := range slide.Content {
			ph := findPlaceholderByID(content.PlaceholderID, layout.Placeholders)
			if ph == nil || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
				continue
			}
			if ph.Type != types.PlaceholderBody && ph.Type != types.PlaceholderContent {
				continue
			}
			paragraphs := extractContentParagraphs(&content)
			if len(paragraphs) == 0 {
				continue
			}
			path := slidepath.ContentIndex(si, ci)
			fontSizeHPt := authoredOrTemplateFontSizeHPt(&content, ph.FontSize)
			findings = append(findings, generator.DetectTextAutofitPreflight(generator.TextAutofitPreflightInput{
				Path:           path,
				Paragraphs:     paragraphs,
				WidthEMU:       ph.Bounds.Width,
				HeightEMU:      ph.Bounds.Height,
				FontSizeHPt:    fontSizeHPt,
				FontName:       ph.FontFamily,
				NormalizeBody:  contentUsesBodyTypography(&content, ph),
				NoAutofit:      ph.NoAutofit,
				InsetsEMU:      ph.InsetsEMU,
				GrowsWithText:  ph.GrowsWithText,
				LeftMarginPt:   ph.BodyMarginLPt,
				LineSpacingPct: ph.LineSpacingPct,
				TypeScale:      input.TypeScale,
				Frame:          frame,
				// The readability policy the render-time autofit tags this text
				// with, so validate reports TEXT_BELOW_READABLE_MIN wherever
				// generate would (go-slide-creator-nlrg).
				ViewingMode: tokens.ParseViewingMode(input.ViewingMode),
				TextRole:    tokens.TextRoleBody,
				// The per-paragraph space-before the master declares. The
				// renderer budgets it whenever the shape carries no explicit
				// size, so without it the prediction under-counts the height a
				// dense list needs (go-slide-creator-nlrg).
				ExtraSpacingPt: generator.InheritedParagraphSpacingPt(ph.SpcBefPt),
			})...)
		}
	}

	return SourcePreservingPreflightParagraphRepairs(findings, input)
}

// CollectContrastPreflightFindingsAt is collectContrastPreflightFindings on a
// slide of the given size (0 = the 16:9 default). The size matters: each grid
// is resolved in the geometry generation renders it in, because resolution
// decides the text sizes the contrast pass reads. theme.BodyFont is the template's
// body font, which a native diagram in a grid cell fits its text with.
func CollectContrastPreflightFindingsAt(input *PresentationInput, layouts []types.LayoutMetadata, theme *types.ThemeInfo, slideWidth, slideHeight int64) []patterns.FitFinding {
	if theme == nil || input == nil {
		return nil
	}
	// A slide on a layout of a second master is judged against that master's
	// theme: its colours, colour map and fonts, not the template's
	// (go-slide-creator-m6wue). The common deck has one theme and one pass;
	// otherwise one pass per distinct theme, each keeping the findings of its
	// own slides.
	themes, distinct := SlideLayoutThemes(input, layouts, theme)
	if len(distinct) == 0 {
		distinct = append(distinct, theme)
	}
	if len(distinct) == 1 {
		return collectContrastPreflightFindingsForTheme(input, layouts, distinct[0], slideWidth, slideHeight)
	}
	var findings []patterns.FitFinding
	for _, th := range distinct {
		for _, f := range collectContrastPreflightFindingsForTheme(input, layouts, th, slideWidth, slideHeight) {
			si := slidepath.SlideIndex(f.Path)
			if (si >= 0 && si < len(themes) && themes[si] == th) || (si < 0 && th == distinct[0]) {
				findings = append(findings, f)
			}
		}
	}
	return findings
}

func collectContrastPreflightFindingsForTheme(input *PresentationInput, layouts []types.LayoutMetadata, theme *types.ThemeInfo, slideWidth, slideHeight int64) []patterns.FitFinding {
	themeColors := theme.Colors
	if len(themeColors) == 0 {
		return nil
	}

	pairs := PlaceholderContrastPairs(input, layouts, themeColors)
	predictedLayouts := predictSlideLayouts(input, layouts)
	rhythm := resolvedValidRhythmGrid(input, layouts, slideWidth, slideHeight)
	findings := generator.DetectContrastPreflight(pairs, themeColors)
	findings = append(findings, collectChromeContrastFindings(input, layouts, predictedLayouts, themeColors)...)
	sectionIndices := slideSectionIndices(input.Slides, layouts)
	for si, slide := range input.Slides {
		if slide.ShapeGrid == nil || (slide.ContrastCheck != nil && !*slide.ContrastCheck) {
			continue
		}
		inheritedBackground := ""
		inheritedUnknown := false
		if predictedLayouts[si] != nil {
			inheritedUnknown = predictedLayouts[si].BackgroundUnknown
			inheritedBackground = predictedLayouts[si].BackgroundHex
			if predictedLayouts[si].BackgroundRef != "" {
				inheritedBackground = template.ResolveBackgroundRefHexWithMods(
					predictedLayouts[si].BackgroundRef, predictedLayouts[si].BackgroundMods, themeColors)
			}
		}
		gridBackground := generator.EffectiveGridBackgroundHexKnown(BackgroundSpecFor(&slide), inheritedBackground, inheritedUnknown, themeColors)
		source := contrastGridSource(slide)
		geom, contentBounds := patternExpansionGeometry(slide, layouts, slideWidth, slideHeight, rhythm)
		grid, sources := PredictedSlideGridShapes(slide.ShapeGrid, si, NestedExpansionGeometry{
			Geom: geom, ContentBounds: contentBounds, SlideWidth: slideWidth, SlideHeight: slideHeight,
			Theme: theme, Strategy: patterns.AccentStrategy(input.AccentStrategy), SlideIdx: si, SectionIdx: sectionIndices[si],
		})
		if grid == nil {
			continue
		}
		swaps := generator.PredictCompiledGridContrast(grid.Shapes, themeColors, si, gridBackground)
		// The pass names a shape by its index in the list; sources is that
		// index's authored element. Generation attributes its swaps with the
		// same call, so both name the same element.
		generator.AttributeGridSwaps(swaps, sources, si)
		for _, swap := range swaps {
			authoredColor := ""
			if swap.Authored != nil {
				for _, tc := range extractShapeTextColors(swap.Authored.Text) {
					resolved, ok := ThemeHexMapped(tc.Color, themeColors, theme.ColorMap)
					if ok && strings.EqualFold(resolved.Hex(), swap.OriginalColor) {
						authoredColor = tc.Color
						break
					}
				}
			}
			findings = append(findings, generator.CompiledGridSwapFinding(swap, swap.AuthoredPath(), authoredColor, source, themeColors))
		}
	}

	return findings
}

// UnresolvedPlaceholderContrastFindings keeps unrepairable fill failures
// visible in generate responses even when the optional full fit report is off.
func UnresolvedPlaceholderContrastFindings(input *PresentationInput, layouts []types.LayoutMetadata, themeColors []types.ThemeColor) []patterns.FitFinding {
	var out []patterns.FitFinding
	for _, finding := range generator.DetectContrastPreflight(PlaceholderContrastPairs(input, layouts, themeColors), themeColors) {
		if finding.Code == patterns.ErrCodeContrastUnresolved {
			out = append(out, finding)
		}
	}
	return out
}

func collectChromeContrastFindings(input *PresentationInput, layouts []types.LayoutMetadata, predictedLayouts []*types.LayoutMetadata, themeColors []types.ThemeColor) []patterns.FitFinding {
	if footer := footerConfigForInput(input, len(input.Slides)); footer != nil && footer.Enabled {
		specs := make([]generator.SlideSpec, len(input.Slides))
		var findings []patterns.FitFinding
		for si, layout := range predictedLayouts {
			if layout != nil {
				specs[si].LayoutID = layout.ID
			}
		}
		if input.Chrome != nil {
			applyChromeSkip(specs, input.Chrome, layouts)
		}
		// One verdict per layout: it reads the template file.
		type layoutVerdict struct {
			swap *generator.ContrastSwap
			ok   bool
		}
		verdicts := map[string]layoutVerdict{}
		for si, layout := range predictedLayouts {
			if layout == nil || specs[si].SkipFooter {
				continue
			}
			v, seen := verdicts[layout.ID]
			if !seen {
				v.swap, v.ok = generator.PredictLayoutChromeContrast(layout, themeColors)
				verdicts[layout.ID] = v
			}
			var swap *generator.ContrastSwap
			if v.ok {
				// Decided against the band behind the footer slot, as generation does.
				if v.swap != nil {
					s := *v.swap
					s.SlideIndex, s.Path = si, slidepath.SlideField(si, "chrome")
					swap = &s
				}
			} else if layout.ChromeBackgroundRef != "" {
				bg := template.ResolveBackgroundRefHexWithMods(layout.ChromeBackgroundRef, layout.ChromeBackgroundMods, themeColors)
				fg := template.ResolveBackgroundRefHex(layout.ChromeTextRef, themeColors)
				swap = generator.PredictChromeContrast(bg, fg, themeColors, si)
			}
			if swap != nil {
				findings = append(findings, generator.CompiledGridSwapFinding(*swap, swap.Path, "", "chrome", themeColors))
			}
		}
		return findings
	}
	return nil
}

// PredictedSlideGridShapes is predictedGridShapes for a slide's own grid as
// generation prepares it: patterns nested in its cells are expanded first, on
// a copy, in the content rectangle and expansion context generation uses
// (convertSinglePresentationSlide → expandNestedCellPatternsInBounds), and
// only then resolved. Resolving the unexpanded grid predicted a nested
// pattern cell from a different shape list than the one the contrast pass
// runs on (go-slide-creator-x54jd). The second result is the authored element
// behind each shape, with a nested pattern's shapes pointed at the pattern.
//
// nil means generation refuses the grid (or its nested pattern); there is no
// repair to predict.
func PredictedSlideGridShapes(grid *ShapeGridInput, slideIdx int, g NestedExpansionGeometry) (*ShapeGridResult, []gridShapeSource) {
	expanded, nested, err := expandNestedPatternsForReadability(grid, slidepath.ShapeGrid(slideIdx), g)
	if err != nil {
		return nil, nil
	}
	var themeColors []types.ThemeColor
	bodyFont := ""
	if g.Theme != nil {
		themeColors, bodyFont = g.Theme.Colors, g.Theme.BodyFont
	}
	result := predictedGridShapes(expanded, slideIdx, g.Geom.OverrideBounds, g.Geom.Zone, g.SlideWidth, g.SlideHeight, themeColors, bodyFont)
	if result == nil {
		return nil, nil
	}
	return result, nested.ShapeSources(result.ShapeSources)
}

// predictedGridShapes is the shape list generation writes for a slide's grid,
// with the authored element behind each shape. It is not a second
// implementation: it calls resolveShapeGrid, the function generation calls,
// in the geometry the slide renders in (overrideBounds / zone), so connectors,
// accent bars, tables, grouped cells, native diagrams and nested grids are in
// the list at the index the contrast pass will see them at. Only the media is
// left out (ShapesOnly): a diagram cell is not rendered to an image and icons
// are not resolved, neither of which is a shape.
//
// The list has to be the whole one because the pass is not per shape: sibling
// cells sharing a text colour are decided together, and a colour replaced on
// one fill is carried to every other shape showing it on that fill. A list
// of the text cells alone agrees with generation only while nothing else on
// the slide takes part (go-slide-creator-2ciwz).
//
// nil means generation refuses the grid; there is no repair to predict.
func predictedGridShapes(grid *ShapeGridInput, slideIdx int, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64, themeColors []types.ThemeColor, bodyFont string) *ShapeGridResult {
	return hooks.PredictGridShapes(grid, slideIdx, overrideBounds, zone, slideWidth, slideHeight, themeColors, bodyFont)
}

func contrastGridSource(slide SlideInput) string {
	// These cells were expanded for measurement; repair_slide receives the
	// authored pattern/compose, not an editable shape_grid.
	if slide.Pattern != nil || slide.Compose != nil {
		return "derived_shape_grid"
	}
	return "shape_grid"
}

// PlaceholderContrastPairs pairs the text colour each populated placeholder
// inherits with the background the renderer checks, authored or inherited.
//
// This is the half the shape_grid walk cannot see: the JSON names no text
// colour for template placeholders. AuthorBackground preserves the renderer's
// snap-to-palette vs template-background hue-preserving replacement choice.
func PlaceholderContrastPairs(input *PresentationInput, layouts []types.LayoutMetadata, themeColors []types.ThemeColor) []generator.ContrastPreflightPair {
	if input == nil || len(layouts) == 0 {
		return nil
	}
	predicted := predictSlideLayouts(input, layouts)
	sectionNumbers := contrastSectionNumbers(input, layouts)

	var pairs []generator.ContrastPreflightPair
	for si := range input.Slides {
		slide := &input.Slides[si]
		// A slide that opts out of contrast checking gets no swap at generate
		// time, so predicting one here would be a finding about nothing.
		if slide.ContrastCheck != nil && !*slide.ContrastCheck {
			continue
		}
		layout := predicted[si]
		if layout == nil {
			continue
		}
		bgHex, authorBackground := effectivePlaceholderBackground(slide, layout, themeColors)
		source := "template_background"
		if authorBackground {
			source = "slide_background"
		}
		contents := injectSectionNumber(slide.Content, layout, sectionNumbers[si])
		imageFrames := authoredNativeImageFrames(slide, layout)
		slideType := inferSlideType(*slide, layouts...)
		for ci := range contents {
			content := &contents[ci]
			ph := FindContrastPlaceholderByID(content.PlaceholderID, layout)
			if ph == nil {
				continue
			}
			if generator.NativeImageOverlapsText(*ph, imageFrames) {
				continue // Unknown image pixels are not the canvas behind them.
			}
			if len(extractContentParagraphs(content)) == 0 {
				continue
			}
			pairBackground, gradient, pairSource, pairAuthorBackground, unresolved := placeholderPairBackground(ph, bgHex, source, authorBackground, themeColors)
			if pairBackground == "" && !ph.FillGradient && !unresolved {
				continue
			}
			var skip bool
			pairBackground, pairSource, pairAuthorBackground, skip = placeholderBandBackground(layout, ph, themeColors, bgHex, pairBackground, pairSource, pairAuthorBackground, gradient != nil || ph.FillGradient || unresolved)
			if skip {
				continue
			}
			path := slidepath.ContentIndex(si, ci)
			if ci >= len(slide.Content) {
				path = slidepath.Content(si, ph.ID)
			}
			pairs = append(pairs, placeholderLevelPairs(ph, contentListLevels(content, si, slideType, ph.BulletBaseLevel), contrastPairSurface{
				path: path, background: pairBackground, backgrounds: gradient, unresolved: unresolved,
				source: pairSource, authorBackground: pairAuthorBackground,
			})...)
		}
	}
	return pairs
}

// contrastPairSurface is the surface a placeholder's text pairs are judged on.
type contrastPairSurface struct {
	path             string
	background       string
	backgrounds      []string
	unresolved       bool
	source           string
	authorBackground bool
}

// placeholderLevelPairs is one pair per list level the content's paragraphs
// sit on, each at that level's own colour and size — the render-time passes
// check exactly those (go-slide-creator-50xzk). Levels that would be judged
// the same way are one prediction, not several.
func placeholderLevelPairs(ph *types.PlaceholderInfo, levels []int, on contrastPairSurface) []generator.ContrastPreflightPair {
	var pairs []generator.ContrastPreflightPair
	emitted := map[string]bool{}
	for _, text := range placeholderLevelTexts(ph, levels) {
		textPt := float64(text.FontSize) / 100.0
		key := fmt.Sprintf("%s|%+v|%g|%t", text.Color, text.ColorMods, generator.ContrastThreshold(textPt, text.Bold), text.FromMaster)
		if emitted[key] {
			continue
		}
		emitted[key] = true
		pairs = append(pairs, generator.ContrastPreflightPair{
			Path:                 on.path,
			Foreground:           text.Color,
			ForegroundMods:       text.ColorMods,
			Background:           on.background,
			Backgrounds:          on.backgrounds,
			Gradient:             ph.FillGradient,
			UnresolvedBackground: on.unresolved,
			Source:               on.source,
			TextPt:               textPt,
			Bold:                 text.Bold,
			AuthorBackground:     on.authorBackground,
			Inherited:            text.FromMaster,
		})
	}
	return pairs
}

// placeholderBandBackground refines a placeholder's pair background with the
// band the layout draws beneath a placeholder that has no fill of its own (a
// rail, a title band): generation judges its text against that band, never the
// slide background (go-slide-creator-dkqrg), so the prediction does too. A
// picture or gradient band is left alone by both (skip). ownSurface is true
// when the placeholder's own fill already decided the pair.
func placeholderBandBackground(layout *types.LayoutMetadata, ph *types.PlaceholderInfo, themeColors []types.ThemeColor, canvas, background, source string, authorBackground, ownSurface bool) (string, string, bool, bool) {
	if source == "placeholder_fill" || ownSurface {
		return background, source, authorBackground, false
	}
	band, ok := generator.PredictBandUnderPlaceholder(layout, ph, themeColors, canvas)
	if !ok || band == "" {
		return background, source, authorBackground, false
	}
	if band == generator.BandPicture {
		return background, source, authorBackground, true
	}
	return band, "placeholder_fill", false, false
}

// contentListLevels returns the list levels (0-based a:pPr lvl) the paragraphs
// of one content item are written at. It converts the item the way generation
// does and asks the generator's own population code, so an indented sub-bullet,
// or a bullet on a master whose first level carries no marker, is placed on the
// level it will render at. Content that cannot be converted is read as plain
// first-level text, which is what the preflight assumed before it knew levels.
func contentListLevels(content *ContentInput, slideIndex int, slideType types.SlideType, bulletBaseLevel int) []int {
	items, err := hooks.ConvertPresentationContent([]ContentInput{*content}, slideIndex+1, slideType)
	if err != nil || len(items) != 1 {
		return []int{0}
	}
	if levels := generator.ContentListLevels(items[0], bulletBaseLevel); len(levels) > 0 {
		return levels
	}
	return []int{0}
}

// placeholderLevelTexts returns the text colour a placeholder renders at on
// each of the given list levels, leaving out a level neither the layout nor
// the master colours.
//
// Level 0 is the placeholder's own FontColor / InheritedFontColor. A layout
// that leaves its placeholder colour to the master's txStyles states no
// FontColor, which the preflight must still check — generate swaps the colour,
// so validate has to say so (go-slide-creator-j4364).
// InheritedFontColor is what the placeholder actually renders at, resolved
// through the layout's clrMapOvr the same way the render-time pass resolves
// it. Bold is unknown from placeholder metadata at that level; false is the
// conservative reading, matching the unknown-size rule.
func placeholderLevelTexts(ph *types.PlaceholderInfo, levels []int) []types.PlaceholderLevelText {
	out := make([]types.PlaceholderLevelText, 0, len(levels))
	for _, level := range levels {
		if level == 0 {
			text := types.PlaceholderLevelText{Color: ph.InheritedFontColor, ColorMods: ph.InheritedFontColorMods, FontSize: ph.FontSize,
				FromMaster: ph.InheritedFontColorFromMaster}
			if text.Color == "" {
				text.Color, text.ColorMods = ph.FontColor, ph.FontColorMods
			}
			if text.Color != "" {
				out = append(out, text)
			}
			continue
		}
		for _, text := range ph.LevelText {
			if text.Level == level {
				out = append(out, text)
			}
		}
	}
	return out
}

func placeholderPairBackground(ph *types.PlaceholderInfo, canvas, source string, authorBackground bool, themeColors []types.ThemeColor) (string, []string, string, bool, bool) {
	colors := resolvedPlaceholderFillColors(ph, themeColors, canvas)
	if len(colors) > 0 {
		return colors[0], colors, "placeholder_fill", false, false
	}
	if ph.FillGradient {
		return canvas, nil, "placeholder_fill", false, false
	}
	if ph.FillSolid {
		return canvas, nil, "placeholder_fill", false, true
	}
	return canvas, nil, source, authorBackground, false
}

func contrastSectionNumbers(input *PresentationInput, layouts []types.LayoutMetadata) []string {
	numbers, _ := deckSectionNumbers(input.Slides, layouts)
	return numbers
}

func resolvedPlaceholderFillColors(ph *types.PlaceholderInfo, themeColors []types.ThemeColor, canvas string) []string {
	if ph == nil || len(ph.FillStops) == 0 {
		return nil
	}
	colors := make([]string, 0, len(ph.FillStops))
	for _, stop := range ph.FillStops {
		// A translucent gradient stop composites over the slide beneath it;
		// resolving it over theme lt1 would make a confident but false verdict.
		if ph.FillGradient && stop.Mods.HasAlpha && stop.Mods.Alpha < 100000 {
			return nil
		}
		color := template.ResolveBackgroundRefHexOverCanvas(stop.Ref, stop.Mods, themeColors, canvas)
		if color == "" {
			return nil
		}
		colors = append(colors, color)
	}
	return colors
}

func effectivePlaceholderBackground(slide *SlideInput, layout *types.LayoutMetadata, themeColors []types.ThemeColor) (string, bool) {
	if bg := generator.EffectiveSlideBackgroundHex(BackgroundSpecFor(slide), themeColors); bg != "" {
		return bg, true
	}
	if slide.Background != nil && slide.Background.Image != "" {
		return "", false // Photo without an opaque scrim has no solid canvas.
	}
	if layout.BackgroundRef != "" {
		return template.ResolveBackgroundRefHexWithMods(layout.BackgroundRef, layout.BackgroundMods, themeColors), false
	}
	return layout.BackgroundHex, false
}

// BackgroundSpecFor converts a slide's authored background into the renderer's
// own background type, so the preflight resolves the effective colour through
// exactly the code generate uses.
func BackgroundSpecFor(slide *SlideInput) *generator.BackgroundImage {
	bg := slide.Background
	if bg == nil || (bg.Image == "" && bg.Color == "") {
		return nil
	}
	spec := &generator.BackgroundImage{Path: bg.Image, Fit: bg.Fit, Color: bg.Color}
	if bg.Overlay != nil {
		spec.Overlay = &generator.BackgroundOverlay{Color: bg.Overlay.Color, Alpha: bg.Overlay.Alpha}
	}
	return spec
}

// extractShapeTextColors extracts all authored text colors from a shape text
// RawMessage. A single object-form text contributes one color (if set); a
// paragraphs-array form contributes one color per paragraph that sets one.
// String-form text contributes nothing (no authored color).
func extractShapeTextColors(raw json.RawMessage) []shapeTextColor {
	if len(raw) == 0 {
		return nil
	}
	// String form has no color.
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return nil
	}
	// Object / paragraphs-array form.
	var obj struct {
		Color      string `json:"color"`
		Paragraphs []struct {
			Color string `json:"color"`
		} `json:"paragraphs"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil
	}
	var colors []shapeTextColor
	// ResolveTextInput ignores the outer color whenever paragraph-form text is
	// present. Predicting contrast for it would warn about a run never drawn.
	if len(obj.Paragraphs) == 0 && obj.Color != "" {
		colors = append(colors, shapeTextColor{Color: obj.Color})
	}
	for _, p := range obj.Paragraphs {
		if p.Color == "" {
			continue
		}
		colors = append(colors, shapeTextColor{Color: p.Color})
	}
	return colors
}

// shapeTextColor records the authored spelling of a rendered text color so a
// prediction can offer a repair against the correct JSON field.
type shapeTextColor struct {
	Color string
}

func ExpandComposeForPreflightWithTheme(input *PresentationInput, slideWidth, slideHeight int64, theme *types.ThemeInfo, layoutSets ...types.LayoutMetadata) (*PresentationInput, []patterns.FitFinding) {
	if input == nil {
		return nil, nil
	}
	needsExpansion := false
	for i := range input.Slides {
		s := &input.Slides[i]
		if s.Compose != nil && s.ShapeGrid == nil {
			needsExpansion = true
			break
		}
	}
	if !needsExpansion {
		return input, nil
	}

	expanded := *input
	expanded.Slides = make([]SlideInput, len(input.Slides))
	copy(expanded.Slides, input.Slides)
	rhythm := resolvedValidRhythmGrid(input, layoutSets, slideWidth, slideHeight)
	sectionIndices := slideSectionIndices(input.Slides, layoutSets)
	var findings []patterns.FitFinding

	for i := range expanded.Slides {
		s := &expanded.Slides[i]
		if s.Compose == nil || s.ShapeGrid != nil {
			continue
		}
		var bounds patterns.LayoutBounds
		var zone *shapegrid.ContentZone
		if len(layoutSets) > 0 {
			geom, b := patternExpansionGeometry(*s, layoutSets, slideWidth, slideHeight, rhythm)
			bounds = patterns.LayoutBounds{X: b.X, Y: b.Y, Width: b.CX, Height: b.CY}
			zone = geom.Zone
		}
		ctx := SlideExpandContext(ThemeForSlideLayout(theme, input, layoutSets, s.LayoutID), nil, zone, bounds, slideWidth, slideHeight, patterns.AccentStrategy(input.AccentStrategy), i, sectionIndices[i])
		eg, warnings, err := hooks.ExpandCompose(s.Compose, ctx, patterns.Default())
		if err != nil {
			continue
		}
		for _, warning := range warnings {
			if f := hooks.ComposeWarningAsFinding(i, warning); f != nil {
				findings = append(findings, *f)
			}
		}
		s.ShapeGrid = eg
	}
	return &expanded, findings
}

// DedupFitFindings lists each finding once: findings that share code, action
// and message at the same path, or at a path and one of its ancestors, are one
// finding (patterns.DedupeFindings). The first occurrence keeps its place.
// Same-code findings on unrelated paths are kept, since they describe
// different cells. This guards against double-emission when pre-compose
// detectors and the post-compose structural pass both surface a finding for
// the same diagram cell, and when the preflight reports a diagram note at its
// field and the render reports it again at the content item.
func DedupFitFindings(in []patterns.FitFinding) []patterns.FitFinding {
	return patterns.DedupeFindings(in)
}

// UnresolvedPlaceholderContrastFindingsForTheme is
// UnresolvedPlaceholderContrastFindings with each slide's placeholders judged
// against the colours of its own layout's theme (go-slide-creator-m6wue).
func UnresolvedPlaceholderContrastFindingsForTheme(input *PresentationInput, layouts []types.LayoutMetadata, theme *types.ThemeInfo) []patterns.FitFinding {
	if theme == nil {
		return UnresolvedPlaceholderContrastFindings(input, layouts, nil)
	}
	themes, distinct := SlideLayoutThemes(input, layouts, theme)
	if len(distinct) == 0 {
		distinct = append(distinct, theme)
	}
	if len(distinct) == 1 {
		return UnresolvedPlaceholderContrastFindings(input, layouts, distinct[0].Colors)
	}
	var out []patterns.FitFinding
	for _, th := range distinct {
		for _, f := range UnresolvedPlaceholderContrastFindings(input, layouts, th.Colors) {
			if si := slidepath.SlideIndex(f.Path); si >= 0 && si < len(themes) && themes[si] == th {
				out = append(out, f)
			}
		}
	}
	return out
}

// ContrastSwapsToFindingsForTheme is ContrastSwapsToFindings with the colours
// and colour map taken from the theme of each swap's own slide layout
// (go-slide-creator-m6wue).
func ContrastSwapsToFindingsForTheme(swaps []generator.ContrastSwap, input *PresentationInput, layouts []types.LayoutMetadata, theme *types.ThemeInfo) []patterns.FitFinding {
	themes, _ := SlideLayoutThemes(input, layouts, theme)
	return contrastSwapsToFindingsFor(swaps, input, func(si int) ([]types.ThemeColor, map[string]string) {
		th := theme
		if si >= 0 && si < len(themes) {
			th = themes[si]
		}
		if th == nil {
			return nil, nil
		}
		return th.Colors, th.ColorMap
	})
}

// dropEmptinessEchoesOfContinuation removes SLIDE_UNDERUSED and
// VERTICAL_IMBALANCE from a slide that already carries
// CONTINUATION_UNDERFILLED: the short last page of a continued table is one
// cause, and one finding names it (go-slide-creator-d3o31).
func dropEmptinessEchoesOfContinuation(in []patterns.FitFinding) []patterns.FitFinding {
	underfilled := map[int]bool{}
	for _, f := range in {
		if f.Code == patterns.ErrCodeContinuationUnderfilled {
			underfilled[slidepath.SlideIndex(f.Path)] = true
		}
	}
	if len(underfilled) == 0 {
		return in
	}
	out := in[:0:0]
	for _, f := range in {
		if (f.Code == patterns.ErrCodeSlideUnderused || f.Code == patterns.ErrCodeVerticalImbalance) && underfilled[slidepath.SlideIndex(f.Path)] {
			continue
		}
		out = append(out, f)
	}
	return out
}
