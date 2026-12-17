package main

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/resource"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// render_deck_spec inputs that come from outside the spec: the asset root,
// the URL resolver, a bring-your-own template carried by a deck_id, and the
// server's SVG configuration. Kept apart from the handler so the handler reads
// as the same compile → prepare → run flow the CLI uses.

// semanticAssetBaseDir is the directory relative asset paths (and a new
// template_path) resolve against for a render_deck_spec call: an explicit
// base_dir wins, then the root the deck_id's last render used, then the server
// CWD — the same fallback generate_presentation applies
// (go-slide-creator-b7qqg.1, .8).
func semanticAssetBaseDir(request mcp.CallToolRequest, src specSource) (string, *diagnostics.Diagnostic) {
	if raw, _ := request.GetArguments()["base_dir"].(string); strings.TrimSpace(raw) == "" && src.BaseDir != "" {
		return src.BaseDir, nil
	}
	return resolveBaseDirDiag(request)
}

// semanticAssetPrep resolves a compiled deck's URL and relative local asset
// references with the guards generate_presentation uses: the SSRF-protected
// resource resolver (mc.resolverOpts) and resolveLocalAssetPaths against
// baseDir under the configured image allow-list. RunPresentation expects both
// done (see presentation_runner.go); without them a relative image_case photo
// was silently dropped (go-slide-creator-b7qqg.1).
//
// The resolver's download cache must outlive generation because the resolved
// local paths are embedded in the slides, so the caller defers close until the
// render is finished.
type semanticAssetPrep struct {
	resolver *resource.Resolver
	cacheDir string
	baseDir  string
	allowed  []string
	// skipLocal leaves relative local paths alone (a stdin spec has no
	// directory to resolve them against).
	skipLocal bool

	// errors are the error-severity asset findings the pre-convert hook
	// refused on; warnings are the non-blocking ones, surfaced like generate.
	errors   []diagnostics.Diagnostic
	warnings []string
}

// semanticAssetPrepOptions is what the three render surfaces (CLI, HTTP, MCP)
// differ on; the prep itself is config-free.
type semanticAssetPrepOptions struct {
	ResolverOpts resource.ResolverOptions
	BaseDir      string
	SkipLocal    bool
	// Allow builds the image allow-list from the resolver's download cache
	// directory ("" when the deck has no URL references).
	Allow func(cacheDir string) []string
}

func newSemanticAssetPrep(input *PresentationInput, o semanticAssetPrepOptions) (*semanticAssetPrep, func(), error) {
	p := &semanticAssetPrep{baseDir: o.BaseDir, skipLocal: o.SkipLocal}
	closeFn := func() {}
	if hasURLReferences(input.Slides) {
		r, err := resource.NewResolver(o.ResolverOpts)
		if err != nil {
			return nil, closeFn, fmt.Errorf("resource resolver: %w", err)
		}
		p.resolver, p.cacheDir, closeFn = r, r.Dir(), r.Close
	}
	p.allowed = o.Allow(p.cacheDir)
	return p, closeFn, nil
}

func (mc *mcpConfig) newSemanticAssetPrep(input *PresentationInput, baseDir string) (*semanticAssetPrep, func(), error) {
	return newSemanticAssetPrep(input, semanticAssetPrepOptions{
		ResolverOpts: mc.resolverOpts,
		BaseDir:      baseDir,
		Allow: func(cacheDir string) []string {
			return imageAllowList(mc.cfg.Images.AllowedBasePaths, cacheDir)
		},
	})
}

