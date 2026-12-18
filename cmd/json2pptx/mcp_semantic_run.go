package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// The one run behind render_deck_spec and validate_deck_spec
// (go-slide-creator-3rn3s, go-slide-creator-2dit4).
//
// validate_deck_spec runs the same function render does, into a scratch
// directory it removes, and reports that run's diagnostics, so findings only
// generation produces (a wrapped title, a contrast fix, a collapsed plot area,
// the refusal itself) are never missing from a validate. One spec revision on
// one template has one finding set, whichever tool is asked.

// specRunOptions are the per-call knobs of one compiled-spec run.
type specRunOptions struct {
	// ArgTemplate / RawTemplatePath are the call's own template arguments
	// (not the deck handle's), used to resolve a bring-your-own template.
	ArgTemplate     string
	RawTemplatePath string
	// OutputDir / OutputFilename name the artifact.
	OutputDir        string
	OutputFilename   string
	OutputValidation string
	// DefaultOutputSpec seeds an automatic filename after the effective template
	// has resolved. Validation trials leave this nil and use their scratch path.
	DefaultOutputSpec []byte
	Start             time.Time
	// Stage asks the tool handler to publish and admit cache entries only
	// after the deck revision check.
	Stage bool
}

// specRunOutcome is what one compiled-spec run produced.
type specRunOutcome struct {
	// Result is the render result: success, or a refusal with its findings.
	Result semanticRenderResult
	// Early is a transport-level error result (an unresolvable template, a
	// resolver that could not start) that replaces the tool's own response.
	Early *mcp.CallToolResult
	// EarlyDiagnostics are Early's findings, for a caller that reports them in
	// its own envelope instead.
	EarlyDiagnostics []diagnostics.Diagnostic
	// BaseDir / TemplatePath are the asset root and bring-your-own template
	// file the run resolved, for the deck handle.
	BaseDir      string
	TemplatePath string
	// TemplateHash is the effective digest of the template the run generated on
	// (go-slide-creator-qhhgv).
	TemplateHash     string
	Staged           stagedDeckOutput
	CacheEntry       *validatedRun
	TemplateSnapshot *templateSnapshot
	StageError       error
	// ChartNative reports that the compiled deck asked for native chart
	// output (meta.chart_output).
	ChartNative bool
}

