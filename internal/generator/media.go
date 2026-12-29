package generator

import (
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
)

// complexDiagramTypes lists diagram types that are inherently complex and
// become illegible when compressed into narrow (half-width) placeholders.
// These diagrams contain dense text labels, hierarchical structures, or
// grid-based layouts that require full-width space to remain readable.
var complexDiagramTypes = map[string]bool{
	"org_chart":             true,
	"fishbone":              true,
	"swot":                  true,
	"heatmap":               true,
	"business_model_canvas": true,
	"nine_box_talent":       true,
	"gantt":                 true,
	"pestel":                true,
	"kpi_dashboard":         true,
	"process_flow":          true,
	"timeline":              true,
	"venn":                  true,
	"matrix_2x2":            true,
	"porters_five_forces":   true,
	"value_chain":           true,
	"funnel":                true,
}

// complexityItemThreshold is the minimum number of data items/nodes in a
// diagram before it is considered "complex" for narrow-layout warnings.
// Simple diagrams (e.g., an org chart with 3 nodes) render fine at half-width.
const complexityItemThreshold = 8

// minRenderDimension is the floor (in points) for any derived diagram render
// dimension, preserving the historical clamp so very small target bounds still
// produce a legible raster.
const minRenderDimension = 100

// DiagramDimensionSource records how a diagram's effective render dimensions
// were derived. Fit findings use it to tell apart an aspect the author pinned
// (explicit) from one that adapts to the target bounds (everything else), so an
// adapting diagram is never flagged for an aspect it will not actually render at.
type DiagramDimensionSource string

const (
	// DiagramDimsExplicit: both Width and Height were author-set and are
	// preserved verbatim; the rendered aspect is fixed regardless of bounds.
	DiagramDimsExplicit DiagramDimensionSource = "explicit"
	// DiagramDimsWidthOnly: Width was author-set; Height is derived from the
	// target aspect so the diagram fills the bounds without letterboxing.
	DiagramDimsWidthOnly DiagramDimensionSource = "width_only"
	// DiagramDimsHeightOnly: Height was author-set; Width is derived from the
	// target aspect.
	DiagramDimsHeightOnly DiagramDimensionSource = "height_only"
	// DiagramDimsBounds: neither dimension was set; both are derived from the
	// target bounds, so the rendered aspect equals the bounds aspect.
	DiagramDimsBounds DiagramDimensionSource = "bounds"
	// DiagramDimsUnresolved: no explicit dimensions and no usable target bounds;
	// callers should treat the diagram as unsized.
	DiagramDimsUnresolved DiagramDimensionSource = "unresolved"
)

// ResolveDiagramRenderDimensions computes the effective width/height (in points)
// the renderer will use for a diagram, given the spec's explicit dimensions and
// the target bounds it will be placed in. It is the single source of truth
// shared by the render paths (placeholder + grid cell) and the aspect/fit
// findings, so a finding never disagrees with what is actually drawn.
//
// The SVG is sized in points so its viewBox matches the PPTX placeholder/cell
// exactly. This prevents LibreOffice from scaling text incorrectly: it scales
// SVG shapes proportionally when fitting to a placeholder but does NOT scale
// text, causing oversized text when the viewBox is larger than the frame. PNG
// quality is maintained via the Scale factor independent of the SVG coordinate
// space.
//
// Semantics for partial author intent (deliberately defined here so single-axis
// sizing is never silently discarded):
//   - both Width and Height set -> preserved verbatim (DiagramDimsExplicit)
//   - Width only  -> Width preserved, Height = round(Width / targetAspect) (DiagramDimsWidthOnly)
//   - Height only -> Height preserved, Width = round(Height * targetAspect) (DiagramDimsHeightOnly)
//   - neither set -> both derived from bounds in points (DiagramDimsBounds)
//
// targetAspect is the bounds aspect when bounds are positive, falling back to the
// default chart aspect otherwise. Derived dimensions are clamped to
// minRenderDimension. When neither dimension is set and bounds are non-positive,
// the result is (0, 0, DiagramDimsUnresolved).
func ResolveDiagramRenderDimensions(diagramSpec *types.DiagramSpec, bounds types.BoundingBox) (width, height int, source DiagramDimensionSource) {
	if diagramSpec == nil {
		return 0, 0, DiagramDimsUnresolved
	}
	hasW := diagramSpec.Width > 0
	hasH := diagramSpec.Height > 0

	// Both explicit: preserve author intent verbatim.
	if hasW && hasH {
		return diagramSpec.Width, diagramSpec.Height, DiagramDimsExplicit
	}

	boundsValid := bounds.Width > 0 && bounds.Height > 0
	aspect := targetRenderAspect(bounds, boundsValid)

	switch {
	case hasW:
		// Width-only: keep width, derive height from the target aspect.
		h := int(math.Round(float64(diagramSpec.Width) / aspect))
		if h < minRenderDimension {
			h = minRenderDimension
		}
		return diagramSpec.Width, h, DiagramDimsWidthOnly
	case hasH:
		// Height-only: keep height, derive width from the target aspect.
		w := int(math.Round(float64(diagramSpec.Height) * aspect))
		if w < minRenderDimension {
			w = minRenderDimension
		}
		return w, diagramSpec.Height, DiagramDimsHeightOnly
	}

	// Neither dimension set: derive both from the target bounds.
	if !boundsValid {
		return 0, 0, DiagramDimsUnresolved
	}
	w, h := boundsToRenderPoints(bounds)
	return w, h, DiagramDimsBounds
}

// targetRenderAspect returns the width/height aspect of the target bounds, or
// the default chart aspect when bounds are unavailable.
func targetRenderAspect(bounds types.BoundingBox, boundsValid bool) float64 {
	if boundsValid {
		return float64(bounds.Width) / float64(bounds.Height)
	}
	return float64(types.DefaultChartWidth) / float64(types.DefaultChartHeight)
}

// boundsToRenderPoints converts EMU bounds to point dimensions for the SVG
// viewBox, clamped to minRenderDimension. The SVG builder interprets its
// width/height as points (1pt = 0.3528mm), so point dimensions make the viewBox
// match the placeholder/cell size exactly.
func boundsToRenderPoints(bounds types.BoundingBox) (width, height int) {
	w := int(bounds.Width / types.EMUPerPoint)
	h := int(bounds.Height / types.EMUPerPoint)
	if w < minRenderDimension {
		w = minRenderDimension
	}
	if h < minRenderDimension {
		h = minRenderDimension
	}
	return w, h
}

// GetOptimalRenderDimensions determines the best rendering dimensions for a
// diagram/chart based on placeholder size. It is a thin wrapper over
// ResolveDiagramRenderDimensions kept for callers that only need the
// dimensions; see that function for the partial-dimension semantics and the
// rationale for matching the SVG viewBox to the placeholder.
func GetOptimalRenderDimensions(diagramSpec *types.DiagramSpec, placeholderBounds types.BoundingBox) (width, height int) {
	w, h, _ := ResolveDiagramRenderDimensions(diagramSpec, placeholderBounds)
	return w, h
}

// prepareImages processes image content and prepares media files.
// This method orchestrates image/chart processing for all slides by delegating
// to focused helper methods for each content type.
func (ctx *singlePassContext) prepareImages() error {
	// Sort slide numbers for deterministic media counter allocation
	imgSlideNums := make([]int, 0, len(ctx.templateSlideData))
	for slideNum := range ctx.templateSlideData {
		imgSlideNums = append(imgSlideNums, slideNum)
	}
	slices.Sort(imgSlideNums)

	for _, slideNum := range imgSlideNums {
		slide := ctx.templateSlideData[slideNum]
		slideSpec, hasSpec := ctx.slideContentMap[slideNum]
		if !hasSpec {
			continue
		}
		if err := ctx.prepareSlideImages(slideNum, slide, slideSpec); err != nil {
			return err
		}
	}

	return nil
}

// prepareSlideImages places the image, diagram and table items of one slide.
func (ctx *singlePassContext) prepareSlideImages(slideNum int, slide *slideXML, slideSpec SlideSpec) error {
	resolver := newPlaceholderResolver(slide.CommonSlideData.ShapeTree.Shapes)
	ctx.warnings = append(ctx.warnings, resolver.warnings...)

	// Track which shapes have already received a visual content block. A
	// placeholder can host at most one visual (chart/table/image/diagram);
	// a second visual resolving to the same shape would render on top of the
	// first at identical bounds, silently burying it. Detect that collision
	// and emit a CONTENT_DROPPED finding rather than overlapping the content.
	claimedVisualShapes := make(map[int]int) // shapeIdx -> content index of the visual that claimed it
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	textClaims := textClaimedShapes(shapes, slideSpec.Content, slideSpec.LayoutID)

	for contentIdx, item := range slideSpec.Content {
		// Check for visual content types
		switch item.Type {
		case ContentImage, ContentDiagram, ContentTable:
			// Continue processing
		default:
			continue
		}
		if err := ctx.prepareVisualItem(slideNum, slide, slideSpec, resolver, contentIdx, item, textClaims, claimedVisualShapes); err != nil {
			return err
		}
	}
	return nil
}