// renderCompiledSpec is the one "compiled DeckSpec -> RunPresentation" core
// the CLI, the HTTP endpoint and MCP share: the prep's allow-list and
// pre-convert hook go into opts, the runner runs, and the failure or success
// builder applies the one severity model. A refused deck comes back as a
// result with OK=false plus the runner's error (a caller that must tell a
// cancelled context apart checks it); runRes is valid in both cases.
func renderCompiledSpec(ctx context.Context, input *PresentationInput, cr *semantic.CompileResult, opts RenderOptions, prep *semanticAssetPrep, start time.Time) (semanticRenderResult, RenderResult, error) {
	moved := bindSemanticKindLayoutsMoved(input, cr, opts)
	opts.AllowedImagePaths = prep.allowed
	opts.PreConvert = prep.preConvert(input)
	runRes, cleanup, renderErr := stageSemanticRender(ctx, input, opts, func(opts RenderOptions) (RenderResult, func(), error) {
		return selectSemanticRender(ctx, input, opts, moved)
	})
	defer cleanup()
	if renderErr != nil {
		return buildSemanticRunFailure(input, cr, runRes, renderErr, prep.semanticDiagnostics(cr)...), runRes, renderErr
	}
	res := buildSemanticRenderSuccess(input, cr, runRes, start)
	res.Warnings = append(res.Warnings, prep.warnings...)
	return res, runRes, nil
}

// stageSemanticRender keeps all layout comparison renders private. It publishes
// the selected deck only after the complete semantic render succeeds.
func stageSemanticRender(ctx context.Context, input *PresentationInput, opts RenderOptions, selectRender func(RenderOptions) (RenderResult, func(), error)) (RenderResult, func(), error) {
	staged, err := stageDeckOutput(runnerOutputPath(input, opts))
	if err != nil {
		return RenderResult{}, func() {}, err
	}
	defer staged.discard()
	opts.OutputDir = filepath.Dir(staged.path)
	runRes, cleanup, err := selectRender(opts)
	if err == nil {
		err = staged.publishResult(ctx, &runRes)
	}
	if err != nil {
		runRes.OutputPath = ""
		runRes.Overwrote = false
		if runRes.GenResult != nil {
			runRes.GenResult.OutputPath = ""
		}
	}
	return runRes, cleanup, err
}

func selectSemanticRender(ctx context.Context, input *PresentationInput, opts RenderOptions, moved map[int]string) (RenderResult, func(), error) {
	runRes, cleanup, renderErr := RunPresentation(ctx, input, opts)
	// A slide the default binder moved onto a page of the template that the
	// generator then refuses (text below the readable floor in the smaller
	// zone) goes back to the page it was on: the move may never make a deck
	// worse. Each retry restores the slides the refusal names.
	for try := 0; try < len(moved) && renderErr != nil; try++ {
		back := false
		for _, i := range refusedSlides(renderErr) {
			if prev, ok := moved[i]; ok {
				input.Slides[i].LayoutID = prev
				delete(moved, i)
				back = true
			}
		}
		if !back {
			break
		}
		cleanup()
		runRes, cleanup, renderErr = RunPresentation(ctx, input, opts)
	}
	// A moved slide whose page raises a title, readability or sibling-size finding
	// its own page did not goes back (go-slide-creator-qd93p).
	if renderErr == nil && len(moved) > 0 {
		runRes, cleanup, renderErr = revertMovesThatRenderWorse(ctx, input, opts, moved, runRes, cleanup)
	}
	// A moved slide whose figures now wrap ("9.5 / h") goes back too.
	if renderErr == nil && len(moved) > 0 {
		font := ""
		if a, err := analyzeAndInstallFonts(runRes.TemplatePath, opts.TemplateCache); err == nil && a != nil {
			font = a.Theme.BodyFont
		}
		if bad := movedSlidesWithWrappedFigures(runRes.OutputPath, font, moved, len(input.Slides)); len(bad) > 0 {
			runRes, cleanup, renderErr = revertWrappedMoves(ctx, input, opts, font, moved, bad, cleanup)
		}
	}
	return runRes, cleanup, renderErr
}

// refusedSlideRe finds the slide a refusal names ("slide 10 (layout ...", "slide
// 11: ...") and refusedPathRe the one a located path names ("/slides/9/...").
var (
	refusedSlideRe = regexp.MustCompile(`\bslide (\d+)\b`)
	refusedPathRe  = regexp.MustCompile(`/slides/(\d+)\b`)
)