// runCompiledDeckSpec renders a compiled DeckSpec through the shared runner:
// deck defaults and named settings, the asset root and template file, guarded
// asset resolution, RunPresentation, and the result builders that apply the
// one severity model. It is the whole of a render between "the spec compiled"
// and "here is the result".
func (mc *mcpConfig) runCompiledDeckSpec(ctx context.Context, tool string, request mcp.CallToolRequest, src specSource, spec *semantic.DeckSpec, input *PresentationInput, compileResult *semantic.CompileResult, opts specRunOptions) specRunOutcome {
	var out specRunOutcome

	// Apply the shared pre-render prep a compiled deck still needs (deck defaults
	// and named style references), then render through the shared in-memory
	// runner with the standard native-SVG knobs — the same flow as the CLI.
	applyDefaults(input)
	resolveInputNamedSettingsForDir(mc.templatesDir, input)

	// One root frames every relative path this render reads (asset references
	// and a template_path), and a caller-supplied or deck_id-carried .pptx
	// renders the deck when the spec pins no template of its own
	// (go-slide-creator-ydbk, b7qqg.1, b7qqg.8).
	pinned := src.pinnedSnapshot(spec.Meta.Template, opts.ArgTemplate, opts.RawTemplatePath)
	var baseDir, resolvedTemplatePath string
	var d *diagnostics.Diagnostic
	if pinned == nil {
		baseDir, resolvedTemplatePath, d = semanticRenderRoots(request, src, opts.ArgTemplate, opts.RawTemplatePath, spec.Meta.Template)
	} else {
		baseDir, d = semanticAssetBaseDir(request, src)
		resolvedTemplatePath = src.TemplatePath
	}
	out.BaseDir, out.TemplatePath = baseDir, resolvedTemplatePath
	if d != nil {
		mc.logRenderEvent(ctx, mcp.LoggingLevelWarning, "deck base_dir or template path invalid", map[string]any{"tool": tool})
		out.Result = buildSemanticRenderFailure(compileResult, errors.New(d.Message))
		out.Result.Diagnostics = append(out.Result.Diagnostics, semanticDiagFromCompile(*d))
		return out
	}
	templateFile := resolvedTemplatePath
	if pinned != nil {
		path, cleanup, err := pinned.materialize()
		if err != nil {
			out.Result = buildSemanticRenderFailure(compileResult, fmt.Errorf("restore template snapshot: %w", err))
			return out
		}
		templateFile = path
		defer cleanup()
	} else if templateFile == "" {
		path, templateCleanup, err := resolveTemplatePath(input.Template, mc.templatesDir)
		if err != nil {
			out.EarlyDiagnostics = []diagnostics.Diagnostic{
				*withTemplateRetry(semanticTemplateDiagnostic(input.Template, mc.templatesDir, templateResolutionCode(err), err), request, tool, "template"),
			}
			out.Early = api.MCPDiagnosticsError(out.EarlyDiagnostics)
			return out
		}
		templateFile = path
		defer templateCleanup()
	}
	templateHash, snapshot, hashErr := readTemplateSnapshot(templateFile)
	if hashErr == nil {
		out.TemplateHash = templateHash
		if opts.Stage {
			out.TemplateSnapshot = snapshot
		} else {
			mc.templateSnapshots.keep(templateHash, snapshot)
		}
	}
	if opts.OutputFilename == "" && opts.DefaultOutputSpec != nil {
		opts.OutputFilename = deckSpecOutputFilename(spec.Meta.Title, opts.DefaultOutputSpec,
			cmp.Or(out.TemplatePath, input.Template))
	}

	// URL and relative asset references resolve inside the runner, with the
	// guards generate_presentation uses; the download cache lives until the
	// render is done (go-slide-creator-b7qqg.1).
	assets, closeAssets, assetErr := mc.newSemanticAssetPrep(input, baseDir)
	defer closeAssets()
	if assetErr != nil {
		out.EarlyDiagnostics = []diagnostics.Diagnostic{{
			Code: string(diagnostics.CodeURLResolverInit), Message: assetErr.Error(), Severity: diagnostics.SeverityError,
		}}
		out.Early = api.MCPSimpleError("URL_RESOLVER_INIT", assetErr.Error())
		return out
	}

	if opts.Stage {
		out.Staged, out.StageError = stageSpecRun(input, src.DryRun, &opts)
		if out.StageError != nil {
			return out
		}
	}

	// A render of the deck validate just generated promotes that file instead of
	// generating it again, and one that differs only in speaker notes patches
	// them into the kept deck (go-slide-creator-ubbkl).
	var fp runFingerprint
	if tool == "render_deck_spec" || (tool == "validate_deck_spec" && keepsValidatedRun(ctx)) {
		fp = mc.runFingerprints(input, compileResult.Diagnostics, out.TemplateHash, baseDir, opts)
	}
	if tool == "render_deck_spec" && fp.key != "" && mc.useSpecRunCache(ctx, input, &out, fp, opts, src.DryRun) {
		return out
	}

	// SVG knobs come from the server's effective config, as for
	// generate_presentation (go-slide-creator-b7qqg.11).
	generationRuns.Add(1)
	res, rendered, _ := renderCompiledSpec(ctx, input, compileResult, mc.withServerSVGConfig(RenderOptions{
		OutputDir:            opts.OutputDir,
		OutputFilename:       opts.OutputFilename,
		TemplatesDir:         mc.templatesDir,
		ResolvedTemplatePath: templateFile,
		OutputValidation:     opts.OutputValidation,
		AccentStrategy:       patterns.AccentStrategy(input.AccentStrategy),
	}), assets, opts.Start)
	out.Result = res
	// A live template can change while its deck is rendered. Never promote
	// bytes under an identity different from the analysis that produced them.
	if rendered.TemplateHash != "" && out.TemplateHash != rendered.TemplateHash {
		out.TemplateHash, out.TemplateSnapshot = rendered.TemplateHash, nil
		return out
	}
	if fp.key != "" && (tool == "validate_deck_spec" || tool == "render_deck_spec") {
		mc.keepSpecRun(&out, fp, opts.Stage, src.DryRun)
	}
	return out
}

