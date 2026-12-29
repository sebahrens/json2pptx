package generator

import (
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// slidePreparationInput contains the inputs needed to prepare a single slide.
type slidePreparationInput struct {
	slideSpec            SlideSpec
	slideNum             int
	slideIndex           int // 0-based index into the input slides array (for JSON paths)
	relID                string
	masterPositionsCache map[string]map[string]*transformXML
}

// slidePreparationResult contains the result of preparing a single slide.
type slidePreparationResult struct {
	slide      *slideXML
	slideEntry string
	warnings   []string
}

// prepareSlides creates new slides and prepares text content.
func (ctx *singlePassContext) prepareSlides() error {
	presentationData, err := ctx.loadPresentationXML()
	if err != nil {
		return err
	}

	ctx.promoteStaticText()
	nextRelID := ctx.findMaxPresentationRelID() + 1
	nextSlideNum := ctx.calculateStartingSlideNum()
	masterPositionsCache := make(map[string]map[string]*transformXML)

	var newSlideEntries []string
	for i, slideSpec := range ctx.slideSpecs {
		if err := ctx.ctx.Err(); err != nil {
			return fmt.Errorf("generation cancelled at slide %d: %w", i+1, err)
		}
		input := slidePreparationInput{
			slideSpec:            slideSpec,
			slideNum:             nextSlideNum,
			slideIndex:           i,
			relID:                fmt.Sprintf("rId%d", nextRelID),
			masterPositionsCache: masterPositionsCache,
		}

		result, err := ctx.prepareSingleSlide(input)
		if err != nil {
			return err
		}

		ctx.templateSlideData[nextSlideNum] = result.slide
		ctx.slideRelIDs[nextSlideNum] = input.relID
		ctx.warnings = append(ctx.warnings, result.warnings...)
		newSlideEntries = append(newSlideEntries, result.slideEntry)

		nextSlideNum++
		nextRelID++
	}

	ctx.equalizeContentTitles()
	ctx.updatePresentationSlideList(presentationData, newSlideEntries)
	return nil
}

// loadPresentationXML reads and validates presentation.xml from the template.
func (ctx *singlePassContext) loadPresentationXML() ([]byte, error) {
	presentationData, err := utils.ReadFileFromZipIndex(ctx.templateIndex, PathPresentationXML)
	if err != nil {
		return nil, fmt.Errorf("failed to read presentation.xml: %w", err)
	}

	var presentation pptx.PresentationXML
	if err := xml.Unmarshal(presentationData, &presentation); err != nil {
		return nil, fmt.Errorf("failed to parse presentation.xml: %w", err)
	}

	return presentationData, nil
}

// calculateStartingSlideNum determines where new slides should start numbering.
func (ctx *singlePassContext) calculateStartingSlideNum() int {
	if ctx.excludeTemplateSlides {
		return 1
	}
	return ctx.existingSlides + 1
}

// prepareSingleSlide processes a single slide spec and returns the prepared slide.
func (ctx *singlePassContext) prepareSingleSlide(input slidePreparationInput) (slidePreparationResult, error) {
	layoutData, err := ctx.readLayoutFile(input.slideSpec.LayoutID)
	if err != nil {
		return slidePreparationResult{}, err
	}

	masterPositions := ctx.getMasterPositionsForLayout(input.slideSpec.LayoutID, input.masterPositionsCache)
	if masterPositions == nil {
		slog.Info("master position resolution returned nil, shapes may have zero bounds",
			slog.String("layout_id", input.slideSpec.LayoutID),
			slog.Int("slide_num", input.slideNum),
		)
	}

	slide, err := ctx.createAndParseSlide(layoutData, input.slideNum, masterPositions, input.slideSpec.LayoutID)
	if err != nil {
		return slidePreparationResult{}, err
	}
	layoutTheme := ctx.themeForLayout(input.slideSpec.LayoutID)
	ctx.shapeGridBackgrounds[input.slideNum] = effectiveGridSlideBackgroundHex(
		input.slideSpec.Background, layoutData, ctx.masterXMLForLayout(input.slideSpec.LayoutID), layoutTheme.colors, ctx.slideWidth, ctx.slideHeight,
	)

	// Content on a scrim over busy artwork sits on the panel's page colour, not
	// on whatever the art leaves under it (go-slide-creator-hnp68).
	if scrim, ok := ctx.contentScrimForSpec(input.slideSpec); ok && scrim.Body {
		ctx.shapeGridBackgrounds[input.slideNum] = scrim.Hex
	}

	// A subtitle with no slot of its own joins the title before the collision
	// check sees it competing for the title's placeholder.
	input.slideSpec.Content = ctx.foldSubtitleIntoTitle(newPlaceholderResolver(slide.CommonSlideData.ShapeTree.Shapes, input.slideSpec.LayoutID), slide, input.slideSpec.Content, input.slideSpec.LayoutID, input.slideIndex)

	// Two content items that fall back onto the same physical placeholder would
	// silently bury one another (e.g. body_2 bullets resolving onto the body
	// placeholder a chart then replaces). Fail loudly instead of dropping content.
	if err := checkPlaceholderCollisions(slide.CommonSlideData.ShapeTree.Shapes, input.slideSpec.Content, input.slideSpec.LayoutID, input.slideIndex); err != nil {
		return slidePreparationResult{}, err
	}

	// Reserve the takeaway/source band stack: content placeholders stop above
	// the band derived from the layout's own geometry.
	frame := ctx.chromeFrameForPlacedTakeaway(input.slideSpec.LayoutID, input.slideSpec.Takeaway, input.slideSpec.TakeawayPlacement, input.slideSpec.SourceNote != "", input.slideSpec.FullFrame)
	if input.slideSpec.Takeaway == "" && input.slideSpec.SourceNote == "" {
		// Side art still needs horizontal reservation, but an unrequested
		// band must not newly shorten the template's body placeholder.
		frame.Fits = false
	}
	clampContentPlaceholdersToChrome(slide, frame)
	if input.slideSpec.ColumnLeftPercent != 0 {
		if err := deriveTwoColumnGeometry(slide, input.slideSpec.ColumnLeftPercent, input.slideSpec.StackedSplit); err != nil {
			return slidePreparationResult{}, fmt.Errorf("slide %d: layout %q: %w", input.slideIndex+1, input.slideSpec.LayoutID, err)
		}
	}

	if err := ctx.placeExplicitColumnHeadings(slide, input.slideSpec.Content, input.slideSpec.LayoutID); err != nil {
		return slidePreparationResult{}, fmt.Errorf("slide %d: %w", input.slideIndex+1, err)
	}
	var warnings []string
	if input.slideSpec.Tracker != "" && input.slideSpec.Eyebrow == "" {
		if err := ctx.placeTitleTracker(slide, input.slideSpec.Tracker, input.slideSpec.LayoutID); err != nil {
			warnings = append(warnings, err.Error())
		}
	}
	if err := ctx.placeSticker(slide, input.slideSpec.Sticker, input.slideSpec.LayoutID); errors.Is(err, errStickerNoFit) {
		ctx.emitFitFinding(patterns.StickerDropped(slidepath.Slide(input.slideIndex), input.slideIndex+1, input.slideSpec.Sticker))
	} else if err != nil {
		return slidePreparationResult{}, fmt.Errorf("slide %d: %w", input.slideIndex+1, err)
	}
	ctx.planNavigator(slide, input.slideSpec, input.slideNum)
	if id := ctx.fittingSectionLeadSlot(slide, input.slideSpec); id != "" {
		input.slideSpec.Content = append(slices.Clone(input.slideSpec.Content), ContentItem{PlaceholderID: id, Type: ContentText, Value: input.slideSpec.SectionLine})
		input.slideSpec.SectionLine = ""
		// Later passes read the slide's content from the context.
		ctx.slideContentMap[input.slideNum] = input.slideSpec
	}
	ctx.placeLead(slide, input.slideSpec, input.slideNum)
	coverWarnings := ctx.reserveSectionLine(slide, input.slideSpec, input.slideNum, input.slideIndex)
	ctx.clearCoverTitleOfArtwork(slide, input.slideSpec.LayoutID)
	if len(input.slideSpec.Content) > 0 || input.slideSpec.Eyebrow != "" {
		warnings = ctx.populateTextInSlide(slide, input.slideSpec.Content, input.slideSpec.LayoutID, input.slideIndex, input.slideSpec.Eyebrow)
	}
	warnings = append(warnings, coverWarnings...)
	ctx.clearCoverSubtitleOfArtwork(slide, input.slideSpec.LayoutID)
	ctx.stepCoverSubtitle(slide, input.slideSpec, layoutData)
	warnings = append(warnings, ctx.planCover(slide, input.slideSpec, input.slideNum, input.slideIndex)...)
	// Contrast findings must describe visible output, not template prompts that
	// the final cleanup removes. Preserve mapped shapes and native utility text.
	for _, f := range unfilledSlotFindings(clearSlideUnmappedPlaceholders(slide, input.slideSpec.Content), input.slideSpec.OptionalPictureSlots, input.slideIndex, ctx.slideWidth*ctx.slideHeight) {
		ctx.emitFitFinding(f)
	}

	// Enforce WCAG AA text contrast against the layout background.
	// Some templates (e.g. section dividers) use accent scheme colors for
	// body text that have poor contrast on the layout's background fill.
	// Skip when the slide opts out via contrast_check: false.
	if input.slideSpec.ContrastCheck == nil || *input.slideSpec.ContrastCheck {
		imageExclusions, imageJudged := ctx.nativeImageContrastExclusions(slide, input.slideSpec, input.slideIndex, layoutTheme.colors)
		ctx.inkTextOnHeroPhoto(slide, input.slideSpec, input.slideIndex, imageExclusions)
		ctx.judgeTextOverLayoutArt(slide, input.slideSpec.LayoutID, input.slideIndex+ctx.calculateStartingSlideNum(), imageExclusions, imageJudged)
		// A slide that sets its own background — a dark statement fill, or a
		// scrim over a photo — decides what its text sits on; the layout's fill
		// is underneath it and not what the audience sees
		// (go-slide-creator-uy5s).
		bgHex := EffectiveSlideBackgroundHex(input.slideSpec.Background, layoutTheme.colors)
		masterData := ctx.masterXMLForLayout(input.slideSpec.LayoutID)
		// Provenance decides how the contrast pass repairs text: a background the
		// author introduced is not the one the template's text colour was chosen
		// against, so there is no hue to preserve and the fix snaps to the
		// palette rather than lerping to the WCAG floor (go-slide-creator-s7wmh).
		authorBackground := bgHex != ""
		if bgHex == "" {
			bgHex = inheritedTemplateBackgroundHex(layoutData, masterData, layoutTheme.colors, ctx.slideWidth, ctx.slideHeight)
		}
		// The layout's color map override applies to the slide's own scheme
		// colors too, not just its background (go-slide-creator-hln7).
		override := template.EffectiveColorMap(layoutData, masterData)
		textStyles := ctx.inheritedTextStylesForLayout(input.slideSpec.LayoutID, layoutData)
		var grounded map[int]bool
		if input.slideSpec.Background == nil {
			grounded = ctx.judgeTextOnGround(slide, input.slideSpec, input.slideIndex+ctx.calculateStartingSlideNum(), bgHex, textStyles, imageExclusions, imageJudged)
		}
		swaps := enforceTextContrastInSlideExcept(slide, bgHex, layoutTheme.colors, input.slideIndex, override, authorBackground, imageExclusions, textStyles)
		ctx.contrastSwaps = append(ctx.contrastSwaps, swaps...)

		// Text that names no color at all was invisible to the pass above:
		// there was nothing to rewrite, so five white bullets on a white
		// section divider drew no fix and no finding. Resolve what the
		// placeholder INHERITS and fix that too (go-slide-creator-ucmgr).
		ctx.contrastSwaps = append(ctx.contrastSwaps, enforceInheritedTextContrastExcept(
			slide, textStyles, contrastEnv{bgHex: bgHex, theme: layoutTheme.colors, override: override},
			input.slideIndex, imageExclusions,
		)...)
		ctx.contrastSwaps = append(ctx.contrastSwaps, enforceTextContrastOverPictures(
			slide, imageJudged, ctx.pictureInk[input.slideIndex+ctx.calculateStartingSlideNum()], layoutTheme.colors, input.slideIndex, override, textStyles, grounded,
		)...)
	}

	slideEntry := fmt.Sprintf(`<p:sldId id="%d" r:id="%s"/>`, uint32(256+input.slideNum), input.relID)

	return slidePreparationResult{
		slide:      slide,
		slideEntry: slideEntry,
		warnings:   warnings,
	}, nil
}

// readLayoutFile reads a layout file, checking synthetic files first then the template ZIP.
func (ctx *singlePassContext) readLayoutFile(layoutID string) ([]byte, error) {
	layoutPath := LayoutPath(layoutID)
	if data, ok := ctx.syntheticFiles[layoutPath]; ok {
		return data, nil
	}
	layoutData, err := utils.ReadFileFromZipIndex(ctx.templateIndex, layoutPath)
	if err != nil {
		if layout.IsCanonicalName(layoutID) && ctx.profile != nil {
			canonical := layout.ResolveAllCanonicalLayouts(ctx.profile.Layouts)
			available := make([]string, 0, len(canonical))
			for name := range canonical {
				available = append(available, name)
			}
			return nil, fmt.Errorf("%s", CanonicalLayoutNotFoundError(layoutID, available))
		}
		available := ctx.availableLayoutIDs()
		return nil, fmt.Errorf("%s", LayoutNotFoundError(layoutID, available))
	}
	return layoutData, nil
}

// availableLayoutIDs returns a list of layout IDs available in the template ZIP and synthetic files.
func (ctx *singlePassContext) availableLayoutIDs() []string {
	seen := make(map[string]bool)
	var ids []string

	// Collect from template ZIP
	if ctx.templateReader != nil {
		for _, f := range ctx.templateReader.File {
			if strings.HasPrefix(f.Name, PathSlideLayouts) &&
				strings.HasSuffix(f.Name, ".xml") &&
				!strings.Contains(f.Name, "_rels/") {
				// Extract layout ID from path like "ppt/slideLayouts/slideLayout1.xml"
				name := f.Name[len(PathSlideLayouts):]
				name = strings.TrimSuffix(name, ".xml")
				if name != "" && !seen[name] {
					seen[name] = true
					ids = append(ids, name)
				}
			}
		}
	}

	// Collect from synthetic files
	for path := range ctx.syntheticFiles {
		if strings.HasPrefix(path, PathSlideLayouts) &&
			strings.HasSuffix(path, ".xml") &&
			!strings.Contains(path, "_rels/") {
			name := path[len(PathSlideLayouts):]
			name = strings.TrimSuffix(name, ".xml")
			if name != "" && !seen[name] {
				seen[name] = true
				ids = append(ids, name)
			}
		}
	}

	return ids
}

// readFileWithSyntheticFallback reads a file from synthetic files first, then the template ZIP.
func (ctx *singlePassContext) readFileWithSyntheticFallback(path string) ([]byte, error) {
	if data, ok := ctx.syntheticFiles[path]; ok {
		return data, nil
	}
	return utils.ReadFileFromZipIndex(ctx.templateIndex, path)
}

// createAndParseSlide creates a slide from layout data and returns the XML structure.
func (ctx *singlePassContext) createAndParseSlide(layoutData []byte, slideNum int, masterPositions map[string]*transformXML, layoutID string) (*slideXML, error) {
	slide, err := createSlideFromLayout(layoutData, slideNum, masterPositions)
	if err != nil {
		return nil, fmt.Errorf("failed to create slide from layout: %w", err)
	}

	// Adjust shapes that overlap with the detected logo zone.
	// Only apply the shift for layouts that actually contain a logo image.
	if ctx.logoZones != nil {
		if zone := ctx.logoZones[layoutID]; zone != nil {
			ctx.adjustShapesForLogoZone(slide, zone)
		}
	}

	return slide, nil
}

// adjustShapesForLogoZone shifts title and content placeholders to the right
// when their left edge falls inside the given logo zone. The width is reduced
// by the same amount so the right edge stays in the same position.
// Only shapes whose Y position overlaps vertically with the logo are affected;
// shapes well below the logo (e.g., footer) are left untouched.
func (ctx *singlePassContext) adjustShapesForLogoZone(slide *slideXML, zone *LogoZone) {
	if zone == nil {
		return
	}

	for i := range slide.CommonSlideData.ShapeTree.Shapes {
		shape := &slide.CommonSlideData.ShapeTree.Shapes[i]
		xfrm := shape.ShapeProperties.Transform
		if xfrm == nil {
			continue
		}

		// Only adjust shapes that vertically overlap with the logo zone.
		// A shape overlaps if its top edge is above the logo bottom.
		if xfrm.Offset.Y >= zone.Bottom {
			continue
		}

		// Only adjust shapes whose left edge is inside the logo zone
		if xfrm.Offset.X >= zone.Right {
			continue
		}

		// Only adjust title and content placeholders (not footers, slide numbers, etc.)
		ph := shape.NonVisualProperties.NvPr.Placeholder
		if ph == nil {
			continue
		}
		// After normalization, ctrTitle → title and implicit body (type="") → type="body".
		if ph.Type != "title" && ph.Type != "body" {
			continue
		}
		// A text box the designer placed on the layout (promoted to a
		// placeholder) is where the design wants it.
		if ph.Index != nil && *ph.Index >= types.StaticIndexBase {
			continue
		}

		// Calculate how much to shift right
		shift := zone.Right - xfrm.Offset.X

		slog.Debug("adjusting shape for logo zone",
			slog.String("shape_name", shape.NonVisualProperties.ConnectionNonVisual.Name),
			slog.String("ph_type", ph.Type),
			slog.Int64("original_x", xfrm.Offset.X),
			slog.Int64("shift", shift),
			slog.Int64("new_x", xfrm.Offset.X+shift),
		)

		xfrm.Offset.X += shift
		if xfrm.Extent.CX > shift {
			xfrm.Extent.CX -= shift
		}
	}
}

// updatePresentationSlideList updates presentation.xml with the new slide entries.
func (ctx *singlePassContext) updatePresentationSlideList(presentationData []byte, newSlideEntries []string) {
	var updatedPresentation string
	if ctx.excludeTemplateSlides {
		updatedPresentation = replaceSlideListInPresentationXML(string(presentationData), newSlideEntries)
		// Sections and custom shows name the removed template slides.
		updatedPresentation = stripTemplateSlideReferences(updatedPresentation)
	} else {
		updatedPresentation = insertSlideEntriesIntoPresentationXML(string(presentationData), newSlideEntries)
	}
	ctx.modifiedFiles[PathPresentationXML] = []byte(updatedPresentation)
}

// getMasterPositionsForLayout retrieves placeholder positions from the slide master
// associated with the given layout. Results are cached to avoid re-parsing.
//
// This function delegates to template.ParseSlideMasterPositions for the actual parsing,
// then converts template.MasterTransform to transformXML for use by resolveEmptyTransforms.
func (ctx *singlePassContext) getMasterPositionsForLayout(layoutID string, cache map[string]map[string]*transformXML) map[string]*transformXML {
	masterPath := ctx.masterPathForLayout(layoutID)
	if masterPath == "" {
		slog.Debug("master position resolution failed: no slideMaster relationship",
			slog.String("layout_id", layoutID),
			slog.String("rels_path", LayoutRelsPath(layoutID)),
		)
		return nil
	}

	// Check cache
	if positions, ok := cache[masterPath]; ok {
		slog.Debug("master positions resolved from cache",
			slog.String("layout_id", layoutID),
			slog.String("master_path", masterPath),
			slog.Int("position_count", len(positions)),
		)
		return positions
	}

	// Load and parse the master using the template package
	masterData, err := utils.ReadFileFromZipIndex(ctx.templateIndex, masterPath)
	if err != nil {
		slog.Debug("master position resolution failed: master file not found",
			slog.String("layout_id", layoutID),
			slog.String("master_path", masterPath),
			slog.String("error", err.Error()),
		)
		return nil
	}

	// Delegate to template package for parsing
	masterTransforms, err := template.ParseSlideMasterPositions(masterData)
	if err != nil {
		slog.Debug("master position resolution failed: master XML parse error",
			slog.String("layout_id", layoutID),
			slog.String("master_path", masterPath),
			slog.String("error", err.Error()),
		)
		return nil
	}

	// Convert template.MasterTransform to transformXML for use by resolveEmptyTransforms
	positions := convertMasterTransformsToXML(masterTransforms)

	// Cache for future layouts using the same master
	cache[masterPath] = positions
	slog.Debug("master positions resolved successfully",
		slog.String("layout_id", layoutID),
		slog.String("master_path", masterPath),
		slog.Int("position_count", len(positions)),
	)
	return positions
}

// convertMasterTransformsToXML converts template.MasterTransform map to transformXML map.
// This bridges the template package's flat struct to the generator's nested struct.
func convertMasterTransformsToXML(masterTransforms map[string]*template.MasterTransform) map[string]*transformXML {
	positions := make(map[string]*transformXML, len(masterTransforms))
	for key, mt := range masterTransforms {
		positions[key] = &transformXML{
			Offset: offsetXML{X: mt.OffsetX, Y: mt.OffsetY},
			Extent: extentXML{CX: mt.ExtentCX, CY: mt.ExtentCY},
			Rot:    mt.Rot,
			FlipH:  mt.FlipH,
			FlipV:  mt.FlipV,
		}
	}
	return positions
}

// findMaxPresentationRelID finds the maximum relationship ID in the presentation's relationship file.
func (ctx *singlePassContext) findMaxPresentationRelID() int {
	relsFileName := PathPresentationRels
	maxID := 0

	relsData, err := utils.ReadFileFromZipIndex(ctx.templateIndex, relsFileName)
	if err != nil {
		return maxID
	}

	var rels pptx.RelationshipsXML
	if err := xml.Unmarshal(relsData, &rels); err != nil {
		return maxID
	}

	for _, rel := range rels.Relationships {
		var num int
		if _, err := fmt.Sscanf(rel.ID, "rId%d", &num); err == nil {
			if num > maxID {
				maxID = num
			}
		}
	}

	return maxID
}

// populateTextInSlide populates text and bullet content in a slide.
// Image/chart content is skipped here and handled in prepareImages.
// layoutID is used to look up the slide master's bullet level configuration.
func (ctx *singlePassContext) populateTextInSlide(slide *slideXML, content []ContentItem, layoutID string, slideIndex int, eyebrow string) []string {
	var warnings []string
	// Reserve the eyebrow's own band before title population so measured
	// autofit sees the title's final, shorter geometry.
	if eyebrow != "" {
		if err := ctx.placeTitleEyebrow(slide, eyebrow, layoutID); err != nil {
			warnings = append(warnings, err.Error())
		}
	}
	resolver := newPlaceholderResolver(slide.CommonSlideData.ShapeTree.Shapes, layoutID)
	warnings = append(warnings, resolver.warnings...)

	// Get the first bullet level from the slide master for this layout
	masterBulletLevel := ctx.getFirstBulletLevelForLayout(layoutID)

	// A shape holds one text block: a second block resolving to a shape that
	// already received text would overwrite it, silently dropping the first
	// (go-slide-creator-rioxd). Keep the first and report the loser.
	claimedTextShapes := make(map[int]int) // shapeIdx -> content index

	content = ctx.fitTitleSlideSubtitle(slide.CommonSlideData.ShapeTree.Shapes, content, layoutID, slideIndex)
	content = markColumnHeaders(slide.CommonSlideData.ShapeTree.Shapes, content)
	content = ctx.routeNarrowContent(slide.CommonSlideData.ShapeTree.Shapes, content, layoutID, slideIndex)
	for j, item := range content {
		// Skip visual content types - they are handled in prepareImages
		if item.Type == ContentImage || item.Type == ContentDiagram || item.Type == ContentTable {
			continue
		}

		shapeIdx, tier, found := resolver.ResolveWithFallback(item.PlaceholderID)
		if item.PlaceholderID == "subtitle" && ctx.sectionWithoutSubtitle(layoutID, slide) {
			// Section body placeholders often hold decorative numbers. Bypassing
			// validate_input must not allow semantic fallback to overwrite one.
			found = false
		}
		if !found {
			warnings = append(warnings, ctx.reportPlaceholderNotFound(item, resolver, layoutID, slideIndex, j))
			continue
		}

		// Log non-exact resolutions for observability.
		if tier != TierExact {
			ctx.reportFallbackResolution(slide, item, resolver, shapeIdx, tier, layoutID, slideIndex, j)
		}

		if firstIdx, claimed := claimedTextShapes[shapeIdx]; claimed && contentItemHasText(item) {
			locator := fmt.Sprintf("content block %d (%s)", j+1, item.Type)
			f := patterns.ContentDroppedPlaceholderOccupied(slidepath.ContentIndex(slideIndex, j), locator,
				item.PlaceholderID, layoutID, firstIdx, "text block")
			ctx.emitFitFinding(f)
			warnings = append(warnings, fmt.Sprintf("slide %d: %s dropped — %s", slideIndex+1, locator, f.Fix.Params["reason"]))
			continue
		}
		if contentItemHasText(item) {
			claimedTextShapes[shapeIdx] = j
		}

		shape := &slide.CommonSlideData.ShapeTree.Shapes[shapeIdx]
		if ctx.dropTextForChromePlaceholder(shape, item, layoutID, slideIndex, j) {
			continue
		}
		ctx.reportLayoutTextDuplicate(item, layoutID, slideIndex, j)
		findingPath := slidepath.ContentIndex(slideIndex, j)
		autofitOpts := []autofitOption{withFindingsCollector(&ctx.fitFindings, findingPath)}
		if isTitleShape(shape) {
			autofitOpts = append(autofitOpts, ctx.titleAutofitOptions(layoutID)...)
			autofitOpts = append(autofitOpts, withReadabilityPolicy(ctx.viewingMode, tokens.TextRoleTitle))
			autofitOpts = append(autofitOpts, ctx.contentTitleWrapOptions(slide, shape, item, layoutID, slideIndex)...)
		} else {
			autofitOpts = append(autofitOpts, ctx.bodyAutofitOptions(layoutID, shape)...)
			autofitOpts = append(autofitOpts, withReadabilityPolicy(ctx.viewingMode, tokens.TextRoleBody), withBodyTypeScale(ctx.typeScale), withFrameScale(ctx.slideFrameScale()))
		}
		if item.Link != nil {
			item.linkMarker = contentLinkMarker(j)
		}
		if warning, dropped := ctx.dropTextForNarrowBox(shape, item, layoutID, slideIndex, j); dropped {
			warnings = append(warnings, warning)
			continue
		}
		ctx.moveDividerTitleOutOfRail(shape, item, layoutID)
		shape.masterBullets = ctx.masterBulletsForLayout(layoutID)
		if err := populateShapeText(shape, item, masterBulletLevel, ctx.themeForLayout(layoutID).bodyFont, autofitOpts...); err != nil {
			warnings = append(warnings, err.Error())
		} else {
			sizeFoldedSubtitle(shape, item.subtitleFrom, ctx.slideFrameScale())
			if anchorsTitleTop(shape, item) {
				ctx.anchorContentTitleTop(shape, layoutID)
			}
		}

	}
	equalizeSiblingBodySizes(slide, content, layoutID)
	alignSiblingBodyColumns(slide, content, layoutID)

	return warnings
}

// anchorsTitleTop reports a plain content title without an authored anchor.
func anchorsTitleTop(shape *shapeXML, item ContentItem) bool {
	ph := shape.NonVisualProperties.NvPr.Placeholder
	return item.Type == ContentText && item.VerticalAlign == "" && ph != nil && ph.Type == "title"
}

// moveDividerTitleOutOfRail gives a divider title whose rail box would break a
// word the box RailDividerTitleBox finds for it.
func (ctx *singlePassContext) moveDividerTitleOutOfRail(shape *shapeXML, item ContentItem, layoutID string) {
	if item.Type != ContentSectionTitle || !isTitleShape(shape) {
		return
	}
	text, ok := item.Value.(string)
	t := shape.ShapeProperties.Transform
	if !ok || t == nil || ctx.profile == nil {
		return
	}
	layout := ctx.profile.Layout(layoutID)
	if layout == nil {
		return
	}
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		if ph.Type != types.PlaceholderTitle {
			continue
		}
		if box, moved := RailDividerTitleBox(layout, ph, text); moved {
			t.Offset.X, t.Extent.CX = box.X, box.Width
		}
		return
	}
}

