// presentation_runner.go provides a reusable, in-memory render runner that
// drives the raw generation pipeline shared by the CLI `generate` path
// (runJSONMode) and the MCP `generate_presentation` path (handleGenerate).
//
// Both call sites perform their own boundary validation, error shaping, and
// response construction (which differ on purpose: the CLI returns Go errors /
// writes a JSON file, while MCP returns structured diagnostics with
// idempotency). The steps in between — template resolution, template analysis,
// canonical layout resolution, strict_fit evaluation, rhythm-grid resolution,
// slide conversion, generation, and output validation — are identical in
// ordering and semantics. RunPresentation captures exactly that shared middle
// so a compiled, in-memory *deckinput.PresentationInput can be fed through the
// same gates without round-tripping raw JSON to disk.
//
// The runner assumes the caller has already:
//   - parsed the input into a *deckinput.PresentationInput,
//   - applied deck-level defaults (applyDefaults),
//   - resolved named style settings (resolveInputNamedSettings*),
//   - expanded any structure block into flat slides,
//   - run boundary validation (design mode, emoji, enums, unknown keys),
//   - resolved URL and relative asset references on the slides.
//
// It then runs the raw generation pipeline and returns the artifact path plus
// the findings/warnings each caller folds into its own response shape.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// RenderOptions carries the render-time knobs both call sites already compute.
// Zero values are chosen so the strictest, default behaviour is the default:
// StrictFit defaults to "warn" semantics only when set; OutputValidation
// defaults to "strict" when empty (see RunPresentation).
type RenderOptions struct {
	// OutputDir is the directory the .pptx is written into. Created if missing.
	OutputDir string
	// OutputFilename overrides input.OutputFilename when non-empty. The value
	// is sanitized for path traversal.
	OutputFilename string
	// TemplatesDir is the template search directory passed to resolveTemplatePath.
	TemplatesDir string
	// TemplateCache shares analysis with discovery/validation in a server.
	TemplateCache types.TemplateCache
	// ResolvedTemplatePath, when non-empty, is a template FILE the caller has
	// already resolved and vetted — the MCP template_path guard, or the CLI
	// resolving a deck's template_path against the input JSON's directory
	// (go-slide-creator-ydbk). It takes precedence over input.Template, whose
	// name-only lookup cannot express a bring-your-own template.
	ResolvedTemplatePath string

	// StrictFit is the text-fit gate mode: "off", "warn", or "strict".
	// Empty is treated as "warn" to match the historical CLI/MCP default.
	StrictFit string
	// OutputValidation is the post-generation validation mode: "off", "warn",
	// or "strict". Empty is treated as "strict" — the standing default
	// guarantee that every successful render passes output validation.
	OutputValidation string

	// AccentStrategy is the deck accent rotation strategy.
	AccentStrategy patterns.AccentStrategy

	// Partial drops failing slides instead of aborting (CLI --partial).
	Partial bool

	// AllowedImagePaths restricts local image / background paths to these
	// roots (config Images.AllowedBasePaths plus any URL download cache).
	// Empty means unrestricted apart from the traversal check.
	AllowedImagePaths []string

	// SVG strategy / scaling knobs mirrored from config.Config.SVG so the
	// runner does not depend on a particular config plumbing.
	SVGStrategy     string
	SVGScale        float64
	SVGNativeCompat string
	MaxPNGWidth     int

	// PreConvert, when non-nil, runs AFTER template analysis, canonical layout
	// resolution, and the strict_fit gate, but BEFORE rhythm-grid resolution and
	// slide conversion. This is the point where the CLI path resolves
	// URL / relative-asset references on input.Slides, so callers can
	// keep that step in that position (preserving error-precedence
	// ordering) instead of running it before RunPresentation. Returning an error
	// aborts the run; the error is surfaced verbatim to the caller.
	PreConvert func() error
}

