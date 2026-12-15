package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/fitfindings"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textdist"
	"github.com/sebahrens/json2pptx/internal/types"
)

// dryRunOutput is the top-level JSON printed to stdout in dry-run mode and
// returned by the validate_input MCP tool on the success path. Every warning,
// error, validation finding, and fit finding is folded into the single Findings
// envelope by buildFindingsEnvelope; the legacy parallel arrays
// (warnings/errors/validation_warnings/diagnostics/fit_findings) have been
// removed from the wire. The structural fields (counts, slides) are preserved.
// See docs/AGENT_DIAGNOSTICS.md for the envelope contract.
type dryRunOutput struct {
	Valid        bool          `json:"valid"`
	SlideCount   int           `json:"slide_count"`
	ChartCount   int           `json:"chart_count"`
	DiagramCount int           `json:"diagram_count"`
	TableCount   int           `json:"table_count"`
	ShapeCount   int           `json:"shape_count"`
	Slides       []dryRunSlide `json:"slides"`

	// Findings is the single agent-facing diagnostic surface: a FindingEnvelope
	// carrying every warning, error, validation finding, and fit finding for the
	// deck. It is populated by buildFindingsEnvelope just before serialization,
	// so a freshly built dryRunOutput (e.g. a unit test that calls
	// validateSlidesAgainstTemplate directly) carries an empty envelope and
	// populates the Diagnostics/FitFindings accumulators instead.
	Findings diagnostics.FindingEnvelope `json:"legacy_findings"`

	// ResponseFingerprint is a sha256 hex digest of the canonical JSON of this
	// response with the field zeroed. Agents may use it as a cache key.
	ResponseFingerprint string `json:"response_fingerprint,omitempty"`

	// Diagnostics and FitFindings are internal accumulators that
	// buildFindingsEnvelope folds into Findings. They are never serialized — the
	// wire carries only the Findings envelope. Diagnostics is the complete
	// superset of every warning, error, and validation finding produced during
	// validation.
	Diagnostics []diagnostics.Diagnostic `json:"-"`
	FitFindings []patterns.FitFinding    `json:"-"`

	// verdictOnly asks validateSlidesAgainstTemplate for its verdict alone:
	// the per-placeholder capacity report and the title-fit advisories, which
	// measure text and decide nothing, are skipped. Generation sets it when
	// it reads the verdict before converting a deck.
	verdictOnly bool

	// Envelope metadata captured during validation and stamped onto Findings by
	// buildFindingsEnvelope.
	subcommand  string
	template    string
	inputSHA256 string

	// deck is the decoded deck the findings are about. Findings leave through
	// authoredFindings, which addresses each to the deck the author wrote.
	deck *PresentationInput
}

// authoredFindings is every accumulated finding of the answer — diagnostics,
// then fit findings — addressed to the authored deck (authoredPaths) and
// deduplicated. It is the one list both the success envelope and the error
// envelope are built from.
func (o *dryRunOutput) authoredFindings() []diagnostics.Diagnostic {
	ds := make([]diagnostics.Diagnostic, 0, len(o.Diagnostics)+len(o.FitFindings))
	ds = append(ds, o.Diagnostics...)
	ds = append(ds, diagnostics.FromFitFindings(o.FitFindings)...)
	return dedupeDiagnostics(newAuthoredPaths(o.deck).diagnostics(ds))
}

// buildFindingsEnvelope folds the accumulated Diagnostics and FitFindings into
// the single Findings envelope. Call it exactly once, just before serialization;
// the error-severity findings determine Findings.OK.
//
// The combined diagnostics are stably sorted by descending severity so
// findings[0] is the highest-severity issue — the "most important fix first"
// invariant documented in the skill FINDINGS.md. Within a severity the original
// order is preserved (validation diagnostics in document order, then fit
// findings in their canonical order), keeping output deterministic.
func (o *dryRunOutput) buildFindingsEnvelope() {
	ds := o.authoredFindings()
	sort.SliceStable(ds, func(i, j int) bool {
		return severityRank(ds[i].Severity) < severityRank(ds[j].Severity)
	})
	o.Findings = diagnostics.BuildEnvelope(diagnostics.EnvelopeOptions{
		Subcommand:  o.subcommand,
		Template:    o.template,
		InputSHA256: o.inputSHA256,
	}, ds)
}

// dedupeDiagnostics collapses findings that say the same thing about the same
// place. Two detectors can legitimately notice one fact — a table's row count is
// checked by the validator AND by the fit report — and the deck then carried it
// twice, once as a warning and once as an info, so an agent filtering by
// severity saw the same table in two different work lists
// (go-slide-creator-7xyy).
//
// Identity is (code, path, message, placeholder marker): same words about the
// same field with the same registered placeholder provenance. The
// survivor is the richer record — a remediation, then a next_tool_call, then the
// higher severity — so nothing actionable is lost to the collapse. Order is
// otherwise preserved.
func dedupeDiagnostics(ds []diagnostics.Diagnostic) []diagnostics.Diagnostic {
	type key struct{ code, path, message, placeholder string }
	seen := make(map[key]int, len(ds))
	out := make([]diagnostics.Diagnostic, 0, len(ds))
	for _, d := range ds {
		k := key{d.Code, d.Path, d.Message, placeholderMarkerIdentity(d.Details)}
		if idx, ok := seen[k]; ok {
			if richerDiagnostic(d, out[idx]) {
				out[idx] = d
			}
			continue
		}
		seen[k] = len(out)
		out = append(out, d)
	}
	return out
}

// richerDiagnostic reports whether candidate carries more for an agent to act on
// than incumbent.
func richerDiagnostic(candidate, incumbent diagnostics.Diagnostic) bool {
	if (candidate.Fix != nil) != (incumbent.Fix != nil) {
		return candidate.Fix != nil
	}
	if (candidate.NextToolCall != nil) != (incumbent.NextToolCall != nil) {
		return candidate.NextToolCall != nil
	}
	return severityRank(candidate.Severity) < severityRank(incumbent.Severity)
}

// severityRank orders diagnostics for the findings envelope: error before
// warning before info.
func severityRank(s diagnostics.Severity) int {
	switch s {
	case diagnostics.SeverityError:
		return 0
	case diagnostics.SeverityWarning:
		return 1
	default:
		return 2
	}
}

// dryRunSlide describes one slide in the dry-run report.
type dryRunSlide struct {
	SlideNumber  int                 `json:"slide_number"`
	Title        string              `json:"title,omitempty"`
	LayoutID     string              `json:"layout_id"`
	LayoutName   string              `json:"layout_name,omitempty"`
	Placeholders []dryRunPlaceholder `json:"placeholders"`
	ShapeCount   int                 `json:"shape_count,omitempty"`
	Warnings     []string            `json:"warnings,omitempty"`
}

