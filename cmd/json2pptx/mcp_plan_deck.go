package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/deckplan"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// --- Tool definition ---

func mcpPlanDeckTool() mcp.Tool {
	return mcp.NewTool("plan_deck",
		mcp.WithDescription(withDeploymentPlanDeck(`Plan a deck from a brief — an ordered slide outline with narrative roles (opening, evidence, comparison, close), a canonical layout per slide (opening "title" and closing "closing" with no pattern; content slides "blank-title" plus a pattern) and content seeds. Rhythm: no 3 consecutive slides with the same pattern; emphasis (stat-hero, pull-quote) only for the brief's own headline number or quote.

format:"deckspec" (recommended) returns deck_spec — a DeckSpec draft whose kinds follow the brief — plus slots[] (path, guidance, facts), unplaced_facts[], constraints[] ("8 slides", "on midnight-blue") and budget / budget_note. A sentence that names a slide in the kind catalogue's own words is drafted as that kind, in brief order, with its facts in the kind's fields (bridge, matrix_2x2, image_case, architecture, team, decision / option_matrix, roadmap, process, table, comparison, kpi_snapshot, chart_insight, regions); the narrative defaults are drafted from what is left, and "Ask:" / next steps is the one closer. The cover carries the deck name the brief gives, else __FILL__ — never a cut fragment; no dividers under 12 slides unless asked. Fill the rest from list_slide_kinds, then validate_deck_spec → render_deck_spec.

The plan's slides[] are advisory records, NOT SlideInput objects. For a raw deck, copy each slides[i].skeleton into presentation.slides[], replace its __FILL__ tokens and validate before generating.`)),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaPlanDeck)),
		mcp.WithString("brief",
			mcp.Required(),
			mcp.Description("Deck purpose and content in plain language (e.g., 'Pitch our Series B for an AI infra company')."),
		),
		mcp.WithNumber("slide_budget",
			mcp.Description("Target slide count (3–30). Default: the count the brief states, else 10."),
		),
		mcp.WithString("audience",
			mcp.Description("Target audience (e.g., 'board of directors', 'investors'); influences pattern selection."),
		),
		mcp.WithArray("must_include",
			mcp.Description("Pattern names that must appear in the plan (e.g., [\"bmc-canvas\", \"kpi-3up\"]). A DeckSpec plan reports an error if its draft does not compile to every requested pattern."),
		),
		mcp.WithString("format",
			mcp.Description("\"raw\" (default): pattern outline with raw SlideInput skeletons. \"deckspec\": a DeckSpec draft for validate_deck_spec / render_deck_spec: the slides the brief names, by kind and in brief order, then narrative slots drafted from the rest."),
			mcp.Enum("raw", deckplan.FormatDeckSpec),
		),
		mcp.WithString("template",
			mcp.Description("Template name. Raw slides and DeckSpec slots carry template_support {status, reasons[], required_layout}. Raw planning replaces patterns the template cannot host. DeckSpec slots with unresolved visuals report unknown."),
		),
		mcp.WithString("template_path", mcp.Description("Private template path. Supplies the same planning support checks as template.")),
		mcp.WithString("base_dir", mcp.Description("Root for template_path.")),
	)
}

// --- Handler ---