// prepareVisualItem resolves the placeholder of one visual item and hands it
// to its content processor, or drops it with a finding when it has none.
func (ctx *singlePassContext) prepareVisualItem(slideNum int, slide *slideXML, slideSpec SlideSpec, resolver *placeholderResolver, contentIdx int, item ContentItem, textClaims map[int]int, claimedVisualShapes map[int]int) error {
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	shapeIdx, tier, found := ctx.resolveVisualShape(resolver, shapes, slideSpec, slideNum, contentIdx, textClaims, claimedVisualShapes)
	if !found && item.Type == ContentImage && slideSpec.OptionalPictureSlots {
		// An optional cover picture on a layout with no picture
		// slot: the slide keeps its text and says the picture is
		// not shown (advisory, never a refusal).
		f := patterns.ContentDropped(
			slidepath.ContentIndex(slideNum-1, contentIdx),
			fmt.Sprintf("content block %d (image)", contentIdx+1),
			fmt.Sprintf("layout %q has no picture placeholder, so the picture is not shown; choose a layout with one, use a kind that carries a picture (image_hero, image_case, or layout_page on a picture layout), or remove the picture", slideSpec.LayoutID))
		// A photo the author supplied is gone from the slide: a warning, not
		// an info (go-slide-creator-miywk).
		f.Action = "shrink_or_split"
		f.Fix.Params["cause"] = patterns.CauseNoPictureSlot
		ctx.emitFitFinding(f)
		return nil
	}
	if !found {
		available := resolver.Keys()
		layoutID := slideSpec.LayoutID
		ctx.warnings = append(ctx.warnings, PlaceholderNotFoundError(item.PlaceholderID, layoutID, available))
		// The visual is silently gone from the rendered slide. Emit a
		// machine-actionable CONTENT_DROPPED so callers do not report
		// success with a blank slide (go-slide-creator-lhq6).
		ctx.emitFitFinding(patterns.ContentDroppedNoPlaceholder(
			slidepath.ContentIndex(slideNum-1, contentIdx),
			fmt.Sprintf("content block %d (%s)", contentIdx+1, item.Type),
			item.PlaceholderID, layoutID, available))
		return nil
	}

	// A visual already occupies this placeholder. Rendering this one too
	// would overlap it, so drop it and surface a machine-actionable
	// CONTENT_DROPPED finding suggesting the author split the slide or use
	// `compose` to give each visual its own region.
	if firstIdx, claimed := claimedVisualShapes[shapeIdx]; claimed {
		locator := fmt.Sprintf("content block %d (%s)", contentIdx+1, item.Type)
		f := patterns.ContentDroppedPlaceholderOccupied(slidepath.ContentIndex(slideNum-1, contentIdx), locator,
			item.PlaceholderID, slideSpec.LayoutID, firstIdx, "chart/table/image (use compose to give each visual its own region)")
		ctx.emitFitFinding(f)
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("slide %d: %s dropped — %s", slideNum, locator, f.Fix.Params["reason"]))
		return nil
	}
	claimedVisualShapes[shapeIdx] = contentIdx

	// Log non-exact resolutions for observability (matches populateTextInSlide behavior).
	if tier != TierExact {
		resolvedName := slide.CommonSlideData.ShapeTree.Shapes[shapeIdx].NonVisualProperties.ConnectionNonVisual.Name
		logFallbackResolution(item.PlaceholderID, resolvedName, tier, slideSpec.LayoutID)
	}

	shape := &slide.CommonSlideData.ShapeTree.Shapes[shapeIdx]
	if item.Type != ContentImage {
		topAlignVisualPlaceholder(shape)
	}

	switch item.Type {
	case ContentDiagram:
		item = withTitleSeriesHighlightItem(item, slideSpec)
		item = withoutDuplicateChartTitleItem(item, slideSpec)
		ctx.processDiagramContent(slideNum, contentIdx, item, shape, shapeIdx, resolver)
	case ContentImage:
		ctx.processImageContent(slideNum, contentIdx, item, shape, shapeIdx)
	case ContentTable:
		var tableStyleResolver TableStyleResolver
		if tableSpec, ok := item.Value.(*types.TableSpec); ok && tableSpec != nil {
			var err error
			tableStyleResolver, err = ctx.templateTableStyleResolver()
			if err != nil {
				return fmt.Errorf("slide %d table style resolution: %w", slideNum, err)
			}
		}
		ctx.processTableContent(slideNum, contentIdx, item, shape, shapeIdx, slideSpec.LayoutID, tableStyleResolver)
	}
	return nil
}

func topAlignVisualPlaceholder(shape *shapeXML) {
	if !isContentPlaceholder(shape) || shape.TextBody == nil {
		return
	}
	if shape.TextBody.BodyProperties == nil {
		shape.TextBody.BodyProperties = &bodyPropertiesXML{}
	}
	shape.TextBody.BodyProperties.Anchor = "t"
}

// processTableContent handles standalone table content items.
// It generates the OOXML graphicFrame XML for the table and tracks it
// for placeholder replacement during slide writing.
func (ctx *singlePassContext) processTableContent(slideNum, contentIdx int, item ContentItem, shape *shapeXML, shapeIdx int, layoutID string, styleResolver TableStyleResolver) {
	tableSpec, ok := item.Value.(*types.TableSpec)
	if !ok {
		reason := fmt.Sprintf("invalid table value for placeholder %s", item.PlaceholderID)
		ctx.warnings = append(ctx.warnings, reason)
		ctx.mediaFailures = append(ctx.mediaFailures, MediaFailure{
			SlideNum:      slideNum,
			PlaceholderID: item.PlaceholderID,
			ContentType:   "table",
			Reason:        reason,
			Fallback:      "skipped",
		})
		return
	}

	placeholderBounds := getPlaceholderBounds(shape, nil)
	placeholderBounds = clampBoundsToChrome(placeholderBounds, ctx.chromeFrameForSlide(slideNum))
	placeholder := types.PlaceholderInfo{
		ID: item.PlaceholderID,
		Bounds: types.BoundingBox{
			X:      placeholderBounds.X,
			Y:      placeholderBounds.Y,
			Width:  placeholderBounds.Width,
			Height: placeholderBounds.Height,
		},
	}

	layoutTheme := ctx.themeForSlide(slideNum)
	if (tableSpec.Style.HighlightColumn > 0 || len(tableSpec.Style.HighlightRows) > 0) && len(layoutTheme.colors) > 0 {
		// The highlight column is a tint of the template's primary fill, not
		// of a fixed accent slot (go-slide-creator-290o9). Set on a copy: the
		// spec belongs to the caller.
		themed := *tableSpec
		themed.Style.HighlightAccent = patterns.PrimaryFill(layoutTheme.colors)
		tableSpec = &themed
	}

	result, err := populateTableOnCanvas(tableSpec, placeholder, &types.ThemeInfo{Colors: layoutTheme.colors, ColorMap: ctx.colorMapForLayout(layoutID), DefaultColorMap: ctx.firstMasterColorMap(), SemanticAccents: ctx.semanticAccents, BodyFont: layoutTheme.bodyFont}, ctx.darkCanvasForSlide(slideNum), styleResolver,
		ctx.hasPopulatedSiblingBody(slideNum, shapeIdx), placeholderTableGrowCeiling(ctx.placeholderTextSizeHPt(shape, layoutID), ctx.typeScale))
	if err != nil {
		reason := fmt.Sprintf("failed to generate table XML: %v", err)
		ctx.warnings = append(ctx.warnings, reason)
		ctx.mediaFailures = append(ctx.mediaFailures, MediaFailure{
			SlideNum:      slideNum,
			PlaceholderID: item.PlaceholderID,
			ContentType:   "table",
			Reason:        reason,
			Fallback:      "skipped",
		})
		return
	}

	// Collect table render-time findings.
	for i := range result.Findings {
		result.Findings[i].Path = slidepath.ContentIndex(slideNum-1, contentIdx)
		ctx.fitFindings = append(ctx.fitFindings, result.Findings[i])
	}

	// A style ink the engine had to replace is a contrast autofix like any
	// other: contrast_autofixed names the table and the role.
	for _, sw := range result.ContrastSwaps {
		role := sw.Path
		sw.SlideIndex, sw.Path = slideNum-1, slidepath.ContentIndex(slideNum-1, contentIdx)
		sw.Source = tableStyleSwapSource + " " + role
		ctx.contrastSwaps = append(ctx.contrastSwaps, sw)
	}

	// Track the resolved style GUID so writeOutput can synthesize a
	// populated ppt/tableStyles.xml. Without this, the template's stub
	// <a:tblStyleLst def="{GUID}"/> ships unchanged and strict OOXML readers
	// (LibreOffice in particular) error out when the referenced style is not
	// actually declared in the file.
	if result.ResolvedStyleID != "" {
		ctx.tableStyleIDsUsed[result.ResolvedStyleID] = true
	}

	ctx.tableInserts[slideNum] = append(ctx.tableInserts[slideNum], tableInsert{
		placeholderIdx:  shapeIdx,
		graphicFrameXML: result.XML,
		name:            item.PlaceholderID,
	})
}

