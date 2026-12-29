package generator

import (
	"archive/zip"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// Note: singlePassContext, mediaRel, and nativeSVGInsert are defined in contexts.go
// They have been refactored from a god object into focused sub-contexts:
//   - ZipContext: ZIP I/O operations
//   - SlideContext: Slide tracking and manipulation
//   - MediaContext: Media file management
//   - SVGContext: SVG conversion and embedding
//   - SecurityContext: Security configuration
//   - ChartContext: Chart rendering
//   - OutputContext: Output files and warnings

// slideFileRegexSP matches slide XML files (package-level for single pass)
var slideFileRegexSP = regexp.MustCompile(`ppt/slides/slide\d+\.xml`)

// shapeIDRegex matches id="N" patterns in OOXML to find shape IDs.
// Pre-compiled for efficiency since it's called for every slide with native SVG inserts.
var shapeIDRegex = regexp.MustCompile(`\bid="(\d+)"`)

// findMaxShapeID extracts the maximum shape ID from slide XML using regex.
// Returns the max ID found, or 0 if none found.
func findMaxShapeID(slideData []byte) uint32 {
	matches := shapeIDRegex.FindAllSubmatch(slideData, -1)
	var maxID uint32
	for _, match := range matches {
		if len(match) >= 2 {
			var id uint32
			if _, err := fmt.Sscanf(string(match[1]), "%d", &id); err == nil {
				if id > maxID {
					maxID = id
				}
			}
		}
	}
	return maxID
}

// buildSVGConfig creates an SVG configuration from the request with defaults applied.
func buildSVGConfig(req GenerationRequest) (SVGConfig, SVGNativeCompatibility) {
	svgCfg := SVGConfig{
		Strategy:    SVGConversionStrategy(req.SVGStrategy),
		Scale:       req.SVGScale,
		MaxPNGWidth: req.MaxPNGWidth,
	}
	if svgCfg.Strategy == "" {
		svgCfg.Strategy = SVGStrategyNative
	}
	if svgCfg.Scale <= 0 {
		svgCfg.Scale = DefaultSVGScale
	}
	if svgCfg.MaxPNGWidth == 0 {
		svgCfg.MaxPNGWidth = DefaultMaxPNGWidth
	}

	compatMode := SVGNativeCompatibility(req.SVGNativeCompat)
	if compatMode == "" {
		compatMode = SVGCompatIgnore
	}

	return svgCfg, compatMode
}

// checkNativeSVGCompatibility verifies SVG compatibility when using native strategy.
// It may fall back to PNG strategy if compatibility issues are detected.
func (ctx *singlePassContext) checkNativeSVGCompatibility(compatMode SVGNativeCompatibility) error {
	checker, err := CheckSVGCompatibilityFromReader(&ctx.templateReader.Reader)
	if err != nil {
		return fmt.Errorf("failed to check SVG compatibility: %w", err)
	}

	// Check strict mode - fail if compatibility cannot be confirmed
	if err := checker.CheckStrict(ctx.svgConverter.GetStrategy(), compatMode); err != nil {
		return err
	}

	// Check if we should fallback to PNG
	if checker.ShouldFallback(ctx.svgConverter.GetStrategy(), compatMode) {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf(
			"falling back to PNG strategy: %s",
			checker.CompatibilityMessage,
		))
		ctx.svgConverter.SetStrategy(SVGStrategyPNG)
	} else if warning := checker.GenerateWarning(ctx.svgConverter.GetStrategy()); warning != "" {
		ctx.warnings = append(ctx.warnings, warning)
	}

	return nil
}

// initializeContext opens the template and creates the output file.
// Returns a cleanup function that should be deferred by the caller.
func (ctx *singlePassContext) initializeContext(templatePath string) (cleanup func(), err error) {
	ctx.templateReader, err = openTemplateZip(templatePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open template: %w", err)
	}
	if err := utils.CheckZipLimits(ctx.templateReader.File); err != nil {
		_ = ctx.templateReader.Close()
		ctx.templateReader = nil
		return nil, fmt.Errorf("failed to open template: %w", err)
	}
	ctx.templatePath = templatePath
	ctx.templateIndex = utils.BuildZipIndex(&ctx.templateReader.Reader)
	ctx.loadTemplateProfile(templatePath)

	if ctx.noWrite {
		// Nothing reaches the disk: the archive the phases write is discarded.
		ctx.outputWriter = zip.NewWriter(io.Discard)
	} else {
		outputDir := filepath.Dir(ctx.outputPath)
		ctx.outputFile, err = utils.CreateTempBeside(outputDir, filepath.Base(ctx.outputPath), ctx.outputPath)
		if err != nil {
			_ = ctx.templateReader.Close()
			return nil, fmt.Errorf("failed to create output file: %w", err)
		}
		ctx.tmpPath = ctx.outputFile.Name()

		ctx.outputWriter = zip.NewWriter(ctx.outputFile)
	}

	cleanup = func() {
		if ctx.tableStyleReader != nil {
			_ = ctx.tableStyleReader.Close()
		}
		_ = ctx.templateReader.Close()
		if ctx.outputFile != nil {
			_ = ctx.outputFile.Close()
		}
		if ctx.tmpPath != "" {
			_ = os.Remove(ctx.tmpPath)
		}
		for _, svgCleanup := range ctx.svgCleanupFuncs {
			svgCleanup()
		}
	}

	// Normalize placeholder names in all template layouts so the generator
	// uses canonical names (title, body, image, etc.) regardless of what
	// the original OOXML template used ("Title 1", "Content Placeholder 2").
	ctx.normalizeTemplateLayouts()

	return cleanup, nil
}

