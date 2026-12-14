package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pipeline"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/resource"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ConversionResult holds the result of a single file conversion.
type ConversionResult struct {
	InputPath    string
	OutputPath   string
	Success      bool
	Error        string
	SlideCount   int
	FailedSlides int
	Duration     time.Duration
}

// JSONFooter configures slide footer injection.
// Defined in internal/deckinput; aliased here so package-main call sites are unchanged.
type JSONFooter = deckinput.JSONFooter

func toGeneratorLink(link *LinkInput) *generator.LinkSpec {
	if link == nil {
		return nil
	}
	return &generator.LinkSpec{URL: link.URL, Slide: link.Slide}
}

// SlideResolution describes how a single slide was resolved during generation.
// It tells agents which layout was actually used (after auto-selection / fallback),
// which placeholders received content, and whether synthesis or pagination applied.
type SlideResolution struct {
	Index            int      `json:"index"`
	ResolvedLayoutID string   `json:"resolved_layout_id"`
	PlaceholdersUsed []string `json:"placeholders_used"`
	// PlaceholdersDropped lists the placeholder IDs the slide targeted that the
	// resolved layout does not declare. Their content was NOT rendered, so they
	// are excluded from PlaceholdersUsed (go-slide-creator-lhq6).
	PlaceholdersDropped []string `json:"placeholders_dropped,omitempty"`
	WasSynthesized      bool     `json:"was_synthesized_layout,omitempty"`
	WasAutoSelected     bool     `json:"was_auto_selected,omitempty"`
	OccupancyPct        int      `json:"occupancy_pct,omitempty"`
}

// JSONOutput represents the JSON output for headless mode.
type JSONOutput struct {
	Success                  bool                        `json:"success"`
	DeckID                   string                      `json:"deck_id,omitempty"`
	OutputPath               string                      `json:"output_path,omitempty"`
	SlideCount               int                         `json:"slide_count,omitempty"`
	ContentHash              string                      `json:"content_hash,omitempty"`
	DurationMs               int64                       `json:"duration_ms,omitempty"`
	Error                    string                      `json:"error,omitempty"`
	Warnings                 []string                    `json:"warnings,omitempty"`
	SlideErrors              []SlideError                `json:"slide_errors,omitempty"`
	Quality                  *QualityScore               `json:"quality,omitempty"`
	ValidationErrors         []*patterns.ValidationError `json:"validation_errors,omitempty"`
	FitFindings              []patterns.FitFinding       `json:"fit_findings,omitempty"`
	Slides                   []SlideResolution           `json:"slides,omitempty"`
	OutputValidationFindings []pptx.Finding              `json:"output_validation_findings,omitempty"`
	// IdempotentReplay is true when this response was served from the
	// idempotency cache instead of regenerated. Only set on MCP responses
	// when an idempotency_key was supplied and matched a prior call.
	IdempotentReplay bool `json:"idempotent_replay,omitempty"`
	// Completion block shared with render_deck_spec (go-slide-creator-mn33v).
	// Set on MCP generate_presentation responses: success means the file was
	// written; deterministic_ready means the gate passed; publishable also
	// needs an approved all-slide submit_visual_review of this exact file.
	DeterministicReady           *bool                        `json:"deterministic_ready,omitempty"`
	Publishable                  *bool                        `json:"publishable,omitempty"`
	BlockingReasons              []string                     `json:"blocking_reasons,omitempty"`
	DeterministicBlockingReasons []string                     `json:"deterministic_blocking_reasons,omitempty"`
	NextToolCall                 *patterns.ToolCallSuggestion `json:"next_tool_call,omitempty"`
	// RawRevision ties a cached generate response to its mutable raw handle.
	// It is cache-only metadata, never part of the MCP wire response.
	RawRevision string `json:"-"`
}

