// render_from_json.go implements the render_slide_image_from_json MCP tool —
// a single-slide design-feedback loop that skips the cost of rendering the
// entire deck. Agents iterating on one slide can send the slide JSON + a
// template name and receive a PNG without first calling generate_presentation
// on the whole deck.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/render"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/svggen"
)

// mcpRenderSlideImageFromJSONTool is the tool-definition constructor.
func mcpRenderSlideImageFromJSONTool() mcp.Tool {
	return mcp.NewTool("render_slide_image_from_json",
		mcp.WithDescription(`Render a single slide directly from its JSON definition + a template name, without first generating the full deck. Returns the same envelope as render_slide_image: a native MCP image content block you can look at directly plus small JSON metadata (pass include_base64_json=true for the legacy base64-in-JSON envelope).

Use this for tight single-slide design iteration loops: edit one slide's JSON, see the rendered PNG, repeat. Avoids the cost of rendering N-1 unchanged slides.

Requires LibreOffice and ImageMagick (magick) on PATH. Behind the scenes, this builds a one-slide PPTX in a temp directory, renders it, and discards the intermediate.

Results are cached by (slide JSON content + template content + density) — repeated calls with identical inputs return instantly. Pass force=true to re-render.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaRenderSlideImage)),
		includeBase64JSONOption(),
		mcp.WithObject("slide",
			mcp.Required(),
			mcp.Description("A single slide JSON object. Same schema as one entry in presentation.slides for generate_presentation. Use get_input_schema to discover the slide shape."),
		),
		mcp.WithString("template",
			mcp.Description("Template name (use list_templates to discover available names). Or template_path."),
		),
		mcp.WithString("template_path", mcp.Description("Local .pptx inside base_dir; not with template.")),
		mcp.WithNumber("density",
			mcp.Description("DPI for rendering. Higher = sharper but larger. Default: 100. Range: 50-300."),
		),
		mcp.WithBoolean("force",
			mcp.Description("If true, bypass the render cache and re-convert even if a cached result exists. Default: false."),
		),
		mcp.WithBoolean("overlay",
			mcp.Description(`If true, composite a diagnostic overlay on top of the rendered PNG: shape_grid cell rectangles, density-band tints (info=blue, review=amber, shrink_or_split=orange, refuse=red), and fit-finding badges. Lets agents "see" the diagnostic without cross-referencing finding coordinates against the image manually. Default: false.`),
		),
		mcp.WithString("base_dir",
			mcp.Description("Absolute directory used as the root for resolving relative local-asset paths referenced by the slide (image_value.path, background.image, shape_grid image/icon paths). Same contract as generate_presentation: must be absolute and exist. Omit only if every asset reference is absolute or a URL."),
		),
	)
}

// handleRenderSlideImageFromJSON is the MCP handler for render_slide_image_from_json.
//
// render + optional overlay; each branch returns early. Splitting further would
// obscure the dependency order between template hashing, cache lookup, and generation.
//
//nolint:gocognit,gocyclo // straight-line param parsing + cache short-circuit +
func (mc *mcpConfig) handleRenderSlideImageFromJSON(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	// Required: slide object.
	slideJSON, paramErr := objectParamAsJSON(request, "slide")
	if paramErr != nil {
		return paramErr, nil
	}
	if slideJSON == "" {
		return argRequired(request, "render_slide_image_from_json", "slide", "object", map[string]any{
			"layout_id": "title",
			"content":   []any{},
		}, nextCallGetInputSchema()), nil
	}

	// Required: a template name or a local template_path.
	templateName, _ := request.RequireString("template")
	rawPath, _ := request.GetArguments()["template_path"].(string)
	if templateName == "" && rawPath == "" {
		return argRequired(request, "render_slide_image_from_json", "template", "string", "midnight-blue", nextCallListTemplates()), nil
	}

	// Optional: density (clamped 50-300, default 100).
	density := clampedRenderDensity(request.GetArguments(), 100, 50, 300)

	// Optional: force.
	force := false
	if v, ok := request.GetArguments()["force"].(bool); ok {
		force = v
	}

	// Optional: overlay. When true, post-process the rendered PNG to
	// composite shape_grid cell bounds + fit-finding badges on top of the
	// LibreOffice raster so agents can see the diagnostic visually.
	overlay := false
	if v, ok := request.GetArguments()["overlay"].(bool); ok {
		overlay = v
	}

	// Resolve the template path so we can hash it for the cache key.
	templatePath, templateCleanup, tplDiag := mc.resolveTemplateSource(request, "render_slide_image_from_json", "template", "template_path", templateName, rawPath)
	if tplDiag != nil {
		return api.MCPDiagnosticsError([]diagnostics.Diagnostic{*tplDiag}), nil
	}
	defer templateCleanup()

	tplHash, err := render.HashFile(templatePath)
	if err != nil {
		return api.MCPSimpleError("TEMPLATE_ERROR", fmt.Sprintf("hash template: %v", err)), nil
	}

	// Cache key: sha256(slide JSON || template content hash || engine build ||
	// base_dir || referenced local assets). Density is folded in by
	// RenderSlideWithCacheKey. The JSON alone is not the slide's identity: an
	// image file overwritten in place, or the same relative path under another
	// base_dir, must not return the stale render (go-slide-creator-csclk.24).
	baseDir, _ := request.GetArguments()["base_dir"].(string)
	h := sha256.New()
	h.Write([]byte(slideJSON))
	h.Write([]byte{0})
	h.Write([]byte(tplHash))
	h.Write([]byte{0})
	h.Write([]byte(Version + "+" + CommitSHA))
	h.Write([]byte{0})
	h.Write([]byte(baseDir))
	writeSlideAssetFingerprints(h, slideJSON, baseDir)
	jsonCacheKey := hex.EncodeToString(h.Sum(nil))

	// Fast path: if a cached PNG exists for this (json+template+density)
	// combination, return it without spinning up LibreOffice. When overlay
	// is requested we still need plan resolution + compositing, so fall
	// through to the per-call overlay step below using the cached bytes.
	if !force {
		if cached := render.LookupCachedSlide(jsonCacheKey, 0, density); cached != nil {
			if overlay {
				if applied, applyErr := applyRenderOverlay(cached, slideJSON, templateName, templatePath, mc.templatesDir, jsonCacheKey); applyErr == nil {
					cached = applied
				} else {
					return api.MCPSimpleError("OVERLAY_FAILED", applyErr.Error()), nil
				}
			}
			// The same result a fresh render returns: an image block and the
			// PNG's path. The cached answer used to be the bare image with
			// its base64 inline, so a repeat MCP call answered in a different
			// shape and `render-slide-from-json` failed with INTERNAL
			// ("render result names no image file") until --force.
			return slideImageMCPResult(ctx, request, cached), nil
		}
	}

	// Slow path: generate a single-slide PPTX into a temp dir, then render.
	tempOutDir, err := os.MkdirTemp("", "render-from-json-out-*")
	if err != nil {
		return api.MCPSimpleError("OUTPUT_DIR", fmt.Sprintf("failed to create temp dir: %v", err)), nil
	}
	defer os.RemoveAll(tempOutDir)

	// Build a single-slide presentation by wrapping the caller's slide.
	var slideObj any
	if err := json.Unmarshal([]byte(slideJSON), &slideObj); err != nil {
		return mcpParseError("INVALID_JSON", "slide", fmt.Sprintf("invalid JSON: %v", err)), nil
	}
	presentation := map[string]any{
		"output_filename": "single-slide.pptx",
		"slides":          []any{slideObj},
	}
	if rawPath != "" {
		presentation["template_path"] = rawPath
	} else {
		presentation["template"] = templateName
	}

	// Delegate to handleGenerate via a temp-mc whose outputDir is the temp dir.
	tempMC := &mcpConfig{
		templatesDir: mc.templatesDir,
		outputDir:    tempOutDir,
		cfg:          mc.cfg,
		cache:        mc.cache,
	}
	genArgs := map[string]any{
		"presentation": presentation,
	}
	// Forward base_dir so relative asset paths in the slide resolve the same
	// way handleGenerate would resolve them when called directly.
	if bd, ok := request.GetArguments()["base_dir"].(string); ok && bd != "" {
		genArgs["base_dir"] = bd
	}
	genReq := mcpRequestWithArgs(genArgs)
	genResult, err := tempMC.handleGenerate(ctx, genReq)
	if err != nil {
		return api.MCPSimpleError("GENERATION_FAILED", fmt.Sprintf("generation failed: %v", err)), nil
	}
	if genResult == nil {
		return api.MCPSimpleError("GENERATION_FAILED", "generation returned no result"), nil
	}
	if genResult.IsError {
		// Forward the underlying error to the caller — its diagnostics are
		// more actionable than a wrapped INTERNAL.
		return genResult, nil
	}

	// Extract the generated PPTX path from the JSONOutput envelope.
	var genOut JSONOutput
	rawText := extractMCPTextContent(genResult)
	if rawText == "" {
		return api.MCPSimpleError("GENERATION_FAILED", "generation result missing text content"), nil
	}
	if err := json.Unmarshal([]byte(rawText), &genOut); err != nil {
		return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to parse generation result: %v", err)), nil
	}
	if genOut.OutputPath == "" {
		return api.MCPSimpleError("GENERATION_FAILED", "generation result missing output_path"), nil
	}

	// Render the single slide (index 0), caching under the JSON-derived key.
	img, err := render.RenderSlideWithCacheKeyContext(ctx, genOut.OutputPath, 0, density, force, jsonCacheKey)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return api.MCPSimpleError(diagnostics.CodeCancelled, err.Error()), nil
		}
		return api.MCPSimpleError(renderErrorCode(err), err.Error()), nil
	}
	if err := ctx.Err(); err != nil {
		return api.MCPSimpleError(diagnostics.CodeCancelled, err.Error()), nil
	}

	if overlay {
		if applied, applyErr := applyRenderOverlay(img, slideJSON, templateName, templatePath, mc.templatesDir, jsonCacheKey); applyErr == nil {
			img = applied
		} else {
			return api.MCPSimpleError("OVERLAY_FAILED", applyErr.Error()), nil
		}
	}

	return slideImageMCPResult(ctx, request, img), nil
}

// applyRenderOverlay composites a wireframe overlay (cell bounds, fit
// findings, density tints) on top of the raster PNG carried by img. The
// returned SlideImage shares Index/Width/Height with the input but
// carries the composited PNG (inline base64 when small enough, otherwise
// written to a stable path keyed off the cache key). On failure the
// input is left untouched.
func applyRenderOverlay(img *render.SlideImage, slideJSON, templateName, templatePath, templatesDir, cacheKey string) (*render.SlideImage, error) {
	if img == nil {
		return nil, fmt.Errorf("nil image")
	}

	basePNG, err := readSlideImageBytes(img)
	if err != nil {
		return nil, fmt.Errorf("read base image: %w", err)
	}
	baseImg, err := png.Decode(bytes.NewReader(basePNG))
	if err != nil {
		return nil, fmt.Errorf("decode base PNG: %w", err)
	}

	// Resolve the slide plan so we know cell geometry + findings.
	wfReq, err := buildOverlayWireframeRequest(slideJSON, templateName, templatePath, templatesDir, baseImg.Bounds().Dx())
	if err != nil {
		return nil, err
	}
	if wfReq == nil {
		// No cells/findings — nothing to draw. Return original unchanged.
		return img, nil
	}

	out, err := svggen.RenderWireframe(wfReq, svggen.RenderWireframeOptions{
		IncludePNG:  true,
		PNGScale:    1.0,
		OverlayOnly: true,
	})
	if err != nil {
		return nil, fmt.Errorf("render overlay: %w", err)
	}
	overlayImg, err := png.Decode(bytes.NewReader(out.PNG))
	if err != nil {
		return nil, fmt.Errorf("decode overlay PNG: %w", err)
	}

	composed := compositeImages(baseImg, overlayImg)
	var buf bytes.Buffer
	if err := png.Encode(&buf, composed); err != nil {
		return nil, fmt.Errorf("encode composite PNG: %w", err)
	}

	// Mirror the size-based fan-out from render.SlideImage: large composites get
	// a content-addressed on-disk path, small ones inline as base64. The composite
	// differs in content from the un-overlaid render, so it gets a distinct path.
	composedBytes := buf.Bytes()
	result, err := render.SlideImageFromBytes(img.Index, composedBytes, cacheKey)
	if err != nil {
		return nil, fmt.Errorf("build composite slide image: %w", err)
	}
	result.Width = baseImg.Bounds().Dx()
	result.Height = baseImg.Bounds().Dy()
	return result, nil
}

// readSlideImageBytes returns the raw PNG bytes for a SlideImage carrying
// either inline base64 or a file path.
func readSlideImageBytes(img *render.SlideImage) ([]byte, error) {
	if img.PNG64 != "" {
		return base64.StdEncoding.DecodeString(img.PNG64)
	}
	if img.Path != "" {
		return os.ReadFile(img.Path)
	}
	return nil, fmt.Errorf("SlideImage has neither PNG64 nor Path")
}

// compositeImages draws overlay on top of base. When the overlay
// dimensions match base, stdlib draw.Over does the work. When they
// differ (rounding between EMU→points→pixels can produce a 1-px
// mismatch), we resize the overlay to base dimensions via
// nearest-neighbour and then composite.
func compositeImages(base, overlay image.Image) *image.RGBA {
	bounds := base.Bounds()
	out := image.NewRGBA(bounds)
	draw.Draw(out, bounds, base, bounds.Min, draw.Src)

	ob := overlay.Bounds()
	if ob.Dx() == bounds.Dx() && ob.Dy() == bounds.Dy() {
		draw.Draw(out, bounds, overlay, ob.Min, draw.Over)
		return out
	}
	resized := resizeNearest(overlay, bounds.Dx(), bounds.Dy())
	draw.Draw(out, bounds, resized, resized.Bounds().Min, draw.Over)
	return out
}

// resizeNearest produces an RGBA image of (w,h) by nearest-neighbour
// sampling from src.
func resizeNearest(src image.Image, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	sb := src.Bounds()
	if sb.Dx() == 0 || sb.Dy() == 0 {
		return out
	}
	for y := 0; y < h; y++ {
		sy := sb.Min.Y + y*sb.Dy()/h
		for x := 0; x < w; x++ {
			sx := sb.Min.X + x*sb.Dx()/w
			out.Set(x, y, src.At(sx, sy))
		}
	}
	return out
}

// buildOverlayWireframeRequest resolves the same plan that
// preview_slide_wireframe would, but for the single-slide presentation
// implied by render_slide_image_from_json. Returns nil if the slide has
// no cells and no findings (nothing to overlay).
func buildOverlayWireframeRequest(slideJSON, templateName, templatePath, templatesDir string, baseWidthPx int) (*svggen.WireframeRequest, error) {
	var slideObj any
	if err := json.Unmarshal([]byte(slideJSON), &slideObj); err != nil {
		return nil, fmt.Errorf("parse slide JSON: %w", err)
	}
	presentation := map[string]any{
		"template": templateName,
		"slides":   []any{slideObj},
	}
	presJSON, err := json.Marshal(presentation)
	if err != nil {
		return nil, fmt.Errorf("encode presentation envelope: %w", err)
	}

	var input PresentationInput
	if err := strictUnmarshalJSON(presJSON, &input); err != nil {
		return nil, fmt.Errorf("unmarshal presentation: %w", err)
	}
	applyDefaults(&input)

	tctx, err := loadPreviewTemplate(templatePath)
	if err != nil {
		return nil, fmt.Errorf("load template: %w", err)
	}
	defer func() { _ = tctx.reader.Close() }()
	_ = templatesDir // reserved for future cross-template overrides

	resolveCanonicalLayoutIDs(input.Slides, tctx.layouts)
	plan := resolvePreviewSlides(&input, tctx)
	findings := computePreviewFitFindings(&input, &plan, tctx, true /*verbose*/)

	if len(plan.ResolvedSlides) == 0 {
		return nil, fmt.Errorf("plan produced no resolved slides")
	}
	rs := plan.ResolvedSlides[0]

	// Pick canvas width matching the base raster so the overlay aligns 1:1
	// when composited. svggen's overlay path emits a canvas equal to the
	// slide aspect ratio at this width.
	wf := &svggen.WireframeRequest{
		SlideIndex:    0,
		LayoutID:      rs.LayoutID,
		LayoutName:    rs.LayoutName,
		SlideType:     rs.SlideType,
		TemplateName:  input.Template,
		SlideWidth:    float64(tctx.slideWidth),
		SlideHeight:   float64(tctx.slideHeight),
		OutputWidthPx: float64(baseWidthPx),
	}
	if rs.Occupancy != nil {
		wf.Occupancy = &svggen.WireframeOccupancy{
			FilledPct:   rs.Occupancy.FilledPct,
			FilledSlots: rs.Occupancy.FilledSlots,
			TotalSlots:  rs.Occupancy.TotalSlots,
		}
	}
	if rs.ShapeGridResolution != nil {
		for _, c := range rs.ShapeGridResolution.Cells {
			wf.Cells = append(wf.Cells, svggen.WireframeCell{
				Row:  c.Row,
				Col:  c.Col,
				Kind: c.Kind,
				Rect: svggen.WireframeRect{X: float64(c.X), Y: float64(c.Y), W: float64(c.W), H: float64(c.H)},
			})
		}
	}
	for _, f := range findings {
		if slidepath.SlideIndex(f.Path) != 0 {
			continue
		}
		wfd := svggen.WireframeFinding{Code: f.Code, Action: f.Action, Message: f.Message}
		if _, r, c, ok := slidepath.ParseGridCell(f.Path); ok {
			wfd.HasCell = true
			wfd.Row = r
			wfd.Col = c
		}
		wf.Findings = append(wf.Findings, wfd)
	}

	if len(wf.Cells) == 0 && len(wf.Findings) == 0 {
		return nil, nil
	}
	return wf, nil
}

// extractMCPTextContent pulls the first TextContent block from an MCP
// CallToolResult. Returns "" if none is present.
func extractMCPTextContent(result *mcp.CallToolResult) string {
	if result == nil {
		return ""
	}
	// Prefer the structured payload: for protocol >= 2025-06-18 clients the
	// text block is only a synopsis and lacks fields such as output_path
	// (go-slide-creator-csclk.118).
	if result.StructuredContent != nil {
		if b, err := json.Marshal(result.StructuredContent); err == nil {
			return string(b)
		}
	}
	for _, c := range result.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			return tc.Text
		}
	}
	return ""
}

// renderErrorCode classifies a render/convert failure: a structured timeout
// keeps its LIBREOFFICE_TIMEOUT / IMAGEMAGICK_TIMEOUT code, a missing binary
// maps to LIBREOFFICE_UNAVAILABLE / IMAGEMAGICK_UNAVAILABLE, and anything else
// is RENDER_FAILED.
func renderErrorCode(err error) string {
	var te *render.TimeoutError
	switch {
	case errors.As(err, &te):
		return te.Code
	case strings.Contains(err.Error(), "not found on PATH"):
		if strings.Contains(err.Error(), "libreoffice") {
			return "LIBREOFFICE_UNAVAILABLE"
		}
		return "IMAGEMAGICK_UNAVAILABLE"
	}
	return "RENDER_FAILED"
}

// writeSlideAssetFingerprints folds the identity of every local file the slide
// JSON references into h: each string value that resolves (as given, or
// relative to baseDir / the process CWD) to a regular file contributes its
// absolute path, size and modification time. URLs and data URIs are skipped;
// strings that name no file contribute nothing.
func writeSlideAssetFingerprints(h io.Writer, slideJSON, baseDir string) {
	var root any
	if json.Unmarshal([]byte(slideJSON), &root) != nil {
		return
	}
	var strs []string
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			for _, child := range t {
				walk(child)
			}
		case []any:
			for _, child := range t {
				walk(child)
			}
		case string:
			strs = append(strs, t)
		}
	}
	walk(root)
	sort.Strings(strs)

	seen := make(map[string]bool)
	for _, s := range strs {
		if s == "" || len(s) > 4096 || strings.Contains(s, "://") || strings.HasPrefix(s, "data:") || strings.ContainsAny(s, "\n\x00") {
			continue
		}
		p := s
		if !filepath.IsAbs(p) {
			if baseDir != "" {
				p = filepath.Join(baseDir, p)
			} else if abs, err := filepath.Abs(p); err == nil {
				p = abs
			}
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		info, err := os.Stat(p)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		fmt.Fprintf(h, "\x00asset:%s:%d:%d", p, info.Size(), info.ModTime().UnixNano())
	}
}