// RenderResult bundles everything the callers need to build their responses.
type RenderResult struct {
	// OutputPath is the absolute/relative path the .pptx was written to.
	OutputPath string
	// Overwrote reports that a file already existed at OutputPath and this
	// render replaced it (go-slide-creator-tngh).
	Overwrote bool
	// TableContinuations lists the tables that did not fit their frame and
	// continue on a slide of their own, in the order they were made.
	TableContinuations []tableContinuation
	TemplatePath       string
	TemplateHash       string
	// GenResult is the raw generator output (slide count, hash, warnings,
	// media failures, fit findings, contrast swaps, validation errors).
	GenResult *generator.GenerationResult
	// SlideSpecs are the converted generator specs (for slide-resolution summaries).
	SlideSpecs []generator.SlideSpec

	// TemplateLayouts / SyntheticFiles / dimensions / theme are returned so
	// callers can build slide-resolution summaries and fit reports without
	// re-analyzing the template.
	TemplateLayouts  []types.LayoutMetadata
	SyntheticFiles   map[string][]byte
	SlideWidth       int64
	SlideHeight      int64
	TemplateMetadata *types.TemplateMetadata
	TemplateTheme    types.ThemeInfo

	// Findings collected during the run, in the same buckets the callers merge.
	SynthesisFindings  []patterns.FitFinding // template-level synthesis
	StrictFitFindings  []patterns.FitFinding // text-fit (warn mode) findings
	GridDiagWarnings   []string              // slide-conversion warnings
	GridVisualFindings []patterns.FitFinding // diagram narrow-cell etc.

	// OutputValidationFindings is the post-generation validation report's findings.
	OutputValidationFindings []pptx.Finding

	// ThemeOverrideWarnings are the advisories ThemeInfo.ApplyOverride produced
	// (e.g. a replacement font that is not embedded in the template and may
	// substitute at render time). Callers surface them as deck warnings.
	ThemeOverrideWarnings []string
}

// RunPresentation executes the shared raw generation pipeline in memory.
//
// It does NOT mutate observable behaviour of either caller: the ordering and
// semantics of each step mirror the inline code in runJSONMode and
// handleGenerate. The first error returned aborts at the same point the
// inline code would have. Strict output validation is the default (empty
// OutputValidation => "strict").
//
// ctx is forwarded to generator.Generate. cleanup must be called by the caller
// (it releases the resolved template path).
// runnerTemplatePath returns the .pptx the render should use: the caller's
// already-vetted path when it supplied one (a bring-your-own template reached
// through the MCP template_path guard or the CLI's deck-relative resolution,
// go-slide-creator-ydbk), otherwise the registered-name lookup. The cleanup is
// a no-op except for an embedded template extracted to a temp file.
func runnerTemplatePath(name string, opts RenderOptions) (string, func(), error) {
	noop := func() {}
	if opts.ResolvedTemplatePath != "" {
		return opts.ResolvedTemplatePath, noop, nil
	}
	resolved, cleanup, err := resolveTemplatePath(name, opts.TemplatesDir)
	if err != nil {
		return "", noop, templateNotFound(name, opts.TemplatesDir)
	}
	return resolved, cleanup, nil
}

// runnerModes are the strict-fit and output-validation modes of a render,
// defaulted.
func runnerModes(opts RenderOptions) (strictFit, outputValidation string) {
	strictFit, outputValidation = opts.StrictFit, opts.OutputValidation
	if strictFit == "" {
		strictFit = "warn"
	}
	if outputValidation == "" {
		outputValidation = "strict"
	}
	return strictFit, outputValidation
}

// resolveRunnerGrid resolves the deck-level rhythm grid, nil when the deck
// configures none.
func resolveRunnerGrid(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) (*resolvedGrid, error) {
	if input.Grid == nil {
		return nil, nil
	}
	if err := rhythmGridRefusal(input.Grid); err != nil {
		return nil, err
	}
	return resolveGrid(input.Grid, layouts, slideWidth, slideHeight), nil
}