// reportPlaceholderNotFound logs and reports a content block whose placeholder
// the layout lacks, and returns the warning for it.
func (ctx *singlePassContext) reportPlaceholderNotFound(item ContentItem, resolver *placeholderResolver, layoutID string, slideIndex, j int) string {
	available := resolver.Keys()
	slog.Warn("placeholder not found in layout",
		slog.String("placeholder_id", item.PlaceholderID),
		slog.String("layout_id", layoutID),
		slog.Any("available", available),
	)
	ctx.emitPlaceholderNotFound(item.PlaceholderID, layoutID, available, slideIndex, j)
	// Non-empty text that lands nowhere is dropped content, not just a
	// resolution warning: without a CONTENT_DROPPED finding the caller
	// reports success on a slide missing the author's copy
	// (go-slide-creator-lhq6).
	if contentItemHasText(item) {
		ctx.emitFitFinding(patterns.ContentDroppedNoPlaceholder(
			slidepath.ContentIndex(slideIndex, j),
			fmt.Sprintf("content block %d (%s)", j+1, item.Type),
			item.PlaceholderID, layoutID, available))
	}
	return PlaceholderNotFoundError(item.PlaceholderID, layoutID, available)
}

// reportFallbackResolution logs a placeholder that resolved by a fallback tier
// and, when a subtitle is remapped to a body placeholder, emits the info finding.
func (ctx *singlePassContext) reportFallbackResolution(slide *slideXML, item ContentItem, resolver *placeholderResolver, shapeIdx int, tier ResolutionTier, layoutID string, slideIndex, j int) {
	resolvedName := slide.CommonSlideData.ShapeTree.Shapes[shapeIdx].NonVisualProperties.ConnectionNonVisual.Name
	logFallbackResolution(item.PlaceholderID, resolvedName, tier, layoutID)

	// Emit info-level fit finding when subtitle is remapped to a body placeholder.
	if item.PlaceholderID == "subtitle" && tier == TierSemantic {
		ctx.emitFitFinding(patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    slidepath.ContentField(slideIndex, j, "placeholder_id"),
				Code:    patterns.ErrCodePlaceholderRemapped,
				Message: fmt.Sprintf("slide %d: placeholder \"subtitle\" remapped to \"%s\" (layout %q has no subTitle placeholder)", slideIndex+1, resolvedName, layoutID),
				Fix: &patterns.FixSuggestion{
					Kind:   "remap_placeholder",
					Params: map[string]any{"from": "subtitle", "to": resolvedName, "available_placeholders": resolver.Keys()},
				},
			},
			Action: "info",
		})
	}
}