// minDiagramWidthEMU is the minimum placeholder width (in EMUs) for a diagram
// to render at a visible size. Placeholders narrower than this produce thumbnail
// charts. 2743200 EMU ≈ 3 inches (roughly 25% of a 16:9 slide width).
const minDiagramWidthEMU int64 = 2743200

// minDiagramHeightEMU is the minimum placeholder height (in EMUs) for a diagram
// to render at a visible size. 1828800 EMU ≈ 2 inches.
const minDiagramHeightEMU int64 = 1828800

// containedDiagramFrame fits a chart inside its placeholder without moving it
// down from the content-zone top. Horizontal centring preserves the aspect fit.
func containedDiagramFrame(bounds types.BoundingBox, contentW, contentH float64) types.BoundingBox {
	if bounds.Width <= 0 || bounds.Height <= 0 || contentW <= 0 || contentH <= 0 {
		return bounds
	}
	phW, phH := float64(bounds.Width), float64(bounds.Height)
	contentRatio, phRatio := contentW/contentH, phW/phH
	fitW, fitH := phW, phH
	if contentRatio > phRatio {
		fitH = phW / contentRatio
	} else {
		fitW = phH * contentRatio
	}
	return types.BoundingBox{
		X: bounds.X + int64((phW-fitW)/2), Y: bounds.Y,
		Width: int64(fitW), Height: int64(fitH),
	}
}

// processDiagramContent handles unified diagram content (charts and infographics).
// This is the preferred code path for all visual diagrams.
func (ctx *singlePassContext) processDiagramContent(slideNum, contentIdx int, item ContentItem, shape *shapeXML, shapeIdx int, resolver *placeholderResolver) {
	contentPath := slidepath.ContentIndex(slideNum-1, contentIdx)
	// Any native group registered below carries the authored diagram path, so a
	// refusal on one of its shapes names the diagram, not a shape id.
	defer ctx.tagNativeInserts(slideNum, len(ctx.panelShapeInserts[slideNum]), contentIdx, item)
	// Native diagrams (the panel family, SWOT, PESTEL, ...) are drawn as OOXML
	// shapes through the shared bounded adapter, before SVG rendering.
	if diagramSpec, ok := item.Value.(*types.DiagramSpec); ok && IsNativeDiagramType(diagramSpec) {
		ctx.processNativeDiagramShapes(slideNum, contentIdx, item, shapeIdx)
		return
	}

	// Check if body text also targets the same placeholder. When both text and
	// a diagram share a single placeholder, we split the space: body text occupies
	// the top portion (~25%) and the diagram occupies the remaining space below.
	// Without this, the diagram image replaces the text shape entirely.
	textCollision := ctx.hasTextCollisionForShape(slideNum, shapeIdx, resolver)

	// Get placeholder bounds BEFORE rendering so we can pass dimensions to the renderer
	placeholderBounds := getPlaceholderBounds(shape, nil)
	placeholderBounds = ctx.clampToTemplateGridMargin(slideNum, placeholderBounds)

	// Guard against tiny placeholder bounds that produce thumbnail-sized charts.
	// In two-column layouts, shape transforms can inherit incorrect dimensions
	// from the slide master, yielding near-zero cx/cy values.
	if placeholderBounds.Width > 0 && placeholderBounds.Width < minDiagramWidthEMU {
		slog.Warn("diagram placeholder width below minimum, clamping",
			slog.Int("slide_num", slideNum),
			slog.Int64("width_emu", placeholderBounds.Width),
			slog.Int64("min_emu", minDiagramWidthEMU))
		// Site 7: emit warning when diagram placeholder width is clamped.
		ctx.emitFitFinding(patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    contentPath,
				Code:    patterns.ErrCodeDiagramClamped,
				Message: fmt.Sprintf("diagram placeholder width clamped: %d EMU → %d EMU minimum", placeholderBounds.Width, minDiagramWidthEMU),
				Fix:     &patterns.FixSuggestion{Kind: "swap_layout", Params: map[string]any{"dimension": "width", "original_emu": placeholderBounds.Width, "clamped_emu": minDiagramWidthEMU}},
			},
			Action: "review",
		})
		placeholderBounds.Width = minDiagramWidthEMU
	}
	if placeholderBounds.Height > 0 && placeholderBounds.Height < minDiagramHeightEMU {
		slog.Warn("diagram placeholder height below minimum, clamping",
			slog.Int("slide_num", slideNum),
			slog.Int64("height_emu", placeholderBounds.Height),
			slog.Int64("min_emu", minDiagramHeightEMU))
		// Site 7: emit warning when diagram placeholder height is clamped.
		ctx.emitFitFinding(patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    contentPath,
				Code:    patterns.ErrCodeDiagramClamped,
				Message: fmt.Sprintf("diagram placeholder height clamped: %d EMU → %d EMU minimum", placeholderBounds.Height, minDiagramHeightEMU),
				Fix:     &patterns.FixSuggestion{Kind: "swap_layout", Params: map[string]any{"dimension": "height", "original_emu": placeholderBounds.Height, "clamped_emu": minDiagramHeightEMU}},
			},
			Action: "review",
		})
		placeholderBounds.Height = minDiagramHeightEMU
	}

	// When text collides, use adjusted bounds for rendering (lower 75% of the placeholder)
	diagramBounds := placeholderBounds
	if textCollision {
		textHeight := placeholderBounds.Height / 4 // 25% for text
		diagramBounds.Y = placeholderBounds.Y + textHeight
		diagramBounds.Height = placeholderBounds.Height - textHeight
	}

	if ctx.nativeChart.enabled {
		removeIdx := shapeIdx
		if textCollision {
			removeIdx = -1
		}
		if ctx.tryNativeChart(slideNum, contentPath, item, diagramBounds, removeIdx) {
			if textCollision {
				ctx.shrinkShapeForTextAboveDiagram(shape, placeholderBounds)
			}
			return
		}
	}

	renderResult, ok := ctx.resolveDiagramWithMetadata(slideNum, item, diagramBounds)
	if !ok {
		// Insert a styled placeholder instead of leaving a blank area.
		diagramType := ""
		if ds, ok := item.Value.(*types.DiagramSpec); ok {
			diagramType = ds.Type
		}
		ctx.insertDiagramPlaceholder(slideNum, diagramBounds, shapeIdx, diagramType)
		reason := ctx.lastDiagramWarning(item.PlaceholderID)
		ctx.mediaFailures = append(ctx.mediaFailures, MediaFailure{
			SlideNum:      slideNum,
			PlaceholderID: item.PlaceholderID,
			ContentType:   "diagram",
			DiagramType:   diagramType,
			Reason:        reason,
			Fallback:      "native_placeholder",
		})
		// Site 8: emit finding when diagram render fails and falls back to
		// placeholder. The slide now carries a slide-sized grey box reading
		// "<Type> / Data unavailable" where the chart should be — that is a
		// lost visual, not a styling nit, so the action is "refuse": it blocks
		// the strict-fit gate and penalises the deck score, instead of letting
		// an agent that repairs only what the gate flags ship the placeholder
		// (go-slide-creator-rrjj). Fix kind stays "review": there is no
		// deterministic auto-fix — the author must correct the type or the data.
		ctx.emitFitFinding(patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    contentPath,
				Code:    patterns.ErrCodeDiagramRenderFailed,
				Message: fmt.Sprintf("diagram render failed — the slide shows a \"Data unavailable\" placeholder instead of the chart: %s", reason),
				Fix: &patterns.FixSuggestion{
					Kind:   "review",
					Params: map[string]any{"diagram_type": diagramType, "reason": reason},
				},
			},
			Action: "refuse",
		})
		return
	}

	// Surface what the renderer said while drawing: a thinned axis, a clipped
	// label, a legend that could not show every entry. These were collected for
	// tables and dropped for diagrams, so the chart's own report of what it had
	// to give up never reached the fit report (go-slide-creator-p142).
	if diagramSpec, ok := item.Value.(*types.DiagramSpec); ok {
		for _, f := range SvggenFindingsToFit(renderResult.Findings, diagramSpec.Type,
			contentPath) {
			// Renderer fields can be derived from layout rather than authored
			// data. Keep the target at the authored content item for JSON Patch.
			f.Path = contentPath
			ctx.emitFitFinding(f)
		}
	}

	// Calculate embedding dimensions based on fit mode
	// For "contain" mode (all diagrams), preserve content aspect ratio and center within placeholder
	// For "stretch" mode (explicit override only), use full placeholder dimensions
	embedX := diagramBounds.X
	embedY := diagramBounds.Y
	embedW := diagramBounds.Width
	embedH := diagramBounds.Height

	if renderResult.FitMode == "contain" && renderResult.ContentWidth > 0 && renderResult.ContentHeight > 0 {
		frame := containedDiagramFrame(diagramBounds, renderResult.ContentWidth, renderResult.ContentHeight)
		embedX, embedY, embedW, embedH = frame.X, frame.Y, frame.Width, frame.Height
	}

	// Quality check: warn when complex diagrams are placed in narrow placeholders
	// (e.g., two-column layouts where each column is ~50% of slide width).
	// This does not block rendering — it only adds a warning.
	if diagramSpec, ok := item.Value.(*types.DiagramSpec); ok {
		ctx.checkDiagramInNarrowPlaceholder(slideNum, diagramSpec, embedW, item.PlaceholderID)
	}

	// When text shares this placeholder, keep the text shape (don't remove it)
	// and shrink it to make room for the diagram below.
	removeIdx := shapeIdx
	if textCollision {
		removeIdx = -1 // -1 sentinel: don't remove any shape
		ctx.shrinkShapeForTextAboveDiagram(shape, placeholderBounds)
		slog.Info("text+diagram collision resolved: body text kept above diagram",
			slog.Int("slide_num", slideNum),
			slog.String("placeholder_id", item.PlaceholderID))
	}

	if ctx.svgConverter.GetStrategy() == SVGStrategyNative && len(renderResult.SVG) > 0 {
		// Native SVG embedding: embed SVG + 1x1 transparent PNG stub (asvg:svgBlip).
		// PowerPoint 2016+ renders the crisp vector SVG; the PNG is a spec-required
		// placeholder that is never displayed. Using a constant 67-byte PNG avoids
		// expensive per-diagram rasterization.
		svgMediaFile, pngMediaFile := ctx.allocSVGPNGPair(fmt.Sprintf("diagram-s%d-x%d", slideNum, removeIdx))

		// Use the rendered PNG if available (e.g., when PNG strategy was used
		// for this diagram), otherwise use the 1x1 transparent constant.
		pngFallback := renderResult.PNG
		if len(pngFallback) == 0 {
			pngFallback = transparentPNG1x1
		}

		diagramAlt := diagramAltText(item)

		ctx.nativeSVGInserts[slideNum] = append(ctx.nativeSVGInserts[slideNum], nativeSVGInsert{
			svgData:        StripTemplateSystemFontFaces(renderResult.SVG, ctx.themeForSlide(slideNum).bodyFont),
			pngData:        pngFallback,
			svgMediaFile:   svgMediaFile,
			pngMediaFile:   pngMediaFile,
			description:    diagramAlt,
			offsetX:        embedX,
			offsetY:        embedY,
			extentCX:       embedW,
			extentCY:       embedH,
			placeholderIdx: removeIdx,
			behindText:     true,
		})
	} else {
		// PNG-only embedding (for LibreOffice compatibility or when SVG unavailable).
		// The rasterizer (tdewolff/canvas) correctly scales text and shapes
		// identically. PNG is rendered at 2x from placeholder-sized SVG.
		mediaFileName := ctx.allocPNG(fmt.Sprintf("diagram-s%d-x%d", slideNum, removeIdx))

		diagramAlt := diagramAltText(item)

		ctx.slideRelUpdates[slideNum] = append(ctx.slideRelUpdates[slideNum], mediaRel{
			mediaFileName:  mediaFileName,
			data:           renderResult.PNG,
			description:    diagramAlt,
			offsetX:        embedX,
			offsetY:        embedY,
			extentCX:       embedW,
			extentCY:       embedH,
			placeholderIdx: removeIdx,
		})
	}
}