// dryRunPlaceholder describes a placeholder mapping in the dry-run report.
type dryRunPlaceholder struct {
	PlaceholderID string `json:"placeholder_id"`
	ContentType   string `json:"content_type"`
	MaxChars      int    `json:"max_chars,omitempty"`
	Truncated     bool   `json:"truncated,omitempty"`
	TruncateAt    int    `json:"truncate_at,omitempty"`
}

func runJSONDryRunWithOptions(jsonPath, templateOverride, templatesDir, configPath, designModeOverride string, strictUnknownKeys bool, opts generationOptions, writer io.Writer) error {
	opts = effectiveGenerationOptions([]generationOptions{opts})

	var input PresentationInput
	output := dryRunOutput{
		Valid:      true,
		Slides:     []dryRunSlide{},
		subcommand: "generate -dry-run",
		deck:       &input,
	}

	// Read JSON input
	var inputData []byte
	var err error
	if jsonPath == "-" {
		inputData, err = io.ReadAll(os.Stdin)
	} else {
		inputData, err = os.ReadFile(jsonPath)
	}
	if err != nil {
		output.Valid = false
		output.Diagnostics = append(output.Diagnostics, diagnostics.Diagnostic{
			Code: "READ_FAILED", Message: fmt.Sprintf("failed to read JSON input: %v", err),
			Severity: diagnostics.SeverityError,
		})
		return writeDryRunOutputTo(output, writer)
	}
	output.inputSHA256 = diagnostics.ComputeInputSHA256(inputData)

	parsed, parseDiag := decodeDryRunInput(inputData)
	if parseDiag != nil {
		output.Valid = false
		output.Diagnostics = append(output.Diagnostics, *parseDiag)
		return writeDryRunOutputTo(output, writer)
	}
	input = *parsed

	// CLI --template override wins over the JSON field, exactly as
	// parseJSONInput applies it for the real run, so a dry run validates the
	// template the render would use (go-slide-creator-s1uvj.20).
	if templateOverride != "" {
		input.Template = strings.TrimSuffix(templateOverride, ".pptx")
	}
	applyConfiguredDefaultTemplate(&input)

	// CLI --design-mode override wins over the JSON field.
	if designModeOverride != "" {
		input.DesignMode = designModeOverride
	}

	applyDefaults(&input)
	output.template = input.Template

	// Load configuration (config file + env overrides) before resolving
	// template-dependent settings, so named-style resolution and template
	// lookup share one effective templates dir. config.Load is always called
	// (even with an empty path) so environment overrides apply without --config.
	// An empty templatesDir means --templates-dir was not explicitly set, so the
	// config-file/env/default value is preserved.
	setDeploymentConfigPath(configPath)
	cfg, err := config.Load(configPath)
	if err != nil {
		output.Valid = false
		output.Diagnostics = append(output.Diagnostics, diagnostics.Diagnostic{
			Code: "SETTINGS_ERROR", Message: fmt.Sprintf("failed to load config: %v", err),
			Severity: diagnostics.SeverityError,
		})
		return writeDryRunOutputTo(output, writer)
	}
	if templatesDir != "" {
		cfg.Templates.Dir = templatesDir
	}

	// Resolve named style references from template settings (shared with MCP).
	resolveInputNamedSettingsForDir(cfg.Templates.Dir, &input)

	// Expand a structure block into the flat slide list, exactly as the render
	// does, so a structure deck's empty slides[] is not read as "no slides" and
	// a deck carrying both is refused (go-slide-creator-9k5fh).
	if structDiags := applyStructureExpansion(&input); len(structDiags) > 0 {
		output.Valid = false
		output.Diagnostics = append(output.Diagnostics, structDiags...)
		return writeDryRunOutputTo(output, writer)
	}

	// Check for unknown keys (additionalProperties:false). Warnings by default;
	// when --strict-unknown-keys is set, unknown keys become errors (mirroring
	// MCP validate_input strict_unknown_keys=true semantics).
	for _, ve := range checkInputUnknownKeys(inputData) {
		if strictUnknownKeys {
			output.Valid = false
			output.Diagnostics = append(output.Diagnostics, diagnostics.FromValidationError(ve))
		} else {
			output.Diagnostics = append(output.Diagnostics, diagnostics.FromValidationWarning(ve))
		}
	}

	boundary, _ := deckBoundaryDiagnostics(&input, opts.PlaceholderPolicy, false)
	output.Diagnostics = append(output.Diagnostics, boundary...)
	if diagnostics.HasErrors(boundary) {
		output.Valid = false
	}
	assetRoot := opts.BaseDir
	if assetRoot == "" {
		assetRoot = validateBaseDir(jsonPath, "")
	}
	assetRoot, baseDiag := resolveAssetBaseDir(assetRoot)
	if baseDiag != nil {
		output.Valid = false
		output.Diagnostics = append(output.Diagnostics, *baseDiag)
		return writeDryRunOutputTo(output, writer)
	}

	// Relative asset paths resolve against the deck's own directory, as in
	// the render, which refuses a deck whose icon or image cannot be found.
	if jsonPath != "-" || opts.BaseDir != "" {
		assetFindings := resolveLocalAssetPaths(input.Slides, assetRoot, imageAllowList(cfg.Images.AllowedBasePaths, "")...)
		if diagnostics.HasErrors(assetFindings) {
			output.Valid = false
		}
		output.Diagnostics = append(output.Diagnostics, assetFindings...)
	}

	if input.Template != "" && input.TemplatePath != "" {
		output.Valid = false
		output.Diagnostics = append(output.Diagnostics, deckTemplateFieldDiagnostics(&input, "template is required in JSON input")...)
	}

	if !output.Valid {
		return writeDryRunOutputTo(output, writer)
	}

	// Resolve template for validation: the deck's own .pptx, or a registered name.
	templatePath, templateCleanup, tplDiag := resolveDryRunTemplate(&input, filepath.Join(assetRoot, "deck.json"), cfg.Templates.Dir)
	if tplDiag != nil {
		output.Valid = false
		output.Diagnostics = append(output.Diagnostics, *tplDiag)
		return writeDryRunOutputTo(output, writer)
	}
	defer templateCleanup()

	cache := template.NewMemoryCache(24 * time.Hour)
	templateAnalysis, err := getOrAnalyzeTemplate(templatePath, cache)
	if err != nil {
		output.Valid = false
		output.Diagnostics = append(output.Diagnostics, diagnostics.Diagnostic{
			Code: "TEMPLATE_ERROR", Path: deckTemplateFieldPath(&input),
			Message:  fmt.Sprintf("template analysis failed: %v", err),
			Severity: diagnostics.SeverityError,
		})
		return writeDryRunOutputTo(output, writer)
	}

	// Resolve canonical layout names before validation so agents can use
	// stable aliases like "title", "content", "blank" in dry-run mode.
	resolveCanonicalLayoutIDs(input.Slides, templateAnalysis.Layouts)

	// The structural verdict the render refuses on.
	deckStructuralDiagnostics(&output, &input, templateAnalysis)
	appendGridConverterPreflight(&output, &input, generator.NewSVGConverter().IsPNGAvailable())
	output.FitFindings = append(output.FitFindings, template.AnalysisFindings(templateAnalysis)...)
	if opts.FitReport || opts.VerboseFit {
		output.FitFindings = append(output.FitFindings, collectFitFindings(&input, templateAnalysis.Layouts, templateAnalysis.SlideWidth, templateAnalysis.SlideHeight, &templateAnalysis.Theme)...)
	}
	output.FitFindings = BudgetFitFindings(dedupFitFindings(output.FitFindings), DefaultFindingBudget, opts.VerboseFit)

	return writeDryRunOutputTo(output, writer)
}