// SlideError describes a render-time failure for a specific slide.
// These are populated from generator.MediaFailure records when charts,
// diagrams, images, or tables fail to render during PPTX generation.
type SlideError struct {
	SlideNumber int    `json:"slide_number"`
	ContentType string `json:"content_type"`           // "diagram", "image", "table"
	DiagramType string `json:"diagram_type,omitempty"` // e.g., "pie_chart", "timeline"
	Error       string `json:"error"`
	Fallback    string `json:"fallback,omitempty"` // what was done instead: "native_placeholder", "skipped"
}

// parseJSONInput reads JSON from a file or stdin, applies patch operations if present,
// applies the template and design_mode overrides, and validates required fields.
// The returned warnings include unknown-key detection (additionalProperties:false
// enforcement). A non-empty designModeOverride replaces input.DesignMode after
// parsing so the CLI flag wins over the JSON field. When strictUnknownKeys is
// true, unknown JSON keys are returned as an error instead of warnings — this
// mirrors the MCP strict_unknown_keys=true semantics.
//
// A deck that decoded and is then refused is returned beside the error, so the
// refusal's findings can be addressed to it (authoredPaths).
func parseJSONInput(jsonPath, templateOverride, designModeOverride string, strictUnknownKeys bool) (*PresentationInput, []string, error) {
	var inputData []byte
	var err error

	if jsonPath == "-" {
		inputData, err = io.ReadAll(os.Stdin)
	} else {
		inputData, err = os.ReadFile(jsonPath) // #nosec G703 -- the local CLI intentionally reads the user-selected deck file.
	}
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read JSON input: %w", err)
	}

	var input PresentationInput
	var patchInput PresentationPatchInput
	if err := json.Unmarshal(inputData, &patchInput); err == nil && len(patchInput.Operations) > 0 {
		patched, patchErr := applyPresentationPatch(patchInput)
		if patchErr != nil {
			return nil, nil, cliInvalidArg("failed to apply patch: %w", patchErr)
		}
		input = *patched
	} else {
		if err := json.Unmarshal(inputData, &input); err != nil {
			return nil, nil, cliInvalidJSON("failed to parse JSON: %w", err)
		}
	}

	if templateOverride != "" {
		input.Template = strings.TrimSuffix(templateOverride, ".pptx")
	}
	applyConfiguredDefaultTemplate(&input)

	if designModeOverride != "" {
		input.DesignMode = designModeOverride
	}

	// The findings below are the ones validate and generate --dry-run report
	// for the same deck (deck_verdict.go): one code and one path per refusal,
	// whichever command is asked (go-slide-creator-9k5fh).
	if tplDiags := deckTemplateFieldDiagnostics(&input, "template is required: use --template flag, or set \"template\" (a registered name) or \"template_path\" (a local .pptx) in JSON input"); len(tplDiags) > 0 {
		return &input, nil, newDeckRefusal(tplDiags[0].Message, tplDiags)
	}
	// A structure block IS the slide list — it expands into one later in
	// runJSONMode. Rejecting an empty slides[] here made the documented
	// structure form unusable from the CLI, though validate accepted it and
	// generate_presentation rendered it: the same deck, two verdicts
	// (go-slide-creator-m1kg). The expansion checks its own result below.
	if len(input.Slides) == 0 && input.Structure == nil {
		return &input, nil, newDeckRefusal("at least one slide is required: provide \"slides\" or a top-level \"structure\" block",
			[]diagnostics.Diagnostic{deckSlidesRequiredDiagnostic()})
	}

	// Check for unknown keys (additionalProperties:false). Warn by default; when
	// --strict-unknown-keys is set, unknown keys become a hard error so a typo
	// like "tmplate" or "slidez" fails generation instead of being silently
	// dropped during JSON unmarshal.
	var warnings []string
	unknownKeyErrs := checkInputUnknownKeys(inputData)
	if strictUnknownKeys && len(unknownKeyErrs) > 0 {
		msgs := make([]string, len(unknownKeyErrs))
		for i, ve := range unknownKeyErrs {
			msgs[i] = ve.Error()
		}
		return &input, nil, newDeckRefusal("unknown JSON keys (strict mode): "+strings.Join(msgs, "; "),
			diagnostics.FromValidationErrors(unknownKeyErrs))
	}
	for _, ve := range unknownKeyErrs {
		warnings = append(warnings, ve.Error())
	}

	// Enum validation — unknown values are errors (they silently become no-ops).
	if enumErrs := checkInputEnumValues(&input); len(enumErrs) > 0 {
		msgs := make([]string, len(enumErrs))
		for i, ve := range enumErrs {
			msgs[i] = ve.Error()
		}
		return &input, nil, newDeckRefusal("enum validation failed: "+strings.Join(msgs, "; "),
			diagnostics.FromValidationErrors(enumErrs))
	}

	return &input, warnings, nil
}