// runnerOutputPath is where the deck is written: the caller's filename over
// the deck's own, sanitized to prevent path traversal.
func runnerOutputPath(input *PresentationInput, opts RenderOptions) string {
	outputFilename := sanitizeOutputFilename(input.OutputFilename)
	if opts.OutputFilename != "" {
		outputFilename = sanitizeOutputFilename(opts.OutputFilename)
	}
	return filepath.Join(opts.OutputDir, outputFilename)
}

// runnerFrameFindings are the findings the frame ladder weighs before it
// lowers a slide: the deck's fit findings, the text-fit ones, the grid visual
// ones and what generation itself reported.
func runnerFrameFindings(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, theme *types.ThemeInfo, strict, visual []patterns.FitFinding, gen *generator.GenerationResult) []patterns.FitFinding {
	found := collectFitFindings(input, layouts, slideWidth, slideHeight, theme)
	found = append(found, strict...)
	found = append(found, visual...)
	if gen != nil {
		found = append(found, gen.FitFindings...)
	}
	return found
}

// ctxDone reports a cancelled or expired context; a nil context never is.
func ctxDone(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

func RunPresentation(ctx context.Context, input *PresentationInput, opts RenderOptions) (res RenderResult, cleanup func(), err error) {
	cleanup = func() {}

	strictFit, outputValidation := runnerModes(opts)

	// Create output directory.
	if mkErr := os.MkdirAll(opts.OutputDir, 0o755); mkErr != nil {
		return res, cleanup, fmt.Errorf("failed to create output directory: %w", mkErr)
	}

	// Resolve template path using the shared search path (flag, env, home, cwd,
	// embedded), unless the caller already vetted a file path of its own.
	templatePath, templateCleanup, tplErr := runnerTemplatePath(input.Template, opts)
	if tplErr != nil {
		return res, cleanup, tplErr
	}
	cleanup = templateCleanup
	res.TemplatePath = templatePath
	styleReader, analysis, analysisErr := loadRenderTemplate(templatePath, opts.TemplateCache)
	if analysisErr != nil {
		return res, cleanup, analysisErr
	}
	defer styleReader.Close()
	res.TemplateHash = analysis.Hash
	templateLayouts, slideWidth, slideHeight := analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight
	templateMetadata, templateTheme := analysis.Metadata, analysis.Theme
	synthesisFindings := template.AnalysisFindings(analysis)
	synthesisFindings = append(synthesisFindings, previewFontFindings(analysis.Theme, analysis.Layouts)...)
	syntheticFiles := analysis.SyntheticFiles()
	res.TemplateLayouts = templateLayouts
	res.SyntheticFiles = syntheticFiles
	res.SlideWidth = slideWidth
	res.SlideHeight = slideHeight
	res.TemplateMetadata = templateMetadata

	// Apply the deck's theme_override to the resolved theme BEFORE anything
	// derives colours from it. The chart data palette and the svggen theme
	// colours both resolve scheme names through this struct, so resolving them
	// against the pre-override theme painted chart series in the template's
	// original palette while the artifact's theme part carried the override
	// (go-slide-creator-p327). The generator applies the same override to the
	// theme part itself, so the two now agree.
	var themeOverrideWarnings []string
	if input.ThemeOverride != nil {
		templateTheme, themeOverrideWarnings = templateTheme.ApplyOverride(input.ThemeOverride.ToThemeOverride())
	}
	res.TemplateTheme = templateTheme
	res.SynthesisFindings = synthesisFindings
	res.ThemeOverrideWarnings = themeOverrideWarnings

	// A request whose client has gone away stops here and between phases
	// instead of running every phase to the end (go-slide-creator-zvrcr).
	if ctxErr := ctxDone(ctx); ctxErr != nil {
		return res, cleanup, ctxErr
	}

	// Resolve canonical layout names to concrete layout IDs.
	resolveCanonicalLayoutIDs(input.Slides, templateLayouts)

	// An enum value outside its set is refused by every render, as validation
	// reports it. generate and generate_presentation check it when they parse
	// the deck; a compiled DeckSpec reaches the runner without that check, so a
	// raw_json2pptx slide with transition "teleport" rendered with the value
	// silently ignored. Partial mode renders what it can.
	if refusal := enumRefusalUnlessPartial(input, opts.Partial); refusal != nil {
		return res, cleanup, refusal
	}

	// Text-fit checking via strict_fit. Runs AFTER template analysis and
	// canonical-layout resolution so shape_grid fit checks resolve against the
	// SAME layout-aware bounds generation renders. Strict mode aborts on
	// refuse-class findings; the caller reports them (they are part of
	// each caller's error shape).
	strictFindings, strictErr := runnerStrictFit(input, strictFit, templateLayouts, slideWidth, slideHeight, &templateTheme)
	if strictErr != nil {
		return res, cleanup, strictErr
	}
	res.StrictFitFindings = append(res.StrictFitFindings, strictFindings...)

	// Caller-supplied pre-conversion step (e.g. URL / relative-asset resolution
	// on input.Slides). Runs in the position the CLI path uses,
	// so error precedence matches.
	if opts.PreConvert != nil {
		if hookErr := opts.PreConvert(); hookErr != nil {
			return res, cleanup, hookErr
		}
	}

	if ctxErr := ctxDone(ctx); ctxErr != nil {
		return res, cleanup, ctxErr
	}

	// Resolve deck-level rhythm grid when configured.
	rhythmGrid, gridErr := resolveRunnerGrid(input, templateLayouts, slideWidth, slideHeight)
	if gridErr != nil {
		return res, cleanup, gridErr
	}

	// Convert typed slides to generator specs.
	dataPalette := resolveDataPalette(templateMetadata, templateTheme.Colors)
	diagCtx := &GridDiagramContext{
		TableStyleResolver: styleReader,
		ThemeColors:        templateTheme.Colors,
		ColorMap:           templateTheme.ColorMap,
		DataPalette:        dataPalette,
		FontFamily:         templateTheme.BodyFont,
		TitleFont:          templateTheme.TitleFont,
		ViewingMode:        tokens.ParseViewingMode(input.ViewingMode),
		ThemeOverride:      input.ThemeOverride.ToThemeOverride(),
	}
	// A slide generation refuses at the full frame scale is converted again one
	// ladder step lower (shapegrid.FrameStepScale), down to the pre-frame
	// behaviour, so a canvas never loses a slide because of its framing
	// (go-slide-creator-8gvch).
	frameSteps := &frameStepLadder{layouts: templateLayouts, slideW: slideWidth, slideH: slideHeight}
	strictFitNow := func() []patterns.FitFinding {
		if strictFit == "off" {
			return nil
		}
		found, _ := evaluateStrictFit(input, strictFit, templateLayouts, slideWidth, slideHeight, &templateTheme)
		return found
	}
	var (
		genResult   *generator.GenerationResult
		genErr      error
		outputCheck outputValidationRun
	)
	// A retry after a generation that succeeded has already written the deck;
	// when a later attempt is refused that file is not the deck the caller
	// asked for, so the guard puts the destination back as it was
	// (go-slide-creator-4ip3c).
	guard := newOutputGuard(runnerOutputPath(input, opts))
	defer guard.restoreOnError(&err)
	for {
		if ctxErr := ctxDone(ctx); ctxErr != nil {
			return res, cleanup, ctxErr
		}
		frameSteps.apply(input.Slides)
		slideSpecs, gridDiagWarnings, gridVisualFindings, convErr := convertPresentationSlides(input.Slides, slideConversion{Layouts: templateLayouts, SlideWidth: slideWidth, SlideHeight: slideHeight, Metadata: templateMetadata, RhythmGrid: rhythmGrid, AccentStrategy: opts.AccentStrategy, DiagCtx: diagCtx, Partial: opts.Partial})
		// The structural verdict validate reports: generation refuses what
		// validation rejects, with the same findings (go-slide-creator-9k5fh).
		// The conversion's own refusal, when it made one, stays in the chain for
		// the callers that read its type. Partial mode renders what it can
		// instead, and reports each slide it skips.
		refusal := structuralRefusalUnlessPartial(input, templateLayouts, templateTheme, templateMetadata, slideWidth, slideHeight, convErr, opts.Partial)
		if continueConvertedRefusal(input, refusal, convErr, frameSteps, &res) {
			continue
		}
		if refusal != nil {
			return res, cleanup, refusal
		}
		if convErr != nil {
			return res, cleanup, fmt.Errorf("invalid slide specification: %w", convErr)
		}
		res.SlideSpecs = slideSpecs
		res.GridDiagWarnings = append(gridDiagWarnings, twoColumnNotes(input)...)
		res.GridVisualFindings = gridVisualFindings

		// Determine output filename — sanitize to prevent path traversal.
		outputPath := runnerOutputPath(input, opts)
		res.OutputPath = outputPath

		// Build the generation request: the slides with the merged footer/chrome
		// configuration and theme override every render path uses.
		genReq := deckGenerationRequest(input, slideSpecs, templateLayouts, generator.GenerationRequest{
			TemplatePath:      templatePath,
			OutputPath:        outputPath,
			SVGStrategy:       opts.SVGStrategy,
			SVGScale:          opts.SVGScale,
			SVGNativeCompat:   opts.SVGNativeCompat,
			MaxPNGWidth:       opts.MaxPNGWidth,
			SyntheticFiles:    syntheticFiles,
			StrictFit:         strictFit,
			DataPalette:       dataPalette,
			AllowedImagePaths: opts.AllowedImagePaths,
			// A block the slide would drop refuses the deck before a file is
			// written, as validation reports it (go-slide-creator-ni65k). Partial
			// mode renders what it can; output_validation off keeps its opt-out.
			RefuseDroppedContent: outputValidation == "strict" && !opts.Partial,
		})

		// Hold the target path for the whole write, because the content hash is read
		// back OFF THE FILE after generation. Without this, two renders aimed at one
		// path interleave and a caller gets a content_hash that matches nothing on
		// disk — which makes submit_visual_review and the thumbnail cache
		// unsatisfiable (go-slide-creator-tngh).
		res.Overwrote = guard.existed
		// Output validation reads the finished temporary archive, before it is
		// renamed onto the output path: a deck strict mode rejects never replaces
		// a good deck there and is never left behind (go-slide-creator-kw2tq).
		outputCheck = outputValidationRun{}
		if outputValidation != "off" {
			genReq.BeforeCommit = outputCheck.beforeCommit(outputValidation)
		}
		unlock := lockOutputPath(outputPath)
		genResult, genErr = generateSkippingRefusedSlides(ctx, input, &genReq, templateLayouts, gridVisualFindings, opts.Partial, &res, frameSteps)
		unlock()
		if errors.Is(genErr, errFrameRetry) {
			continue
		}
		if genErr == nil && frameSteps.retryBlocked(genReq.Slides, authoredSlideMap(len(input.Slides), gridVisualFindings), func() []patterns.FitFinding {
			return runnerFrameFindings(input, templateLayouts, slideWidth, slideHeight, &templateTheme, strictFitNow(), gridVisualFindings, genResult)
		}) {
			guard.written = true
			continue
		}
		break
	}
	// The text-fit findings were measured before the ladder moved a slide or a
	// continuation was inserted; they describe the slides as now written.
	if frameSteps.moved() {
		res.StrictFitFindings = strictFitNow()
	}
	if genErr != nil {
		return res, cleanup, outputCheck.failure(genErr, &res)
	}
	res.GenResult = genResult
	res.OutputValidationFindings = outputCheck.findings(res.OutputValidationFindings)

	return res, cleanup, nil
}

// outputGuard remembers what was at the output path before a run, so a run
// that ends refused leaves neither a deck of its own nor a lost earlier one.
type outputGuard struct {
	path    string
	existed bool
	prior   []byte
	// written is set when an attempt committed a deck that a retry then
	// replaced or a refusal followed.
	written bool
}

func newOutputGuard(path string) *outputGuard {
	g := &outputGuard{path: path}
	if data, err := os.ReadFile(path); err == nil { // #nosec G304 -- the runner's own output path
		g.existed, g.prior = true, data
	}
	return g
}

// restoreOnError restores the destination when the run ends in err.
func (g *outputGuard) restoreOnError(err *error) {
	if *err != nil {
		g.restore()
	}
}

// restore puts the destination back as it was when an attempt of this run
// committed a deck: the earlier file is rewritten, or the new one removed.
func (g *outputGuard) restore() {
	if g == nil || !g.written {
		return
	}
	if g.existed {
		_ = os.WriteFile(g.path, g.prior, 0o644) // #nosec G306 -- a deck, as generation writes it
		return
	}
	_ = os.Remove(g.path)
}

// continueConvertedRefusal answers a refusal the conversion step made (a table
// the frame cannot hold, text below the floor) with a continuation slide
// instead of failing the deck (go-slide-creator-vbs4p). It reports whether it
// changed the deck, so the caller converts it again.
func continueConvertedRefusal(input *PresentationInput, refusal, convErr error, ladder *frameStepLadder, res *RenderResult) bool {
	cause := refusal
	if cause == nil {
		cause = convErr
	}
	if cause == nil {
		return false
	}
	loss := generationRefusal(cause)
	if loss == nil {
		loss = patternBodyRefusal(cause)
	}

	if loss == nil {
		// A chart with no room for its plot on a short frame gets a slide of
		// its own.
		if idx, path, ok := chartTooSmallRefusal(refusal, convErr); ok {
			return continueChartAlone(input, idx, path, ladder, res)
		}
		return false
	}
	idx := slidepath.SlideIndex(loss.Path)
	return idx >= 0 && continueRefusedContent(input, idx, idx, loss, ladder, res)
}

// enumRefusalUnlessPartial is deckEnumRefusal, skipped in partial mode, which
// renders what it can.
func enumRefusalUnlessPartial(input *PresentationInput, partial bool) error {
	if partial {
		return nil
	}
	return deckEnumRefusal(input)
}

// structuralRefusalUnlessPartial is deckStructuralRefusal, skipped in partial
// mode, which renders what it can and reports each slide it skips.
func structuralRefusalUnlessPartial(input *PresentationInput, layouts []types.LayoutMetadata, theme types.ThemeInfo, metadata *types.TemplateMetadata, slideWidth, slideHeight int64, convErr error, partial bool) error {
	if partial {
		return nil
	}
	return deckStructuralRefusal(input, layouts, theme, metadata, slideWidth, slideHeight, convErr)
}

// runnerStrictFit runs the strict_fit text-fit check. It returns the findings
// and, when strict mode refuses, a *StrictFitRefusal; mode "off" checks nothing.
func runnerStrictFit(input *PresentationInput, strictFit string, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, theme *types.ThemeInfo) ([]patterns.FitFinding, error) {
	if strictFit == "off" {
		return nil, nil
	}
	rawFindings, refuseErr := evaluateStrictFit(input, strictFit, layouts, slideWidth, slideHeight, theme)
	if refuseErr != nil {
		return nil, &StrictFitRefusal{Findings: rawFindings, Err: refuseErr}
	}
	return rawFindings, nil
}

// outputValidationRun carries what the output-validation hook saw while the
// generator wrote the deck: the report, the validation error, or the rejection.
type outputValidationRun struct {
	report *pptx.Report
	valErr error
	reject *OutputValidationFailure
}

// findings is what output validation reported, else prior.
func (o *outputValidationRun) findings(prior []pptx.Finding) []pptx.Finding {
	if o.report == nil {
		return prior
	}
	return o.report.Findings
}

// failure is the error RunPresentation returns for a failed generation: the
// output-validation rejection or error when that is what stopped it (a
// rejection also puts its findings on res), else genErr itself.
func (o *outputValidationRun) failure(genErr error, res *RenderResult) error {
	switch {
	case o.reject != nil && errors.Is(genErr, o.reject):
		res.OutputValidationFindings = o.reject.Report.Findings
		return o.reject
	case o.valErr != nil && errors.Is(genErr, o.valErr):
		return o.valErr
	}
	return genErr
}

// beforeCommit is the generator's BeforeCommit hook: it validates the finished
// temporary archive and, in strict mode, rejects an invalid one.
func (o *outputValidationRun) beforeCommit(outputValidation string) func(tempPath string) error {
	return func(tempPath string) error {
		report, err := pptx.ValidateOutputFile(tempPath)
		if err != nil {
			o.valErr = fmt.Errorf("output validation failed: %w", err)
			return o.valErr
		}
		o.report = report
		if outputValidation == "strict" && !report.IsValid() {
			o.reject = &OutputValidationFailure{Report: report}
			return o.reject
		}
		return nil
	}
}

func loadRenderTemplate(path string, cache types.TemplateCache) (*template.Reader, *types.TemplateAnalysis, error) {
	reader, err := template.OpenTemplate(path)
	if err != nil {
		return nil, nil, fmt.Errorf("open template for table styles: %w", err)
	}
	analysis, err := analyzeAndInstallFonts(path, cache)
	if err != nil {
		_ = reader.Close()
		return nil, nil, fmt.Errorf("analyze template: %w", err)
	}
	return reader, analysis, nil
}

// deckEnumRefusal is the refusal for a deck with an enum value outside its
// set: the findings validation reports for it. nil when every value is known.
func deckEnumRefusal(input *PresentationInput) error {
	enumErrs := checkInputEnumValues(input)
	if len(enumErrs) == 0 {
		return nil
	}
	ds := diagnostics.FromValidationErrors(enumErrs)
	msgs := make([]string, 0, len(ds))
	for _, d := range ds {
		msgs = append(msgs, d.Message)
	}
	return newDeckRefusal("invalid slide specification: "+strings.Join(msgs, "; "), ds)
}

// StrictFitRefusal is returned when strict_fit=strict encounters a refuse-class
// finding. Callers unwrap it to preserve their distinct error-shaping (the CLI
// puts the findings in its JSON result; MCP emits structured diagnostics).
type StrictFitRefusal struct {
	Findings []patterns.FitFinding
	Err      error
}

func (e *StrictFitRefusal) Error() string { return e.Err.Error() }
func (e *StrictFitRefusal) Unwrap() error { return e.Err }

// OutputValidationFailure is returned when output_validation=strict finds
// blocking issues. Callers unwrap the report to build their error response.
type OutputValidationFailure struct {
	Report *pptx.Report
}

func (e *OutputValidationFailure) Error() string {
	blocking := e.Report.Blocking()
	if len(blocking) == 0 {
		return "output validation failed (strict)"
	}
	return fmt.Sprintf("output validation failed (strict): %d blocking finding(s): %s", len(blocking), describeBlockingFindings(blocking))
}

// describeBlockingFindings names the first blocking findings by code and part,
// so a refusal says what blocked and where, not only how many
// (go-slide-creator-2r8du).
func describeBlockingFindings(blocking []pptx.Finding) string {
	const shown = 3
	parts := make([]string, 0, shown+1)
	for i, f := range blocking {
		if i == shown {
			parts = append(parts, fmt.Sprintf("and %d more", len(blocking)-shown))
			break
		}
		s := f.Code
		if f.Path != "" {
			s += " in " + f.Path
		}
		if f.SlideIndex >= 0 {
			s += fmt.Sprintf(" (slide %d)", f.SlideIndex+1)
		}
		parts = append(parts, s+": "+f.Message)
	}
	return strings.Join(parts, "; ")
}