// resolveDryRunTemplate returns the .pptx a dry run validates against: the
// deck's own template_path, resolved against the deck file's directory as the
// render resolves it, or the registered template name.
func resolveDryRunTemplate(input *PresentationInput, jsonPath, templatesDir string) (string, func(), *diagnostics.Diagnostic) {
	noop := func() {}
	if input.TemplatePath != "" {
		path, err := resolveDeckTemplatePath(input.TemplatePath, jsonPath)
		if err != nil {
			d := codedErrorDiagnostic(err)
			return "", noop, &d
		}
		return path, noop, nil
	}
	path, cleanup, err := resolveTemplatePath(input.Template, templatesDir)
	if err != nil {
		return "", noop, &diagnostics.Diagnostic{
			Code: diagnostics.CodeTemplateNotFound, Path: "/template",
			Message:  templateNotFoundError(input.Template, templatesDir),
			Severity: diagnostics.SeverityError,
		}
	}
	return path, cleanup, nil
}

// CLI generate --dry-run does not run the broader fit-report collector. Keep
// its existing scope while surfacing the grid raster dependency that would
// otherwise make the subsequent generation fail.
func appendGridConverterPreflight(output *dryRunOutput, input *PresentationInput, converterAvailable bool) {
	for _, finding := range collectChartDryRenderFindingsWithConverter(input, converterAvailable) {
		if finding.Message != generator.GridDiagramConverterMissingMessage {
			continue
		}
		output.FitFindings = append(output.FitFindings, finding)
		output.Valid = false
	}
}

// resolveCanonicalLayoutIDs resolves canonical layout names (e.g. "title",
// "content", "blank") to concrete slideLayoutN IDs using tag-based matching
// against the available template layouts. This MUST be called before any
// validation or generation that compares layout_id values against the template.
func resolveCanonicalLayoutIDs(slides []SlideInput, layouts []types.LayoutMetadata) {
	if len(layouts) == 0 {
		return
	}
	for i := range slides {
		if slides[i].LayoutID == "" && slides[i].SlideType == "image" && imageHasText(slides[i].Content) {
			slides[i].LayoutID = "image-left"
		}
		if slides[i].LayoutID != "" {
			resolveSlideCanonicalLayout(&slides[i], layouts)
		}
	}
}

// resolveSlideCanonicalLayout resolves one slide's non-empty layout_id: the
// stacked/column/image-side bookkeeping, then the concrete slideLayoutN id.
func resolveSlideCanonicalLayout(slide *SlideInput, layouts []types.LayoutMetadata) {
	requested := slide.LayoutID
	if layout.IsCanonicalName(requested) {
		slide.StackedSplit = layout.IsStackedName(requested)
	}
	percent := layout.DerivedColumnLeftPercent(requested)
	if side := layout.ImageColumnFallback(requested, layouts); side != "" {
		slide.ImageColumnSide = side
		slide.Content = portableImageContent(slide.Content, side)
		percent = 50
	}
	if percent != 0 {
		slide.ColumnLeftPercent = percent
	} else if layout.IsCanonicalName(requested) ||
		(slide.ColumnBaseLayoutID != "" && requested != slide.ColumnBaseLayoutID) {
		slide.ColumnLeftPercent = 0
		slide.ColumnBaseLayoutID = ""
	}
	if resolved, ok := layout.ResolveCanonicalLayoutID(slide.LayoutID, layouts); ok {
		if requested == "content" {
			resolved = wideCompositionHost(*slide, resolved, layouts)
		}
		if requested == "content" || requested == "blank-title" {
			resolved = roomierCompositionHost(*slide, resolved, layouts)
		}
		if requested == "title" {
			resolved = bindCoverLayout(*slide, resolved, layouts)
		}
		slide.LayoutID = resolved
		if percent != 0 {
			slide.ColumnBaseLayoutID = resolved
		}
	} else if requested == "section" || requested == "closing" {
		// A template without a section or closing family still renders
		// the slide: dropping the canonical id leaves slide_type to
		// pick a layout (go-slide-creator-1axuq).
		slide.LayoutID = ""
		if slide.SlideType == "" {
			slide.SlideType = map[string]string{"section": "section", "closing": "title"}[requested]
		}
	}
}