// refusedSlides are the 0-based indices of the slides a failed run's error
// names, in order and without repeats.
func refusedSlides(err error) []int {
	var out []int
	add := func(i int) {
		if i >= 0 && !slices.Contains(out, i) {
			out = append(out, i)
		}
	}
	msg := err.Error()
	for _, m := range refusedSlideRe.FindAllStringSubmatch(msg, -1) {
		if n, e := strconv.Atoi(m[1]); e == nil {
			add(n - 1)
		}
	}
	for _, m := range refusedPathRe.FindAllStringSubmatch(msg, -1) {
		if n, e := strconv.Atoi(m[1]); e == nil {
			add(n)
		}
	}
	return out
}

// preConvert is the RunPresentation PreConvert hook: it runs at the point the
// raw pipeline resolves assets, so error precedence matches the CLI.
func (p *semanticAssetPrep) preConvert(input *PresentationInput) func() error {
	return func() error {
		if p.resolver != nil {
			if urlFindings := resolveURLs(input.Slides, p.resolver); len(urlFindings) > 0 {
				p.errors = append(p.errors, diagnostics.FilterBySeverity(urlFindings, diagnostics.SeverityError)...)
				return iconFindingsToError(urlFindings)
			}
		}
		if p.skipLocal {
			return nil
		}
		findings := resolveLocalAssetPaths(input.Slides, p.baseDir, p.allowed...)
		if err := iconFindingsToError(findings); err != nil {
			p.errors = append(p.errors, diagnostics.FilterBySeverity(findings, diagnostics.SeverityError)...)
			return err
		}
		for _, d := range findings {
			if d.Severity != diagnostics.SeverityError {
				p.warnings = append(p.warnings, fmt.Sprintf("%s at %s: %s", d.Code, d.Path, d.Message))
			}
		}
		return nil
	}
}

// semanticDiagnostics maps the refused asset findings back to the DeckSpec
// paths the author wrote, keeping the raw path as evidence.
func (p *semanticAssetPrep) semanticDiagnostics(cr *semantic.CompileResult) []semanticDiagnostic {
	return semanticAssetDiagnostics(cr, p.errors)
}

// semanticRenderRoots resolves a DeckSpec call's asset root and its
// bring-your-own template file: a template_path argument (when the spec pins
// no meta.template) vetted against the asset root, else the deck_id's stored
// file. The returned baseDir is set even when the template fails, so the
// handle keeps it.
func semanticRenderRoots(request mcp.CallToolRequest, src specSource, argTemplate, rawTemplatePath, metaTemplate string) (baseDir, templatePath string, d *diagnostics.Diagnostic) {
	baseDir, d = semanticAssetBaseDir(request, src)
	if d != nil {
		return "", "", d
	}
	if rawTemplatePath != "" && metaTemplate == "" {
		templatePath, d = resolveGuardedTemplatePath("template_path", rawTemplatePath, baseDir)
	} else {
		templatePath, d = storedByoTemplatePath(src, argTemplate, rawTemplatePath, metaTemplate)
	}
	return baseDir, templatePath, d
}

// storedByoTemplatePath returns the bring-your-own template a deck_id carries,
// re-vetted against the root it was first vetted in, when this call names no
// template of its own. "" means the handle has none or the call overrides it.
func storedByoTemplatePath(src specSource, argTemplate, rawTemplatePath, metaTemplate string) (string, *diagnostics.Diagnostic) {
	if src.TemplatePath == "" || argTemplate != "" || rawTemplatePath != "" || metaTemplate != "" {
		return "", nil
	}
	return resolveGuardedTemplatePath("template_path", src.TemplatePath, src.BaseDir)
}

// withServerSVGConfig fills the SVG knobs from the server's effective config
// (defaults + config file + SVG_* env overrides), the same values
// generate_presentation hands the generator, so an operator's PNG / EMF
// strategy, scale, compatibility mode and PNG width apply to render_deck_spec
// too (go-slide-creator-b7qqg.11).
func (mc *mcpConfig) withServerSVGConfig(opts RenderOptions) RenderOptions {
	opts.SVGStrategy = string(mc.cfg.SVG.Strategy)
	opts.SVGScale = mc.cfg.SVG.Scale
	opts.SVGNativeCompat = string(mc.cfg.SVG.NativeCompatibility)
	opts.MaxPNGWidth = mc.cfg.SVG.MaxPNGWidth
	return opts
}