// loadRunConfig loads configuration from configPath (always, so environment
// overrides apply even when no --config is supplied) and then applies explicit
// CLI overrides. An empty templatesDir/outputDir means the flag was not
// explicitly set, so the config-file/env/default value is preserved.
func loadRunConfig(configPath, templatesDir, outputDir string, chartPNG bool) (config.Config, error) {
	setDeploymentConfigPath(configPath)
	cfg, err := config.Load(configPath)
	if err != nil {
		return cfg, fmt.Errorf("failed to load config: %w", err)
	}
	if templatesDir != "" {
		cfg.Templates.Dir = templatesDir
	}
	if outputDir != "" {
		cfg.Storage.OutputDir = outputDir
	}
	if chartPNG {
		slog.Warn("--chart-png is deprecated and will be removed in a future release; native SVG is the default strategy")
		cfg.SVG.Strategy = types.SVGStrategyPNG
	}
	return cfg, nil
}

// analyzeTemplateLayouts returns the shared, cached analysis or the original
// template error. A broken template never becomes an empty layout universe.
func analyzeTemplateLayouts(templatePath string) (*types.TemplateAnalysis, error) {
	return template.Analyze(templatePath, nil, false)
}

// runJSONModeDeck is runJSONMode returning the decoded deck beside the error
// (nil when the input did not decode): the caller that reports the failure
// itself addresses its findings to that deck (authoredPaths).
func runJSONModeDeck(run jsonModeRun) (*PresentationInput, error) {
	var deck *PresentationInput
	err := runJSONModeInto(&deck, run)
	return deck, err
}

// jsonModeRun is the full set of inputs to one JSON-mode generation run.
type jsonModeRun struct {
	JSONPath, JSONOutputPath, TemplatesDir, OutputDir, ConfigPath string
	Verbose, ChartPNG                                             bool
	TemplateOverride, StrictFit                                   string
	Partial                                                       bool
	OutputValidation, DesignModeOverride                          string
	StrictUnknownKeys                                             bool
	Options                                                       generationOptions
}