// validateSlidesAgainstTemplate validates the slides in a PresentationInput
// against a resolved TemplateAnalysis, populating the dryRunOutput with
// per-slide details and accumulating diagnostics in output.Diagnostics (folded
// into the Findings envelope at serialization). This is the shared validation
// core used by both the CLI dry-run and the MCP validate_input handler.
func validateSlidesAgainstTemplate(output *dryRunOutput, slides []SlideInput, analysis *types.TemplateAnalysis, source ...*PresentationInput) {
	// A deck default every table adopts is one field in the deck: report a
	// fault in it once, not once per table.
	defer func() { output.Diagnostics = onePerDefaultsField(output.Diagnostics) }()
	// A portable body id on a box too narrow for its text is validated against
	// the placeholder generation writes it into (go-slide-creator-kyo6b); the
	// findings for the move and for a text no box holds come from the fit pass.
	routed := PresentationInput{Slides: slides}
	if len(source) > 0 && source[0] != nil {
		routed.ViewingMode = source[0].ViewingMode
	}
	fitfindings.RouteNarrowBodies(&routed, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight)
	// Build layout and placeholder lookup maps from template analysis
	layoutByID := make(map[string]types.LayoutMetadata, len(analysis.Layouts))
	for _, l := range analysis.Layouts {
		layoutByID[l.ID] = l
	}

	// Build table style lookup for style_id validation.
	tableStyleByID := make(map[string]string, len(analysis.TableStyles))
	availableStyleIDs := make([]string, 0, len(analysis.TableStyles))
	for _, ts := range analysis.TableStyles {
		tableStyleByID[ts.ID] = ts.Name
		availableStyleIDs = append(availableStyleIDs, ts.ID)
	}

	output.SlideCount = len(slides)
	if len(source) > 0 && source[0] != nil && source[0].Chrome != nil && len([]rune(source[0].Chrome.Sticker)) > 20 {
		output.Valid = false
		output.Diagnostics = append(output.Diagnostics, diagnostics.Diagnostic{Code: diagnostics.CodeInvalidParameter, Path: "/chrome/sticker", Severity: diagnostics.SeverityError, Message: "sticker holds at most 20 characters"})
	}

	// The layout each slide will actually land on, so a title without an
	// explicit layout_id is still measured against a real box instead of
	// falling through to the character estimate (go-slide-creator-t64e).
	// Only the title measurement uses it: placeholder-existence validation
	// stays on the author's own layout_id, because the generator auto-maps
	// placeholder IDs and a predicted layout would produce false
	// placeholder_not_found errors.
	var predictedLayouts []*types.LayoutMetadata
	if !output.verdictOnly {
		predictedLayouts = predictSlideLayouts(&PresentationInput{Slides: slides}, analysis.Layouts)
	}

	densityInput := &PresentationInput{Slides: slides}
	if len(source) > 0 && source[0] != nil {
		densityInput = source[0]
	}
	rhythm := resolvedValidRhythmGrid(densityInput, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight)
	densityLayouts := predictSlideLayouts(densityInput, analysis.Layouts)

	// Validate each slide
	for i, slideInput := range slides {
		if len([]rune(slideInput.Sticker)) > 20 {
			output.Valid = false
			output.Diagnostics = append(output.Diagnostics, diagnostics.Diagnostic{Code: diagnostics.CodeInvalidParameter, Path: slidepath.SlideField(i, "sticker"), Severity: diagnostics.SeverityError, Message: "sticker holds at most 20 characters"})
		}
		slide := dryRunSlide{
			SlideNumber:  i + 1,
			LayoutID:     slideInput.LayoutID,
			Placeholders: []dryRunPlaceholder{},
		}

		lm, layoutFound, layoutDiags := validateSlideLayout(slideInput, i, analysis, layoutByID)
		output.addValidationDiagnostics(layoutDiags...)
		if layoutFound {
			slide.LayoutName = lm.Name
		}

		slide.Placeholders = validateSlideContent(output, slideInput, i, lm, layoutFound, predictedLayouts, densityLayouts[i], analysis, tableStyleByID, availableStyleIDs)

		slide.ShapeCount = validateSlideVisuals(output, slideInput, i, analysis, rhythm, tableStyleByID, availableStyleIDs)

		output.Slides = append(output.Slides, slide)
	}
}

// hexColorRe matches #RGB or #RRGGBB hex color strings.
var hexColorRe = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// brandHexAllowlist contains lowercase hex values that are deliberately used as
// raw colors (black, white) and should NOT trigger the hex_fill_non_brand
// warning. Lookups must lowercase the input first.
var brandHexAllowlist = map[string]bool{
	"#000000": true, "#000": true,
	"#ffffff": true, "#fff": true,
}

// isAllowlistedHex reports whether a hex color string is in the brand allowlist.
func isAllowlistedHex(s string) bool {
	return brandHexAllowlist[strings.ToLower(s)]
}

// schemeColorNames aliases the canonical set from the pptx package, plus "none".
var schemeColorNames = func() map[string]bool {
	m := make(map[string]bool, len(pptx.SchemeColorNames)+1)
	for k, v := range pptx.SchemeColorNames {
		m[k] = v
	}
	m["none"] = true
	return m
}()

// isValidFillColor checks whether a color string is a valid hex color or scheme color name.
func isValidFillColor(s string) bool {
	return hexColorRe.MatchString(s) || schemeColorNames[s]
}

// countPatternVisuals adds the charts and diagrams a slide-level pattern draws
// to the deck's content counts. A pattern slide carries no content items and no
// shape_grid until it is expanded, so a deck whose only chart sat inside
// chart-insights-split was summarised as "Charts: 0 | Diagrams: 0"
// (go-slide-creator-pikfw).
func countPatternVisuals(output *dryRunOutput, input *PresentationInput, analysis *types.TemplateAnalysis) {
	if input == nil || analysis == nil {
		return
	}
	expanded, fromPattern := expandPatternsForFit(input, analysis.SlideWidth, analysis.SlideHeight, &analysis.Theme, analysis.Layouts...)
	for i := range fromPattern {
		charts, diagrams := countGridVisuals(expanded.Slides[i].ShapeGrid)
		output.ChartCount += charts
		output.DiagramCount += diagrams
	}
}

// countGridVisuals counts the charts and other diagrams a grid draws,
// including those in nested sub-grids and composite cells.
func countGridVisuals(grid *jsonschema.ShapeGridInput) (charts, diagrams int) {
	if grid == nil {
		return 0, 0
	}
	count := func(spec *types.DiagramSpec) {
		switch {
		case spec == nil:
		case strings.HasSuffix(spec.Type, "_chart") || spec.Type == "waterfall":
			charts++
		default:
			diagrams++
		}
	}
	for _, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell == nil {
				continue
			}
			count(cell.Diagram)
			if cell.Composite != nil {
				count(cell.Composite.SubDiagram)
			}
			c, d := countGridVisuals(cell.Grid)
			charts += c
			diagrams += d
		}
	}
	return charts, diagrams
}

// gridContentCounts holds counts of content types found inside shape_grid cells.
type gridContentCounts struct {
	Shapes   int
	Tables   int
	Diagrams int
}