func (mc *mcpConfig) useSpecRunCache(ctx context.Context, input *PresentationInput, out *specRunOutcome, fp runFingerprint, opts specRunOptions, dryRun bool) bool {
	target := runnerOutputPath(input, RenderOptions{OutputDir: opts.OutputDir, OutputFilename: opts.OutputFilename})
	if promoted, ok, err := mc.promoteValidatedRun(ctx, fp.key, target, opts.Start); ok || err != nil {
		out.Result, out.StageError = promoted, err
		return true
	}
	patched, ok, err := mc.patchKeptNotes(ctx, fp, target, opts.Start)
	if ok || err != nil {
		out.Result, out.StageError = patched, err
	}
	if ok {
		mc.keepSpecRun(out, fp, opts.Stage, dryRun)
	}
	return ok || err != nil
}

func stageSpecRun(input *PresentationInput, dryRun bool, opts *specRunOptions) (stagedDeckOutput, error) {
	if dryRun {
		opts.OutputFilename = "preview-" + strings.TrimPrefix(newDeckID(), "deck_") + ".pptx"
	}
	target := runnerOutputPath(input, RenderOptions{OutputDir: opts.OutputDir, OutputFilename: opts.OutputFilename})
	staged, err := stageDeckOutput(target)
	if err != nil {
		return staged, err
	}
	opts.OutputDir = filepath.Dir(staged.path)
	opts.OutputFilename = filepath.Base(staged.path)
	return staged, nil
}

func (mc *mcpConfig) keepSpecRun(out *specRunOutcome, fp runFingerprint, staged, dryRun bool) {
	if staged && dryRun {
		return
	}
	if staged {
		out.CacheEntry = mc.prepareValidatedRun(fp, out.Result)
	} else {
		mc.keepValidatedRun(fp, out.Result)
	}
}

// specTemplateChoice is the template a DeckSpec call evaluates and where the
// choice came from (go-slide-creator-2dit4).
type specTemplateChoice struct {
	// Default is the template to compile with when the spec pins none: the
	// call's argument, else the deck handle's bound template.
	Default string
	// Source names what decided the evaluated template: "meta.template",
	// "template argument", "template_path argument", "deck_id", or
	// "archetype default".
	Source string
	// Warnings explain a choice the caller may not expect.
	Warnings []string
	// Bind is the template to bind to the deck handle on this call ("" keeps
	// what the handle has).
	Bind string
	// OneOff reports that the call's template argument applies to this call
	// only: the handle is already bound to another template.
	OneOff bool
	// Override is the template argument when it replaces the spec's own
	// meta.template for this call (go-slide-creator-ifkxs).
	Override string
	// PathNote says a template_path argument was ignored because a template
	// argument came with it.
	PathNote string
}

// addPathNote appends the ignored-template_path warning unless a warning
// already names the file.
func (c *specTemplateChoice) addPathNote() {
	if c.PathNote == "" {
		return
	}
	for _, w := range c.Warnings {
		if strings.Contains(w, "template_path") {
			return
		}
	}
	c.Warnings = append(c.Warnings, c.PathNote)
}

// evaluated returns the spec as this call evaluates it: the spec itself, or a
// copy whose meta.template is the call's template argument.
func (c specTemplateChoice) evaluated(spec *semantic.DeckSpec) *semantic.DeckSpec {
	if c.Override == "" || spec == nil {
		return spec
	}
	out := *spec
	out.Meta.Template = c.Override
	return &out
}