func runJSONModeInto(deck **PresentationInput, run jsonModeRun) error { //nolint:gocognit,gocyclo // one pass per JSON-mode phase, kept in order
	jsonPath, jsonOutputPath, templatesDir, outputDir, configPath := run.JSONPath, run.JSONOutputPath, run.TemplatesDir, run.OutputDir, run.ConfigPath
	chartPNG, templateOverride, strictFit, partial := run.ChartPNG, run.TemplateOverride, run.StrictFit, run.Partial
	outputValidation, designModeOverride, strictUnknownKeys := run.OutputValidation, run.DesignModeOverride, run.StrictUnknownKeys
	opts := effectiveGenerationOptions([]generationOptions{run.Options})
	if jsonOutputPath == "" && (opts.FitReport || opts.VerboseFit) {
		jsonOutputPath = "-"
	}

	startTime := time.Now()

	// If --output looks like a .pptx file path (e.g. "/tmp/deck.pptx"), split
	// it into the parent directory + filename so users can intuitively pass a
	// file destination instead of being forced to use a directory. The filename
	// portion overrides input.OutputFilename below.
	outputFilenameOverride := ""
	if strings.HasSuffix(strings.ToLower(outputDir), ".pptx") {
		outputFilenameOverride = filepath.Base(outputDir)
		outputDir = filepath.Dir(outputDir)
	}

	// Parse and validate JSON input
	input, inputWarnings, err := parseJSONInput(jsonPath, templateOverride, designModeOverride, strictUnknownKeys)
	*deck = input
	if err != nil {
		return writeJSONError(*deck, jsonOutputPath, err)
	}
	if outputFilenameOverride != "" {
		input.OutputFilename = outputFilenameOverride
	}
	if opts.ChartOutput != "" {
		input.ChartOutput = opts.ChartOutput
	}
	// inputWarnings consumed below via result.Warnings merge.

	// Apply deck-level defaults before any validation or conversion.
	applyDefaults(input)

	// Load configuration (config file + env overrides) with explicit CLI
	// overrides before resolving template-dependent settings, so named-style
	// resolution and the rest of the pipeline share one effective templates dir.
	cfg, err := loadRunConfig(configPath, templatesDir, outputDir, chartPNG)
	if err != nil {
		return writeJSONError(*deck, jsonOutputPath, err)
	}

	// Resolve named style references from template settings (shared with MCP).
	resolveInputNamedSettingsForDir(cfg.Templates.Dir, input)

	// Expand structure block into flat slides (mutually exclusive with top-level slides).
	if input.Structure != nil {
		if structDiags := applyStructureExpansion(input); len(structDiags) > 0 {
			return writeJSONError(*deck, jsonOutputPath, newDeckRefusal(structDiags[0].Message, structDiags))
		}
		if len(input.Slides) == 0 {
			return writeJSONError(*deck, jsonOutputPath, newDeckRefusal("structure expanded to no slides: add a section with slides, or a cover / closing",
				[]diagnostics.Diagnostic{deckSlidesRequiredDiagnostic()}))
		}
	}

	// Partial mode drops only invalid design-mode slides before the shared
	// boundary checks; retained slides keep their authored addresses.
	if partial && effectiveDesignMode(input) == designModeConstrained {
		deckinput.KeepSlideAddresses(input.Slides)
		kept := make([]SlideInput, 0, len(input.Slides))
		for i := range input.Slides {
			violations := validateSlideDesignMode(&input.Slides[i], i+1, input.Defaults)
			if len(violations) == 0 {
				kept = append(kept, input.Slides[i])
				continue
			}
			messages := make([]string, 0, len(violations))
			for _, v := range violations {
				messages = append(messages, v.Message)
			}
			inputWarnings = append(inputWarnings, fmt.Sprintf("slide %d: skipped (partial mode): design_mode violation(s): %s", i+1, strings.Join(messages, "; ")))
		}
		input.Slides = kept
	}
	boundary, structureWarnings := deckBoundaryDiagnostics(input, opts.PlaceholderPolicy, partial)
	if diagnostics.HasErrors(boundary) {
		messages := make([]string, 0, len(boundary))
		for _, d := range boundary {
			if d.Severity == diagnostics.SeverityError {
				messages = append(messages, d.Message)
			}
		}
		return writeJSONError(*deck, jsonOutputPath, newDeckRefusal(strings.Join(messages, "; "), boundary))
	}
	inputWarnings = append(inputWarnings, structureWarnings...)
	for _, d := range boundary {
		if d.Severity == diagnostics.SeverityWarning {
			inputWarnings = append(inputWarnings, d.Message)
		}
	}
	baseRoot := opts.BaseDir
	if baseRoot == "" {
		baseRoot = validateBaseDir(jsonPath, "")
	}
	assetBaseDir, baseDiag := resolveAssetBaseDir(baseRoot)
	if baseDiag != nil {
		return writeJSONError(*deck, jsonOutputPath, newDeckRefusal(baseDiag.Message, []diagnostics.Diagnostic{*baseDiag}))
	}

	// urlResolverCleanup releases any URL-download cache opened by the PreConvert
	// hook. Held here so it survives until after generation (the resolved local
	// paths are embedded in the slides). Defaulted to a no-op.
	urlResolverCleanup := func() {}
	defer func() { urlResolverCleanup() }()

	// preConvertErr captures a fatal error raised inside the PreConvert hook so
	// it can be surfaced with the original CLI error shape (the hook itself only
	// returns a sentinel; the real error is stored here).
	var preConvertErr error

	// Run the shared raw generation pipeline. RunPresentation performs, in the
	// same order as before: output-dir creation, template resolution, template
	// analysis, canonical layout resolution, strict_fit, then (via PreConvert)
	// URL + relative-asset resolution, then rhythm-grid resolution, slide
	// conversion, generation, and output validation.
	// A deck that names its own .pptx resolves it against the deck file's own
	// directory, the same frame relative asset paths use (go-slide-creator-ydbk).
	resolvedTemplatePath, tplPathErr := resolveDeckTemplatePath(input.TemplatePath, filepath.Join(assetBaseDir, "deck.json"))
	if tplPathErr != nil {
		return writeJSONError(*deck, jsonOutputPath, newDeckRefusal(tplPathErr.Error(), []diagnostics.Diagnostic{codedErrorDiagnostic(tplPathErr)}))
	}

	// The URL resolver is created up front (it is only used inside PreConvert)
	// so its download dir can join the image allow-list: with
	// ALLOWED_IMAGE_PATHS configured, validated URL downloads must not be
	// rejected as files outside the allowed roots.
	var urlResolver *resource.Resolver
	if hasURLReferences(input.Slides) {
		resolver, resolverErr := resource.NewResolver(resource.ResolverOptions{})
		if resolverErr != nil {
			return writeJSONError(*deck, jsonOutputPath, cliCoded(diagnostics.CodeURLResolverInit, "resource resolver: %w", resolverErr))
		}
		urlResolver = resolver
		urlResolverCleanup = func() { resolver.Close() }
	}
	var urlCacheDir string
	if urlResolver != nil {
		urlCacheDir = urlResolver.Dir()
	}

	runRes, renderCleanup, renderErr := RunPresentation(context.Background(), input, RenderOptions{
		OutputDir:            cfg.Storage.OutputDir,
		AllowedImagePaths:    imageAllowList(cfg.Images.AllowedBasePaths, urlCacheDir),
		TemplatesDir:         cfg.Templates.Dir,
		ResolvedTemplatePath: resolvedTemplatePath,
		StrictFit:            strictFit,
		OutputValidation:     outputValidation,
		AccentStrategy:       patterns.AccentStrategy(input.AccentStrategy),
		Partial:              partial,
		SVGStrategy:          string(cfg.SVG.Strategy),
		SVGScale:             cfg.SVG.Scale,
		SVGNativeCompat:      string(cfg.SVG.NativeCompatibility),
		MaxPNGWidth:          cfg.SVG.MaxPNGWidth,
		PreConvert: func() error {
			// Resolve any URL references (icon.url, image.url, background.url) by
			// downloading them to a session-scoped cache with SSRF protection.
			if urlResolver != nil {
				if urlFindings := resolveURLs(input.Slides, urlResolver); len(urlFindings) > 0 {
					preConvertErr = assetRefusal(urlFindings)
					return preConvertErr
				}
			}

			// Resolve relative asset paths (icon.path, content image_value.path,
			// shape_grid cell image.path, slide background.image) against the JSON
			// input directory. This must happen before convertPresentationSlides so
			// that downstream specs see absolute paths.
			//
			// Errors abort with an aggregated message; non-blocking warnings (e.g.
			// ICON_FILL_IGNORED_ON_INLINE) flow into inputWarnings so the user sees
			// them in the success output instead of having generation refused.
			if jsonPath != "-" || opts.BaseDir != "" {
				// Resolve relative assets against the deck's own directory, absolutized so
				// the base dir satisfies the absolute-path contract that the MCP base_dir
				// resolver enforces and that resolveIconInputPath's symlink-escape check
				// assumes. A raw filepath.Dir(jsonPath) leaves the base dir relative (".")
				// when -json is itself relative (e.g. `generate -json deck.json`), which
				// makes a valid relative icon *file path* falsely trip
				// ICON_PATH_SYMLINK_ESCAPE. validate already absolutizes via
				// validateBaseDir; sharing it keeps the two CLI surfaces in lockstep.
				inputDir := assetBaseDir
				assetFindings := resolveLocalAssetPaths(input.Slides, inputDir, imageAllowList(cfg.Images.AllowedBasePaths, urlCacheDir)...)
				if assetErr := assetRefusal(assetFindings); assetErr != nil {
					preConvertErr = assetErr
					return preConvertErr
				}
				for _, d := range newAuthoredPaths(input).diagnostics(assetFindings) {
					if d.Severity != diagnostics.SeverityError {
						inputWarnings = append(inputWarnings, fmt.Sprintf("%s at %s: %s", d.Code, d.Path, d.Message))
					}
				}
			}
			return nil
		},
	})
	defer renderCleanup()
	if renderErr != nil {
		// Preserve each historical error shape:
		//   - PreConvert (URL/asset) failures surface verbatim, as before.
		//   - strict_fit refusal carries its findings in the result.
		//   - output-validation strict failure aggregates blocking findings.
		if preConvertErr != nil {
			return writeJSONError(*deck, jsonOutputPath, preConvertErr)
		}
		switch e := renderErr.(type) {
		case *StrictFitRefusal:
			// The findings are reported once, in the result: the report when
			// one was asked for, else the summary runGenerate prints on
			// stdout (go-slide-creator-pikfw).
			if jsonOutputPath == "" {
				return e
			}
			return writeJSONErrorWithFindings(*deck, jsonOutputPath, e, e.Findings)
		case *OutputValidationFailure:
			blocking := e.Report.Blocking()
			msgs := make([]string, 0, len(blocking))
			for _, f := range blocking {
				msgs = append(msgs, f.Error())
			}
			return writeJSONError(*deck, jsonOutputPath, cliCoded(diagnostics.CodeOutputValidationError, "output validation failed (strict): %s", strings.Join(msgs, "; ")))
		default:
			return writeJSONError(*deck, jsonOutputPath, renderErr)
		}
	}

	// Unpack render results into the local names the rest of runJSONMode uses.
	templateLayouts := runRes.TemplateLayouts
	syntheticFiles := runRes.SyntheticFiles
	slideSpecs := runRes.SlideSpecs
	outputPath := runRes.OutputPath
	outputValidationFindings := runRes.OutputValidationFindings
	result := runRes.GenResult

	inputWarnings = append(inputWarnings, runRes.GridDiagWarnings...)
	inputWarnings = append(inputWarnings, runRes.ThemeOverrideWarnings...)
	inputWarnings = append(inputWarnings, themeFontSubstitutionWarnings(runRes.TemplateTheme)...)
	// Pre-validate chart/diagram data structures via svggen Validate().
	// Issues are collected as warnings so generation still proceeds.
	inputWarnings = append(inputWarnings, validateSlidesChartData(input.Slides)...)

	// Merge input-layer warnings with generation warnings
	allWarnings := append(inputWarnings, result.Warnings...)

	// Convert structured media failures to per-slide error details
	slideErrors := convertMediaFailures(result.MediaFailures)

	// Build success output
	allFitFindings := assembleGenerationFindings(input, runRes, jsonOutputPath != "" || opts.FitReport, opts.VerboseFit)

	// A chart or diagram that failed to render left a grey "Data unavailable"
	// box where the visual should be. That deck is not a result at any
	// strictness level: remove it and fail, instead of exiting 0 with the
	// failure visible only in a WARN line (go-slide-creator-gr64x).
	// Only what the generator reported counts here: a dry-render prediction of
	// the same failure would list the chart twice.
	if failed := diagramRenderFailures(result.FitFindings); len(failed) > 0 {
		_ = os.Remove(outputPath)
		lines := make([]string, 0, len(failed))
		for _, f := range failed {
			lines = append(lines, fmt.Sprintf("%s: %s", f.Path, f.Message))
		}
		return writeJSONErrorWithFindings(*deck, jsonOutputPath, fmt.Errorf(
			"generation failed: %s: %d chart/diagram(s) could not be rendered, so no deck was written — fix the type or data and rerun:\n  %s",
			patterns.ErrCodeDiagramRenderFailed, len(failed), strings.Join(lines, "\n  ")), failed)
	}

	// Build per-slide resolution summary
	slideResolutions := buildSlideResolutions(input.Slides, slideSpecs, templateLayouts, syntheticFiles,
		droppedPlaceholdersBySlide(allFitFindings))

	quality := computeQualityScoreWithLayouts(input.Slides, allWarnings, templateLayouts, allFitFindings...)
	evidence := &pipeline.QualityEvidence{ArtifactSHA256: result.ContentHash, SchemaValid: true, Generated: true, FitChecked: true, StructuralValid: !hasBlockingOutputFinding(outputValidationFindings), TotalSlides: result.SlideCount}
	evidence.Finalize()
	quality.Evidence = evidence
	output := JSONOutput{
		Success:                  renderSucceeded(allFitFindings, outputValidation),
		OutputPath:               outputPath,
		SlideCount:               result.SlideCount,
		ContentHash:              result.ContentHash,
		DurationMs:               time.Since(startTime).Milliseconds(),
		Warnings:                 allWarnings,
		SlideErrors:              slideErrors,
		Quality:                  quality,
		ValidationErrors:         result.ValidationErrors,
		FitFindings:              newAuthoredPaths(input).fitFindings(allFitFindings),
		Slides:                   slideResolutions,
		OutputValidationFindings: outputValidationFindings,
	}

	// A deck that still carries a refuse-class finding is a draft: say so in
	// the result, not only in quality.issues (go-slide-creator-k8u2t).
	blocking := cliBlockingReasons(allFitFindings)

	// Write JSON output if requested
	if jsonOutputPath != "" {
		applyCLIBlocking(&output, blocking)
		return writeJSONOutput(jsonOutputPath, output)
	}

	// Otherwise print summary to stdout. Surface every collected warning so the
	// human-readable CLI path is not silent about partial-mode dropped slides and
	// other non-fatal issues that the JSON path already reports via the
	// "warnings" field. Without this, --partial could drop slides with no message
	// (e.g. 44 inputs -> 41 outputs and nothing explaining the 3 that vanished).
	for _, w := range allWarnings {
		slog.Warn("generation warning", slog.String("detail", w))
	}

	// A hard content drop (a block whose placeholder is missing or already
	// filled) is source loss, not a warning: the JSON path answers
	// success:false, so the human path must not exit 0 on the same deck
	// (go-slide-creator-k3lyz).
	if !output.Success {
		var drops []string
		for _, f := range allFitFindings {
			if patterns.IsHardContentDrop(f) {
				drops = append(drops, fmt.Sprintf("%s: %s", f.Path, f.Message))
			}
		}
		return fmt.Errorf("generation failed: %s: %d author content block(s) dropped, so %s is incomplete; split the slide, choose a layout with a slot for each block, or retarget the placeholder:\n  %s",
			patterns.ErrCodeContentDropped, len(drops), outputPath, strings.Join(drops, "\n  "))
	}

	slog.Info("JSON conversion complete",
		"output", outputPath,
		"slides", result.SlideCount,
		"duration_ms", output.DurationMs,
	)

	// The result — above all where the deck was written — belongs on stdout,
	// not only in the INFO log line above on stderr (go-slide-creator-pikfw).
	// Same field names as the full report (--json-output-report), reduced to
	// what a caller needs to carry on.
	summary := JSONOutput{
		Success:     true,
		OutputPath:  outputPath,
		SlideCount:  result.SlideCount,
		ContentHash: result.ContentHash,
		DurationMs:  output.DurationMs,
		Warnings:    allWarnings,
	}
	applyCLIBlocking(&summary, blocking)
	return printGenerateSummary(summary)
}

