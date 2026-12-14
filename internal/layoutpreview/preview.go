// Package layoutpreview generates PNG preview images for template slide layouts.
// It creates a minimal single-slide PPTX per layout using the generator, converts
// to PNG via LibreOffice + ImageMagick, and caches the results on disk.
package layoutpreview

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/libreoffice"
	"github.com/sebahrens/json2pptx/internal/render"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/userdirs"
)

// Result holds the preview PNG paths keyed by layout ID.
type Result struct {
	Paths         map[string]string // layout ID -> absolute path to PNG file
	CacheIdentity string            // template, recipe, runtime and density identity
	// Failed names the layouts that could not be rendered (the generator
	// refused their sample content, or their synthesized part is missing) and
	// why. The remaining layouts still carry previews (go-slide-creator-pr6ab).
	Failed []Failure
}

// Failure is one layout whose preview could not be generated.
type Failure struct {
	LayoutID string `json:"layout_id"`
	Reason   string `json:"reason"`
}

// generateError marks a failure of the deterministic generation step (as
// opposed to a renderer timeout or cancellation), which a retry cannot fix and
// is therefore cached.
type generateError struct{ err error }

func (e *generateError) Error() string { return e.err.Error() }
func (e *generateError) Unwrap() error { return e.err }

const (
	failedFileName = "failed.json"
)

// previewFailures is the on-disk record of a build's failed layouts, or of a
// whole-build generation failure (Error), so the next call does not re-run it.
type previewFailures struct {
	Layouts []Failure `json:"layouts,omitempty"`
	Error   string    `json:"error,omitempty"`
}

func readFailures(previewDir string) (previewFailures, bool) {
	var pf previewFailures
	data, err := os.ReadFile(filepath.Join(previewDir, failedFileName)) // #nosec G304 -- configured preview cache
	if err != nil {
		return pf, false
	}
	if json.Unmarshal(data, &pf) != nil {
		return pf, false
	}
	return pf, true
}

func writeFailures(previewDir string, pf previewFailures) {
	if data, err := json.Marshal(pf); err == nil {
		_ = os.WriteFile(filepath.Join(previewDir, failedFileName), data, 0o644) // #nosec G306 -- cache file
	}
}

// Options configures preview generation.
type Options struct {
	// CacheDir is the base directory for cached previews.
	// Defaults to ~/.cache/json2pptx/layout-previews if empty.
	CacheDir string
	// DPI controls the rendering density (default: 96).
	DPI int
	// LibreOfficeProfileDir, when set, runs LibreOffice with a private user
	// profile (-env:UserInstallation) so concurrent renders do not collide on
	// the shared default profile. Empty = LibreOffice's default profile.
	LibreOfficeProfileDir string
}

func (o *Options) loProfileArgs() []string {
	if o == nil {
		return nil
	}
	return libreoffice.ProfileArgs(o.LibreOfficeProfileDir)
}

func (o *Options) cacheDir() string {
	if o != nil && o.CacheDir != "" {
		return o.CacheDir
	}
	return DefaultCacheDir()
}

// DefaultCacheDir returns the base directory layout-preview PNGs are cached
// under when no explicit Options.CacheDir is set
// (the per-OS cache directory + layout-previews, see defaultCacheDirIn; a temp
// dir when no home directory can be resolved). It is exported so discovery
// surfaces (skill-info / list_templates) can report the preview cache location
// to agents alongside the read-only opt-out.
func DefaultCacheDir() string { return defaultCacheDirIn(userdirs.Current()) }

// defaultCacheDirIn resolves the cache through the shared per-OS resolver:
// JSON2PPTX_CACHE_DIR, JSON2PPTX_HOME, then ~/Library/Caches/json2pptx,
// %LOCALAPPDATA%\json2pptx or $XDG_CACHE_HOME|~/.cache, each + layout-previews.
// A pre-resolver ~/.cache/json2pptx/layout-previews that already exists is read
// (and written) until the new directory exists, so an upgrade keeps its cache.
func defaultCacheDirIn(env userdirs.Env) string {
	cands := env.Dirs(userdirs.KindCache, "layout-previews", "")
	if len(cands) == 0 {
		return filepath.Join(os.TempDir(), "json2pptx-layout-previews")
	}
	if first, ok := userdirs.First(cands); ok {
		return first.Path
	}
	if env.Home != "" {
		legacy := filepath.Join(env.Home, ".cache", "json2pptx", "layout-previews")
		if env.Exists != nil && env.Exists(legacy) {
			return legacy
		}
	}
	return cands[0].Path
}

