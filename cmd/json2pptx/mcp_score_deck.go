package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	rhythmpkg "github.com/sebahrens/json2pptx/internal/rhythm"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/visualqa/deterministic"
)

func mcpScoreDeckTool() mcp.Tool {
	return mcp.NewTool("score_deck",
		mcp.WithDescription(`Score a presentation's STRUCTURAL quality using deterministic rules. Returns overall_score on the shared 0-100 scale with basis="structural", per-slide scores, and structured findings with fix suggestions. It never looks at rendered pixels, so it cannot visually approve a deck; render (render_deck_thumbnails) and look at the slides for that.

It generates the deck into a temporary directory, so the score reflects the GENERATED structure (pagination, autofit shrink, contrast swaps, layout synthesis), not only the input.

Score: per-slide 100 minus finding weights and a deck-wide breadth penalty; a finding no slide owns (deck_findings, e.g. CHROME_TRUNCATED) costs its weight once on overall_score. Weights: refuse=25, shrink_or_split=15, review=5, info=0. Severe reviews cost 15–20; only confirmed defects block.

Send exactly one of spec (inline DeckSpec), presentation (inline raw deck), or deck_id (stored DeckSpec or raw deck).`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaScoreDeck)),
		mcp.WithObject("spec",
			mcp.Description("Inline DeckSpec as a JSON object or a YAML/JSON string. See validate_deck_spec for its fields."),
			func(schema map[string]any) { schema["type"] = []string{"object", "string"} },
		),
		mcp.WithObject("presentation",
			mcp.Description("Raw json2pptx presentation JSON (PresentationInput). For a DeckSpec, use spec or deck_id instead."),
			mcp.Properties(map[string]any{
				"template": map[string]any{"type": "string", "description": "Template name"},
				"slides":   map[string]any{"type": "array", "description": "Array of slide definitions", "items": map[string]any{"type": "object"}},
			}),
		),
		mcp.WithString("deck_id", mcp.Description("Stored DeckSpec handle (validate_deck_spec / render_deck_spec) or raw presentation handle. Alternative to presentation; scoring does not mutate either source.")),
		mcp.WithString("template",
			mcp.Description("Template name override. If omitted, uses the template field from the presentation object."),
		),
		mcp.WithString("mode",
			mcp.Description("Only 'deterministic' (default) is implemented; 'with_heuristics' is rejected with UNSUPPORTED_MODE."),
			mcp.Enum("deterministic", "with_heuristics"),
		),
		mcp.WithArray("slide_indices",
			mcp.Description("0-based slides to score; the rest are skipped (faster). per_slide and findings cover only these, summary.slide_count the whole deck, and composition is omitted."),
			mcp.Items(map[string]any{"type": "integer", "minimum": 0}),
		),
		mcp.WithString("base_dir",
			mcp.Description("Absolute directory relative asset paths (images, backgrounds, icons) resolve against. Default: the server CWD."),
		),
		mcp.WithBoolean("allow_degraded_scoring",
			mcp.Description("true: score on static analysis when rendering fails (render_evidence complete=false, degraded=true). Default false: a render failure is a blocking RENDER_EVIDENCE_INCOMPLETE finding."),
		),
	)
}

// handleScoreDeck renders the deck and returns visual-quality findings. All
// error responses (missing params, invalid JSON, template lookup, marshal
// failure) carry a next_tool_call suggestion so the agent can chain to the
// recovery tool (get_input_schema, list_templates) without inferring it.
// scoreDeckModeError rejects unimplemented modes rather than silently
// downgrading; nil means the mode is supported.
// prepareDeckAssets is the asset preamble shared by score_deck and auto_repair:
// materialize URL references through the SSRF-safe resolver, then resolve
// relative local asset paths against baseDir, short-circuiting on
// error-severity findings. The caller defers urls.Cleanup() (always non-nil)
// whatever the outcome. urlRetry, when set, is the next_tool_call hint on a
// resolver init failure.
func (mc *mcpConfig) prepareDeckAssets(slides []SlideInput, baseDir string, urlRetry *patterns.ToolCallSuggestion) (*urlMaterialization, *mcp.CallToolResult) {
	urls, urlErr := mc.materializeURLs(slides)
	if urlErr != nil {
		msg := fmt.Sprintf("resource resolver: %v", urlErr)
		if urlRetry != nil {
			return urls, mcpErrorWithNext("URL_RESOLVER_INIT", msg, urlRetry)
		}
		return urls, api.MCPSimpleError("URL_RESOLVER_INIT", msg)
	}
	if len(urls.Findings) > 0 {
		return urls, api.MCPDiagnosticsError(urls.Findings)
	}
	if assetFindings := resolveLocalAssetPaths(slides, baseDir, imageAllowList(mc.cfg.Images.AllowedBasePaths, urls.CacheDir)...); len(assetFindings) > 0 {
		if assetErrors := diagnostics.FilterBySeverity(assetFindings, diagnostics.SeverityError); len(assetErrors) > 0 {
			return urls, api.MCPDiagnosticsError(assetErrors)
		}
	}
	return urls, nil
}