// subtitleAndTitleIndices finds the subtitle item and the title item that
// would take it as a second line; -1 for either one that is absent.
func subtitleAndTitleIndices(content []ContentItem) (subIdx, titleIdx int) {
	subIdx, titleIdx = -1, -1
	for j, item := range content {
		switch {
		case item.PlaceholderID == "subtitle" && contentItemHasText(item):
			subIdx = j
		case isTitlePlaceholder(item.PlaceholderID) && (item.Type == ContentText || item.Type == ContentTitleSlideTitle):
			titleIdx = j
		}
	}
	if titleIdx < 0 && subIdx >= 0 && content[subIdx].Type == ContentTitleSlideTitle {
		// A title already mapped onto a body slot (a layout with no title placeholder).
		for j, item := range content {
			if j != subIdx && (item.Type == ContentText || item.Type == ContentTitleSlideTitle) && contentItemHasText(item) {
				titleIdx = j
				break
			}
		}
	}
	return subIdx, titleIdx
}

// foldSubtitleIntoTitle keeps a subtitle on a layout with no subtitle slot
// (a title-only cover) as a second line of the title instead of dropping it,
// and says so with an info finding (go-slide-creator-uwqwp).
func (ctx *singlePassContext) foldSubtitleIntoTitle(resolver *placeholderResolver, slide *slideXML, content []ContentItem, layoutID string, slideIndex int) []ContentItem {
	subIdx, titleIdx := subtitleAndTitleIndices(content)
	if subIdx < 0 || titleIdx < 0 {
		return content
	}
	// A divider's own subtitle is deliberately not drawn; a title-slide
	// subtitle on a layout that is classed a divider still folds.
	if content[subIdx].Type != ContentTitleSlideTitle && ctx.sectionWithoutSubtitle(layoutID, slide) {
		return content
	}
	if subShape, _, found := resolver.ResolveWithFallback("subtitle"); found {
		// The subtitle has a slot of its own unless it resolved onto the title's.
		if titleShape, _, titleFound := resolver.ResolveWithFallback(content[titleIdx].PlaceholderID); !titleFound || titleShape != subShape {
			return content
		}
	}
	sub, ok1 := content[subIdx].Value.(string)
	title, ok2 := content[titleIdx].Value.(string)
	if !ok1 || !ok2 {
		return content
	}
	out := make([]ContentItem, 0, len(content)-1)
	for j, item := range content {
		switch j {
		case subIdx:
			continue
		case titleIdx:
			item.Value = title + "\n" + sub
			item.subtitleFrom = strings.Count(title, "\n") + 2
		}
		out = append(out, item)
	}
	ctx.emitFitFinding(patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path:    slidepath.ContentField(slideIndex, subIdx, "placeholder_id"),
			Code:    patterns.ErrCodePlaceholderRemapped,
			Message: fmt.Sprintf("slide %d: layout %q has no subtitle slot; the subtitle was added as a second line of the title", slideIndex+1, layoutID),
			Fix: &patterns.FixSuggestion{
				Kind:   "remap_placeholder",
				Params: map[string]any{"from": "subtitle", "to": "title"},
			},
		},
		Action: "info",
	})
	return out
}