func (mc *mcpConfig) handlePlanDeck(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	brief, err := request.RequireString("brief")
	if err != nil || strings.TrimSpace(brief) == "" {
		return argRequired(request, "plan_deck", "brief", "string", "Pitch our Q3 product launch to the executive team", nil), nil
	}

	// Without slide_budget the plan takes the slide count the brief states
	// ("8 slides"), else the default of 10.
	slideBudget, budgetExplicit, badBudget := planDeckSlideBudget(request)
	if badBudget != nil {
		return badBudget, nil
	}

	audience, _ := request.GetArguments()["audience"].(string)

	var mustInclude []string
	if bad := decodeOptionalArg(request, "plan_deck", "must_include", &mustInclude, "array of pattern names", []string{"kpi-3up"}); bad != nil {
		return bad, nil
	}

	format, badFormat := planDeckFormat(request)
	if badFormat != nil {
		return badFormat, nil
	}

	// Validate must_include patterns exist.
	reg := patterns.Default()
	for _, name := range mustInclude {
		if _, ok := reg.Get(name); !ok {
			return argInvalidValue("plan_deck", "INVALID_PARAMETER", "must_include", fmt.Sprintf("must_include pattern %q not found; use list_patterns to see available patterns", name), "array", []any{"kpi-3up"}, nextCallListPatterns()), nil
		}
	}

	// Optional template context — when supplied, the plan becomes template-aware:
	// the DeckSpec slots and raw slides receive template_support. The raw
	// planner can also substitute supported patterns in its outline.
	analysis, cleanup, errResult := mc.resolveTemplateAnalysis(request, "plan_deck")
	if errResult != nil {
		return errResult, nil
	}
	if cleanup != nil {
		defer cleanup()
	}
	var tc *generator.TemplateSupportContext
	templateName := ""
	if analysis != nil {
		tc = generator.NewTemplateSupportContext(analysis, reg)
		if t, ok := request.GetArguments()["template"].(string); ok {
			templateName = t
		}
	}

	if format == deckplan.FormatDeckSpec {
		specPlan := deckplan.BuildDeckSpecPlan(deckplan.Params{
			Brief:          brief,
			SlideBudget:    slideBudget,
			BudgetExplicit: budgetExplicit,
			Audience:       audience,
			TemplateName:   templateName,
		})
		if failure := checkDeckSpecPlan(request, specPlan, tc, reg, mustInclude); failure != nil {
			return failure, nil
		}
		var kinds []plannedSlideName
		for _, sl := range specPlan.Slots {
			kinds = append(kinds, plannedSlideName{sl.SlideIndex, sl.Kind})
		}
		specPlan.Stencils = planStencilHints(templateName, mc.templatesDir, brief, kinds)
		return planDeckSpecResult(ctx, specPlan), nil
	}

	result := deckplan.BuildDeckPlan(reg, deckplan.Params{
		Brief:          brief,
		SlideBudget:    slideBudget,
		BudgetExplicit: budgetExplicit,
		Audience:       audience,
		MustInclude:    mustInclude,
		TemplateCtx:    tc,
		TemplateName:   templateName,
	}, planPredictor{reg: reg})
	var planned []plannedSlideName
	for _, sl := range result.Slides {
		planned = append(planned, plannedSlideName{sl.SlideIndex, sl.RecommendedPattern})
	}
	result.Stencils = planStencilHints(templateName, mc.templatesDir, brief, planned)

	if err := api.ComputeResponseFingerprint(result); err != nil {
		return mcpErrorWithNext("INTERNAL", fmt.Sprintf("failed to compute response fingerprint: %v", err), nextCallRetry("plan_deck", "brief")), nil
	}

	mcpResult, err := api.MCPSuccessResult(ctx, result)
	if err != nil {
		return mcpErrorWithNext("INTERNAL", fmt.Sprintf("failed to marshal response: %v", err), nextCallRetry("plan_deck", "brief")), nil
	}
	return mcpResult, nil
}

// checkDeckSpecPlan applies pattern requirements and template annotations to
// the same DeckSpec draft the caller will author.
func checkDeckSpecPlan(request mcp.CallToolRequest, plan *deckplan.DeckSpecPlan, tc *generator.TemplateSupportContext, reg *patterns.Registry, mustInclude []string) *mcp.CallToolResult {
	if tc == nil && len(mustInclude) == 0 {
		return nil
	}
	draftJSON, err := json.Marshal(plan.DeckSpec)
	if err != nil {
		return mcpErrorWithNext("INTERNAL", fmt.Sprintf("failed to encode DeckSpec draft: %v", err), nextCallRetry("plan_deck", "brief"))
	}
	spec, _ := semantic.ParseJSON(draftJSON)
	if len(mustInclude) > 0 {
		if missing := missingMandatoryPatterns(spec, tc, reg, mustInclude); len(missing) > 0 {
			next := nextCallRetryWith("plan_deck", "format", "raw", request.GetArguments())
			return mcpStructuredError(diagnostics.CodeUnsupported, "must_include",
				fmt.Sprintf("The DeckSpec draft could not honor must_include for %s within the %d-slide budget. Use format raw to plan by pattern, or refine the brief with enough content to draft the corresponding DeckSpec kinds.",
					strings.Join(missing, ", "), plan.SlideBudget), nil, next)
		}
	}
	if tc != nil {
		annotateDeckSpecSlots(plan.Slots, spec, tc)
	}
	return nil
}