func (o *Options) dpi() int {
	if o != nil && o.DPI > 0 {
		return o.DPI
	}
	return 96
}

// Deadlines for the external preview subprocesses and for a whole cold
// preview build. They are vars so tests can shrink them to force a timeout
// with a fake hung binary (go-slide-creator-b7qqg.6). The LibreOffice step
// converts one slide per layout in a single run, so it gets more headroom than
// a render-tool conversion; each ImageMagick call rasterizes a single page.
var (
	previewLibreOfficeTimeout = 180 * time.Second
	previewImageMagickTimeout = 60 * time.Second
	previewTotalTimeout       = 5 * time.Minute
)

// previewTimeoutError rewraps a renderer *render.TimeoutError with guidance
// for the discovery surfaces (list_templates, examine_template, skill-info)
// rather than the render tools' force=true retry. errors.As still reaches the
// underlying *render.TimeoutError (tool, code, elapsed).
func previewTimeoutError(step string, err error) error {
	var te *render.TimeoutError
	if !errors.As(err, &te) {
		return err
	}
	return &previewTimeout{
		msg: fmt.Sprintf("layout preview %s: %s. Previews are optional: retry discovery, or pass "+
			"read_only=true / --no-preview to skip them; if it recurs the renderer is likely wedged — "+
			"restart LibreOffice/ImageMagick", step, te.Summary()),
		err: te,
	}
}

// previewTimeout carries discovery guidance in its message while unwrapping to
// the structured *render.TimeoutError, whose own message cites the render
// tools' force=true retry that discovery does not take.
type previewTimeout struct {
	msg string
	err error
}

func (e *previewTimeout) Error() string { return e.msg }
func (e *previewTimeout) Unwrap() error { return e.err }

// Generate produces PNG preview images for each layout in the template.
// Returns nil if LibreOffice or ImageMagick is not available (graceful degradation).
// It runs without a request context; callers on a request path should use
// GenerateContext so cancellation reaches the renderer subprocesses.
func Generate(templatePath string, analysis *types.TemplateAnalysis, opts *Options) (*Result, error) {
	return GenerateContext(context.Background(), templatePath, analysis, opts)
}

// GenerateContext is Generate bound to ctx: cancelling ctx (or exceeding the
// per-step / total preview deadlines) kills the LibreOffice or ImageMagick
// process group it started, removes its own temp files and partially written
// PNGs, and returns an error. Deadline overruns wrap a *render.TimeoutError.
func GenerateContext(ctx context.Context, templatePath string, analysis *types.TemplateAnalysis, opts *Options) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	// Check tool availability — graceful degradation when missing
	if !hasLibreOffice() || !hasRasterizer() {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	cacheDir := opts.cacheDir()
	templateName := strings.TrimSuffix(filepath.Base(templatePath), ".pptx")

	// Reuse only previews from the same template, generator, recipe, renderer
	// and effective resolution. Legacy template-only caches are left untouched.
	hash, err := currentPreviewCacheIdentityContext(templatePath, analysis, opts)
	if err != nil {
		return nil, fmt.Errorf("identify preview cache: %w", err)
	}

	previewDir := filepath.Join(cacheDir, templateName, hash)

	// Check if cache is valid (marker file exists and PNGs present)
	markerPath := filepath.Join(previewDir, ".done")
	known, hasKnown := readFailures(previewDir)
	if hasKnown && known.Error != "" {
		// A deterministic generation failure was recorded for this exact
		// template, recipe and runtime: re-running it only costs seconds.
		return nil, fmt.Errorf("%s (cached failure)", known.Error)
	}
	if _, err := os.Stat(markerPath); err == nil {
		if result, _ := collectCachedPreviews(previewDir, analysis, known.Layouts); result != nil {
			result.CacheIdentity = hash
			// A hit counts as use: the sweep ages sets by their marker.
			now := time.Now()
			_ = os.Chtimes(markerPath, now, now)
			return result, nil
		}
		// Stale marker with no PNGs — regenerate
		_ = os.Remove(markerPath)
	}

	// Generate previews
	if err := os.MkdirAll(previewDir, 0755); err != nil {
		return nil, fmt.Errorf("create preview dir: %w", err)
	}

	// Generate a single PPTX with all layouts (one slide per layout)
	// then split the resulting PDF pages into individual PNGs.
	buildCtx, cancel := context.WithTimeout(ctx, previewTotalTimeout)
	defer cancel()
	failed, err := generateAllPreviews(buildCtx, templatePath, analysis, previewDir, opts.dpi(), opts.loProfileArgs())
	if err != nil {
		var ge *generateError
		if errors.As(err, &ge) {
			writeFailures(previewDir, previewFailures{Error: err.Error()})
		}
		return nil, err
	}

	result, err := collectCachedPreviews(previewDir, analysis, failed)
	if err != nil {
		return nil, fmt.Errorf("incomplete layout previews: %w", err)
	}
	if result == nil {
		return nil, fmt.Errorf("no layout previews generated")
	}
	result.CacheIdentity = hash
	if len(failed) > 0 {
		writeFailures(previewDir, previewFailures{Layouts: failed})
	}
	// Only a complete, readable set may be marked reusable.
	if err := os.WriteFile(markerPath, []byte(time.Now().Format(time.RFC3339)), 0644); err != nil {
		return nil, fmt.Errorf("mark layout previews complete: %w", err)
	}
	// A new set was just added, so this is the moment the cache can have
	// outgrown its bound; hits above never pay for the walk.
	_, _ = SweepCache(cacheDir, CacheMaxAge, CacheMaxBytes, previewDir)
	return result, nil
}