// analyzedTemplate analyzes the template at path (through the shared cache)
// and returns a private copy with the deck's theme_override applied, or a
// TEMPLATE_ERROR result pointing at list_templates.
func (mc *mcpConfig) analyzedTemplate(path string, input *PresentationInput) (*types.TemplateAnalysis, *mcp.CallToolResult) {
	cached, err := getOrAnalyzeTemplate(path, mc.cache)
	if err != nil {
		return nil, mcpErrorWithNext("TEMPLATE_ERROR", fmt.Sprintf("template analysis failed: %v", err), nextCallListTemplates())
	}
	analysis := *cached
	if input.ThemeOverride != nil {
		analysis.Theme, _ = analysis.Theme.ApplyOverride(input.ThemeOverride.ToThemeOverride())
	}
	return &analysis, nil
}

func scoreDeckModeError(mode string) *mcp.CallToolResult {
	switch mode {
	case "deterministic":
		return nil
	case "with_heuristics":
		return mcpErrorWithNext(
			"UNSUPPORTED_MODE",
			"score_deck mode 'with_heuristics' is not implemented; call inspect_slide_images on rendered thumbnails for vision-based visual QA, or omit the mode parameter to use 'deterministic'",
			nextCallInspectSlideImages(),
		)
	default:
		return mcpErrorWithNext(
			"UNSUPPORTED_MODE",
			fmt.Sprintf("score_deck mode %q is not recognized; supported modes: 'deterministic'", mode),
			nextCallGetInputSchema(),
		)
	}
}

// scoreDeckMissingSlides distinguishes a present-but-empty slides array from
// a missing one — argRequired would otherwise say "must be an array, got an
// array" (go-slide-creator-csclk.31).
// scoreDeckTemplatePath resolves the template score_deck renders against: a
// registered name, or — when no name is given — the deck's template_path
// under the base_dir containment guard (go-slide-creator-b7qqg.8).
func (mc *mcpConfig) scoreDeckTemplatePath(request mcp.CallToolRequest, templateName, templateFile string) (string, func(), *mcp.CallToolResult) {
	if templateFile != "" {
		path, cleanup, d := mc.resolveTemplateSource(request, "score_deck",
			"presentation.template", "presentation.template_path", "", templateFile)
		if d != nil {
			return "", func() {}, api.MCPDiagnosticsError([]diagnostics.Diagnostic{*d})
		}
		return path, cleanup, nil
	}
	path, cleanup, err := resolveTemplatePath(templateName, mc.templatesDir)
	if err != nil {
		return "", func() {}, mc.templateMissingResult(request, "score_deck", "template", templateName)
	}
	return path, cleanup, nil
}

func scoreDeckMissingSlides(request mcp.CallToolRequest, jsonStr string) *mcp.CallToolResult {
	example := []any{map[string]any{"layout_id": "title"}}
	var raw struct {
		Slides []json.RawMessage `json:"slides"`
	}
	if json.Unmarshal([]byte(jsonStr), &raw) == nil && raw.Slides != nil {
		return argInvalidValue("score_deck", "INVALID_PARAMETER", "presentation.slides",
			"presentation.slides must contain at least one slide", "array", example, nextCallGetInputSchema())
	}
	return argRequired(request, "score_deck", "presentation.slides", "array", example, nextCallGetInputSchema())
}

// scoreDeckTemplateSource resolves the registered template name (an explicit
// template argument wins over the deck's) and, when no name is given, the
// deck's template_path: a bring-your-own .pptx, e.g. the one a
// render_deck_spec deck_id carries (go-slide-creator-b7qqg.8).
func scoreDeckTemplateSource(request mcp.CallToolRequest, input *PresentationInput) (name, file string) {
	name = input.Template
	if override, err := request.RequireString("template"); err == nil && override != "" {
		name = override
	}
	if name == "" {
		file = input.TemplatePath
	}
	return name, file
}