// missingMandatoryPatterns checks the compiled draft so an incomplete payload
// or a compiler fallback cannot be mistaken for a requested pattern.
func missingMandatoryPatterns(spec *semantic.DeckSpec, tc *generator.TemplateSupportContext, reg *patterns.Registry, requested []string) []string {
	placed := make(map[string]bool)
	if spec != nil {
		input, _, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessOff})
		if err == nil {
			for _, slide := range input.Slides {
				if slide.Pattern != nil {
					name := slide.Pattern.Name
					placed[name] = tc == nil || tc.Support(patterns.VisualCategoryPattern, name, nil).Status != patterns.TemplateSupportUnsupported
				}
			}
		}
	}
	var missing []string
	for _, name := range requested {
		pattern, ok := reg.Get(name)
		if (!ok || !placed[pattern.Name()]) && !slices.Contains(missing, name) {
			missing = append(missing, name)
		}
	}
	return missing
}

// annotateDeckSpecSlots checks each authored slide independently so a missing
// field on one slot does not obscure template support for the others.
func annotateDeckSpecSlots(slots []deckplan.DeckSpecSlot, spec *semantic.DeckSpec, tc *generator.TemplateSupportContext) {
	sources := make(map[string]semantic.SlideSpec)
	for _, source := range semantic.ExpandedSlideSources(spec) {
		sources[source.SourcePath] = source.Slide
	}
	for i := range slots {
		slot := &slots[i]
		slot.TemplateSupport = &patterns.TemplateSupport{
			Status: "unknown", Reasons: []string{"Fill the draft's fields to resolve the slide's composition and template requirements."},
		}
		slide, ok := sources[slot.Path]
		if !ok {
			continue
		}
		input, _, err := semantic.Compile(&semantic.DeckSpec{Meta: spec.Meta, Slides: []semantic.SlideSpec{slide}}, semantic.CompileOptions{Strict: semantic.StrictnessOff})
		if err != nil || len(input.Slides) != 1 {
			continue
		}
		if support := compiledSlotTemplateSupport(tc, input.Slides[0]); support != nil {
			slot.TemplateSupport = support
		}
	}
}

func compiledSlotTemplateSupport(tc *generator.TemplateSupportContext, slide SlideInput) *patterns.TemplateSupport {
	switch {
	case slide.Pattern != nil:
		return tc.Support(patterns.VisualCategoryPattern, slide.Pattern.Name, nil)
	case slide.Compose != nil:
		return tc.Support(patterns.VisualCategoryCompose, "", nil)
	case slide.ShapeGrid != nil:
		return tc.Support(patterns.VisualCategoryShapeGrid, "", nil)
	}
	switch layout := cmp.Or(slide.LayoutID, slide.SlideType); layout {
	case "title", "section", "closing", "content", "two-column", "image", "blank":
		return tc.Support(patterns.VisualCategoryPlaceholder, layout, nil)
	case "chart":
		return tc.Support(patterns.VisualCategoryChart, "", nil)
	case "diagram":
		return tc.Support(patterns.VisualCategoryDiagram, "", nil)
	default:
		return nil
	}
}

// planDeckSlideBudget reads slide_budget: the default 10 when absent, else a
// whole number from 3 to 30 (explicit true), else an invalid-value result.
func planDeckSlideBudget(request mcp.CallToolRequest) (budget int, explicit bool, bad *mcp.CallToolResult) {
	sb, ok := request.GetArguments()["slide_budget"]
	if !ok || sb == nil {
		return 10, false, nil
	}
	f, isNum := sb.(float64)
	if !isNum || f != math.Trunc(f) || f < 3 || f > 30 {
		return 0, false, argInvalidValue("plan_deck", "INVALID_PARAMETER", "slide_budget", fmt.Sprintf("slide_budget must be a whole number of slides from 3 to 30, got %v", sb), "integer", 10, nextCallRetry("plan_deck", "slide_budget"))
	}
	return int(f), true, nil
}

// planDeckFormat reads format: "raw" by default, else "raw" or the deckspec
// format, else an invalid-value result.
func planDeckFormat(request mcp.CallToolRequest) (string, *mcp.CallToolResult) {
	format := "raw"
	if f, ok := request.GetArguments()["format"].(string); ok && f != "" {
		format = f
	}
	if format != "raw" && format != deckplan.FormatDeckSpec {
		return "", argInvalidValue("plan_deck", "INVALID_PARAMETER", "format", fmt.Sprintf("format must be \"raw\" or %q, got %q", deckplan.FormatDeckSpec, format), "string", deckplan.FormatDeckSpec, nextCallRetry("plan_deck", "format"))
	}
	return format, nil
}