// printGenerateSummary prints generate's one-line JSON result on stdout.
func printGenerateSummary(summary any) error {
	data, err := json.Marshal(summary)
	if err != nil {
		return fmt.Errorf("failed to marshal result: %w", err)
	}
	_, err = os.Stdout.Write(append(data, '\n'))
	return err
}

// writeJSONError writes an error response to JSON output or returns the error.
func writeJSONError(deck *PresentationInput, jsonOutputPath string, err error) error {
	var findings []patterns.FitFinding
	var loss *patterns.ValidationError
	if errors.As(err, &loss) && loss != nil && (loss.Code == patterns.ErrCodeTextTrimmed || loss.Code == patterns.ErrCodeReadabilityTrimmed || loss.Code == patterns.ErrCodeTableRowsTruncated || loss.Code == patterns.ErrCodeTextBelowReadableMin) {
		findings = []patterns.FitFinding{{ValidationError: *loss, Action: "refuse"}}
	}
	return writeJSONErrorWithFindings(deck, jsonOutputPath, err, findings)
}

func writeJSONErrorWithFindings(deck *PresentationInput, jsonOutputPath string, err error, findings []patterns.FitFinding) error {
	if jsonOutputPath == "" {
		return err
	}

	// The report carries the shared finding envelope beside generate's own
	// failure fields (go-slide-creator-fbft2).
	if writeErr := writeJSONDocument(jsonOutputPath, newGenerateFailure(deck, err, findings)); writeErr != nil {
		return fmt.Errorf("%v (also failed to write JSON output: %v)", err, writeErr)
	}

	return err
}