// generateAllPreviews creates a PPTX with one slide per layout, converts to PDF,
// then splits into per-layout PNG files. Every external step is bounded by ctx
// and its own deadline through internal/render's owned-process runner, and on
// failure the PNGs this call wrote are removed so no partial set lingers in the
// cache directory (other files there are left alone).
func generateAllPreviews(ctx context.Context, templatePath string, analysis *types.TemplateAnalysis, previewDir string, dpi int, loArgs []string) (failed []Failure, err error) {
	tmpDir, err := os.MkdirTemp("", "layoutpreview-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	var written []string
	defer func() {
		if err != nil {
			for _, p := range written {
				_ = os.Remove(p)
			}
		}
	}()

	// Build slide specs — one slide per layout with sample content so
	// placeholder positions are visible in the rendered PNG. The synthesized
	// and normalized layout parts travel with the request: a layout the
	// template only gets from synthesis does not exist in the raw package.
	synthetic := analysis.SyntheticFiles()
	build := func(layouts []types.LayoutMetadata, out string) error {
		slides := make([]generator.SlideSpec, len(layouts))
		for i, layout := range layouts {
			slides[i] = generator.SlideSpec{LayoutID: layout.ID, Content: SampleContent(layout)}
		}
		_, gerr := generator.Generate(ctx, generator.GenerationRequest{
			TemplatePath:          templatePath,
			OutputPath:            out,
			Slides:                slides,
			ExcludeTemplateSlides: true,
			SyntheticFiles:        synthetic,
		})
		return gerr
	}

	// Generate a PPTX using the real generator. When it refuses the deck, find
	// the layouts it refuses one by one and render the rest, so one
	// unrenderable layout does not cost the template every preview.
	layouts := analysis.Layouts
	pptxPath := filepath.Join(tmpDir, "layouts.pptx")
	if gerr := build(layouts, pptxPath); gerr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("layout preview cancelled: %w", ctxErr)
		}
		var good []types.LayoutMetadata
		for _, l := range layouts {
			if lerr := build([]types.LayoutMetadata{l}, filepath.Join(tmpDir, "probe.pptx")); lerr != nil {
				failed = append(failed, Failure{LayoutID: l.ID, Reason: lerr.Error()})
				continue
			}
			good = append(good, l)
		}
		if len(failed) == 0 || len(good) == 0 {
			return nil, &generateError{fmt.Errorf("generate preview pptx: %w", gerr)}
		}
		layouts = good
		if gerr := build(layouts, pptxPath); gerr != nil {
			return nil, &generateError{fmt.Errorf("generate preview pptx: %w", gerr)}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("layout preview cancelled: %w", err)
	}

	// Convert to PDF via LibreOffice
	args := append(append([]string(nil), loArgs...), "--headless", "--convert-to", "pdf", "--outdir", tmpDir, pptxPath)
	if stderr, err := render.RunLibreOfficeBounded(ctx, pptxPath, previewLibreOfficeTimeout, libreOfficeBin(), args...); err != nil {
		return nil, previewStepError(ctx, "libreoffice convert", err, stderr)
	}

	pdfPath := filepath.Join(tmpDir, "layouts.pdf")
	if _, err := os.Stat(pdfPath); err != nil {
		return nil, fmt.Errorf("pdf not created by libreoffice")
	}

	// Split PDF pages into individual PNGs: ImageMagick, or poppler's pdftoppm
	// where ImageMagick cannot read the PDF (no Ghostscript, a security policy)
	// or is not installed.
	rast := &pageRasterizer{pdfPath: pdfPath, dpi: dpi}
	for i, layout := range layouts {
		pngPath := filepath.Join(previewDir, layout.ID+".png")
		written = append(written, pngPath)
		if stderr, err := rast.page(ctx, i, pngPath); err != nil {
			return nil, previewStepError(ctx, fmt.Sprintf("rasterize layout %s (page %d)", layout.ID, i+1), err, stderr)
		}
	}

	return failed, nil
}