// normalizeTemplateLayouts reads each slideLayout*.xml from the template ZIP,
// applies placeholder name normalization, and stores the result in syntheticFiles.
// Layouts already present in syntheticFiles (e.g., synthesized two-column layouts)
// are also normalized so their placeholder names and types match what the resolver expects.
func (ctx *singlePassContext) normalizeTemplateLayouts() {
	if ctx.syntheticFiles == nil {
		ctx.syntheticFiles = make(map[string][]byte)
	}

	// Pass 1: Normalize layouts from the template ZIP.
	for _, f := range ctx.templateReader.File {
		if !strings.HasPrefix(f.Name, PathSlideLayouts) ||
			!strings.HasSuffix(f.Name, ".xml") ||
			strings.Contains(f.Name, "_rels/") {
			continue
		}

		// Skip if already in syntheticFiles (caller already normalized)
		if _, ok := ctx.syntheticFiles[f.Name]; ok {
			continue
		}

		data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, f.Name)
		if err != nil {
			continue
		}

		if normalized, changed := template.NormalizeLayoutBytes(data); changed {
			ctx.syntheticFiles[f.Name] = normalized
		}
	}

	// Pass 2: Normalize synthesized layout files already in syntheticFiles.
	// These were generated by synthesis and may have raw placeholder names
	// (e.g., "slot1"/"slot2") that need canonical normalization.
	for path, data := range ctx.syntheticFiles {
		if !strings.HasPrefix(path, PathSlideLayouts) ||
			!strings.HasSuffix(path, ".xml") ||
			strings.Contains(path, "_rels/") {
			continue
		}

		if normalized, changed := template.NormalizeLayoutBytes(data); changed {
			ctx.syntheticFiles[path] = normalized
		}
	}
}

// runPipelinePhases executes the 4-phase generation pipeline.
func (ctx *singlePassContext) runPipelinePhases() error {
	// Phase 1: Scan template to understand structure
	if err := ctx.scanTemplate(); err != nil {
		return fmt.Errorf("failed to scan template: %w", err)
	}

	if err := ctx.ctx.Err(); err != nil {
		return fmt.Errorf("generation cancelled after template scan: %w", err)
	}

	// Phase 2: Prepare all slide modifications and new slides
	if err := ctx.prepareSlides(); err != nil {
		return fmt.Errorf("failed to prepare slides: %w", err)
	}

	if err := ctx.ctx.Err(); err != nil {
		return fmt.Errorf("generation cancelled after slide preparation: %w", err)
	}

	// Phase 3: Prepare image content and media files
	if err := ctx.prepareImages(); err != nil {
		return fmt.Errorf("failed to prepare images: %w", err)
	}

	if err := ctx.ctx.Err(); err != nil {
		return fmt.Errorf("generation cancelled after image preparation: %w", err)
	}

	// Phase 3.5: Clear unmapped placeholder shapes to prevent template text leaking
	ctx.clearUnmappedPlaceholders()

	// Phase 3.6: Update docProps/app.xml with accurate slide/word counts
	ctx.updateAppProperties(len(ctx.slideSpecs))

	// Phase 4: Single-pass write - copy unchanged, write modified, add new
	if err := ctx.writeOutput(); err != nil {
		return fmt.Errorf("failed to write output: %w", err)
	}

	return nil
}

// finalizePPTX closes the ZIP writer, finalizes the output file, and returns the result.
func (ctx *singlePassContext) finalizePPTX(slideCount int) (*GenerationResult, error) {
	if err := ctx.outputWriter.Close(); err != nil {
		return nil, fmt.Errorf("failed to close ZIP writer: %w", err)
	}
	if ctx.noWrite {
		return &GenerationResult{
			SlideCount:       slideCount,
			Warnings:         ctx.warnings,
			ValidationErrors: ctx.validationErrors,
			MediaFailures:    ctx.mediaFailures,
			ContrastSwaps:    ctx.contrastSwaps,
			FitFindings:      ctx.fitFindings,
		}, nil
	}
	if err := ctx.outputFile.Close(); err != nil {
		return nil, fmt.Errorf("failed to close output file: %w", err)
	}
	ctx.outputFile = nil // prevent double-close in deferred cleanup

	if ctx.beforeCommit != nil {
		if err := ctx.beforeCommit(ctx.tmpPath); err != nil {
			return nil, err // deferred cleanup removes the temporary file
		}
	}
	if err := os.Rename(ctx.tmpPath, ctx.outputPath); err != nil {
		return nil, fmt.Errorf("failed to finalize output: %w", err)
	}
	ctx.tmpPath = "" // file renamed; prevent deferred cleanup from removing it

	info, err := os.Stat(ctx.outputPath)
	if err != nil {
		return nil, fmt.Errorf("failed to stat output: %w", err)
	}

	// Log structured media failures for observability
	for _, mf := range ctx.mediaFailures {
		slog.Warn("media content failed",
			slog.Int("slide", mf.SlideNum),
			slog.String("placeholder", mf.PlaceholderID),
			slog.String("type", mf.ContentType),
			slog.String("diagram_type", mf.DiagramType),
			slog.String("fallback", mf.Fallback),
			slog.String("reason", mf.Reason),
		)
	}

	return &GenerationResult{
		OutputPath:       ctx.outputPath,
		FileSize:         info.Size(),
		SlideCount:       slideCount,
		Warnings:         ctx.warnings,
		ValidationErrors: ctx.validationErrors,
		MediaFailures:    ctx.mediaFailures,
		ContrastSwaps:    ctx.contrastSwaps,
		FitFindings:      ctx.fitFindings,
	}, nil
}