// planDeckSpecResult fingerprints and wraps a format:"deckspec" plan.
func planDeckSpecResult(ctx context.Context, plan *deckplan.DeckSpecPlan) *mcp.CallToolResult {
	if err := api.ComputeResponseFingerprint(plan); err != nil {
		return mcpErrorWithNext("INTERNAL", fmt.Sprintf("failed to compute response fingerprint: %v", err), nextCallRetry("plan_deck", "brief"))
	}
	mcpResult, err := api.MCPSuccessResult(ctx, plan)
	if err != nil {
		return mcpErrorWithNext("INTERNAL", fmt.Sprintf("failed to marshal response: %v", err), nextCallRetry("plan_deck", "brief"))
	}
	return mcpResult
}

// --- Prediction (cell budgets, fit findings) ---

// maxPredictedFindings caps the predicted_findings list emitted per slide.
const maxPredictedFindings = 3

// planPredictor adapts package main's render-coupled forecasters to the
// deckplan.Predictor interface. The fit-finding predictor needs the full
// PresentationInput → collectFitFindings machinery, which lives in package
// main, so the planning core in internal/deckplan reaches it through this seam.
type planPredictor struct {
	reg *patterns.Registry
}

func (p planPredictor) CellBudgets(name string) []deckplan.CellBudget {
	return predictCellBudgetsForPattern(p.reg, name)
}

func (p planPredictor) FitFindings(name string, slideIdx int) []deckplan.Finding {
	return predictFitFindingsForPattern(p.reg, name)
}

// predictCellBudgetsForPattern returns the per-configuration cell budgets the
// renderer would impose on the pattern. Uses the existing text_budget_guide
// computation; returns nil for non-grid patterns.
func predictCellBudgetsForPattern(reg *patterns.Registry, name string) []deckplan.CellBudget {
	pat, ok := reg.Get(name)
	if !ok {
		return nil
	}
	guide := computeTextBudgetGuide(pat)
	if guide == nil || len(guide.Configurations) == 0 {
		return nil
	}
	out := make([]deckplan.CellBudget, 0, len(guide.Configurations))
	for _, c := range guide.Configurations {
		out = append(out, deckplan.CellBudget{
			Columns:        c.Columns,
			Rows:           c.Rows,
			BodyMaxChars:   c.BodyMaxChars,
			HeaderMaxChars: c.HeaderMaxChars,
		})
	}
	return out
}

// predictFitFindingsForPattern expands a pattern with its declared exemplar
// values and runs the full fit-finding collector against a synthetic
// PresentationInput. Returns the top-ranked findings (up to maxPredictedFindings).
//
// No template/theme are available at planning time, so structural checks that
// need a layout (placeholder overflow, footer collision) are skipped and only
// shape-grid-resident detectors fire (text overflow, sparse layout, pattern
// occupancy, table preflight). That is intentional — the plan path must not
// render.
func predictFitFindingsForPattern(reg *patterns.Registry, name string) []deckplan.Finding {
	pat, ok := reg.Get(name)
	if !ok {
		return nil
	}
	ex, ok := pat.(patterns.Exemplar)
	if !ok {
		return nil
	}
	values := ex.ExemplarValues()
	if values == nil {
		return nil
	}

	// Default 16:9 slide bounds, matching computeTextBudgetGuide so budgets
	// and findings are derived from the same canonical geometry.
	const (
		slideWidth  int64 = 9144000
		slideHeight int64 = 5143500
	)
	expandCtx := patterns.ExpandContext{
		SlideWidth:  slideWidth,
		SlideHeight: slideHeight,
		LayoutBounds: patterns.LayoutBounds{
			X:      457200,
			Y:      457200,
			Width:  8229600,
			Height: 4229100,
		},
	}

	grid, err := pat.Expand(expandCtx, values, nil, nil)
	if err != nil || grid == nil {
		return nil
	}
	patterns.ApplyGridDefaults(grid)

	input := &PresentationInput{
		Slides: []SlideInput{{
			ShapeGrid: grid,
			Pattern:   &PatternInput{Name: name},
		}},
	}

	findings := collectFitFindings(input, nil, slideWidth, slideHeight, nil)
	if len(findings) == 0 {
		return nil
	}

	limit := maxPredictedFindings
	if len(findings) < limit {
		limit = len(findings)
	}
	out := make([]deckplan.Finding, 0, limit)
	for i := 0; i < limit; i++ {
		f := findings[i]
		nextTool := ""
		if f.NextToolCall != nil {
			nextTool = f.NextToolCall.Tool
		}
		out = append(out, deckplan.Finding{
			Code:         f.Code,
			Path:         f.Path,
			Message:      f.Message,
			Action:       f.Action,
			NextToolCall: nextTool,
		})
	}
	return out
}