// previewStepError turns a failed bounded subprocess into an actionable error:
// a renderer deadline keeps its *render.TimeoutError (with discovery-specific
// guidance), an exhausted total preview budget or caller cancellation keeps the
// context error, and other failures carry the captured stderr.
func previewStepError(ctx context.Context, step string, err error, stderr string) error {
	var te *render.TimeoutError
	if errors.As(err, &te) {
		return previewTimeoutError(step, err)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			return fmt.Errorf("layout preview %s: preview build exceeded its %s budget. Previews are optional: "+
				"retry discovery, or pass read_only=true / --no-preview to skip them: %w", step, previewTotalTimeout, ctxErr)
		}
		return fmt.Errorf("layout preview %s cancelled: %w", step, ctxErr)
	}
	if s := strings.TrimSpace(stderr); s != "" {
		return fmt.Errorf("%s: %w: %s", step, err, s)
	}
	return fmt.Errorf("%s: %w", step, err)
}

func collectCachedPreviews(previewDir string, analysis *types.TemplateAnalysis, failed []Failure) (*Result, error) {
	result := &Result{Paths: make(map[string]string), Failed: failed}
	skip := make(map[string]bool, len(failed))
	for _, f := range failed {
		skip[f.LayoutID] = true
	}
	for _, layout := range analysis.Layouts {
		if skip[layout.ID] {
			continue
		}
		pngPath := filepath.Join(previewDir, layout.ID+".png")
		f, err := os.Open(pngPath) // #nosec G304 -- expected layout ID in configured preview cache
		if err != nil {
			return nil, fmt.Errorf("layout %s preview missing: %w", layout.ID, err)
		}
		_, err = png.Decode(f)
		_ = f.Close()
		if err != nil {
			return nil, fmt.Errorf("layout %s preview unreadable: %w", layout.ID, err)
		}
		result.Paths[layout.ID] = pngPath
	}
	if len(result.Paths) == 0 {
		return nil, nil
	}
	return result, nil
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// The render binaries are resolved by internal/render, the single place that
// knows libreoffice/soffice and magick/convert are the same tool under
// different names (go-slide-creator-rdql).
func hasLibreOffice() bool {
	_, err := render.OfficeCommand()
	return err == nil
}

func libreOfficeBin() string {
	bin, err := render.OfficeCommand()
	if err != nil {
		return "soffice"
	}
	return bin
}

func hasImageMagick() bool {
	_, err := render.ImageMagickCommand()
	return err == nil
}

func imageMagickBin() string {
	path, _ := render.ImageMagickCommand()
	return path
}

func hasPdftoppm() bool {
	_, err := render.PdftoppmCommand()
	return err == nil
}

// hasRasterizer reports a way to turn a PDF page into a PNG: ImageMagick or
// poppler's pdftoppm.
func hasRasterizer() bool { return hasImageMagick() || hasPdftoppm() }

// rasterizerBin is the binary whose identity keys the preview cache: ImageMagick
// when installed (so existing caches stay valid), else pdftoppm.
func rasterizerBin() string {
	if bin := imageMagickBin(); bin != "" {
		return bin
	}
	bin, _ := render.PdftoppmCommand()
	return bin
}

// pageRasterizer writes single PDF pages as PNGs. ImageMagick goes first (the
// recipe the cache identity and shipped previews were made with); when it fails
// for a reason other than a deadline, pdftoppm takes that page and every later
// one, so one broken ImageMagick does not cost 126 failed calls.
type pageRasterizer struct {
	pdfPath string
	dpi     int
	// poppler is set once ImageMagick has failed on this PDF.
	poppler bool
}

// page writes page i (0-based) to pngPath, creating its folder first: a cache
// sweep or a cleaned-up temp folder must not turn into "unable to open image".
func (r *pageRasterizer) page(ctx context.Context, i int, pngPath string) (stderr string, err error) {
	if err := os.MkdirAll(filepath.Dir(pngPath), 0o755); err != nil {
		return "", err
	}
	var magickErr error
	if !r.poppler && hasImageMagick() {
		pageSpec := fmt.Sprintf("%s[%d]", r.pdfPath, i)
		stderr, magickErr = render.RunImageMagickBounded(ctx, pageSpec, previewImageMagickTimeout, imageMagickBin(),
			"-density", fmt.Sprintf("%d", r.dpi), pageSpec, "-quality", "90", pngPath)
		if magickErr == nil {
			return "", nil
		}
		var te *render.TimeoutError
		if errors.As(magickErr, &te) || ctx.Err() != nil || !hasPdftoppm() {
			return stderr, magickErr
		}
		r.poppler = true
	}
	bin, perr := render.PdftoppmCommand()
	if perr != nil {
		return stderr, perr
	}
	n := fmt.Sprintf("%d", i+1)
	pstderr, err := render.RunPdftoppmBounded(ctx, r.pdfPath, previewImageMagickTimeout, bin,
		"-f", n, "-l", n, "-r", fmt.Sprintf("%d", r.dpi), "-png", "-singlefile", r.pdfPath, strings.TrimSuffix(pngPath, ".png"))
	if err != nil && magickErr != nil {
		return pstderr, fmt.Errorf("%w (ImageMagick failed first: %v)", err, magickErr)
	}
	return pstderr, err
}

// SampleContent builds placeholder content items for a layout so the preview
// renders visible text in each placeholder region rather than a blank slide.
func SampleContent(layout types.LayoutMetadata) []generator.ContentItem {
	var items []generator.ContentItem
	isSectionDivider := layout.CanonicalType == types.CanonicalLayoutSectionDivider
	idCount := make(map[string]int, len(layout.Placeholders))
	for _, ph := range layout.Placeholders {
		idCount[ph.ID]++
	}
	for _, ph := range layout.Placeholders {
		// Two placeholders can share one name (unnamed content frames all
		// resolve to the same ID); address those by their OOXML idx so each
		// gets its own item instead of colliding (go-slide-creator-uufrs).
		if ph.ID == "" || idCount[ph.ID] > 1 {
			ph.ID = fmt.Sprintf("idx:%d", ph.Index)
		}
		if types.IsDisclosurePlaceholder(ph) {
			items = append(items, generator.ContentItem{PlaceholderID: ph.ID, Type: generator.ContentText, Value: "Illustrative disclosure for review"})
			continue
		}
		if ph.Role == types.PlaceholderRoleSectionNumber || types.IsAutoFilledPlaceholder(ph.ID) {
			items = append(items, generator.ContentItem{
				PlaceholderID: ph.ID,
				Type:          generator.ContentText,
				Value:         "01",
			})
			continue
		}
		switch ph.Type {
		case types.PlaceholderTitle:
			value := layout.Name
			if isSectionDivider {
				value = "Section"
			}
			items = append(items, generator.ContentItem{
				PlaceholderID: ph.ID,
				Type:          generator.ContentText,
				Value:         value,
			})
		case types.PlaceholderSubtitle:
			items = append(items, generator.ContentItem{
				PlaceholderID: ph.ID,
				Type:          generator.ContentText,
				Value:         "Subtitle placeholder",
			})
		case types.PlaceholderBody, types.PlaceholderContent:
			if isSectionDivider {
				items = append(items, generator.ContentItem{
					PlaceholderID: ph.ID,
					Type:          generator.ContentText,
					Value:         "Overview",
				})
				continue
			}
			items = append(items, bodySample(ph))
			// Skip PlaceholderOther (date, footer, slide number) — not useful for previews.
		}
	}
	return items
}

// bodySample sizes a body placeholder's sample text by what its slot holds:
// a slot one line high takes one short line, two lines two bullets, anything
// taller the usual three. Three bullets in a strip one line high need an
// autofit below the readable minimum, which the generator refuses
// (go-slide-creator-uufrs).
func bodySample(ph types.PlaceholderInfo) generator.ContentItem {
	bullets := []string{"First bullet point", "Second bullet point", "Third bullet point"}
	lines := 3
	if ph.Bounds.Height > 0 {
		fontPt := 18.0
		if ph.FontSize > 0 {
			fontPt = float64(ph.FontSize) / 100
		}
		lines = int(float64(ph.Bounds.Height) / (fontPt * 1.2 * types.EMUPerPoint))
	}
	short := ph.MaxChars > 0 && ph.MaxChars < 40
	switch {
	case lines <= 1:
		text := "Sample text"
		if short {
			text = "Sample"
		}
		return generator.ContentItem{PlaceholderID: ph.ID, Type: generator.ContentText, Value: text}
	case lines == 2:
		bullets = bullets[:2]
	}
	if short {
		for i := range bullets {
			bullets[i] = "Sample"
		}
	}
	return generator.ContentItem{PlaceholderID: ph.ID, Type: generator.ContentBullets, Value: bullets}
}