// generateSinglePass performs PPTX generation in a single ZIP pass.
// This is the optimized implementation that eliminates the 3x ZIP read/write overhead.
//
// AC1 (C1 fix): Given a generation request with 10 slides,
// When processed, Then only ONE ZIP read and ONE ZIP write operation occurs.
func generateSinglePass(goCtx context.Context, req GenerationRequest) (*GenerationResult, []string, error) {
	svgCfg, compatMode := buildSVGConfig(req)

	ctx := newSinglePassContext(req.OutputPath, req.Slides, req.AllowedImagePaths, req.ExcludeTemplateSlides, req.SyntheticFiles)
	ctx.viewingMode = tokens.ParseViewingMode(req.ViewingMode)
	ctx.nativeChart.enabled = req.ChartOutput == ChartOutputNative
	ctx.typeScale = req.TypeScale
	ctx.ctx = goCtx
	ctx.svgConverter = NewSVGConverterWithConfig(svgCfg)
	ctx.themeOverride = req.ThemeOverride
	ctx.footerConfig = req.Footer
	ctx.strictFit = req.StrictFit
	ctx.dataPalette = req.DataPalette
	ctx.noWrite = req.NoWrite
	ctx.beforeCommit = req.BeforeCommit

	cleanup, err := ctx.initializeContext(req.TemplatePath)
	if err != nil {
		return nil, nil, err
	}
	defer cleanup()
	ctx.lang = ctx.resolveLanguage(req.Language)

	// Check native SVG compatibility if using native strategy
	if svgCfg.Strategy == SVGStrategyNative {
		if err := ctx.checkNativeSVGCompatibility(compatMode); err != nil {
			return nil, nil, err
		}
	}

	if err := ctx.runPipelinePhases(); err != nil {
		return nil, ctx.warnings, err
	}
	// Predictions are not authoritative: direct callers and inherited styles
	// can bypass preflight. Refuse actual paragraph or table-row loss before the temporary
	// archive is renamed, preserving any existing destination on failure.
	for _, finding := range ctx.fitFindings {
		if finding.Code == patterns.ErrCodeTextTrimmed || finding.Code == patterns.ErrCodeReadabilityTrimmed || finding.Code == patterns.ErrCodeTableRowsTruncated {
			loss := SourcePreservingParagraphRepair(finding.ValidationError, req.Slides)
			prefix := "generation refused"
			if ctx.strictFit == "strict" {
				prefix = "strict-fit"
			}
			return nil, ctx.warnings, fmt.Errorf("%s: generated source loss: %w", prefix, &loss)
		}
	}
	// An ordinary native body carrying a known sub-floor size/scale is not a
	// generic pattern fit prediction. Preserve the source and destination and
	// return a lossless continuation remedy instead of publishing tiny text.
	if refusal := ctx.readabilityRefusal(req.Slides); refusal != nil {
		return nil, ctx.warnings, fmt.Errorf("generation refused: unreadable generated text: %w", refusal)
	}

	// A block whose placeholder is missing or already filled is not in the
	// deck. A caller that asked for that to be a refusal gets one before the
	// archive is renamed into place (go-slide-creator-ni65k).
	if req.RefuseDroppedContent {
		var drops []patterns.FitFinding
		for _, finding := range ctx.fitFindings {
			if patterns.IsHardContentDrop(finding) {
				drops = append(drops, finding)
			}
		}
		if len(drops) > 0 {
			return nil, ctx.warnings, &ContentDropRefusal{Findings: drops}
		}
	}

	result, err := ctx.finalizePPTX(len(req.Slides))
	if err != nil {
		return nil, ctx.warnings, err
	}

	return result, ctx.warnings, nil
}