func (ctx *singlePassContext) sectionWithoutSubtitle(layoutID string, slide *slideXML) bool {
	layout := ctx.profile.Layout(layoutID)
	isSection := template.EffectiveCanonicalType(layout) == types.CanonicalLayoutSectionDivider || strings.EqualFold(layoutID, "section")
	for i := range slide.CommonSlideData.ShapeTree.Shapes {
		shape := &slide.CommonSlideData.ShapeTree.Shapes[i]
		// A direct generator call may have no profile; the decorative number
		// shape still identifies the unsafe body fallback.
		if strings.EqualFold(shape.NonVisualProperties.ConnectionNonVisual.Name, "Section Number") {
			isSection = true
		}
		if classifyShapeRole(shape) == RoleSubtitle {
			return false
		}
	}
	return isSection
}

// eyebrowFontSize keeps the eyebrow subordinate to the title-slide subtitle
// while never letting it fall below the 12pt readable floor. Title layouts
// without a dedicated subtitle use the floor rather than an unrelated body.
func eyebrowFontSize(slide *slideXML) int {
	if slide == nil {
		return 1200
	}
	for i := range slide.CommonSlideData.ShapeTree.Shapes {
		shape := &slide.CommonSlideData.ShapeTree.Shapes[i]
		ph := shape.NonVisualProperties.NvPr.Placeholder
		if ph == nil || ph.Type != "subTitle" {
			continue
		}
		size := extractFontSizeFromShape(shape) * 7 / 10
		if size > 1800 {
			return 1800
		}
		if size > 1200 {
			return size
		}
		break
	}
	return 1200
}