// diagramAltText builds the alt-text string for a diagram content item. The
// description comes from DiagramAltTextFor, so an authored alt wins and the
// derived fallback says what is in the diagram rather than naming its type.
func diagramAltText(item ContentItem) string {
	ds, ok := item.Value.(*types.DiagramSpec)
	if !ok {
		return "Diagram"
	}
	return DiagramAltTextFor(ds)
}

// hasTextCollisionForShape checks if any text content item resolves to the
// same physical shape as the diagram. This handles the case where body text
// and a diagram target the same shape via different ID forms (name vs idx:N).
func (ctx *singlePassContext) hasTextCollisionForShape(slideNum int, diagramShapeIdx int, resolver *placeholderResolver) bool {
	slideSpec, ok := ctx.slideContentMap[slideNum]
	if !ok {
		return false
	}
	for _, ci := range slideSpec.Content {
		if ci.Type == ContentText {
			if textShapeIdx, _, found := resolver.ResolveWithFallback(ci.PlaceholderID); found && textShapeIdx == diagramShapeIdx {
				return true
			}
		}
	}
	return false
}

// shrinkShapeForTextAboveDiagram modifies the shape's transform so it only
// occupies the top 25% of the placeholder space, leaving room for the diagram below.
func (ctx *singlePassContext) shrinkShapeForTextAboveDiagram(shape *shapeXML, fullBounds types.BoundingBox) {
	if shape.ShapeProperties.Transform == nil {
		return
	}
	textHeight := fullBounds.Height / 4
	shape.ShapeProperties.Transform.Extent.CY = textHeight
}

// checkDiagramInNarrowPlaceholder emits a quality warning when a complex diagram
// is placed in a narrow (half-width) placeholder such as a two-column layout.
// Complex diagrams compressed to ~50% width become illegible because their text
// labels and structural elements are too small to read.
//
// The check is non-blocking: it adds a warning to ctx.warnings and logs via slog.Warn
// but does not prevent the diagram from being rendered. This allows users to override
// the layout choice while still being informed of the quality issue.
func (ctx *singlePassContext) checkDiagramInNarrowPlaceholder(slideNum int, diagramSpec *types.DiagramSpec, embedW int64, placeholderID string) {
	if embedW > diagramSlideWidth(ctx.slideWidth)/2 {
		return
	}
	if !complexDiagramTypes[diagramSpec.Type] {
		return
	}

	complexity := estimateDiagramComplexity(diagramSpec)
	if complexity < complexityItemThreshold {
		return
	}

	slideWidthEMU := diagramSlideWidth(ctx.slideWidth)
	widthPct := float64(embedW) / float64(slideWidthEMU) * 100

	warning := fmt.Sprintf(
		"slide %d: complex %s diagram (%d items) in narrow placeholder %q (width %.0f%% of slide) may be illegible — consider using a full-width layout",
		slideNum,
		diagramSpec.Type,
		complexity,
		placeholderID,
		widthPct,
	)

	ctx.warnings = append(ctx.warnings, warning)
	slog.Warn("complex diagram in narrow placeholder",
		slog.Int("slide_num", slideNum),
		slog.String("diagram_type", diagramSpec.Type),
		slog.Int("complexity_items", complexity),
		slog.Int64("embed_width_emu", embedW),
		slog.String("placeholder_id", placeholderID),
	)
}