// scanTemplate reads the template to understand its structure
func (ctx *singlePassContext) scanTemplate() error {
	ctx.scanTemplateMedia()

	// Extract actual slide dimensions from presentation.xml <p:sldSz>
	ctx.extractSlideDimensions()

	ctx.loadTemplateTheme()

	// Detect logo images in slide layouts so title/diagram positions can be adjusted
	ctx.logoZones = detectLogoZones(&ctx.templateReader.Reader, ctx.templateIndex)

	// Initialize per-layout footer position cache (populated lazily during slide writing)
	if ctx.footerConfig != nil && ctx.footerConfig.Enabled {
		ctx.footerPositionsByLayout = make(map[string]map[string]*transformXML)
	}

	// Build slide content map
	// When excluding template slides, new slides start at 1
	// Otherwise, they start at existingSlides+1
	startSlideNum := ctx.existingSlides + 1
	if ctx.excludeTemplateSlides {
		startSlideNum = 1
	}
	for i, slide := range ctx.slideSpecs {
		if err := ctx.registerSlideSpec(startSlideNum+i, startSlideNum, slide); err != nil {
			return err
		}
	}

	return nil
}

// scanTemplateMedia counts the existing slides and scans media files for
// collision-free numbering.
func (ctx *singlePassContext) scanTemplateMedia() {
	var mediaPaths []string
	for _, f := range ctx.templateReader.File {
		if slideFileRegexSP.MatchString(f.Name) {
			// New slides are numbered after the highest template slide file,
			// so a template with gaps (1, 2, 40) never collides.
			if n, ok := parseSlideNum(f.Name); ok && n > ctx.existingSlides {
				ctx.existingSlides = n
			}
		}
		if strings.HasPrefix(f.Name, PathMedia) {
			mediaPaths = append(mediaPaths, f.Name)
		}
	}
	ctx.media.ScanPaths(mediaPaths)
}

// loadTemplateTheme parses the theme colors and fonts for chart styling and
// the template's semantic accents.
func (ctx *singlePassContext) loadTemplateTheme() {
	// Parse theme colors for chart styling
	themeInfo := template.ParseThemeFromZip(&ctx.templateReader.Reader)
	// Apply per-deck theme overrides from frontmatter (if any)
	if ctx.themeOverride != nil {
		themeInfo, _ = themeInfo.ApplyOverride(ctx.themeOverride)
	}
	ctx.themeColors = themeInfo.Colors
	ctx.corners = themeInfo.Corners
	ctx.whiteTextSafeHex = computeWhiteTextSafeHex(themeInfo.Colors)
	ctx.themeFontName = themeInfo.BodyFont
	ctx.titleFontName = themeInfo.TitleFont
	var metadata *types.TemplateMetadata
	if _, ok := ctx.templateIndex[template.MetadataFilePath]; ok {
		data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, template.MetadataFilePath)
		if err != nil {
			slog.Warn("template semantic accents unavailable", "error", err)
		} else {
			var parsed types.TemplateMetadata
			if err := json.Unmarshal(data, &parsed); err != nil {
				slog.Warn("template semantic accents unavailable", "error", err)
			} else {
				metadata = &parsed
				ctx.semanticAccents = parsed.SemanticAccents
			}
		}
	}
	ctx.loadLayoutThemes(metadata)
}

// registerSlideSpec records one slide's content, notes, stencil and the media
// its shape_grid icons, images and background need.
func (ctx *singlePassContext) registerSlideSpec(slideNum, startSlideNum int, slide SlideSpec) error {
	ctx.slideContentMap[slideNum] = slide
	if slide.SpeakerNotes != "" {
		ctx.slideNotes[slideNum] = slide.SpeakerNotes
	}
	if slide.SourceNote != "" {
		ctx.slideSources[slideNum] = slide.SourceNote
	}
	if slide.Takeaway != "" {
		ctx.slideTakeaways[slideNum] = takeawayPlainText(slide.Takeaway)
	}
	if slide.Stencil != nil {
		if err := ctx.prepareStencil(slideNum, slide.Stencil); err != nil {
			return fmt.Errorf("slide %d: %w", slideNum-startSlideNum+1, err)
		}
	}
	// Register icon inserts from shape_grid as native SVG inserts
	for iconIdx, icon := range slide.IconInserts {
		if err := ctx.registerGridIcon(slideNum, iconIdx, icon); err != nil {
			return err
		}
	}
	// Register image inserts from shape_grid as media relationships
	for imgIdx, img := range slide.ImageInserts {
		if err := ctx.registerGridImage(slideNum, startSlideNum, imgIdx, img); err != nil {
			return err
		}
	}
	// Register background image as media relationship
	if slide.Background != nil && slide.Background.Path != "" {
		ctx.registerBackgroundImage(slideNum, startSlideNum, slide.Background.Path)
	}
	return nil
}