// validateShapeGrid validates a ShapeGridInput and returns content counts,
// warnings, errors, and structured validation warnings.
// validateGridColumns checks a shape_grid `columns` value: a whole number
// from 1 to shapegrid.MaxColumns, checked before any int() conversion
// (go-slide-creator-4kq5m), or an array of at most MaxColumns widths, which it
// returns for the track-weight check. A non-empty string is the error.
func validateGridColumns(raw json.RawMessage, slideNum int) ([]float64, string) {
	if len(raw) == 0 {
		return nil, ""
	}
	var n float64
	if err := json.Unmarshal(raw, &n); err == nil {
		if _, err := shapegrid.ColumnCount(n); err != nil {
			return nil, fmt.Sprintf("slide %d: %v", slideNum, err)
		}
		return nil, ""
	}
	var arr []float64
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, fmt.Sprintf("slide %d: shape_grid columns must be a number or array of numbers", slideNum)
	}
	if len(arr) > shapegrid.MaxColumns {
		return nil, fmt.Sprintf("slide %d: shape_grid columns array has %d entries; at most %d columns are supported", slideNum, len(arr), shapegrid.MaxColumns)
	}
	return arr, ""
}

// maxShapeRotationDeg bounds a shape's rotation in degrees: the OOXML angle is
// a 32-bit count of 60000ths of a degree, and a turn or ten is already more
// than any drawing needs.
const maxShapeRotationDeg = 3600

func validateShapeGrid(grid *ShapeGridInput, slideNum int, resolved ...*shapegrid.ResolveResult) (counts gridContentCounts, warnings []string, errors []string, valWarnings []*patterns.ValidationError) {
	if len(grid.Rows) == 0 {
		errors = append(errors, fmt.Sprintf("slide %d: shape_grid has no rows", slideNum))
		return
	}

	if _, ok := shapegrid.ParseVerticalAlign(grid.VerticalAlign); !ok {
		errors = append(errors, fmt.Sprintf("slide %d: shape_grid vertical_align must be one of \"stretch\", \"top\", \"center\", \"bottom\", \"auto\", got %q", slideNum, grid.VerticalAlign))
	}

	// A negative gap overlaps neighbouring cells and a zero-size bounds box
	// writes zero-extent shapes (go-slide-creator-u3r3w).
	for _, g := range []struct {
		name string
		v    float64
	}{{"gap", grid.Gap}, {"col_gap", grid.ColGap}, {"row_gap", grid.RowGap}} {
		if g.v < 0 || math.IsNaN(g.v) || math.IsInf(g.v, 0) {
			errors = append(errors, fmt.Sprintf("slide %d: shape_grid %s is %g; a gap is a finite number of points >= 0", slideNum, g.name, g.v))
		}
	}
	if b := grid.Bounds; b != nil && (!(b.Width > 0) || !(b.Height > 0)) {
		errors = append(errors, fmt.Sprintf("slide %d: shape_grid bounds width and height are %g and %g; both are percentages of the slide and must be greater than 0", slideNum, b.Width, b.Height))
	}

	// Validate columns
	colWeights, colErr := validateGridColumns(grid.Columns, slideNum)
	if colErr != "" {
		errors = append(errors, colErr)
	}

	// Negative / non-finite column widths and row weights resolve to
	// negative extents; reject them here as shapegrid.Validate does at
	// generation time (go-slide-creator-s1uvj.39).
	weightGrid := &shapegrid.Grid{Columns: colWeights, Rows: make([]shapegrid.Row, len(grid.Rows))}
	for i, row := range grid.Rows {
		weightGrid.Rows[i] = shapegrid.Row{Height: row.Height, Flex: row.Flex, MinHeight: row.MinHeight, MaxHeight: row.MaxHeight, Grow: row.Grow, GrowMax: row.GrowMax}
	}
	for _, err := range shapegrid.ValidateTrackWeights(weightGrid) {
		errors = append(errors, fmt.Sprintf("slide %d: %v", slideNum, err))
	}

	for rowIdx, row := range grid.Rows {
		for cellIdx, cell := range row.Cells {
			if cell == nil {
				continue
			}
			cellErrs, cellWarns, cellValWarns := validateGridCell(cell, &counts, slideNum, rowIdx, cellIdx)
			errors = append(errors, cellErrs...)
			warnings = append(warnings, cellWarns...)
			valWarnings = append(valWarnings, cellValWarns...)
		}
	}

	var result *shapegrid.ResolveResult
	if len(resolved) > 0 {
		result = resolved[0]
	} else {
		result = resolveGridForStructural(grid, nil, nil, 0, 0)
	}
	valWarnings = append(valWarnings, collectGridTableDensityResolved(grid, result, slidepath.ShapeGrid(slideNum-1), 0)...)
	return
}

// validateGridCell checks one shape_grid cell (its shape, layers, table and
// diagram), adding what it holds to counts.
func validateGridCell(cell *GridCellInput, counts *gridContentCounts, slideNum, rowIdx, cellIdx int) (errors, warnings []string, valWarnings []*patterns.ValidationError) {
	if cell.Shape != nil {
		counts.Shapes++
		// Validate geometry name
		if cell.Shape.Geometry == "" {
			errors = append(errors, fmt.Sprintf("slide %d: shape_grid row %d cell %d: geometry is required", slideNum, rowIdx+1, cellIdx+1))
		} else if !pptx.IsKnownGeometry(cell.Shape.Geometry) {
			errors = append(errors, fmt.Sprintf("slide %d: shape_grid row %d cell %d: unknown geometry %q", slideNum, rowIdx+1, cellIdx+1, cell.Shape.Geometry))
		}
		if r := cell.Shape.Rotation; math.IsNaN(r) || math.Abs(r) > maxShapeRotationDeg {
			errors = append(errors, fmt.Sprintf("slide %d: shape_grid row %d cell %d: rotation %g is out of range; rotation is in degrees, between -%d and %d", slideNum, rowIdx+1, cellIdx+1, r, maxShapeRotationDeg, maxShapeRotationDeg))
		}
		// Validate fill color
		errors = appendShapeFillInputError(errors, cell.Shape.Fill, slideNum, rowIdx+1, cellIdx+1)
		vw := validateShapeFillColor(cell.Shape.Fill, slideNum, rowIdx+1, cellIdx+1, &warnings)
		valWarnings = append(valWarnings, vw...)
	}
	layerShapes, layerErrors := validateGridLayerShapes(cell.Layers, slideNum, rowIdx, cellIdx)
	counts.Shapes += layerShapes
	errors = append(errors, layerErrors...)
	if cell.Table != nil {
		counts.Shapes++
		counts.Tables++
	}
	if cell.Diagram != nil {
		counts.Shapes++
		counts.Diagrams++
		if cell.Diagram.Type == "" {
			errors = append(errors, fmt.Sprintf("slide %d: shape_grid row %d cell %d: diagram type is required", slideNum, rowIdx+1, cellIdx+1))
		}
	}
	return errors, warnings, valWarnings
}