// CheckDiagramInNarrowBounds checks whether a complex diagram would be illegible
// when rendered in a narrow area (e.g. a shape_grid cell). Returns a warning
// message if the diagram is complex enough to warrant concern, or empty string
// if the diagram is fine at the given width.
func CheckDiagramInNarrowBounds(diagramSpec *types.DiagramSpec, widthEMU int64, slideNum int, location string, slideWidths ...int64) string {
	if widthEMU > diagramSlideWidth(slideWidths...)/2 {
		return ""
	}
	if !complexDiagramTypes[diagramSpec.Type] {
		return ""
	}
	complexity := estimateDiagramComplexity(diagramSpec)
	if complexity < complexityItemThreshold {
		return ""
	}
	slideWidthEMU := diagramSlideWidth(slideWidths...)
	widthPct := float64(widthEMU) / float64(slideWidthEMU) * 100
	return fmt.Sprintf(
		"slide %d: complex %s diagram (%d items) in narrow %s (width %.0f%% of slide) may be illegible — consider using a wider cell or full-width layout",
		slideNum,
		diagramSpec.Type,
		complexity,
		location,
		widthPct,
	)
}

// CheckDiagramInNarrowBoundsFinding checks whether a complex diagram would be
// illegible in a narrow grid cell and returns a structured FitFinding instead of
// a warning string. Returns nil if the diagram fits fine at the given width.
func CheckDiagramInNarrowBoundsFinding(diagramSpec *types.DiagramSpec, widthEMU int64, path string, slideWidths ...int64) *patterns.FitFinding {
	if widthEMU > diagramSlideWidth(slideWidths...)/2 {
		return nil
	}
	if !complexDiagramTypes[diagramSpec.Type] {
		return nil
	}
	complexity := estimateDiagramComplexity(diagramSpec)
	if complexity < complexityItemThreshold {
		return nil
	}
	slideWidthEMU := diagramSlideWidth(slideWidths...)
	widthPct := float64(widthEMU) / float64(slideWidthEMU) * 100
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path: path,
			Code: patterns.ErrCodeGridDiagramNarrow,
			Message: fmt.Sprintf(
				"complex %s diagram (%d items) in narrow grid cell (width %.0f%% of slide) may be illegible — consider a wider cell or full-width layout",
				diagramSpec.Type,
				complexity,
				widthPct,
			),
			Fix: &patterns.FixSuggestion{
				Kind: "reshape_grid",
				Params: map[string]any{
					"diagram_type":   diagramSpec.Type,
					"complexity":     complexity,
					"cell_width_pct": widthPct,
					"cell_width_emu": widthEMU,
					"threshold_emu":  diagramSlideWidth(slideWidths...) / 2,
				},
			},
		},
		Action: "review",
		Measured: &patterns.Extent{
			WidthEMU: widthEMU,
		},
		Allowed: &patterns.Extent{
			WidthEMU: diagramSlideWidth(slideWidths...) / 2,
		},
		OverflowRatio: float64(diagramSlideWidth(slideWidths...)/2) / float64(widthEMU),
	}
}

// diagramAspectMismatchThreshold is the relative aspect-ratio deviation at
// which a diagram is flagged as a mismatch between its authored aspect and the
// post-fit frame it renders into. 0.25 means the render frame aspect differs
// from the authored aspect by more than 25% (in either direction), at which
// point svggen's internal preserveAspectRatio behavior can cause noticeable
// letterboxing or stretching of chart content.
const diagramAspectMismatchThreshold = 0.25

// CheckDiagramAspectMismatchFinding compares a diagram's authored aspect against
// the frame it is actually rendered into. It takes two rects so the finding can
// distinguish authoring intent from the post-fit reality:
//
//   - cellBounds   — the original grid cell rect (pre-fit allocation)
//   - renderBounds — the post-fit frame the SVG is sized into and placed at
//     (equal to cellBounds when no cell.fit adjustment applies)
//
// The effective render dimensions come from the shared
// ResolveDiagramRenderDimensions resolver against renderBounds — the same bounds
// the render path uses — so the finding stays in lockstep with what is actually
// drawn: when the spec omits a dimension the renderer derives it from the frame,
// the SVG adopts the frame aspect, and no mismatch is reported. Only fully
// explicit DiagramSpec.Width/Height pin an aspect that can diverge from the
// frame — those are the sole trigger here. An explicit output box wins over a
// diagram's natural aspect, so partial or derived sizing cannot conflict
// (go-slide-creator-rkq0).
//
// The flagged deviation is the authored aspect vs the post-fit render frame (the
// actual letterbox/stretch). The finding additionally carries the original cell
// aspect and a fit_adjusted flag as evidence, so an agent can tell apart an
// authoring mistake (authored dims fight the cell) from a fit-driven render
// mismatch even when cell.fit reshaped the frame. Returns nil when dimensions
// are non-positive, the spec is not fully explicit, or the aspects align.
func CheckDiagramAspectMismatchFinding(diagramSpec *types.DiagramSpec, cellBounds, renderBounds types.BoundingBox, path string) *patterns.FitFinding {
	if diagramSpec == nil || renderBounds.Width <= 0 || renderBounds.Height <= 0 {
		return nil
	}

	// Resolve the dimensions the renderer will use for the post-fit frame.
	// Anything other than fully explicit dims adapts to the frame aspect (so any
	// residual deviation is rounding/clamp noise, not a real letterbox); skip those.
	svgW, svgH, source := ResolveDiagramRenderDimensions(diagramSpec, renderBounds)
	if source != DiagramDimsExplicit || svgW <= 0 || svgH <= 0 {
		return nil
	}

	authoredAspect := float64(svgW) / float64(svgH)
	renderAspect := float64(renderBounds.Width) / float64(renderBounds.Height)
	if authoredAspect <= 0 || renderAspect <= 0 {
		return nil
	}

	// The rendered mismatch is the authored aspect vs the frame the SVG is
	// actually sized into (post-fit). This is what stretches or letterboxes.
	deviation := (renderAspect - authoredAspect) / authoredAspect
	if deviation < 0 {
		deviation = -deviation
	}
	if deviation <= diagramAspectMismatchThreshold {
		return nil
	}

	// Original (pre-fit) cell aspect, when available, lets an agent see whether a
	// cell.fit reshaped the frame the diagram renders into.
	cellAspect := 0.0
	if cellBounds.Width > 0 && cellBounds.Height > 0 {
		cellAspect = float64(cellBounds.Width) / float64(cellBounds.Height)
	}
	fitAdjusted := cellBounds.Width != renderBounds.Width || cellBounds.Height != renderBounds.Height

	var message string
	if fitAdjusted && cellAspect > 0 {
		message = fmt.Sprintf(
			"%s authored aspect %.2f (explicit %d×%d) differs from the post-fit render frame aspect %.2f by %.0f%% (cell.fit reshaped the frame from cell aspect %.2f) — chart will be stretched or letterboxed; resize the cell, change cell.fit, or change diagram.width/height",
			diagramSpec.Type, authoredAspect, svgW, svgH, renderAspect, deviation*100, cellAspect,
		)
	} else {
		message = fmt.Sprintf(
			"%s authored aspect %.2f (explicit %d×%d) differs from the rendered cell aspect %.2f by %.0f%% — chart will be stretched or letterboxed; resize the cell, set cell.fit, or change diagram.width/height",
			diagramSpec.Type, authoredAspect, svgW, svgH, renderAspect, deviation*100,
		)
	}

	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path:    path,
			Code:    patterns.ErrCodeDiagramAspectMismatch,
			Message: message,
			Fix: &patterns.FixSuggestion{
				Kind: "reshape_grid",
				Params: map[string]any{
					"diagram_type": diagramSpec.Type,
					// Authoring intent: the explicit dims the spec pinned.
					"authored_width":  svgW,
					"authored_height": svgH,
					"authored_aspect": authoredAspect,
					// Effective render dims the resolver produced for this frame.
					// For an explicit spec these equal the authored dims; the
					// source records that the resolver preserved them verbatim.
					"effective_width":  svgW,
					"effective_height": svgH,
					"effective_aspect": authoredAspect,
					"dimension_source": string(source),
					// Original (pre-fit) cell allocation.
					"cell_width_emu":  cellBounds.Width,
					"cell_height_emu": cellBounds.Height,
					"cell_aspect":     cellAspect,
					// Post-fit frame the SVG is actually sized into.
					"render_width_emu":  renderBounds.Width,
					"render_height_emu": renderBounds.Height,
					"render_aspect":     renderAspect,
					"fit_adjusted":      fitAdjusted,
					"deviation":         deviation,
				},
			},
		},
		Action: "review",
		// Measured is the frame the diagram is sized into (post-fit); Allowed is
		// the effective render dims it would occupy at its authored aspect.
		Measured: &patterns.Extent{
			WidthEMU:  renderBounds.Width,
			HeightEMU: renderBounds.Height,
		},
		Allowed: &patterns.Extent{
			WidthEMU:  int64(svgW),
			HeightEMU: int64(svgH),
		},
		OverflowRatio: renderAspect / authoredAspect,
	}
}