// registerGridIcon registers an icon insert from shape_grid as a native SVG
// insert (or, under the png / emf strategy, a raster picture).
func (ctx *singlePassContext) registerGridIcon(slideNum, iconIdx int, icon IconInsert) error {
	if icon.ChartSpec != nil {
		item := ContentItem{Type: ContentDiagram, Value: icon.ChartSpec}
		bounds := types.BoundingBox{X: icon.OffsetX, Y: icon.OffsetY, Width: icon.ExtentCX, Height: icon.ExtentCY}
		if ctx.tryNativeChart(slideNum, icon.ChartPath, item, bounds, -1) {
			return nil
		}
	}
	sourceID := fmt.Sprintf("icon-s%d-i%d", slideNum, iconIdx)
	if icon.Diagram && ctx.svgConverter.GetStrategy() != SVGStrategyNative {
		// png / emf strategy: a grid diagram embeds as a raster
		// picture only, exactly like a placeholder chart under the
		// same strategy (go-slide-creator-4c9m7).
		pngData, err := ctx.gridDiagramRaster(icon)
		if err != nil {
			return fmt.Errorf("slide %d diagram PNG: %w", slideNum, err)
		}
		ctx.slideRelUpdates[slideNum] = append(ctx.slideRelUpdates[slideNum], mediaRel{
			mediaFileName:  ctx.allocPNG(sourceID),
			data:           pngData,
			description:    icon.Alt,
			offsetX:        icon.OffsetX,
			offsetY:        icon.OffsetY,
			extentCX:       icon.ExtentCX,
			extentCY:       icon.ExtentCY,
			placeholderIdx: -1, // No placeholder to remove — injected as new p:pic
		})
		return nil
	}
	svgMediaFile, pngMediaFile := ctx.allocSVGPNGPair(sourceID)
	var pngData []byte
	if icon.FallbackSizePx > 0 {
		var err error
		if ctx.useInProcessRaster(icon) {
			pngData = ctx.inProcessFallbackPNG(icon)
		} else {
			pngData, err = ctx.svgConverter.rasterizeWithinMaxWidth(ctx.ctx, icon.SVGData,
				ctx.svgConverter.capLongerSideToMaxWidth(icon.FallbackSizePx, icon.ExtentCX, icon.ExtentCY))
		}
		if err != nil {
			return fmt.Errorf("slide %d diagram fallback PNG: %w", slideNum, err)
		}
	} else {
		pngData = iconFallbackPNG(icon.SVGData)
	}
	ctx.nativeSVGInserts[slideNum] = append(ctx.nativeSVGInserts[slideNum], nativeSVGInsert{
		svgData:        icon.SVGData,
		pngData:        pngData,
		svgMediaFile:   svgMediaFile,
		pngMediaFile:   pngMediaFile,
		description:    icon.Alt,
		offsetX:        icon.OffsetX,
		offsetY:        icon.OffsetY,
		extentCX:       icon.ExtentCX,
		extentCY:       icon.ExtentCY,
		placeholderIdx: -1, // No placeholder to remove — injected as new p:pic
		group:          icon.Group,
	})

	return nil
}

// registerGridImage registers an image insert from shape_grid as a media
// relationship. An image that cannot be embedded is reported, not an error.
func (ctx *singlePassContext) registerGridImage(slideNum, startSlideNum, imgIdx int, img ImageInsert) error {
	if IsPlaceholderImage(img.Path) {
		src := img.SourcePath
		if src == "" {
			src = slidepath.ShapeGrid(slideNum - startSlideNum)
		}
		frame := types.BoundingBox{X: img.OffsetX, Y: img.OffsetY, Width: img.ExtentCX, Height: img.ExtentCY}
		path, ok := ctx.materializePlaceholderImage(slideNum, img.Path, frame, src)
		if !ok {
			return nil
		}
		img.Alt, img.Path, img.Fit = placeholderAlt(img.Path, img.Alt), path, "cover"
	}
	// Validate the path (traversal / allowed roots), existence and
	// image signature. A picture that cannot be embedded is a
	// refuse-class finding addressed to its authored field, never
	// just a warning beside an empty frame (go-slide-creator-b7qqg.2).
	if problem := imageAssetProblem(img.Path, ctx.allowedImagePaths); problem != "" {
		src := img.SourcePath
		if src == "" {
			src = slidepath.ShapeGrid(slideNum - startSlideNum)
		}
		ctx.reportUnavailableImage("shape_grid image", img.Path, src, problem)
		return nil
	}
	if IsSVGFile(img.Path) {
		return ctx.registerGridSVGImage(slideNum, imgIdx, img)
	}
	mediaFileName := ctx.allocateMediaSlot(img.Path)
	if mediaFileName == "" {
		ctx.reportUnavailableImage("shape_grid image", img.Path, img.SourcePath, "unsupported or unreadable image format")
		return nil
	}
	placed, crop := gridImagePlacement(img)
	ctx.recordPictureFrame(slideNum, placed)
	ctx.recordPictureSource(slideNum, placed, img.Path, crop)
	ctx.slideRelUpdates[slideNum] = append(ctx.slideRelUpdates[slideNum], mediaRel{
		imagePath:       img.Path,
		mediaFileName:   mediaFileName,
		description:     img.Alt,
		offsetX:         placed.X,
		offsetY:         placed.Y,
		extentCX:        placed.Width,
		extentCY:        placed.Height,
		placeholderIdx:  -1, // No placeholder to remove — injected as new p:pic
		crop:            crop,
		geometry:        img.Geometry,
		behindRawShapes: img.BehindShapes,
	})

	return nil
}