// resolveSpecTemplate applies the DeckSpec template precedence and the deck
// handle's binding rule. The call's template argument wins for that call;
// then meta.template; then a template_path argument; then the template the
// deck_id is bound to; then the configured default template (templates.default),
// then the archetype default.
//
// A template argument that differs from meta.template replaces it for the
// call, and the response says so; the spec and the deck's binding keep the pin
// (go-slide-creator-ifkxs).
//
// A deck_id is bound by the first call that names a template for it, and the
// binding then changes only through a patch to /meta/template: a later call
// naming a different template is evaluated on that template for that call
// alone and says so, so a one-off render never changes what later validates
// measure against.
func resolveSpecTemplate(metaTemplate, argTemplate, argTemplatePath string, src specSource) specTemplateChoice {
	c := specTemplateChoice{Default: argTemplate}
	bound := cmp.Or(src.Template, src.TemplatePath)
	// template outranks template_path; say so rather than drop the file
	// without a word (go-slide-creator-yg9p9).
	pathNote := ""
	if argTemplate != "" && argTemplatePath != "" {
		pathNote = fmt.Sprintf("template_path %q was ignored: the template argument %q wins over a template file (template > meta.template > template_path > archetype default); drop one of them", argTemplatePath, argTemplate)
	}
	c.PathNote = pathNote
	switch {
	case metaTemplate != "" && argTemplate != "" && argTemplate != metaTemplate:
		c.Source = "template argument"
		c.Override = argTemplate
		c.Bind = metaTemplate
		c.Warnings = append(c.Warnings, semantic.TemplateOverrideWarning(metaTemplate, argTemplate))
		c.addPathNote()
		return c
	case metaTemplate != "":
		// The spec's own pin is the deck's template, and the handle follows
		// it: patching /meta/template is how a deck changes template.
		c.Source = "meta.template"
		c.Bind = metaTemplate
		if w := templatePrecedenceWarning(metaTemplate, argTemplatePath); w != "" {
			c.Warnings = append(c.Warnings, w)
		}
	case argTemplatePath != "" && argTemplate == "":
		c.Source = "template_path argument"
		c.OneOff = bound != "" && src.TemplatePath != argTemplatePath
	case argTemplate != "":
		c.Source = "template argument"
		if bound == "" {
			c.Bind = argTemplate
		} else if src.Template != argTemplate {
			c.OneOff = true
		}
	case bound != "":
		c.Source = "deck_id"
		c.Default = src.Template
	case semantic.ConfiguredDefaultTemplate() != "":
		c.Source = "configured default"
	default:
		c.Source = "archetype default"
	}
	if c.OneOff {
		requested, boundName := argTemplate, src.Template
		if argTemplatePath != "" && requested == "" {
			requested = filepath.Base(argTemplatePath)
		}
		if src.TemplatePath != "" && boundName == "" {
			boundName = filepath.Base(src.TemplatePath)
		}
		c.Warnings = append(c.Warnings, fmt.Sprintf(
			"this call was evaluated on %s, but the deck_id stays bound to %q: a deck's template changes only by patch; to switch it, patch [{\"op\":\"add\",\"path\":\"/meta/template\",\"value\":<name>}]",
			requested, boundName))
	}
	c.addPathNote()
	return c
}

// resolveSpecTemplateMCP is resolveSpecTemplate for the MCP tools: their
// caller can patch the deck, so the override warning ends with the patch that
// keeps the template. The CLI and the HTTP endpoints call resolveSpecTemplate
// and get the sentence without it — their caller edits the spec it sent
// (go-slide-creator-7kh6y).
func resolveSpecTemplateMCP(metaTemplate, argTemplate, argTemplatePath string, src specSource) specTemplateChoice {
	c := resolveSpecTemplate(metaTemplate, argTemplate, argTemplatePath, src)
	if c.Override != "" {
		c.Warnings = []string{semantic.TemplateOverridePatchWarning(metaTemplate, c.Override)}
		c.addPathNote()
	}
	if src.TemplateNote != "" {
		c.Warnings = append(c.Warnings, src.TemplateNote)
	}
	return c
}

// unpinnedTemplateWarning tells the caller that nothing in the spec fixes the
// template its findings were measured against.
func unpinnedTemplateWarning(evaluated, source string) string {
	if evaluated == "" {
		return "the spec pins no template and none was given, so template-dependent checks (fit, readability, contrast) did not run; set meta.template or pass template / template_path"
	}
	return fmt.Sprintf("the spec pins no template: findings were measured on %q (%s). Fit and readability differ by template, so render on the same one — set meta.template, or pass the same template when you render", evaluated, source)
}

// trialRenderDir creates the scratch directory a validating run writes its
// throwaway deck into.
func trialRenderDir() (string, func(), error) {
	dir, err := os.MkdirTemp("", "json2pptx-validate-*")
	if err != nil {
		return "", func() {}, err
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil
}