// validateGridLayerShapes checks the shapes of a cell's layers as a cell shape
// is checked (geometry, fill). It returns how many shapes the layers add to the
// slide.
func validateGridLayerShapes(layers []jsonschema.LayerInput, slideNum, rowIdx, cellIdx int) (shapes int, errors []string) {
	for li, layer := range layers {
		if layer.Shape == nil {
			continue // shapegrid validation reports the missing shape
		}
		shapes++
		where := fmt.Sprintf("slide %d: shape_grid row %d cell %d layer %d", slideNum, rowIdx+1, cellIdx+1, li+1)
		switch {
		case layer.Shape.Geometry == "":
			errors = append(errors, where+": geometry is required")
		case !pptx.IsKnownGeometry(layer.Shape.Geometry):
			errors = append(errors, fmt.Sprintf("%s: unknown geometry %q", where, layer.Shape.Geometry))
		}
		if r := layer.Shape.Rotation; math.IsNaN(r) || math.Abs(r) > maxShapeRotationDeg {
			errors = append(errors, fmt.Sprintf("%s: rotation %g is out of range; rotation is in degrees, between -%d and %d", where, r, maxShapeRotationDeg, maxShapeRotationDeg))
		}
		if len(layer.Shape.Fill) > 0 {
			if _, err := shapegrid.ResolveFillInput(layer.Shape.Fill); err != nil {
				errors = append(errors, fmt.Sprintf("%s: %v", where, err))
			}
		}
	}
	return shapes, errors
}

func appendShapeFillInputError(errors []string, raw json.RawMessage, slideNum, row, cell int) []string {
	if len(raw) == 0 {
		return errors
	}
	if _, err := shapegrid.ResolveFillInput(raw); err != nil {
		return append(errors, fmt.Sprintf("slide %d: shape_grid row %d cell %d: %v", slideNum, row, cell, err))
	}
	return errors
}

// validateShapeFillColor checks that a shape fill value has a valid color format.
// It also returns structured warnings for hex colors not in the brand allowlist.
func validateShapeFillColor(raw json.RawMessage, slideNum, row, cell int, warnings *[]string) []*patterns.ValidationError {
	if len(raw) == 0 {
		return nil
	}
	var valWarnings []*patterns.ValidationError
	checkHex := func(color string) {
		if hexColorRe.MatchString(color) && !isAllowlistedHex(color) {
			path := slidepath.GridCellField(slideNum-1, row-1, cell-1, "shape/fill")
			valWarnings = append(valWarnings, &patterns.ValidationError{
				Pattern: "shape_grid",
				Path:    path,
				Code:    patterns.ErrCodeHexFillNonBrand,
				Message: fmt.Sprintf("slide %d: shape_grid row %d cell %d: fill color %q is a raw hex value; prefer a scheme color for template portability", slideNum, row, cell, color),
				Fix:     &patterns.FixSuggestion{Kind: "use_semantic_color", Params: map[string]any{"message": "use accent1/accent2/lt2/dk1 instead"}},
			})
		}
	}
	// Try string form
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if s != "" && !isValidFillColor(s) {
			*warnings = append(*warnings, fmt.Sprintf("slide %d: shape_grid row %d cell %d: fill color %q should be #RGB, #RRGGBB, or a scheme color name (e.g. accent1, dk1)", slideNum, row, cell, s))
		}
		checkHex(s)
		return valWarnings
	}
	// Try object form
	var obj ShapeFillInput
	if err := json.Unmarshal(raw, &obj); err == nil {
		if obj.Color != "" && !isValidFillColor(obj.Color) {
			*warnings = append(*warnings, fmt.Sprintf("slide %d: shape_grid row %d cell %d: fill color %q should be #RGB, #RRGGBB, or a scheme color name (e.g. accent1, dk1)", slideNum, row, cell, obj.Color))
		}
		checkHex(obj.Color)
	}
	return valWarnings
}

// gridTableValueDiagnostics reports, for every table in grid (cell sub-grids
// included), the style_id and conditional-format faults validation reports
// for a placeholder table: errs refuse the deck, warns are advisory.
func gridTableValueDiagnostics(grid *ShapeGridInput, gridPath string, slideIdx int, styleByID map[string]string, availableIDs []string) (errs, warns []diagnostics.Diagnostic) {
	if grid == nil {
		return nil, nil
	}
	for rowIdx, row := range grid.Rows {
		for cellIdx, cell := range row.Cells {
			if cell == nil {
				continue
			}
			cellPath := fmt.Sprintf("%s/rows/%d/cells/%d", gridPath, rowIdx, cellIdx)
			if cell.Table != nil {
				tablePath := cellPath + "/table"
				if d := invalidTableStyleIDDiagnostic(cell.Table, tablePath, slideIdx); d != nil {
					errs = append(errs, *d)
				}
				if vw := validateTableStyleID(cell.Table, tablePath, slideIdx, styleByID, availableIDs); vw != nil {
					warns = append(warns, diagnostics.FromValidationWarning(vw))
				}
				errs = append(errs, invalidConditionalFillDiagnostics(cell.Table, tablePath, slideIdx)...)
				errs = append(errs, conditionalRuleDiagnostics(cell.Table, tablePath, slideIdx)...)
			}
			subErrs, subWarns := gridTableValueDiagnostics(cell.Grid, cellPath+"/grid", slideIdx, styleByID, availableIDs)
			errs, warns = append(errs, subErrs...), append(warns, subWarns...)
		}
	}
	return errs, warns
}

// gridTableRowWidthDiagnostics reports every table in grid (recursing into
// cell sub-grids) whose rows span more columns than its headers define, the
// same CheckRowWidths refusal generate raises (go-slide-creator-csclk.5).
func gridTableRowWidthDiagnostics(grid *ShapeGridInput, gridPath string, slideIdx int) []diagnostics.Diagnostic {
	if grid == nil {
		return nil
	}
	var out []diagnostics.Diagnostic
	for rowIdx, row := range grid.Rows {
		for cellIdx, cell := range row.Cells {
			if cell == nil {
				continue
			}
			cellPath := fmt.Sprintf("%s/rows/%d/cells/%d", gridPath, rowIdx, cellIdx)
			if cell.Table != nil {
				if err := cell.Table.ToTableSpec().CheckRowWidths(); err != nil {
					out = append(out, diagnostics.Diagnostic{
						Code:     diagnostics.CodeInvalidParameter,
						Path:     cellPath + "/table/" + tableGridErrorField(cell.Table.ToTableSpec()),
						Message:  fmt.Sprintf("slide %d: %v", slideIdx+1, err),
						Severity: diagnostics.SeverityError,
					})
				}
			}
			out = append(out, gridTableRowWidthDiagnostics(cell.Grid, cellPath+"/grid", slideIdx)...)
		}
	}
	return out
}