// registerBackgroundImage registers a slide background image as a media relationship.
func (ctx *singlePassContext) registerBackgroundImage(slideNum, startSlideNum int, bgPath string) {
	if problem := imageAssetProblem(bgPath, ctx.allowedImagePaths); problem != "" {
		ctx.reportUnavailableImage("background image", bgPath,
			slidepath.SlideField(slideNum-startSlideNum, "background/image"), problem)
	} else {
		mediaFileName := ctx.allocateMediaSlot(bgPath)
		if mediaFileName == "" {
			ctx.reportUnavailableImage("background image", bgPath, slidepath.SlideField(slideNum-startSlideNum, "background/image"), "unsupported or unreadable image format")
			return
		}
		ctx.slideBgMedia[slideNum] = mediaRel{
			imagePath:     bgPath,
			mediaFileName: mediaFileName,
		}
	}
}

// extractSlideDimensions reads slide width and height from presentation.xml <p:sldSz>.
// Falls back to standard 16:9 dimensions if the element is missing or unreadable.
func (ctx *singlePassContext) extractSlideDimensions() {
	data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, PathPresentationXML)
	if err != nil {
		slog.Debug("could not read presentation.xml for slide dimensions", slog.String("error", err.Error()))
		return
	}

	var pres pptx.PresentationXML
	if err := xml.Unmarshal(data, &pres); err != nil {
		slog.Debug("could not parse presentation.xml for slide dimensions", slog.String("error", err.Error()))
		return
	}

	if pres.SlideSize != nil && pres.SlideSize.CX > 0 && pres.SlideSize.CY > 0 {
		ctx.slideWidth = pres.SlideSize.CX
		ctx.slideHeight = pres.SlideSize.CY
		slog.Debug("slide dimensions extracted",
			slog.Int64("width", ctx.slideWidth),
			slog.Int64("height", ctx.slideHeight),
		)
	}
}

// getFooterPositionsForLayout returns footer placeholder positions for a given layout.
// Positions are resolved from the layout's slide master and cached per-layout.
// Different layouts may reference different slide masters, so footer positions can vary.
func (ctx *singlePassContext) getFooterPositionsForLayout(layoutID string) map[string]*transformXML {
	// Check cache first
	if positions, ok := ctx.footerPositionsByLayout[layoutID]; ok {
		return positions
	}

	// Anything the layout's master cannot supply falls back to the default
	// footer positions, cached like a resolved set.
	useDefault := func(level slog.Level, reason string, attrs ...any) map[string]*transformXML {
		slog.Log(context.Background(), level, "footer: "+reason+", using default positions", append([]any{slog.String("layout_id", layoutID)}, attrs...)...)
		positions := resolveFooterPositionsOnSlide(nil, ctx.slideWidth, ctx.slideHeight)
		ctx.footerPositionsByLayout[layoutID] = positions
		return positions
	}

	masterPath := ctx.masterPathForLayout(layoutID)
	if masterPath == "" {
		return useDefault(slog.LevelDebug, "no master relationship for layout")
	}

	masterData, err := utils.ReadFileFromZipIndex(ctx.templateIndex, masterPath)
	if err != nil {
		return useDefault(slog.LevelWarn, "failed to read slide master", slog.String("master_path", masterPath), slog.String("error", err.Error()))
	}

	masterTransforms, err := template.ParseSlideMasterPositions(masterData)
	if err != nil {
		return useDefault(slog.LevelWarn, "failed to parse slide master", slog.String("master_path", masterPath), slog.String("error", err.Error()))
	}

	allPositions := convertMasterTransformsToXML(masterTransforms)

	// A footer placeholder the layout positions itself wins over the master's
	// (ECMA-376 inheritance, and what the content frame / conformance reason
	// about); types the layout leaves to the master keep the master's slot
	// (go-slide-creator-43ylo).
	// The same precedence applies to the text size the placeholder declares
	// and to the layout's <p:hf> flags (go-slide-creator-sx8m7).
	sizes := footerPlaceholderSizes(masterData)
	styles := footerPlaceholderStyles(masterData)
	var hidePageNumber, hideLeftFooter, artworkNumber bool
	layoutPath := fmt.Sprintf(PatternSlideLayoutXML, layoutID)
	if layoutData, err := ctx.readFileWithSyntheticFallback(layoutPath); err == nil {
		artworkNumber = artworkDrawsPageNumber(layoutData)
		if !artworkNumber && !regexShowMasterSpOff.Match(layoutData) {
			artworkNumber = artworkDrawsPageNumber(masterData)
		}
		for key, pos := range parseLayoutFooterPositions(layoutData) {
			allPositions[key] = pos
		}
		for key, size := range footerPlaceholderSizes(layoutData) {
			sizes[key] = size
		}
		mergeFooterStyles(styles, footerPlaceholderStyles(layoutData))
		hidePageNumber, hideLeftFooter = footerHiddenByLayout(layoutData)
	}
	for key, pos := range allPositions {
		size, st := sizes[key], styles[key]
		if pos == nil || (size == 0 && st == (footerStyle{})) {
			continue
		}
		styled := *pos
		styled.fontSize, styled.ink, styled.align = size, st.ink, st.align
		allPositions[key] = &styled
	}

	positions := resolveFooterPositionsOnSlide(allPositions, ctx.slideWidth, ctx.slideHeight)
	if hidePageNumber {
		delete(positions, "type:sldNum")
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("layout %s declares <p:hf sldNum=\"0\">: the page number is not drawn on its slides", layoutID))
	}
	if artworkNumber && !hidePageNumber {
		// The template draws its own slide number as artwork: a second one
		// at the placeholder slot reads as a duplicate (go-slide-creator-7hg4o).
		delete(positions, "type:sldNum")
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("layout %s draws its own slide number: the page number is not drawn again on its slides", layoutID))
	}
	if hideLeftFooter {
		delete(positions, "type:dt")
		delete(positions, "type:ftr")
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("layout %s declares <p:hf dt=\"0\" ftr=\"0\">: the footer line is not drawn on its slides", layoutID))
	}
	// A deck without footers never built the cache, and a sticker or cover byline
	// asks for the layout's chrome ink all the same.
	if ctx.footerPositionsByLayout == nil {
		ctx.footerPositionsByLayout = make(map[string]map[string]*transformXML)
	}
	ctx.footerPositionsByLayout[layoutID] = positions

	slog.Debug("footer positions extracted for layout",
		slog.String("layout_id", layoutID),
		slog.String("master_path", masterPath),
		slog.Int("footer_position_count", len(positions)),
	)
	return positions
}