// alignSiblingBodyColumns keeps two populated, side-by-side body placeholders
// on the same top baseline when one column is taller or contains a visual.
// Balanced sparse text columns may retain their intentional centering.
func alignSiblingBodyColumns(slide *slideXML, content []ContentItem, layoutID string) {
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	indices := buildPlaceholderMap(shapes)
	leftIdx, hasLeft := indices["body"]
	rightIdx, hasRight := indices["body_2"]
	if !hasLeft || !hasRight || !sideBySideBodies(&shapes[leftIdx], &shapes[rightIdx]) {
		return
	}

	populated, visual := populatedSiblingBodyColumns(shapes, content, layoutID, leftIdx, rightIdx)
	if !populated[0] || !populated[1] {
		return
	}

	left, right := &shapes[leftIdx], &shapes[rightIdx]
	leftParas, rightParas := bodyParagraphCount(left), bodyParagraphCount(right)
	leftChars, rightChars := bodyTextLength(left), bodyTextLength(right)
	balancedText := leftChars <= rightChars+rightChars/2 && rightChars <= leftChars+leftChars/2
	if !visual[0] && !visual[1] && leftParas == rightParas && balancedText &&
		bodyAnchor(left) == "ctr" && bodyAnchor(right) == "ctr" {
		return
	}
	for column, idx := range []int{leftIdx, rightIdx} {
		if visual[column] {
			continue
		}
		if shape := &shapes[idx]; shape.TextBody != nil && shape.TextBody.BodyProperties != nil && bodyAnchor(shape) == "ctr" {
			shape.TextBody.BodyProperties.Anchor = "t"
		}
	}
}