// sanitizeOutputFilename strips directory components from a user-supplied
// filename to prevent path-traversal attacks (e.g. "../../evil.pptx").
// It returns a bare filename with a .pptx suffix, defaulting to "output.pptx"
// when the input is empty or resolves to nothing useful.
func sanitizeOutputFilename(raw string) string {
	// filepath.Base strips all directory components:
	//   "../../evil.pptx"  → "evil.pptx"
	//   "/tmp/secret.pptx" → "secret.pptx"
	//   ""                 → "."
	name := filepath.Base(raw)
	if name == "" || name == "." || name == ".." {
		name = "output.pptx"
	}
	if !strings.HasSuffix(name, ".pptx") {
		name += ".pptx"
	}
	return name
}

// convertMediaFailures converts generator.MediaFailure records into
// SlideError structs for JSON output. Each MediaFailure represents a
// chart, diagram, image, or table that failed to render on a specific slide.
func convertMediaFailures(failures []generator.MediaFailure) []SlideError {
	if len(failures) == 0 {
		return nil
	}
	errors := make([]SlideError, len(failures))
	for i, f := range failures {
		errors[i] = SlideError{
			SlideNumber: f.SlideNum,
			ContentType: f.ContentType,
			DiagramType: f.DiagramType,
			Error:       f.Reason,
			Fallback:    f.Fallback,
		}
	}
	return errors
}