// estimateDiagramComplexity estimates the number of visual elements in a diagram
// based on its type and data payload. This is used to detect diagrams that would
// be illegible when compressed into narrow placeholders.
//
// The function inspects DiagramSpec.Data (a map[string]any) and counts elements
// appropriate to each diagram type:
//   - org_chart: total nodes in the tree (root + all descendants)
//   - fishbone: total causes across all categories
//   - swot: total items across all four quadrants
//   - heatmap: rows x columns
//   - business_model_canvas, nine_box_talent, pestel: total items across all sections
//   - gantt: number of tasks
//   - kpi_dashboard: number of KPI cards
//   - fallback: counts top-level array/map entries in data
func estimateDiagramComplexity(spec *types.DiagramSpec) int {
	if spec == nil || len(spec.Data) == 0 {
		return 0
	}

	switch spec.Type {
	case "org_chart":
		return countOrgChartNodes(spec.Data)
	case "fishbone":
		return countFishboneCauses(spec.Data)
	case "swot":
		return countSWOTItems(spec.Data)
	case "heatmap":
		return countHeatmapCells(spec.Data)
	case "business_model_canvas", "nine_box_talent", "pestel":
		return countSectionItems(spec.Data)
	case "gantt":
		return countArrayItems(spec.Data, "tasks")
	case "kpi_dashboard":
		return countArrayItems(spec.Data, "cards")
	default:
		return countGenericItems(spec.Data)
	}
}

// countOrgChartNodes counts the total number of nodes in an org chart tree.
func countOrgChartNodes(data map[string]any) int {
	rootRaw, ok := data["root"]
	if !ok {
		return 0
	}
	rootMap, ok := rootRaw.(map[string]any)
	if !ok {
		return 0
	}
	return countOrgNodeRecursive(rootMap)
}

// countOrgNodeRecursive recursively counts a node and all its children.
func countOrgNodeRecursive(node map[string]any) int {
	count := 1 // count this node
	childrenRaw, ok := node["children"]
	if !ok {
		return count
	}
	children, ok := childrenRaw.([]any)
	if !ok {
		return count
	}
	for _, child := range children {
		childMap, ok := child.(map[string]any)
		if !ok {
			count++ // count non-map children as a node
			continue
		}
		count += countOrgNodeRecursive(childMap)
	}
	return count
}

// countFishboneCauses counts total causes across all fishbone categories.
func countFishboneCauses(data map[string]any) int {
	categoriesRaw, ok := data["categories"]
	if !ok {
		return 0
	}
	categories, ok := categoriesRaw.([]any)
	if !ok {
		return 0
	}
	total := 0
	for _, catRaw := range categories {
		catMap, ok := catRaw.(map[string]any)
		if !ok {
			continue
		}
		causesRaw, ok := catMap["causes"]
		if !ok {
			total++ // count the category itself
			continue
		}
		causes, ok := causesRaw.([]any)
		if !ok {
			total++
			continue
		}
		total += len(causes)
	}
	return total
}

// countSWOTItems counts total items across all four SWOT quadrants.
func countSWOTItems(data map[string]any) int {
	total := 0
	for _, key := range []string{"strengths", "weaknesses", "opportunities", "threats"} {
		quadRaw, ok := data[key]
		if !ok {
			continue
		}
		switch q := quadRaw.(type) {
		case map[string]any:
			// SWOT quadrants can be {items: [...]}
			if items, ok := q["items"]; ok {
				if arr, ok := items.([]any); ok {
					total += len(arr)
				}
			}
		case []any:
			total += len(q)
		}
	}
	return total
}

// countHeatmapCells counts rows x columns in a heatmap.
func countHeatmapCells(data map[string]any) int {
	// Count by row_labels x col_labels, or by values matrix dimensions
	rows := countStringArray(data, "row_labels")
	if rows == 0 {
		rows = countStringArray(data, "y_labels")
	}
	cols := countStringArray(data, "col_labels")
	if cols == 0 {
		cols = countStringArray(data, "x_labels")
	}
	if rows > 0 && cols > 0 {
		return rows * cols
	}

	// Fallback: count from values matrix
	valuesRaw, ok := data["values"]
	if !ok {
		return 0
	}
	valuesArr, ok := valuesRaw.([]any)
	if !ok {
		return 0
	}
	if len(valuesArr) == 0 {
		return 0
	}
	// Estimate: rows * cols from first row length
	firstRow, ok := valuesArr[0].([]any)
	if !ok {
		return len(valuesArr)
	}
	return len(valuesArr) * len(firstRow)
}

// countSectionItems counts total items across all sections in section-based diagrams
// (business_model_canvas, nine_box_talent, pestel). These diagrams typically have
// a "sections" or similar top-level key containing arrays of items.
func countSectionItems(data map[string]any) int {
	total := 0
	for _, v := range data {
		switch val := v.(type) {
		case []any:
			// Each array element might contain items
			for _, elem := range val {
				if elemMap, ok := elem.(map[string]any); ok {
					if items, ok := elemMap["items"]; ok {
						if arr, ok := items.([]any); ok {
							total += len(arr)
							continue
						}
					}
				}
				total++ // count the element itself
			}
		case map[string]any:
			// Nested sections
			if items, ok := val["items"]; ok {
				if arr, ok := items.([]any); ok {
					total += len(arr)
				}
			}
		}
	}
	return total
}

// countArrayItems counts elements in a named array within data.
func countArrayItems(data map[string]any, key string) int {
	raw, ok := data[key]
	if !ok {
		return 0
	}
	arr, ok := raw.([]any)
	if !ok {
		return 0
	}
	return len(arr)
}

// countStringArray counts elements in a named string array within data.
func countStringArray(data map[string]any, key string) int {
	raw, ok := data[key]
	if !ok {
		return 0
	}
	arr, ok := raw.([]any)
	if !ok {
		return 0
	}
	return len(arr)
}

// countGenericItems provides a rough complexity estimate for unknown diagram types
// by counting top-level data entries and array elements.
func countGenericItems(data map[string]any) int {
	total := 0
	for _, v := range data {
		switch val := v.(type) {
		case []any:
			total += len(val)
		case map[string]any:
			total += len(val)
		default:
			total++
		}
	}
	return total
}

// resolveDiagramWithMetadata renders a DiagramSpec via svggen and returns full metadata.
// The placeholderBounds parameter provides the placeholder dimensions for sizing the output.
// Returns the render result (PNG bytes + fit metadata) and true if successful,
// or false with a warning added on failure.
func (ctx *singlePassContext) resolveDiagramWithMetadata(slideNum int, item ContentItem, placeholderBounds types.BoundingBox) (*DiagramRenderResult, bool) {
	diagramSpec, ok := item.Value.(*types.DiagramSpec)
	if !ok {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("invalid diagram value for placeholder %s: expected *types.DiagramSpec", item.PlaceholderID))
		return nil, false
	}

	// Guard: skip render if diagram data is empty to avoid blank chart frames
	// (axes/grids with no data points).
	if len(diagramSpec.Data) == 0 {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("empty diagram data for placeholder %s (type %s), skipping render", item.PlaceholderID, diagramSpec.Type))
		return nil, false
	}

	// Inject theme colors if diagram doesn't have explicit Colors set
	if diagramSpec.Style == nil {
		diagramSpec.Style = &types.DiagramStyle{}
	}
	layoutTheme := ctx.themeForSlide(slideNum)
	layoutTheme.colors = ctx.diagramThemeForSlide(slideNum, layoutTheme.colors)
	if len(diagramSpec.Style.Colors) == 0 && len(layoutTheme.colors) > 0 {
		diagramSpec.Style.ThemeColors = layoutTheme.colors
	}
	// Inject data palette for chart series ordering (from TemplateMetadata)
	if len(diagramSpec.Style.Colors) == 0 && len(layoutTheme.dataPalette) > 0 {
		diagramSpec.Style.DataPalette = layoutTheme.dataPalette
	}
	if len(diagramSpec.Style.SemanticAccents) == 0 && len(ctx.semanticAccents) > 0 {
		diagramSpec.Style.SemanticAccents = ctx.semanticAccents
	}
	// Inject the template body font when the diagram doesn't set one explicitly,
	// so placeholder diagrams (and placeholder charts, which share this path)
	// render with the template's typography instead of the svggen default. An
	// explicit style.font_family always wins. This mirrors the shape-grid
	// diagram path (generateDiagramCellInserts) so both surfaces resolve font
	// the same way.
	if diagramSpec.Style.FontFamily == "" && layoutTheme.bodyFont != "" {
		diagramSpec.Style.FontFamily = layoutTheme.bodyFont
	}

	// Use placeholder-aware dimensions if diagram doesn't have explicit dimensions set.
	if diagramSpec.Width == 0 || diagramSpec.Height == 0 {
		diagramSpec.Width, diagramSpec.Height = GetOptimalRenderDimensions(diagramSpec, placeholderBounds)
	}

	maxPNGWidth := 0
	if ctx.svgConverter != nil {
		maxPNGWidth = ctx.svgConverter.MaxPNGWidth
	}
	// When using native SVG strategy, skip PNG rasterization entirely.
	// The OOXML blip fallback uses a 1x1 transparent PNG constant instead.
	svgOnly := ctx.svgConverter != nil && ctx.svgConverter.GetStrategy() == SVGStrategyNative
	rendered, err := renderDiagramSpecFull(diagramSpec, layoutTheme.colors, maxPNGWidth, svgOnly, ctx.strictFit, ctx.viewingMode, nil)
	if err != nil {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("failed to render diagram for placeholder %s: %v", item.PlaceholderID, err))
		return nil, false
	}
	return rendered, true
}