// validateTableStyleID checks whether an authored style_id is declared in the
// template's tableStyles.xml. Returns a ValidationError if the GUID is unknown,
// or nil if no style_id is set, if it's the @template-default sentinel, or if
// the GUID is found in the template.
func validateTableStyleID(table *TableInput, tablePath string, slideIdx int, styleByID map[string]string, availableIDs []string) *patterns.ValidationError {
	if table.Style == nil || table.Style.StyleID == "" {
		return nil
	}
	styleID := table.Style.StyleID

	// @template-default is always valid — it resolves at generation time.
	if styleID == template.TemplateDefaultSentinel {
		return nil
	}

	// If no table styles are declared in the template, skip validation — the
	// template's tableStyles.xml may be absent and we can't enumerate.
	if len(styleByID) == 0 {
		return nil
	}

	if _, ok := styleByID[styleID]; ok {
		return nil
	}
	for declared := range styleByID {
		if strings.EqualFold(styleID, declared) {
			return nil
		}
	}

	path := tableStyleIDPath(table, tablePath)
	msg := fmt.Sprintf("slide %d: style_id %q not found in template table styles; use list_templates to see available table_styles",
		slideIdx+1, styleID)

	fix := &patterns.FixSuggestion{
		Kind:   "use_one_of",
		Params: map[string]any{"available": generator.FormatAvailableIDs(availableIDs)},
	}
	if match, _ := textdist.Within(styleID, availableIDs, 10); match != "" {
		fix.Params["did_you_mean"] = match
	}

	return &patterns.ValidationError{
		Path:    path,
		Code:    patterns.ErrCodeUnknownTableStyleID,
		Message: msg,
		Fix:     fix,
	}
}

// deckTemplateFieldPath is the JSON Pointer of the field a deck names its
// template with.
func deckTemplateFieldPath(input *PresentationInput) string {
	if input.TemplatePath != "" {
		return "/template_path"
	}
	return "/template"
}