// hasPopulatedSiblingBody identifies visuals that should share their top
// baseline with adjacent content. A lone table keeps its balanced centring.
func (ctx *singlePassContext) hasPopulatedSiblingBody(slideNum, shapeIdx int) bool {
	slide := ctx.templateSlideData[slideNum]
	spec, ok := ctx.slideContentMap[slideNum]
	if slide == nil || !ok {
		return false
	}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	indices := buildPlaceholderMap(shapes)
	leftIdx, hasLeft := indices["body"]
	rightIdx, hasRight := indices["body_2"]
	if !hasLeft || !hasRight || (shapeIdx != leftIdx && shapeIdx != rightIdx) ||
		!sideBySideBodies(&shapes[leftIdx], &shapes[rightIdx]) {
		return false
	}
	populated, _ := populatedSiblingBodyColumns(shapes, spec.Content, spec.LayoutID, leftIdx, rightIdx)
	return populated[0] && populated[1]
}

func populatedSiblingBodyColumns(shapes []shapeXML, content []ContentItem, layoutID string, leftIdx, rightIdx int) ([2]bool, [2]bool) {
	resolver := newPlaceholderResolver(shapes, layoutID)
	var populated, visual [2]bool
	for _, item := range content {
		idx, _, found := resolver.ResolveWithFallback(item.PlaceholderID)
		if !found {
			continue
		}
		isVisual := item.Type == ContentImage || item.Type == ContentDiagram || item.Type == ContentTable
		if idx == leftIdx {
			populated[0], visual[0] = true, visual[0] || isVisual
		} else if idx == rightIdx {
			populated[1], visual[1] = true, visual[1] || isVisual
		}
	}
	return populated, visual
}