// scoreDeckEvidence is what score_deck scores: the deck as it was read and the
// findings of its preflight and of its render, each listed once.
type scoreDeckEvidence struct {
	input        PresentationInput
	slideIndices []int
	findings     []patterns.FitFinding
	render       deterministic.RenderEvidence
}

func (mc *mcpConfig) handleScoreDeck(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	ev, errResult := mc.collectScoreDeckEvidence(ctx, request)
	if errResult != nil {
		return errResult, nil
	}
	input, slideIndices, findings, renderEvidence := ev.input, ev.slideIndices, ev.findings, ev.render

	// Score the combined findings (correctness axis). When slide_indices is
	// set, PerSlide only contains entries for those indices; composition is
	// omitted because it only meaningfully scores the full deck.
	var ds *deterministic.DeckScore
	gateFindings := findings
	if len(slideIndices) > 0 {
		ds = deterministic.ScoreFromFindingsForIndices(findings, len(input.Slides), slideIndices)
		gateFindings = filterFindingsForSlideIndices(findings, slideIndices)
	} else {
		ds = deterministic.ScoreFromFindings(findings, len(input.Slides))
		// 4. Composition axis — deck-level rhythm analysis.
		ds.Composition = compositionAxis(input.Slides)
	}

	// 5. Quality gate — machine-readable definition of done. Computed on the
	//    findings the scorer actually saw, so the subset path's gate reflects
	//    only the requested slides (plus template/synthesis findings, which
	//    have no slide index).
	ds.QualityGate = deterministic.EvaluateQualityGate(ds, gateFindings, deterministic.DefaultQualityGateCriteria())

	// Surface render-evidence completeness on the response when the render pass
	// failed, so the score can never be mistaken for a clean pass. Present only
	// on incomplete evidence; a clean render omits the field.
	if !renderEvidence.Complete {
		re := renderEvidence
		ds.RenderEvidence = &re
	}

	mcpResult, err := api.MCPSuccessResult(ctx, ds)
	if err != nil {
		return mcpErrorWithNext("INTERNAL", fmt.Sprintf("failed to marshal response: %v", err), nextCallRetry("score_deck", "presentation")), nil
	}
	return mcpResult, nil
}