// processImageContent handles image content items (file-based images).
func (ctx *singlePassContext) processImageContent(slideNum, contentIdx int, item ContentItem, shape *shapeXML, shapeIdx int) {
	imgContent, ok := item.Value.(ImageContent)
	if !ok {
		reason := fmt.Sprintf("invalid image value for placeholder %s", item.PlaceholderID)
		ctx.warnings = append(ctx.warnings, reason)
		ctx.mediaFailures = append(ctx.mediaFailures, MediaFailure{
			SlideNum:      slideNum,
			PlaceholderID: item.PlaceholderID,
			ContentType:   "image",
			Reason:        reason,
			Fallback:      "skipped",
		})
		return
	}

	// Warn when image has no alt-text (accessibility compliance).
	if err := ValidateImageFit(imgContent.Fit); err != nil {
		ctx.warnings = append(ctx.warnings, err.Error())
		ctx.mediaFailures = append(ctx.mediaFailures, MediaFailure{SlideNum: slideNum, PlaceholderID: item.PlaceholderID, ContentType: "image", Reason: err.Error(), Fallback: "skipped"})
		return
	}

	if imgContent.Alt == "" && !IsPlaceholderImage(imgContent.Path) {
		ctx.warnings = append(ctx.warnings,
			fmt.Sprintf("slide %d: image in placeholder %q has no alt text — consider adding alt text for accessibility",
				slideNum, item.PlaceholderID))
	}

	imagePath := imgContent.Path
	bounds := imgContent.Bounds
	if IsPlaceholderImage(imagePath) {
		var ok bool
		if imagePath, ok = ctx.materializePlaceholderImage(slideNum, imagePath, getPlaceholderBounds(shape, bounds), slidepath.ContentField(slideNum-1, contentIdx, "image_value")); !ok {
			return
		}
		imgContent.Alt = placeholderAlt(imgContent.Path, imgContent.Alt)
	}

	// Validate path (allowed roots), existence and image signature. A
	// picture that cannot be embedded is a refuse-class finding, not only a
	// warning (go-slide-creator-b7qqg.2).
	if problem := imageAssetProblem(imagePath, ctx.allowedImagePaths); problem != "" {
		ctx.reportUnavailableImage("image", imagePath, slidepath.Content(slideNum-1, item.PlaceholderID), problem)
		ctx.mediaFailures = append(ctx.mediaFailures, MediaFailure{
			SlideNum:      slideNum,
			PlaceholderID: item.PlaceholderID,
			ContentType:   "image",
			Reason:        fmt.Sprintf("image %s: %s", imagePath, problem),
			Fallback:      "skipped",
		})
		return
	}

	// Get placeholder bounds
	placeholderBounds := getPlaceholderBounds(shape, bounds)
	if imgContent.Caption != "" {
		placeholderBounds = ctx.reservePictureCaption(slideNum, placeholderBounds, imgContent.Caption)
	}

	// An omitted fit means cover only in a real picture placeholder; a body
	// placeholder keeps the whole image (go-slide-creator-dk5sk).
	fit := effectiveImageFit(imgContent.Fit, shape)

	if fit == "cover" {
		if crop, ok := sourceCoverCrop(imagePath, placeholderBounds); ok {
			if discard := coverDiscardFraction(imageCoverCrop(crop)); discard > heavyCropThreshold {
				ctx.emitFitFinding(patterns.ImageHeavyCropIn(slidepath.ContentIndex(slideNum-1, contentIdx), item.PlaceholderID, discard, imgContent.Fit == "", ctx.imageCropContext(placeholderBounds, discard)))
			}
		}
	}

	// Handle SVG files with appropriate strategy
	if IsSVGFile(imagePath) {
		if problem := ctx.processSVGImage(slideNum, imagePath, imgContent.Alt, placeholderBounds, shape, shapeIdx, fit, imgContent.FocalPoint); problem != "" {
			ctx.reportUnavailableImage("image", imagePath, slidepath.Content(slideNum-1, item.PlaceholderID), problem)
		}
		return
	}

	// Process regular (non-SVG) image
	ctx.processRegularImage(slideNum, imagePath, imgContent.Alt, placeholderBounds, shape, shapeIdx, fit, imgContent.FocalPoint)
}

// processSVGImage handles SVG files based on the configured conversion strategy.
// It returns a non-empty reason when no picture could be produced at all.
func (ctx *singlePassContext) processSVGImage(slideNum int, imagePath string, alt string, placeholderBounds types.BoundingBox, shape *shapeXML, shapeIdx int, fit string, focal ...*types.ImageFocalPoint) string {
	if ctx.svgConverter.GetStrategy() == SVGStrategyNative {
		return ctx.processNativeSVG(slideNum, imagePath, alt, placeholderBounds, shape, shapeIdx, fit, focal...)
	}

	// PNG/EMF conversion strategy
	convertedPath, ok := ctx.convertSVGToRaster(imagePath, placeholderBounds, slideNum, shapeIdx)
	if !ok {
		// Fallback was already inserted by convertSVGToRaster if needed
		return ""
	}

	// Process as regular image with converted path
	ctx.processRegularImage(slideNum, convertedPath, alt, placeholderBounds, shape, shapeIdx, fit, focal...)
	return ""
}

// processNativeSVG embeds an SVG natively. The PNG blip fallback is rendered
// when a rasteriser is available; without one (or when rendering fails) the
// SVG still embeds, placed by its own width / height / viewBox, over a blank
// 1x1 fallback that only pre-2016 viewers display. Only an SVG whose size
// cannot be read at all is refused: the returned reason is non-empty and the
// caller reports IMAGE_ASSET_UNAVAILABLE.
func (ctx *singlePassContext) processNativeSVG(slideNum int, imagePath string, alt string, placeholderBounds types.BoundingBox, shape *shapeXML, shapeIdx int, fit string, focal ...*types.ImageFocalPoint) string {
	pngPath, pngData := ctx.nativeSVGFallback(imagePath)
	placePath := imagePath
	if pngPath != "" {
		placePath = pngPath
	}

	// Crop the native SVG and its PNG fallback to the same placeholder frame.
	placeholderBounds, crop, err := imagePlacement(placePath, placeholderBounds, fit, focal...)
	if err != nil {
		ctx.recordImagePlacementFailure(slideNum, shapeIdx, err)
		if pngPath == "" {
			return fmt.Sprintf("SVG size could not be read: %v", err)
		}
		return ""
	}
	ctx.recordPictureFrame(slideNum, placeholderBounds)

	// Allocate media filenames
	svgMediaFile, pngMediaFile := ctx.allocSVGPNGPair(fmt.Sprintf("nativesvg-s%d-x%d", slideNum, shapeIdx))

	// Track as native SVG insert; the picture keeps the placeholder's identity
	// and frame (p:ph link, custom geometry, outline, rotation, flips) as a
	// raster picture does.
	ctx.nativeSVGInserts[slideNum] = append(ctx.nativeSVGInserts[slideNum], nativeSVGInsert{
		svgPath:        imagePath,
		pngPath:        pngPath,
		pngData:        pngData,
		svgMediaFile:   svgMediaFile,
		pngMediaFile:   pngMediaFile,
		description:    alt,
		offsetX:        placeholderBounds.X,
		offsetY:        placeholderBounds.Y,
		extentCX:       placeholderBounds.Width,
		extentCY:       placeholderBounds.Height,
		crop:           crop,
		origin:         pictureOriginFor(shape),
		placeholderIdx: shapeIdx,
		behindText:     true,
	})
	return ""
}