// writeJSONOutput writes a JSON output to file or stdout.
func writeJSONOutput(path string, output JSONOutput) error {
	return writeJSONDocument(path, output)
}

// writeJSONDocument writes any result document to path ("-" is stdout).
func writeJSONDocument(path string, output any) error {
	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal JSON output: %w", err)
	}

	if path == "-" {
		_, err = os.Stdout.Write(data)
		_, _ = os.Stdout.WriteString("\n")
	} else {
		err = os.WriteFile(path, append(data, '\n'), 0644) // #nosec G703 -- local CLI output path is explicitly selected by the user.
	}

	return err
}

// patternThemeFromDiag exposes template colors and the body font to pattern
// expanders for contrast and content-sized text measurement. Returns the zero
// ThemeInfo when no diagram context is available.
func patternThemeFromDiag(diagCtx *GridDiagramContext) types.ThemeInfo {
	if diagCtx == nil {
		return types.ThemeInfo{}
	}
	// Both theme fonts: a pattern sizes its heading-font text (the agenda and
	// next-steps numerals) in the title font the slide writes it in.
	return types.ThemeInfo{Colors: diagCtx.ThemeColors, ColorMap: diagCtx.ColorMap, BodyFont: diagCtx.FontFamily, TitleFont: diagCtx.TitleFont}
}