// collectScoreDeckEvidence reads the presentation argument of a score_deck
// call and collects the findings the score is computed from. The second
// result is the tool's error answer when the call cannot be scored.
func (mc *mcpConfig) collectScoreDeckEvidence(ctx context.Context, request mcp.CallToolRequest) (*scoreDeckEvidence, *mcp.CallToolResult) {
	jsonStr, _, paramErr := mc.presentationForTool("score_deck", request)
	if paramErr != nil {
		return nil, paramErr
	}

	mode := "deterministic"
	if m, err := request.RequireString("mode"); err == nil && m != "" {
		mode = m
	}

	// Reject unimplemented modes up front rather than silently downgrading.
	// 'with_heuristics' is reserved for a future render+inspect pass; until
	// that ships, agents that want vision-based QA should call
	// inspect_slide_images directly on rendered thumbnails.
	if modeErr := scoreDeckModeError(mode); modeErr != nil {
		return nil, modeErr
	}

	// A semantic DeckSpec unmarshals into a PresentationInput whose slides are
	// all empty, and the tool would go on to grade that emptiness — answering
	// "99, PASS" for a deck it never read (go-slide-creator-xx9i).
	if looksLikeDeckSpec([]byte(jsonStr)) {
		return nil, deckSpecInputError("score_deck")
	}

	// Parse JSON input.
	var input PresentationInput
	if err := strictUnmarshalJSON([]byte(jsonStr), &input); err != nil {
		return nil, argInvalidJSON("presentation", fmt.Sprintf("invalid JSON: %v", err), "object", nil, nextCallGetInputSchema())
	}

	// Apply deck-level defaults before checks.
	applyDefaults(&input)

	// Resolve named style references from template settings.
	mc.resolveInputNamedSettings(&input)

	// Expand structure block into flat slides (mutually exclusive with
	// top-level slides). Mirrors the CLI path so MCP and CLI agree on the
	// effective slide list before slide-count checks.
	if structDiags := applyStructureExpansion(&input); len(structDiags) > 0 {
		return nil, api.MCPDiagnosticsError(structDiags)
	}

	templateName, templateFile := scoreDeckTemplateSource(request, &input)
	if templateName == "" && templateFile == "" {
		return nil, argRequired(request, "score_deck", "template", "string", "midnight-blue", nextCallListTemplates())
	}
	if len(input.Slides) == 0 {
		return nil, scoreDeckMissingSlides(request, jsonStr)
	}

	// Resolve relative local-asset paths (icons, content images, grid images,
	// background images) against base_dir before rendering. The score reflects
	// the actual generated deck, so its asset resolution must use the same
	// helper and contract as generate_presentation / validate_input — otherwise
	// a deck that scores here would render differently (or fail) under generate.
	// base_dir resolution failures short-circuit before per-asset findings;
	// error-severity asset findings short-circuit too, mirroring handleGenerate.
	baseDir, baseDirErr := resolveBaseDir(request)
	if baseDirErr != nil {
		return nil, baseDirErr
	}
	// URL references are materialized through the same SSRF-safe resolver
	// generate_presentation uses, so a required picture that cannot be
	// fetched is a structured blocker addressed to its authored url field,
	// never a silently empty frame scored 100 (go-slide-creator-b7qqg.10).
	// Scoring never stores the deck, so the cache only has to outlive the
	// render pass below.
	urls, assetErr := mc.prepareDeckAssets(input.Slides, baseDir, nextCallRetry("score_deck", "presentation"))
	defer urls.Cleanup()
	if assetErr != nil {
		return nil, assetErr
	}

	// Optional slide_indices: when provided, only those slides are rendered +
	// scored, which is significantly faster than rerunning the whole deck.
	slideIndices, idxErr := extractSlideIndices(request, len(input.Slides))
	if idxErr != nil {
		return nil, argInvalidValue("score_deck", "INVALID_PARAMETER", "slide_indices", idxErr.Error(), "array", []any{0, 1}, nil)
	}

	// Resolve and analyze template.
	templatePath, templateCleanup, tplErr := mc.scoreDeckTemplatePath(request, templateName, templateFile)
	if tplErr != nil {
		return nil, tplErr
	}
	defer templateCleanup()

	analysisPtr, tplErrResult := mc.analyzedTemplate(templatePath, &input)
	if tplErrResult != nil {
		return nil, tplErrResult
	}
	analysis := *analysisPtr
	layouts, slideWidth, slideHeight := analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight
	synthesisFindings := template.AnalysisFindings(&analysis)
	var syntheticFiles map[string][]byte
	if analysis.Synthesis != nil {
		syntheticFiles = analysis.Synthesis.SyntheticFiles
	}
	templateMetadata := analysis.Metadata
	resolveCanonicalLayoutIDs(input.Slides, layouts)

	// 1. Collect static fit findings from input JSON.
	findings := collectFitFindings(&input, layouts, slideWidth, slideHeight, &analysis.Theme)

	// 2. Run actual generation to a temp directory to capture render-time findings
	//    (contrast swaps, autofit shrink, pagination, clamping). When
	//    slide_indices is set, render only that subset (significantly faster
	//    for iterative per-slide refinement) and remap finding paths from the
	//    subset index space back to the original deck index space.
	dataPalette := resolveDataPalette(templateMetadata, analysis.Theme.Colors)
	allowDegraded := extractAllowDegradedScoring(request)
	renderFindings, renderEvidence := mc.collectScoreDeckRenderFindings(ctx, &input, slideIndices, templatePath, layouts, slideWidth, slideHeight, syntheticFiles, templateMetadata, dataPalette, allowDegraded, urls.CacheDir)
	findings = append(findings, renderFindings...)

	// 3. Append synthesis findings (template-level).
	findings = append(findings, synthesisFindings...)

	// The render reports again what the preflight predicted: the same
	// template-size note at the same placeholder, the same diagram note at
	// the content item the preflight named a field of. One list, each finding
	// once, for the score and for the gate alike (go-slide-creator-t3k06).
	// Contrast records are folded first: score_deck does not map a swap back
	// to its shape, so two shapes swapped alike on one slide are two records
	// with one path and one message, and the fold counts them as two surfaces.
	findings = dedupFitFindings(supersedeRealizedContrastPredictions(findings))

	return &scoreDeckEvidence{input: input, slideIndices: slideIndices, findings: findings, render: renderEvidence}, nil
}