// nativeSVGFallback renders the PNG blip fallback of an SVG picture. It returns
// the PNG path when one was rendered, else the blank 1x1 PNG bytes plus a
// warning that pre-2016 viewers will show nothing.
func (ctx *singlePassContext) nativeSVGFallback(imagePath string) (string, []byte) {
	if !ctx.svgConverter.IsPNGAvailable() {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("SVG file %s: no PNG rasteriser found; embedded as native SVG with a blank fallback image (PowerPoint 2016+ shows it, older viewers do not)", imagePath))
		return "", transparentPNG1x1
	}
	pngPath, cleanup, err := ctx.svgConverter.ConvertToPNG(ctx.ctx, imagePath, 0)
	if err != nil {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("SVG PNG fallback generation failed for %s: %v; embedded as native SVG with a blank fallback image", imagePath, err))
		return "", transparentPNG1x1
	}
	ctx.svgCleanupFuncs = append(ctx.svgCleanupFuncs, cleanup)
	return pngPath, nil
}

// convertSVGToRaster converts an SVG to PNG/EMF format.
// Returns the converted path and true if successful. On failure, inserts a fallback
// placeholder image and returns false.
func (ctx *singlePassContext) convertSVGToRaster(imagePath string, placeholderBounds types.BoundingBox, slideNum int, shapeIdx int) (string, bool) {
	if !ctx.svgConverter.IsAvailable() {
		toolName := "rsvg-convert"
		if ctx.svgConverter.GetStrategy() == SVGStrategyEMF {
			toolName = "inkscape"
		}
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("SVG file %s: %s not available for %s conversion, using placeholder", imagePath, toolName, ctx.svgConverter.GetStrategy()))
		ctx.insertSVGFallbackImage(slideNum, placeholderBounds, shapeIdx)
		return "", false
	}

	convertedPath, cleanup, err := ctx.svgConverter.Convert(ctx.ctx, imagePath)
	if err != nil {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("SVG conversion failed for %s: %v, using placeholder", imagePath, err))
		ctx.insertSVGFallbackImage(slideNum, placeholderBounds, shapeIdx)
		return "", false
	}
	ctx.svgCleanupFuncs = append(ctx.svgCleanupFuncs, cleanup)

	return convertedPath, true
}

// processRegularImage handles non-SVG images (PNG, JPG, etc.) or converted SVGs.
func (ctx *singlePassContext) processRegularImage(slideNum int, imagePath string, alt string, placeholderBounds types.BoundingBox, shape *shapeXML, shapeIdx int, fit string, focal ...*types.ImageFocalPoint) {
	origin := pictureOriginFor(shape)
	// A JPEG stored sideways (EXIF orientation 2-8) is embedded upright.
	if path, cleanup, err := uprightJPEG(imagePath); err != nil {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("image %s keeps its EXIF orientation tag: %v", imagePath, err))
	} else if cleanup != nil {
		ctx.svgCleanupFuncs = append(ctx.svgCleanupFuncs, cleanup)
		imagePath = path
	}
	// A flipped layout frame mirrors the pixels it holds: place a mirrored copy
	// so the picture reads upright (go-slide-creator-31pbz).
	if path, f, cleanup, err := compensateFlippedFrame(imagePath, origin, focal); err != nil {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("picture in a flipped layout frame stays mirrored: %v", err))
	} else if cleanup != nil {
		ctx.svgCleanupFuncs = append(ctx.svgCleanupFuncs, cleanup)
		imagePath, focal = path, f
	}
	placeholderBounds, crop, err := imagePlacement(imagePath, placeholderBounds, fit, focal...)
	if err != nil {
		ctx.recordImagePlacementFailure(slideNum, shapeIdx, err)
		return
	}
	ctx.recordPictureFrame(slideNum, placeholderBounds)
	ctx.recordPictureSource(slideNum, placeholderBounds, imagePath, crop)

	// Allocate media slot if not already present
	mediaFileName := ctx.allocateMediaSlot(imagePath)
	if mediaFileName == "" {
		ctx.recordImagePlacementFailure(slideNum, shapeIdx, fmt.Errorf("unsupported or unreadable image format"))
		return
	}

	// Track relationship update with position for p:pic insertion
	// The placeholder shape will be removed and replaced with a p:pic element
	ctx.slideRelUpdates[slideNum] = append(ctx.slideRelUpdates[slideNum], mediaRel{
		imagePath:      imagePath,
		mediaFileName:  mediaFileName,
		description:    alt,
		offsetX:        placeholderBounds.X,
		offsetY:        placeholderBounds.Y,
		extentCX:       placeholderBounds.Width,
		extentCY:       placeholderBounds.Height,
		placeholderIdx: shapeIdx,
		crop:           crop,
		origin:         origin,
	})
}

func (ctx *singlePassContext) recordImagePlacementFailure(slideNum, shapeIdx int, err error) {
	reason := fmt.Sprintf("image placeholder %d: %v", shapeIdx, err)
	ctx.warnings = append(ctx.warnings, reason)
	ctx.mediaFailures = append(ctx.mediaFailures, MediaFailure{SlideNum: slideNum, ContentType: "image", Reason: reason, Fallback: "skipped"})
}

// allocateMediaSlot registers an image file and returns its media filename.
// If the image is already registered, returns the existing filename.
func (ctx *singlePassContext) allocateMediaSlot(imagePath string) string {
	return ctx.allocPNGForFile(imagePath)
}

// insertSVGFallbackImage inserts a placeholder image indicating SVG rendering is unavailable.
// This is used when SVG conversion tools are not available or conversion fails.
//
// The placeholder is native OOXML for every conversion strategy so it remains
// visible even when the viewer cannot display SVG and follows the template theme.
func (ctx *singlePassContext) insertSVGFallbackImage(slideNum int, placeholderBounds types.BoundingBox, shapeIdx int) {
	ctx.insertSVGFallbackImageSVG(slideNum, placeholderBounds, shapeIdx)
}

// insertSVGFallbackImageSVG is the legacy entry point for a native themed placeholder.
func (ctx *singlePassContext) insertSVGFallbackImageSVG(slideNum int, placeholderBounds types.BoundingBox, shapeIdx int) {
	ctx.insertNativeMediaPlaceholder(slideNum, placeholderBounds, shapeIdx, "SVG Unavailable\nSee the generation warnings")
}

// insertDiagramPlaceholder inserts a styled placeholder image when a chart/diagram
// fails validation or rendering. Instead of leaving a blank area, this shows the
// diagram type name and "Data unavailable" in a professional placeholder.
//
// The placeholder is native OOXML for every conversion strategy so it remains
// visible even when the viewer cannot display SVG and follows the template theme.
func (ctx *singlePassContext) insertDiagramPlaceholder(slideNum int, placeholderBounds types.BoundingBox, shapeIdx int, diagramType string) {
	ctx.insertDiagramPlaceholderSVG(slideNum, placeholderBounds, shapeIdx, diagramType)
}

// insertDiagramPlaceholderSVG inserts native themed text for failed diagrams
// (the name is historical; no SVG is involved).
func (ctx *singlePassContext) insertDiagramPlaceholderSVG(slideNum int, placeholderBounds types.BoundingBox, shapeIdx int, diagramType string) {
	ctx.insertNativeMediaPlaceholder(slideNum, placeholderBounds, shapeIdx, formatDiagramType(diagramType)+"\nData unavailable")
}

// lastDiagramWarning returns the most recent warning that mentions the given placeholder ID.
// Used to populate MediaFailure.Reason with the specific error message.
func (ctx *singlePassContext) lastDiagramWarning(placeholderID string) string {
	for i := len(ctx.warnings) - 1; i >= 0; i-- {
		if strings.Contains(ctx.warnings[i], placeholderID) {
			return ctx.warnings[i]
		}
	}
	return "diagram rendering failed"
}

// diagramSlideWidth keeps compatibility for callers without template geometry.
func diagramSlideWidth(widths ...int64) int64 {
	if len(widths) > 0 && widths[0] > 0 {
		return widths[0]
	}
	return 12192000
}

func (ctx *singlePassContext) insertNativeMediaPlaceholder(slideNum int, bounds types.BoundingBox, shapeIdx int, label string) {
	if ctx.panelShapeInserts == nil {
		ctx.panelShapeInserts = map[int][]panelShapeInsert{}
	}
	ctx.panelShapeInserts[slideNum] = append(ctx.panelShapeInserts[slideNum], panelShapeInsert{placeholderIdx: shapeIdx, bounds: bounds, fallbackLabel: label})
}