// onePerDefaultsField drops the repeats of a finding addressed at a
// deck-level defaults field.
func onePerDefaultsField(ds []diagnostics.Diagnostic) []diagnostics.Diagnostic {
	seen := map[string]bool{}
	out := ds[:0]
	for _, d := range ds {
		if strings.HasPrefix(d.Path, "/defaults/") {
			key := d.Code + "\x00" + d.Path
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		out = append(out, d)
	}
	return out
}

// contentValuePath is the JSON Pointer of the field a content block's value
// is written in: the legacy value field, or <type>_value — the field to add
// when the block carries no value. A block whose type has no value field (an
// unknown type) is addressed itself.
func contentValuePath(c *ContentInput, slideIdx, contentIdx int) string {
	if c.UsesLegacyValue() {
		return slidepath.ContentField(slideIdx, contentIdx, "value")
	}
	if _, known := typedFieldForType[c.Type]; !known {
		return slidepath.ContentIndex(slideIdx, contentIdx)
	}
	return slidepath.ContentField(slideIdx, contentIdx, typedFieldForType[c.Type])
}

// tableStyleIDPath is the JSON Pointer of the style_id a table renders with.
// tablePath points at the table object. A table that wrote no style_id of its
// own takes the deck default, so that is the field to correct.
func tableStyleIDPath(table *TableInput, tablePath string) string {
	if table.Style != nil && table.Style.StyleIDFromDefaults {
		return "/defaults/table_style/style_id"
	}
	return tablePath + "/style/style_id"
}

// invalidTableStyleIDDiagnostic returns an error diagnostic when an authored
// style_id is neither empty, the @template-default sentinel, nor a well-formed
// OOXML table style GUID. The renderer only emits GUID-shaped style IDs (see
// generator.IsValidTableStyleID / types.IsValidTableStyleID) and drops anything
// else to prevent malformed or injected OOXML, so surface a clear error —
// rather than silently losing the style_id — when an XML-metacharacter or typo
// value is authored.
//
// This is distinct from validateTableStyleID, which only warns when a
// well-formed GUID is not declared by the template (advisory). Here the value
// can never render at all, so the deck is reported invalid.
func invalidTableStyleIDDiagnostic(table *TableInput, tablePath string, slideIdx int) *diagnostics.Diagnostic {
	if table == nil || table.Style == nil {
		return nil
	}
	styleID := table.Style.StyleID
	if styleID == "" || styleID == template.TemplateDefaultSentinel || types.IsValidTableStyleID(styleID) {
		return nil
	}
	return &diagnostics.Diagnostic{
		Code: diagnostics.CodeInvalidParameter,
		Path: tableStyleIDPath(table, tablePath),
		Message: fmt.Sprintf("slide %d: table style_id %q is invalid; use %q or a table style GUID such as %q",
			slideIdx+1, styleID, template.TemplateDefaultSentinel, types.DefaultTableStyleID),
		Severity: diagnostics.SeverityError,
	}
}

// condFillRe matches the strict allowlist for table conditional-format fills:
// an optional leading '#' followed by exactly six hexadecimal digits.
var condFillRe = regexp.MustCompile(`^#?[0-9a-fA-F]{6}$`)

// isValidConditionalFill reports whether a table conditional-format fill value
// is allowed by generator.resolveConditionalFill: a scheme color name, or a
// 6-digit hex color (with or without a leading '#'). Any other value — a typo
// or an attribute/element injection attempt — is rejected.
func isValidConditionalFill(fill string) bool {
	if condFillRe.MatchString(fill) {
		return true
	}
	// A '#'-prefixed value that is not exactly six hex digits (e.g. "#FFF") is
	// not something resolveConditionalFill can emit, so reject it here too.
	if strings.HasPrefix(fill, "#") {
		return false
	}
	// The only remaining valid values are scheme color names.
	return isValidFillColor(fill)
}

// invalidConditionalFillDiagnostics returns an error diagnostic for every cell
// whose conditional-format fill is neither a scheme color nor a 6-digit hex
// value. The renderer drops such values (see generator.resolveConditionalFill)
// to avoid malformed or injected OOXML, so the deck is reported invalid with a
// clear, actionable message instead of silently losing the fill.
func invalidConditionalFillDiagnostics(table *TableInput, tablePath string, slideIdx int) []diagnostics.Diagnostic {
	if table == nil {
		return nil
	}
	var out []diagnostics.Diagnostic
	for ri, row := range table.Rows {
		for ci, cell := range row {
			if cell.Conditional == nil || cell.Conditional.Fill == "" {
				continue
			}
			if isValidConditionalFill(cell.Conditional.Fill) {
				continue
			}
			out = append(out, diagnostics.Diagnostic{
				Code: diagnostics.CodeInvalidParameter,
				Path: slidepath.TableCell(tablePath, ri, ci) + "/conditional/fill",
				Message: fmt.Sprintf("slide %d: table conditional fill %q is invalid; use a scheme color (e.g. accent2) or a 6-digit hex value (e.g. #CC0000)",
					slideIdx+1, cell.Conditional.Fill),
				Severity: diagnostics.SeverityError,
			})
		}
	}
	return out
}

// conditionalRuleDiagnostics reports table conditional-format rules the renderer
// cannot act on: a rule outside the closed vocabulary, and a threshold whose
// shape the rule cannot use (a string where a number is compared, a missing
// operand, a "between" without two bounds). Each one means the cell renders
// with no conditional fill, which is invisible in the JSON.
func conditionalRuleDiagnostics(table *TableInput, tablePath string, slideIdx int) []diagnostics.Diagnostic {
	if table == nil {
		return nil
	}
	var out []diagnostics.Diagnostic
	for ri, row := range table.Rows {
		for ci, cell := range row {
			cond := cell.Conditional
			if cond == nil {
				continue
			}
			base := slidepath.TableCell(tablePath, ri, ci) + "/conditional"
			if !types.ConditionalRuleKnown(cond.Rule) {
				params := map[string]any{
					"path":    base + "/rule",
					"allowed": types.ConditionalRules,
				}
				message := fmt.Sprintf("slide %d: table conditional rule %q is not recognised, so the cell gets no fill; use one of %s",
					slideIdx+1, cond.Rule, strings.Join(types.ConditionalRules, ", "))
				// A typo is the common case, so name the rule the author meant
				// rather than leaving them to scan the list.
				if match, _ := textdist.Within(cond.Rule, types.ConditionalRules, 3); match != "" {
					params["did_you_mean"] = match
					message = fmt.Sprintf("slide %d: table conditional rule %q is not recognised, so the cell gets no fill; did you mean %q? (allowed: %s)",
						slideIdx+1, cond.Rule, match, strings.Join(types.ConditionalRules, ", "))
				}
				out = append(out, diagnostics.Diagnostic{
					Code:     diagnostics.CodeInvalidParameter,
					Path:     base + "/rule",
					Message:  message,
					Severity: diagnostics.SeverityError,
					Fix:      &diagnostics.Fix{Kind: "use_one_of", Params: params},
				})
				continue
			}
			if msg := conditionalThresholdProblem(cond); msg != "" {
				out = append(out, diagnostics.Diagnostic{
					Code:     diagnostics.CodeInvalidParameter,
					Path:     base + "/threshold",
					Message:  fmt.Sprintf("slide %d: table conditional rule %q %s, so the cell gets no fill", slideIdx+1, conditionalRuleName(cond.Rule), msg),
					Severity: diagnostics.SeverityError,
					Fix: &diagnostics.Fix{
						Kind:   "provide_value",
						Params: map[string]any{"path": base + "/threshold"},
					},
				})
			}
		}
	}
	return out
}

// conditionalRuleName spells the empty rule the way the message reads.
func conditionalRuleName(rule string) string {
	if rule == "" {
		return types.ConditionalRuleAlways
	}
	return rule
}

// conditionalThresholdProblem returns a clause describing why a rule cannot use
// its threshold, or "" when the pair is usable.
func conditionalThresholdProblem(cond *jsonschema.ConditionalFormatInput) string {
	value, ok := cond.ThresholdValue()
	if !ok {
		return "needs a number, a string or a two-number range as its threshold"
	}
	switch cond.Rule {
	case types.ConditionalRuleThreshold, types.ConditionalRuleGTE, types.ConditionalRuleLTE:
		switch v := value.(type) {
		case float64:
			return ""
		case string:
			if _, numeric := parseThresholdNumber(v); numeric {
				return ""
			}
			return fmt.Sprintf("compares numbers, but its threshold %q is not one", v)
		default:
			return "needs a number as its threshold"
		}
	case types.ConditionalRuleBetween:
		if pair, isPair := value.([]float64); isPair && len(pair) == 2 {
			return ""
		}
		return "needs a two-number range as its threshold, e.g. [0, 10]"
	case types.ConditionalRuleEquals, types.ConditionalRuleContains:
		if value == nil {
			return "needs a threshold to compare the cell against"
		}
		if cond.Rule == types.ConditionalRuleContains {
			if text, isText := value.(string); !isText || strings.TrimSpace(text) == "" {
				return "needs a non-empty string as its threshold"
			}
		}
		return ""
	default:
		// always / positive / negative take no threshold; one is harmless.
		return ""
	}
}

// parseThresholdNumber reads a numeric threshold written as a string, the way
// the renderer does.
func parseThresholdNumber(s string) (float64, bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// writeDryRunOutput writes the dry-run result as JSON to stdout. The accumulated
// diagnostics and fit findings are folded into the single Findings envelope just
// before encoding. Returns nil on valid output, or an error to signal exit code 1
// for invalid.
func writeDryRunOutputTo(output dryRunOutput, writer io.Writer) error {
	output.buildFindingsEnvelope()
	enc := json.NewEncoder(writer)
	enc.SetIndent("", "  ")
	if err := enc.Encode(output); err != nil {
		return fmt.Errorf("failed to encode dry-run output: %w", err)
	}

	if !output.Valid {
		return fmt.Errorf("dry-run validation failed")
	}
	return nil
}

// decodeDryRunInput handles the shared authoring model and its patch envelope.
func decodeDryRunInput(data []byte) (*PresentationInput, *diagnostics.Diagnostic) {
	var patch PresentationPatchInput
	if err := json.Unmarshal(data, &patch); err == nil && len(patch.Operations) > 0 {
		input, err := applyPresentationPatch(patch)
		if err != nil {
			return nil, &diagnostics.Diagnostic{Code: "PATCH_ERROR", Message: fmt.Sprintf("failed to apply patch: %v", err), Severity: diagnostics.SeverityError}
		}
		return input, nil
	}
	var input PresentationInput
	if err := json.Unmarshal(data, &input); err != nil {
		return nil, &diagnostics.Diagnostic{Code: "INVALID_JSON", Message: fmt.Sprintf("failed to parse JSON: %v", err), Severity: diagnostics.SeverityError}
	}
	return &input, nil
}