// collectRenderFindings runs the generation pipeline to a temp directory and
// returns findings that only materialize at render time: contrast swaps,
// autofit shrink/truncation, clamping, etc.
//
// The second return value reports whether the render pass completed. When a
// stage fails (slide conversion, temp-dir creation, or generation) the findings
// slice is empty and the returned RenderEvidence has Complete=false with the
// failing stage and detail. Callers MUST treat that empty slice as missing
// evidence — never as a clean render — and surface a RENDER_EVIDENCE_INCOMPLETE
// diagnostic (see renderEvidenceFinding) instead of silently scoring on static
// findings alone.
func (mc *mcpConfig) collectRenderFindings(
	ctx context.Context,
	input *PresentationInput,
	templatePath string,
	layouts []types.LayoutMetadata,
	slideWidth, slideHeight int64,
	syntheticFiles map[string][]byte,
	templateMetadata *types.TemplateMetadata,
	dataPalette []string,
	extraImageDirs ...string,
) ([]patterns.FitFinding, deterministic.RenderEvidence) {
	// Resolve deck-level rhythm grid when configured.
	var rhythmGrid *resolvedGrid
	if input.Grid != nil {
		rhythmGrid = resolveGrid(input.Grid, layouts, slideWidth, slideHeight)
	}

	// Convert slides to generator specs.
	slideSpecs, _, _, err := convertPresentationSlides(input.Slides, slideConversion{Layouts: layouts, SlideWidth: slideWidth, SlideHeight: slideHeight, Metadata: templateMetadata, RhythmGrid: rhythmGrid, AccentStrategy: patterns.AccentStrategy(input.AccentStrategy)})
	if err != nil {
		return nil, deterministic.RenderEvidence{Complete: false, Stage: "convert", Detail: err.Error()}
	}

	// Create temp directory for the generation output.
	tmpDir, err := os.MkdirTemp("", "score-deck-*")
	if err != nil {
		return nil, deterministic.RenderEvidence{Complete: false, Stage: "tempdir", Detail: err.Error()}
	}
	defer os.RemoveAll(tmpDir)

	outputPath := filepath.Join(tmpDir, "scored.pptx")

	genReq := generator.GenerationRequest{
		TemplatePath:          templatePath,
		OutputPath:            outputPath,
		Slides:                slideSpecs,
		SVGStrategy:           string(mc.cfg.SVG.Strategy),
		SVGScale:              mc.cfg.SVG.Scale,
		SVGNativeCompat:       string(mc.cfg.SVG.NativeCompatibility),
		MaxPNGWidth:           mc.cfg.SVG.MaxPNGWidth,
		ExcludeTemplateSlides: true,
		SyntheticFiles:        syntheticFiles,
		StrictFit:             "warn",
		DataPalette:           dataPalette,
		ViewingMode:           input.ViewingMode,
		TypeScale:             input.TypeScale,
		AllowedImagePaths:     imageAllowList(mc.cfg.Images.AllowedBasePaths, extraImageDirs...),
	}

	// Wire footer/chrome configuration.
	genReq.Footer = footerConfigForInput(input, len(slideSpecs))
	if input.Chrome != nil {
		applyChromeSkip(slideSpecs, input.Chrome, layouts)
		applyChromeTracker(slideSpecs, input.Chrome, input.Slides, layouts)
		applyChromeSectionCrumb(genReq.Footer, slideSpecs, input.Chrome, input.Slides, layouts)
	}
	applyAppendixPageLabels(genReq.Footer, input.Slides, layouts)
	if input.ThemeOverride != nil {
		genReq.ThemeOverride = input.ThemeOverride.ToThemeOverride()
	}

	result, err := generator.Generate(ctx, genReq)
	if err != nil {
		return nil, deterministic.RenderEvidence{Complete: false, Stage: "generate", Detail: err.Error()}
	}

	var renderFindings []patterns.FitFinding
	renderFindings = append(renderFindings, result.FitFindings...)
	// Score-deck can render a slide subset, so generated shape indices do not
	// map safely back to the caller's raw deck here. Keep swaps informational.
	renderFindings = append(renderFindings, contrastSwapsToFindings(result.ContrastSwaps, nil, nil, nil)...)
	return renderFindings, deterministic.RenderEvidence{Complete: true}
}