// mergeFooterStyles lays a layout's declared footer styles over the master's,
// field by field: a layout that sets only the colour keeps the master's
// alignment.
func mergeFooterStyles(base, over map[string]footerStyle) {
	for key, st := range over {
		merged := base[key]
		if st.ink != (footerInk{}) {
			merged.ink = st.ink
		}
		if st.align != "" {
			merged.align = st.align
		}
		base[key] = merged
	}
}

// parseLayoutFooterPositions extracts footer placeholder positions from layout XML.
// Returns positions keyed by "type:dt", "type:ftr", "type:sldNum".
func parseLayoutFooterPositions(layoutData []byte) map[string]*transformXML {
	var layout slideLayoutXML
	if err := xml.Unmarshal(layoutData, &layout); err != nil {
		return nil
	}

	positions := make(map[string]*transformXML)
	for _, shape := range layout.CommonSlideData.ShapeTree.Shapes {
		ph := shape.NonVisualProperties.NvPr.Placeholder
		if ph == nil || !footerPlaceholderTypes[ph.Type] {
			continue
		}
		if shape.ShapeProperties.Transform == nil {
			continue
		}
		key := "type:" + ph.Type
		positions[key] = shape.ShapeProperties.Transform
	}
	return positions
}

// detectLogoZones scans each slide layout for small decorative images (logos)
// in the top-left corner. Returns a per-layout map so the logo zone shift is
// only applied to slides that actually use a layout containing a logo.
//
// A shape is considered a logo candidate when:
//   - It is a p:pic element (picture shape) in a slide layout
//   - It is positioned in the top-left quadrant (x < 25% slide width, y < 25% slide height)
//   - It is small relative to the slide (width < 25% and height < 25%)
//   - It is NOT a full-slide background image (width > 90% of slide)
//
// When multiple logo candidates exist within the same layout, the one with the
// largest right-edge is used so all content clears the widest logo placement.
func detectLogoZones(zipReader *zip.Reader, idx utils.ZipIndex) map[string]*LogoZone {
	// Standard widescreen slide dimensions in EMU
	const (
		slideWidthEMU  int64 = 12192000 // 13.33 inches
		slideHeightEMU int64 = 6858000  // 7.50 inches
		logoMarginEMU  int64 = 137160   // 0.15 inches
	)

	zones := make(map[string]*LogoZone)

	for _, f := range zipReader.File {
		if !strings.HasPrefix(f.Name, "ppt/slideLayouts/") ||
			!strings.HasSuffix(f.Name, ".xml") ||
			strings.Contains(f.Name, "_rels/") {
			continue
		}

		data, err := utils.ReadFileFromZipIndex(idx, f.Name)
		if err != nil {
			continue
		}

		// Extract layout basename (e.g. "slideLayout1" from "ppt/slideLayouts/slideLayout1.xml")
		layoutBasename := strings.TrimPrefix(f.Name, "ppt/slideLayouts/")
		layoutBasename = strings.TrimSuffix(layoutBasename, ".xml")

		var bestZone *LogoZone
		pics := parseLayoutPictures(data)
		for _, pic := range pics {
			if pic.ExtCX <= 0 || pic.ExtCY <= 0 {
				continue
			}
			if pic.ExtCX > slideWidthEMU*9/10 {
				continue
			}
			if pic.OffX > slideWidthEMU/4 || pic.OffY > slideHeightEMU/4 {
				continue
			}
			if pic.ExtCX > slideWidthEMU/4 || pic.ExtCY > slideHeightEMU/4 {
				continue
			}

			right := pic.OffX + pic.ExtCX
			bottom := pic.OffY + pic.ExtCY

			if bestZone == nil || right > bestZone.Right {
				bestZone = &LogoZone{Right: right, Bottom: bottom}
			}

			slog.Debug("logo candidate detected in layout",
				slog.String("layout", f.Name),
				slog.String("pic_name", pic.Name),
				slog.Int64("off_x", pic.OffX),
				slog.Int64("off_y", pic.OffY),
				slog.Int64("ext_cx", pic.ExtCX),
				slog.Int64("ext_cy", pic.ExtCY),
			)
		}

		if bestZone != nil {
			bestZone.Right += logoMarginEMU
			zones[layoutBasename] = bestZone

			slog.Info("logo zone detected in layout",
				slog.String("layout", layoutBasename),
				slog.Int64("logo_right_emu", bestZone.Right),
				slog.Int64("logo_bottom_emu", bestZone.Bottom),
			)
		}
	}

	if len(zones) == 0 {
		return nil
	}
	return zones
}