func sideBySideBodies(left, right *shapeXML) bool {
	a, b := left.ShapeProperties.Transform, right.ShapeProperties.Transform
	if a == nil || b == nil || a.Extent.CX <= 0 || b.Extent.CX <= 0 || a.Extent.CY <= 0 || b.Extent.CY <= 0 {
		return false
	}
	if a.Offset.X+a.Extent.CX > b.Offset.X && b.Offset.X+b.Extent.CX > a.Offset.X {
		return false
	}
	top := max(a.Offset.Y, b.Offset.Y)
	bottom := min(a.Offset.Y+a.Extent.CY, b.Offset.Y+b.Extent.CY)
	return bottom-top >= min(a.Extent.CY, b.Extent.CY)/2
}

func bodyParagraphCount(shape *shapeXML) int {
	if shape.TextBody == nil {
		return 0
	}
	return len(shape.TextBody.Paragraphs)
}

func bodyTextLength(shape *shapeXML) int {
	if shape.TextBody == nil {
		return 0
	}
	chars := 0
	for _, paragraph := range shape.TextBody.Paragraphs {
		for _, run := range paragraph.Runs {
			chars += utf8.RuneCountInString(run.Text)
		}
	}
	return chars
}

func bodyAnchor(shape *shapeXML) string {
	if shape.TextBody == nil || shape.TextBody.BodyProperties == nil {
		return ""
	}
	return shape.TextBody.BodyProperties.Anchor
}

// clearUnmappedPlaceholders removes template sample text from placeholder shapes
// that were not targeted by any content item. This prevents layout placeholder text
// (e.g., "Click to add text") from leaking into the final output.
//
// Content placeholders (body, subtitle, obj, implicit) are always cleared if unmapped.
// Placeholders with hasCustomPrompt="1" are also cleared regardless of type, since
// their custom prompt text (e.g., "0" for section numbers) would otherwise render
// as literal content in the output.
// Non-placeholder shapes (decorative elements, logos) are never touched.
func (ctx *singlePassContext) clearUnmappedPlaceholders() {
	for slideNum, slide := range ctx.templateSlideData {
		clearSlideUnmappedPlaceholders(slide, ctx.slideContentMap[slideNum].Content)
	}
}

// unfilledSlot names a non-text placeholder no content item fills, with the
// slide area its frame covers and the number of slots of its kind the layout has.
type unfilledSlot struct {
	kind, name string
	area       int64
	total      int
}

// unfilledSlotFindings groups the empty slots by kind into one finding each
// (go-slide-creator-g5v2f); an optional picture slot is dropped silently.
func unfilledSlotFindings(slots []unfilledSlot, optionalPics bool, slideIndex int, slideArea int64) []patterns.FitFinding {
	var order []string
	byKind := map[string]*patterns.UnfilledSlots{}
	areas := map[string]int64{}
	for _, s := range slots {
		if s.kind == "pic" && optionalPics {
			continue
		}
		u := byKind[s.kind]
		if u == nil {
			u = &patterns.UnfilledSlots{Kind: s.kind, Total: s.total}
			byKind[s.kind] = u
			order = append(order, s.kind)
		}
		u.Names = append(u.Names, s.name)
		areas[s.kind] += s.area
	}
	var out []patterns.FitFinding
	for _, k := range order {
		u := byKind[k]
		if slideArea > 0 {
			u.AreaPct = 100 * float64(areas[k]) / float64(slideArea)
		}
		out = append(out, patterns.PlaceholderUnfilledSlots(slidepath.Slide(slideIndex), slideIndex+1, *u))
	}
	return out
}