// collectScoreDeckRenderFindings runs the render pass for score_deck, handling
// both the full-deck and slide-subset paths, and converts an incomplete render
// into an explicit RENDER_EVIDENCE_INCOMPLETE finding so the empty render-finding
// set is never mistaken for a clean render. The diagnostic is a refuse finding
// (fails the quality gate) by default; with allow_degraded_scoring it drops to
// advisory and the caller labels the score degraded via the returned evidence.
func (mc *mcpConfig) collectScoreDeckRenderFindings(
	ctx context.Context,
	input *PresentationInput,
	slideIndices []int,
	templatePath string,
	layouts []types.LayoutMetadata,
	slideWidth, slideHeight int64,
	syntheticFiles map[string][]byte,
	templateMetadata *types.TemplateMetadata,
	dataPalette []string,
	allowDegraded bool,
	extraImageDirs ...string,
) ([]patterns.FitFinding, deterministic.RenderEvidence) {
	var renderFindings []patterns.FitFinding
	var evidence deterministic.RenderEvidence
	if len(slideIndices) > 0 {
		subset, subsetToOrig := buildSlideSubset(input, slideIndices)
		renderFindings, evidence = mc.collectRenderFindings(ctx, subset, templatePath, layouts, slideWidth, slideHeight, syntheticFiles, templateMetadata, dataPalette, extraImageDirs...)
		renderFindings = dropSubsetNumberedDeckFindings(remapFindingsSlideIndex(renderFindings, subsetToOrig))
	} else {
		renderFindings, evidence = mc.collectRenderFindings(ctx, input, templatePath, layouts, slideWidth, slideHeight, syntheticFiles, templateMetadata, dataPalette, extraImageDirs...)
	}
	if !evidence.Complete {
		evidence.Degraded = allowDegraded
		renderFindings = append(renderFindings, renderEvidenceFinding(evidence))
	}
	return renderFindings, evidence
}

// dropSubsetNumberedDeckFindings removes, from the findings of a subset
// render, the deck-level ones that name slides (CHROME_TRUNCATED's
// fix.params.slides and message). The subset was renumbered from 1, so such
// a finding cites slides that are not the deck's, and its message does not
// match the preflight finding for the same footer line: the two would be
// listed as two findings and cost twice. Preflight runs on the whole deck and
// states the same fact with the deck's own slide numbers
// (go-slide-creator-qhgm8).
func dropSubsetNumberedDeckFindings(findings []patterns.FitFinding) []patterns.FitFinding {
	out := findings[:0:0]
	for _, f := range findings {
		if slidepath.SlideIndex(f.Path) < 0 && f.Fix != nil {
			if _, names := f.Fix.Params["slides"]; names {
				continue
			}
		}
		out = append(out, f)
	}
	return out
}

// renderEvidenceIncompleteCode is the stable, machine-readable code for the
// synthetic finding emitted when render-time evidence collection failed. It is
// distinct from any pattern fit-finding code so agents can branch on it.
const renderEvidenceIncompleteCode = "RENDER_EVIDENCE_INCOMPLETE"

// renderEvidenceFinding converts an incomplete RenderEvidence into a
// machine-readable fit finding. By default the action is "refuse" so it counts
// as a P0 finding — it lowers the score, fails the quality gate, and blocks
// auto_repair's gate, because a deck whose render couldn't be validated must not
// be reported as clean. When the caller explicitly permitted degraded scoring
// (ev.Degraded), the action drops to "review" (advisory): the gate may pass but
// the score is still labeled degraded.
func renderEvidenceFinding(ev deterministic.RenderEvidence) patterns.FitFinding {
	action := "refuse"
	if ev.Degraded {
		action = "review"
	}
	msg := fmt.Sprintf("render-time validation evidence is incomplete: the %q stage failed (%s); reported findings reflect static analysis only and may miss render-time defects (contrast swaps, autofit shrink, pagination, clamping)", ev.Stage, ev.Detail)
	if ev.Degraded {
		msg += " — degraded scoring was explicitly permitted by the caller (allow_degraded_scoring)"
	}
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Code:    renderEvidenceIncompleteCode,
			Message: msg,
		},
		Action: action,
	}
}

// extractAllowDegradedScoring reads the optional allow_degraded_scoring boolean
// (default false). When false, an incomplete render pass produces a blocking
// (refuse) diagnostic; when true, scoring proceeds on static evidence with the
// result labeled degraded.
func extractAllowDegradedScoring(request mcp.CallToolRequest) bool {
	if raw, ok := request.GetArguments()["allow_degraded_scoring"]; ok {
		if b, ok := raw.(bool); ok {
			return b
		}
	}
	return false
}