// layoutPicInfo holds position and size data for a p:pic element in a layout.
type layoutPicInfo struct {
	Name  string
	OffX  int64
	OffY  int64
	ExtCX int64
	ExtCY int64
}

// parseLayoutPictures extracts p:pic elements from a slide layout XML using a
// lightweight streaming XML decoder. Only the transform (position/size) data is
// extracted — no images are loaded.
func parseLayoutPictures(data []byte) []layoutPicInfo {
	// Use a simple XML struct that captures p:pic elements within the shape tree.
	// The shape tree is <p:cSld><p:spTree>, and pictures are <p:pic> children.
	type picNvCNvPr struct {
		Name string `xml:"name,attr"`
	}
	type picNvPicPr struct {
		CNvPr picNvCNvPr `xml:"cNvPr"`
	}
	type picOff struct {
		X int64 `xml:"x,attr"`
		Y int64 `xml:"y,attr"`
	}
	type picExt struct {
		CX int64 `xml:"cx,attr"`
		CY int64 `xml:"cy,attr"`
	}
	type picXfrm struct {
		Off picOff `xml:"off"`
		Ext picExt `xml:"ext"`
	}
	type picSpPr struct {
		Xfrm picXfrm `xml:"xfrm"`
	}
	type picXML struct {
		NvPicPr picNvPicPr `xml:"nvPicPr"`
		SpPr    picSpPr    `xml:"spPr"`
	}

	// Parse the layout using a streaming decoder to find p:pic elements
	decoder := xml.NewDecoder(strings.NewReader(string(data)))
	var pics []layoutPicInfo

	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		// Match p:pic in the presentationml namespace, or just "pic" in local name
		if se.Name.Local == "pic" {
			var pic picXML
			if err := decoder.DecodeElement(&pic, &se); err != nil {
				continue
			}
			pics = append(pics, layoutPicInfo{
				Name:  pic.NvPicPr.CNvPr.Name,
				OffX:  pic.SpPr.Xfrm.Off.X,
				OffY:  pic.SpPr.Xfrm.Off.Y,
				ExtCX: pic.SpPr.Xfrm.Ext.CX,
				ExtCY: pic.SpPr.Xfrm.Ext.CY,
			})
		}
	}

	return pics
}

// gridDiagramRaster renders a shape_grid diagram's SVG to the PNG a non-native
// SVG strategy embeds, honoring the configured scale and MaxPNGWidth.
func (ctx *singlePassContext) gridDiagramRaster(icon IconInsert) ([]byte, error) {
	c := ctx.svgConverter
	if ctx.useInProcessRaster(icon) {
		// Here the PNG is the picture itself, so a failure stays fatal.
		data, err := icon.RenderFallback(c.MaxPNGWidth)
		if err == nil {
			ctx.warnInProcessRaster()
		}
		return data, err
	}
	return c.rasterizeWithinMaxWidth(ctx.ctx, icon.SVGData, c.gridDiagramRasterSizePx(icon.ExtentCX, icon.ExtentCY))
}

// useInProcessRaster reports whether a grid diagram's PNG has to be drawn by
// svggen because no external SVG rasteriser is installed.
func (ctx *singlePassContext) useInProcessRaster(icon IconInsert) bool {
	return icon.RenderFallback != nil && !ctx.svgConverter.IsPNGAvailable()
}

// inProcessFallbackPNG is the PNG paired with a natively embedded diagram SVG.
// PowerPoint 2016+ never shows it, so a failed render degrades to a blank
// image with a warning rather than losing the deck (go-slide-creator-x1f6j).
func (ctx *singlePassContext) inProcessFallbackPNG(icon IconInsert) []byte {
	data, err := icon.RenderFallback(ctx.svgConverter.MaxPNGWidth)
	if err != nil || len(data) == 0 {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("diagram PNG fallback generation failed: %v; embedded as native SVG with a blank fallback image", err))
		return transparentPNG1x1
	}
	ctx.warnInProcessRaster()
	return data
}

// inProcessRasterWarning names the missing tools once per deck.
const inProcessRasterWarning = "rsvg-convert and resvg not found in PATH: grid-cell diagram PNGs were drawn by the built-in rasteriser; install either tool for full SVG fidelity"

func (ctx *singlePassContext) warnInProcessRaster() {
	if !slices.Contains(ctx.warnings, inProcessRasterWarning) {
		ctx.warnings = append(ctx.warnings, inProcessRasterWarning)
	}
}