// slotPlaceholderTypes are the non-text placeholder types that are dropped when
// no content fills them (go-slide-creator-rlzgv).
var slotPlaceholderTypes = map[string]bool{
	"pic": true, "chart": true, "tbl": true, "media": true, "clipArt": true, "dgm": true,
}

// clearSlideUnmappedPlaceholders empties every unmapped text placeholder and
// returns the unfilled non-text slots, whose prompt text is cleared so the
// final empty-placeholder pass drops them.
func clearSlideUnmappedPlaceholders(slide *slideXML, content []ContentItem) []unfilledSlot {
	// Build resolver to translate idx:N placeholder IDs to canonical shape names.
	resolver := newPlaceholderResolver(slide.CommonSlideData.ShapeTree.Shapes)

	// Build set of canonical shape names that were targeted by content items.
	// Uses ResolveWithFallback so that content using legacy names (e.g.,
	// "Content Placeholder 2") or idx:N syntax correctly marks the resolved
	// shape as populated, even when matched via semantic/fuzzy/positional tier.
	var unfilled []unfilledSlot
	slotsOfKind := map[string]int{}
	populated := make(map[string]bool)
	for _, item := range content {
		if shapeIdx, _, ok := resolver.ResolveWithFallback(item.PlaceholderID); ok {
			shapeName := slide.CommonSlideData.ShapeTree.Shapes[shapeIdx].NonVisualProperties.ConnectionNonVisual.Name
			populated[shapeName] = true
		}
	}

	shapes := slide.CommonSlideData.ShapeTree.Shapes
	for i := range shapes {
		shape := &shapes[i]
		ph := shape.NonVisualProperties.NvPr.Placeholder
		if ph == nil {
			continue // Not a placeholder — decorative shape, skip
		}

		// A layout's own text box the engine turned into a placeholder keeps
		// the words the layout drew in it on a slide that does not fill it.
		if ph.Index != nil && *ph.Index >= types.StaticIndexBase {
			continue
		}
		// Determine if this placeholder should be cleared when unmapped.
		shouldClear := false
		switch ph.Type {
		case "body", "subTitle", "obj", "":
			// Content placeholders are always cleared if unmapped
			shouldClear = true
		case "title", "ctrTitle":
			// Title placeholders are always cleared if unmapped.
			// Without this, empty title shapes cause PowerPoint to render
			// the layout's prompt text (e.g., "Click to add title") which
			// leaks into the visible output.
			shouldClear = true
		case "pic", "chart", "tbl", "media", "clipArt", "dgm":
			// A picture / chart / table slot nothing fills is dropped like an
			// empty body: its layout prompt must not ship as a literal text run.
			shouldClear = true
		default:
			// dt, ftr, sldNum, etc. — preserve
		}

		if !shouldClear {
			continue
		}

		// After normalization, the canonical shape name is the single lookup key.
		shapeName := shape.NonVisualProperties.ConnectionNonVisual.Name
		if slotPlaceholderTypes[ph.Type] {
			slotsOfKind[ph.Type]++
		}
		if slotPlaceholderTypes[ph.Type] && !populated[shapeName] {
			var area int64
			if x := shape.ShapeProperties.Transform; x != nil {
				area = x.Extent.CX * x.Extent.CY
			}
			unfilled = append(unfilled, unfilledSlot{kind: ph.Type, name: shapeName, area: area})
		}
		if !populated[shapeName] && !shape.textPlanned && shape.TextBody != nil && len(shape.TextBody.Paragraphs) > 0 {
			// Clear text content by replacing with a single empty paragraph.
			// This preserves the shape XML structure (needed for layout inheritance)
			// while removing the template sample text and hasCustomPrompt content
			// (e.g., the "0" section number placeholder).
			shape.TextBody.Paragraphs = []paragraphXML{emptyParagraph()}

			// Strip hasCustomPrompt from the slide's placeholder element.
			// This attribute is layout-only (ECMA-376 §19.3.1.36) — when
			// present in a slide, it causes PowerPoint to display the
			// layout's custom prompt text (e.g., "0" in 350pt orange for
			// section numbers) even though the slide's text body is empty.
			if ph.HasCustomPrompt != "" {
				ph.HasCustomPrompt = ""
			}
		}
	}
	for i := range unfilled {
		unfilled[i].total = slotsOfKind[unfilled[i].kind]
	}
	return unfilled
}

// emitPlaceholderNotFound constructs and appends a structured ValidationError
// when a content item targets a placeholder_id that doesn't exist in the layout.
func (ctx *singlePassContext) emitPlaceholderNotFound(placeholderID, layoutID string, available []string, slideIndex, contentIndex int) {
	path := slidepath.ContentField(slideIndex, contentIndex, "placeholder_id")
	msg := fmt.Sprintf("slide %d: %s", slideIndex+1, PlaceholderNotFoundError(placeholderID, layoutID, available))

	fix := &patterns.FixSuggestion{
		Kind:   "use_one_of",
		Params: map[string]any{"available": FormatAvailableIDs(available)},
	}
	if match, _ := ClosestMatch(placeholderID, available, 3); match != "" && placeholderID != "subtitle" {
		fix.Params["did_you_mean"] = match
	}

	ctx.validationErrors = append(ctx.validationErrors, &patterns.ValidationError{
		Path:    path,
		Code:    patterns.ErrCodePlaceholderNotFound,
		Message: msg,
		Fix:     fix,
	})
}

// contentItemHasText reports whether a text-bearing content item actually
// carries non-empty author copy. An empty item that fails to resolve is a
// no-op, not dropped content, and must not raise CONTENT_DROPPED.
func contentItemHasText(item ContentItem) bool {
	switch v := item.Value.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(v) != ""
	case []string:
		for _, s := range v {
			if strings.TrimSpace(s) != "" {
				return true
			}
		}
		return false
	default:
		return true
	}
}