// compositionAxis runs analyze_deck_rhythm on the input slides and converts
// the result into a CompositionResult for the score_deck response.
func compositionAxis(slides []SlideInput, layouts ...types.LayoutMetadata) *deterministic.CompositionResult {
	if len(slides) == 0 {
		return nil
	}

	rhythm := analyzeDeckRhythmOnLayouts(slides, "", rhythmpkg.Options{}, layouts)
	compositionScore := rhythm.CompositionScore

	// Always non-nil so JSON marshals as [] (not null) when no diagnostics.
	diags := []deterministic.CompositionDiagnostic{}

	// Flag duplicate titles on content slides (case-insensitive). Title and
	// section-divider slides are exempt. Each duplicate group adds one
	// diagnostic and lowers the composition score by 5 per occurrence beyond
	// the first, capped at 30 so a single offending group can't sink the
	// composition axis alone.
	dupBeyondFirst, dupGroups, dupExamples := duplicateTitleSummary(slides)
	if dupGroups > 0 {
		penalty := 5 * dupBeyondFirst
		if penalty > 30 {
			penalty = 30
		}
		compositionScore -= penalty
		if compositionScore < 0 {
			compositionScore = 0
		}
		msg := fmt.Sprintf("%d content slide(s) repeat a title used earlier in the deck — distinct headlines improve audience comprehension", dupBeyondFirst)
		if len(dupExamples) > 0 {
			preview := dupExamples
			if len(preview) > 3 {
				preview = preview[:3]
			}
			quoted := make([]string, len(preview))
			for i, t := range preview {
				quoted[i] = fmt.Sprintf("%q", t)
			}
			msg += " (e.g., " + strings.Join(quoted, ", ") + ")"
		}
		diags = append(diags, deterministic.CompositionDiagnostic{
			Code:     "duplicate_title",
			Severity: "warning",
			Message:  msg,
		})
	}

	// Flag long pattern runs (3+).
	for _, run := range rhythm.Aggregates.PatternRuns {
		if run.Len >= 3 {
			diags = append(diags, deterministic.CompositionDiagnostic{
				Code:     "pattern_run",
				Severity: "warning",
				Message:  fmt.Sprintf("pattern %q repeats %d consecutive slides (index %d–%d); vary with a different layout", run.Name, run.Len, run.Start, run.End),
			})
		}
	}

	// Look-alike slides drawn by different patterns, a deck with one look, and
	// a continued exhibit with a slide between its parts — reported by the
	// rhythm engine, which also took them off the composition score
	// (go-slide-creator-rd7oj, -xy51l).
	for _, rec := range rhythm.Recommendations {
		code := ""
		switch rec.Code {
		case rhythmpkg.CodeBreakMotifRun:
			code = "motif_run"
		case rhythmpkg.CodeMotifDominant:
			code = "motif_dominance"
		case rhythmpkg.CodeContinuationInterrupted:
			code = "continuation_interrupted"
		default:
			continue
		}
		msg := rec.Message
		if len(rec.RecommendedBreak) > 0 {
			msg += " (try: " + strings.Join(rec.RecommendedBreak, ", ") + ")"
		}
		diags = append(diags, deterministic.CompositionDiagnostic{Code: code, Severity: "warning", Message: msg})
	}

	// Flag accent dominance (>80%).
	for accent, frac := range rhythm.Aggregates.AccentBalance {
		if frac > 0.8 && len(rhythm.Aggregates.AccentBalance) > 1 {
			diags = append(diags, deterministic.CompositionDiagnostic{
				Code:     "accent_dominance",
				Severity: "warning",
				Message:  fmt.Sprintf("accent %q dominates %.0f%% of accented slides; consider using more accent colors", accent, frac*100),
			})
		}
	}

	// Flag low density variation.
	if rhythm.Aggregates.DensityCV < 0.15 && len(slides) > 3 {
		diags = append(diags, deterministic.CompositionDiagnostic{
			Code:     "density_monotony",
			Severity: "info",
			Message:  fmt.Sprintf("density coefficient of variation is %.2f (low); mix content-heavy and content-light slides", rhythm.Aggregates.DensityCV),
		})
	}

	// No missing_emphasis diagnostic (go-slide-creator-kod2i): a deck whose
	// every slide carries a sourced chart, KPI or decision needs no
	// stat-hero / pull-quote "breather", and the warning pushed agents to add
	// a quote from nobody to clear it. A stat or quote slide belongs in a deck
	// only when the message is a single number or a stakeholder voice.

	return &deterministic.CompositionResult{
		Score:       compositionScore,
		Diagnostics: diags,
	}
}

// extractSlideIndices parses an optional slide_indices array parameter into a
// validated, sorted, deduplicated slice of 0-based indices. Returns (nil, nil)
// when the parameter is absent or empty (full-deck scoring). Returns an error
// when any value is non-numeric or out of range.
func extractSlideIndices(request mcp.CallToolRequest, slideCount int) ([]int, error) {
	out, _, err := parseSlideIndices(request)
	if err != nil {
		return nil, err
	}
	for _, idx := range out {
		if idx < 0 || idx >= slideCount {
			return nil, fmt.Errorf("slide_indices: index %d out of range (deck has %d slides, valid range 0-%d)", idx, slideCount, slideCount-1)
		}
	}
	return out, nil
}

// parseSlideIndices decodes a slide_indices argument into sorted, deduplicated
// 0-based indices, without range-checking them: render_deck_thumbnails does not
// know the deck's slide count until it has converted the deck, so the range
// check belongs to its caller (go-slide-creator-2018). present distinguishes
// "argument absent" from "argument present and empty", which the two callers
// answer differently.
func parseSlideIndices(request mcp.CallToolRequest) (indices []int, present bool, err error) {
	raw, ok := request.GetArguments()["slide_indices"]
	if !ok || raw == nil {
		return nil, false, nil
	}

	// Re-marshal/unmarshal so we accept either []float64, []int, or json.Number.
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, true, fmt.Errorf("slide_indices: %w", err)
	}
	if string(data) == "null" {
		return nil, false, nil
	}
	var arr []json.Number
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&arr); err != nil {
		return nil, true, fmt.Errorf("slide_indices must be an array of integers: %v", err)
	}
	if len(arr) == 0 {
		return nil, true, nil
	}

	seen := make(map[int]bool, len(arr))
	out := make([]int, 0, len(arr))
	for _, n := range arr {
		i64, nerr := n.Int64()
		if nerr != nil {
			return nil, true, fmt.Errorf("slide_indices must contain integers, got %s", n.String())
		}
		idx := int(i64)
		if seen[idx] {
			continue
		}
		seen[idx] = true
		out = append(out, idx)
	}
	sort.Ints(out)
	return out, true, nil
}

// buildSlideSubset returns a shallow copy of input containing only the slides
// at indices (in ascending order) and a mapping from subset position back to
// the original index, so finding paths emitted by the renderer can be remapped
// to the original index space.
func buildSlideSubset(input *PresentationInput, indices []int) (*PresentationInput, map[int]int) {
	clone := *input
	clone.Slides = make([]SlideInput, 0, len(indices))
	subsetToOrig := make(map[int]int, len(indices))
	for subsetIdx, origIdx := range indices {
		clone.Slides = append(clone.Slides, input.Slides[origIdx])
		subsetToOrig[subsetIdx] = origIdx
	}
	return &clone, subsetToOrig
}

// filterFindingsForSlideIndices keeps only findings whose path's slide index
// is in includedIndices, plus findings without a slide path (synthesis,
// template-level). Used to scope the quality gate to the same slides the
// per-slide score saw when slide_indices is set on score_deck.
func filterFindingsForSlideIndices(findings []patterns.FitFinding, includedIndices []int) []patterns.FitFinding {
	if len(includedIndices) == 0 {
		return findings
	}
	included := make(map[int]bool, len(includedIndices))
	for _, i := range includedIndices {
		included[i] = true
	}
	out := make([]patterns.FitFinding, 0, len(findings))
	for _, f := range findings {
		si := slidepath.SlideIndex(f.Path)
		if si < 0 || included[si] {
			out = append(out, f)
		}
	}
	return out
}

// remapFindingsSlideIndex rewrites the "/slides/{idx}/..." prefix in each
// finding's Path from the subset (rendered) index back to the original deck
// index, using subsetToOrig. Findings whose path doesn't begin with "/slides/"
// or whose subset index isn't in the mapping are returned unchanged.
func remapFindingsSlideIndex(findings []patterns.FitFinding, subsetToOrig map[int]int) []patterns.FitFinding {
	if len(findings) == 0 || len(subsetToOrig) == 0 {
		return findings
	}
	out := make([]patterns.FitFinding, len(findings))
	for i, f := range findings {
		out[i] = f
		subsetIdx := slidepath.SlideIndex(f.Path)
		if subsetIdx < 0 {
			continue
		}
		origIdx, ok := subsetToOrig[subsetIdx]
		if !ok || origIdx == subsetIdx {
			continue
		}
		oldPrefix := slidepath.Slide(subsetIdx)
		newPrefix := slidepath.Slide(origIdx)
		out[i].Path = newPrefix + f.Path[len(oldPrefix):]
	}
	return out
}
