package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/placeholderrole"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// convertPresentationSlides converts typed SlideInput definitions to generator specs.
// This is the primary conversion path that supports both typed fields (text_value,
// bullets_value, etc.) and legacy json.RawMessage Value field.
// When layouts is non-empty and a slide omits layout_id, auto-layout selection is used.
// slideConversion carries the template context of one convertPresentationSlides
// call. Refused gives the caller a say in what a refused slide does to the
// run: it is called with each slide the conversion refuses and the error it
// refused it with; returning true skips the slide and carries on, as partial
// mode does. Validation passes one that records every refusal, so the slides
// it reports as unrenderable are the ones this function — the one generation
// runs — refuses (go-slide-creator-9k5fh). nil keeps generation's behaviour:
// stop at the first refusal unless Partial.
type slideConversion struct {
	Layouts     []types.LayoutMetadata
	SlideWidth  int64
	SlideHeight int64
	Metadata    *types.TemplateMetadata
	RhythmGrid  *resolvedGrid
	// AccentStrategy rotates diagram accents per slide.
	AccentStrategy patterns.AccentStrategy
	DiagCtx        *GridDiagramContext
	Partial        bool
	Refused        func(slideIdx int, err error) bool
}

func convertPresentationSlides(slides []SlideInput, conv slideConversion) ([]generator.SlideSpec, []string, []patterns.FitFinding, error) {
	layouts, slideWidth, slideHeight, metadata := conv.Layouts, conv.SlideWidth, conv.SlideHeight, conv.Metadata
	rhythmGrid, accentStrategy, diagCtx, partial, refused := conv.RhythmGrid, conv.AccentStrategy, conv.DiagCtx, conv.Partial, conv.Refused
	specs := make([]generator.SlideSpec, 0, len(slides))
	seriesSlots := deckSeriesSlots(slides)
	if diagCtx != nil && seriesSlots != nil {
		withSlots := *diagCtx
		withSlots.SeriesSlots = seriesSlots
		diagCtx = &withSlots
	}
	var gridWarnings []string
	var gridFitFindings []patterns.FitFinding

	// Track layout usage for variety scoring during auto-selection
	var usedLayouts map[string]int
	if len(layouts) > 0 {
		usedLayouts = make(map[string]int)
	}

	// Compute the formatted section number for each section-divider slide.
	// The number is injected into the correct placeholder per-slide, after
	// layout resolution, so it lands in the decorative section_number frame when
	// the layout has one and falls back to the body/tagline slot otherwise
	// (see convertSinglePresentationSlide / injectSectionNumber).
	sectionNumbers, _ := deckSectionNumbers(slides, layouts)

	// Build per-slide section index for accent-strategy=section-keyed.
	// Section indices start at 0 and increment each time a "section" slide is seen.
	// Slides before the first section divider get index 0.
	sectionIndices := slideSectionIndices(slides, layouts)

	for i, slide := range slides {
		spec, slideWarnings, slideFindings, err := convertSinglePresentationSlide(
			slide, i, slides, specs, layouts, metadata,
			slideWidth, slideHeight, rhythmGrid, accentStrategy,
			sectionIndices, usedLayouts, diagCtx, sectionNumbers[i],
		)
		gridWarnings = append(gridWarnings, slideWarnings...)
		gridFitFindings = append(gridFitFindings, slideFindings...)
		if err != nil {
			if refused != nil && refused(i, err) {
				continue
			}
			if !partial {
				return nil, nil, nil, &slideRefusedError{slideIdx: i, err: err}
			}
			// Partial mode: skip the failing slide and record a warning plus a
			// machine-actionable CONTENT_DROPPED finding so the dropped slide is
			// a repairable signal, not just a human-readable string.
			gridWarnings = append(gridWarnings, fmt.Sprintf("slide %d: skipped (partial mode): %v", i+1, err))
			gridFitFindings = append(gridFitFindings, patterns.ContentDropped(
				slidepath.Slide(i),
				fmt.Sprintf("slide %d", i+1),
				fmt.Sprintf("skipped in partial mode: %v", err),
			))
			continue
		}
		applyDiagramAccentStrategy(&spec, accentStrategy)
		applyDeckSeriesSlots(&spec, seriesSlots)
		specs = append(specs, spec)
	}

	return specs, gridWarnings, gridFitFindings, nil
}

// convertSinglePresentationSlide converts a single slide input into a generator SlideSpec.
// Returns the spec, any warnings, any structured fit findings, and an error if the slide cannot be converted.
func convertSinglePresentationSlide( //nolint:gocognit,gocyclo // one pass per slide-conversion phase, kept in order
	slide SlideInput,
	i int,
	allSlides []SlideInput,
	existingSpecs []generator.SlideSpec,
	layouts []types.LayoutMetadata,
	metadata *types.TemplateMetadata,
	slideWidth, slideHeight int64,
	rhythmGrid *resolvedGrid,
	accentStrategy patterns.AccentStrategy,
	sectionIndices []int,
	usedLayouts map[string]int,
	diagCtx *GridDiagramContext,
	sectionNumber string,
) (generator.SlideSpec, []string, []patterns.FitFinding, error) {
	var warnings []string
	var slideFitFindings []patterns.FitFinding
	hasComposition := hasPatternContent(slide)
	explicitLayout := slide.LayoutID != ""
	// Resolve the same canonical role, image fallback, and derived-column
	// provenance used by validate, preview, and score.
	normalized := []SlideInput{slide}
	resolveCanonicalLayoutIDs(normalized, layouts)
	slide = normalized[0]

	// Visual compositions need a title-bearing canvas with the remainder of the
	// slide available for shapes. Bind that role before heuristic scoring so
	// variety and misleading layout names cannot select a section or closing
	// layout. Templates without a canonical blank-title layout fall back to the
	// regular compatibility-scored diagram path.
	autoComposeHost := false
	if hasComposition && slide.LayoutID == "" && len(layouts) > 0 {
		// The canvas validate predicts on is the virtual layout resolution
		// (gridgeom.ResolveVirtualLayout, which prefers a title-above host over
		// a side-rail title); bind that same layout so generation expands the
		// pattern in the frame validate expanded it in.
		if vl := gridgeom.ResolveVirtualLayout(layouts, slideWidth, slideHeight); vl != nil && vl.LayoutID != "" {
			slide.LayoutID = vl.LayoutID
			autoComposeHost = true
		} else if resolved, ok := layout.ResolveCanonicalLayoutID("blank-title", layouts); ok {
			slide.LayoutID = resolved
		}
	}

	// An explicit override remains authoritative when it is compatible. Reject
	// unsafe overrides using the same structural gate as auto-selection; shape
	// grids also accept the canonical blank-title canvas, which deliberately has
	// no body placeholder because its free area is derived from title/footer
	// geometry.
	if hasComposition && explicitLayout && len(layouts) > 0 {
		if selected := findLayoutMetadataByID(layouts, slide.LayoutID); selected != nil &&
			!isCompositionLayoutCompatible(*selected) && !gridgeom.HostsCompositionCanvas(selected, slideWidth, slideHeight) {
			return generator.SlideSpec{}, nil, nil, cliSlideErrorAt(slidepath.SlideField(i, "layout_id"), "slide %d: layout %q is incompatible with pattern/compose/shape_grid content", i+1, slide.LayoutID)
		}
	}

	if slide.LayoutID == "" {
		if len(layouts) == 0 {
			return generator.SlideSpec{}, nil, nil, cliSlideErrorAt(slidepath.SlideField(i, "layout_id"), "slide %d: layout_id is required (no template layouts available for auto-selection)", i+1)
		}

		// Auto-select layout using heuristic engine
		slideDef := jsonSlideToDefinition(slide)
		req := layout.SelectionRequest{
			Slide:   slideDef,
			Layouts: layouts,
			Context: layout.SelectionContext{
				Position:    i,
				TotalSlides: len(allSlides),
				UsedLayouts: usedLayouts,
			},
		}
		if i > 0 && len(existingSpecs) > 0 {
			req.Context.PreviousType = existingSpecs[len(existingSpecs)-1].LayoutID
		}

		resolvedID, confidence, fallbackWarning, selErr := resolveAutoLayout(req, slide, hasComposition, layouts, i)
		if selErr != nil {
			return generator.SlideSpec{}, nil, nil, selErr
		}
		if fallbackWarning != "" {
			warnings = append(warnings, fallbackWarning)
		}

		if slideDef.Type == types.SlideTypeTitle {
			resolvedID = bindCoverLayout(slide, resolvedID, layouts)
		}
		slide.LayoutID = resolvedID
		usedLayouts[resolvedID]++

		slog.Info("auto-layout selected",
			slog.Int("slide", i+1),
			slog.String("layout_id", resolvedID),
			slog.String("slide_type", string(slideDef.Type)),
			slog.Float64("confidence", confidence),
		)

		// Auto-map placeholder IDs for items that don't have one
		var selectedLayout *types.LayoutMetadata
		for j := range layouts {
			if layouts[j].ID == resolvedID {
				selectedLayout = &layouts[j]
				break
			}
		}
		// Route the auto-assigned section number into the resolved layout's
		// section_number frame (or body fallback) before virtual IDs are mapped.
		slide.Content = injectSectionNumber(slide.Content, selectedLayout, sectionNumber)
		if selectedLayout != nil {
			slide.Content = autoMapPlaceholders(slide.Content, *selectedLayout)
		}
	} else {
		if usedLayouts != nil {
			// Track explicitly-specified layouts too, for variety scoring
			usedLayouts[slide.LayoutID]++
		}
		var selectedLayout *types.LayoutMetadata
		for j := range layouts {
			if layouts[j].ID == slide.LayoutID {
				selectedLayout = &layouts[j]
				break
			}
		}
		// Route the auto-assigned section number into the resolved layout's
		// section_number frame (or body fallback) before virtual IDs are mapped.
		slide.Content = injectSectionNumber(slide.Content, selectedLayout, sectionNumber)
		// Resolve virtual placeholder IDs even for explicit layout IDs
		if selectedLayout != nil && (hasVirtualPlaceholders(slide.Content) || usesLayoutSlotNames(slide.Content, selectedLayout)) {
			slide.Content = autoMapPlaceholders(slide.Content, *selectedLayout)
		}
	}

	slide = bindLeadToSubtitleBox(slide, layouts)

	contentItems, err := convertPresentationContent(slide.Content, i+1, inferSlideType(slide, layouts...))
	if err != nil {
		return generator.SlideSpec{}, nil, nil, err
	}
	if accentStrategy == patterns.AccentStrategySectionKeyed && sectionNumber != "" {
		accent := patterns.AccentForStrategy(accentStrategy, i, sectionIndices[i])
		layout := findLayoutMetadataByID(layouts, slide.LayoutID)
		for j := range contentItems {
			if contentItems[j].Type == generator.ContentSectionTitle && contentItems[j].Value == sectionNumber &&
				isSectionNumberContentTarget(contentItems[j].PlaceholderID, layout) {
				contentItems[j].TextColor = accent
			}
		}
	}

	spec := generator.SlideSpec{
		LayoutID:          slide.LayoutID,
		ColumnLeftPercent: slide.ColumnLeftPercent,
		StackedSplit:      slide.StackedSplit,
		Sticker:           slide.Sticker,
		Content:           contentItems,
		Eyebrow:           slide.Eyebrow,
		Byline:            slide.Byline,
		CoverAccent:       slide.CoverAccent,
		SectionLine:       slide.SectionLine,
		SpeakerNotes:      slide.SpeakerNotes,
		SourceNote:        slide.Source,
		SourceLink:        toGeneratorLink(slide.SourceLink),
		Takeaway:          slide.Takeaway,
		TakeawayPlacement: slide.TakeawayPlacement,
		FullFrame:         slide.FullFrame,
		Transition:        slide.Transition,
		TransitionSpeed:   slide.TransitionSpeed,
		Build:             slide.Build,
		ContrastCheck:     slide.ContrastCheck,

		OptionalPictureSlots: slide.OptionalPictureSlots,
	}
	if slide.Subtitle != "" {
		// A layout without a subtitle box: the lead line is drawn under the
		// title and the grid zone has already given up its height.
		if g := gridgeom.ResolveGridGeometry(slide, layouts, slideWidth, slideHeight); g.Lead != nil {
			spec.Lead, spec.LeadRect = slide.Subtitle, g.Lead
		} else {
			spec.SpeakerNotes = strings.TrimSpace(spec.SpeakerNotes + "\n\nSubtitle: " + slide.Subtitle)
			warnings = append(warnings, fmt.Sprintf("slide %d: the subtitle could not be drawn under the title (the layout's title is not a band above the body); it is in the speaker notes", i+1))
		}
	}
	if slide.Navigator != nil {
		spec.Navigator = &generator.SlideNavigator{Labels: slide.Navigator.Labels, Current: slide.Navigator.Current}
	}
	if slide.Stencil != nil {
		spec.Stencil = &generator.StencilInsert{ID: slide.Stencil.ID, Values: slide.Stencil.Values}
	}
	if finding, ok := derivedColumnLayoutFinding(slide, i); ok {
		slideFitFindings = append(slideFitFindings, finding)
	}
	// The slide renders in its layout's theme: a layout on a second master
	// resolves colours and fonts through that master's theme (go-slide-creator-m6wue).
	diagCtx = diagCtx.forLayout(layouts, slide.LayoutID, metadata)
	if strings.TrimSpace(slide.Headline) != "" && headlineLayout(slide.LayoutID, layouts) {
		headlineXML, headlineErr := generateCanvasHeadline(slide.Headline, canvasHeadlineBounds(slideWidth, slideHeight), diagCtx)
		if headlineErr != nil {
			return generator.SlideSpec{}, nil, nil, cliSlideErrorAt(slidepath.SlideField(i, "headline"), "slide %d: headline: %w", i+1, headlineErr)
		}
		spec.OverlayShapeXML = append(spec.OverlayShapeXML, headlineXML)
	}

	// Convert the background spec: an image, a solid colour, or both
	// (go-slide-creator-uy5s).
	if bg := slide.Background; bg != nil && (bg.Image != "" || bg.Color != "") {
		spec.Background = &generator.BackgroundImage{
			Path:  bg.Image,
			Fit:   bg.Fit,
			Color: bg.Color,
		}
		if bg.Overlay != nil {
			spec.Background.Overlay = &generator.BackgroundOverlay{
				Color: bg.Overlay.Color,
				Alpha: bg.Overlay.Alpha,
			}
		}
	}

	// Record which authored field supplied each image file before pattern /
	// compose expansion replaces the grid (go-slide-creator-b7qqg.2).
	imageSources := authoredImageSources(&slide, i)

	// XOR enforcement: pattern, compose, and shape_grid are mutually exclusive (D1)
	{
		setCount := 0
		if slide.Pattern != nil {
			setCount++
		}
		if slide.Compose != nil {
			setCount++
		}
		if slide.ShapeGrid != nil {
			setCount++
		}
		if setCount > 1 {
			return generator.SlideSpec{}, nil, nil, cliSlideErrorAt(slidepath.Slide(i), "slide %d: only one of pattern, compose, or shape_grid may be set", i+1)
		}
	}

	// Resolve the content rectangle before expanding patterns. Content-sized
	// patterns must size themselves against the same rectangle the grid renderer
	// will use, including the rhythm grid and reserved takeaway/source band.
	// A canvas bound above from the virtual resolution is measured the way
	// validate measures it (no layout named, virtual zone), not as a concrete
	// layout whose zone can be wider than the virtual one.
	geomSlide := slide
	if autoComposeHost {
		geomSlide.LayoutID = ""
	}
	geom, contentBounds := patternExpansionGeometry(geomSlide, layouts, slideWidth, slideHeight, rhythmGrid)
	patternBounds := patterns.LayoutBounds{X: contentBounds.X, Y: contentBounds.Y, Width: contentBounds.CX, Height: contentBounds.CY}
	// One context for the slide's pattern, its compose envelope and the
	// patterns nested in its cells — the context validate predicts them in.
	expansionTheme := patternThemeFromDiag(diagCtx)
	ctx := slideExpandContext(&expansionTheme, metadata, geom.Zone, patternBounds, slideWidth, slideHeight, accentStrategy, i, sectionIndices[i])

	// Expand compose envelope into shape_grid before downstream processing
	if slide.Compose != nil {
		expanded, composeWarnings, err := expandCompose(slide.Compose, ctx, patterns.Default())
		if err != nil {
			return generator.SlideSpec{}, nil, nil, newSlidePatternError(i, "compose", "compose", err)
		}
		for _, w := range composeWarnings {
			slog.Warn("compose warning",
				slog.Int("slide", i+1),
				slog.String("message", w))
			if f := composeWarningAsFinding(i, w); f != nil {
				slideFitFindings = append(slideFitFindings, *f)
			}
		}
		slide.ShapeGrid = expanded
	}

	// Expand pattern into shape_grid before downstream processing
	if slide.Pattern != nil {
		expanded, patternWarnings, err := expandPattern(slide.Pattern, ctx, patterns.Default())
		if err != nil {
			return generator.SlideSpec{}, nil, nil, newSlidePatternError(i, "pattern", "pattern", err)
		}
		for _, warning := range patternWarnings {
			if f := patternWarningFinding(i, slide.Pattern, warning); f != nil {
				slideFitFindings = append(slideFitFindings, *f)
			}
		}
		slide.ShapeGrid = expanded
	}

	// Expand any cell-level nested patterns into nested grids. This runs
	// after slide-level Pattern/Compose expansion so it covers every grid
	// path. The same ExpandContext (accent strategy, slide/section indices)
	// is reused, so nested patterns inherit accent rotation from the deck.
	// Which cells authored a nested pattern, recorded before expansion replaces
	// them: a contrast repair inside one is reported at the pattern.
	nestedCells := nestedPatternCells{}
	if slide.ShapeGrid != nil {
		if err := collectNestedPatternCells(slide.ShapeGrid, slidepath.ShapeGrid(i), nestedCells, 0); err != nil {
			return generator.SlideSpec{}, nil, nil, newSlidePatternError(i, "shape_grid", "nested pattern", err)
		}
		// Expansion rewrites the cells it expands, and an authored grid is
		// the caller's: expand a copy, so the same parsed input generates the
		// same deck a second time (go-slide-creator-8jp05).
		slide.ShapeGrid = nestedPatternExpansionCopy(slide.ShapeGrid)
		if err := expandNestedCellPatternsInBounds(slide.ShapeGrid, ctx, contentBounds, patterns.Default(), true); err != nil {
			return generator.SlideSpec{}, nil, nil, newSlidePatternError(i, "shape_grid", "nested pattern", err)
		}
	}

	// Resolve shape_grid into raw p:sp XML fragments
	// A grid the semantic compiler built (a regions slide) is sized by the
	// engine, so its stored shrink is measured in the theme faces it renders
	// in, as a pattern's is: a Poppins bullet list measured in the narrower
	// stand-in was written unshrunk and ran its lines into each other
	// (go-slide-creator-vb65n).
	if g := slide.ShapeGrid; g != nil && diagCtx != nil && strings.HasPrefix(g.Source, jsonschema.CompilerSourcePrefix) {
		stampPatternMeasureFonts(g, jsonschema.MeasureFonts{Major: diagCtx.TitleFont, Minor: diagCtx.FontFamily})
	}

	if slide.ShapeGrid != nil {
		// Virtual layout resolution: derive layout and bounds from template
		overrideBounds := geom.OverrideBounds
		contentZone := geom.Zone

		// Derive the ContentZone so shape_grid bounds respect the real title
		// height and footer clearance. resolveGridGeometry is the shared
		// contract used by preflight and preview, so the geometry validated
		// before render matches what generation lays down: a slide with a
		// concrete (explicit or auto-selected) layout takes its zone from THAT
		// layout's placeholders, while blank/virtual slides go through virtual
		// resolution, which also drives the layout pick and override bounds
		// (go-slide-creator-j15r, go-slide-creator-s1rd).
		if geom.VirtualUsed {
			spec.LayoutID = geom.LayoutID
			slog.Info("virtual layout resolved",
				slog.Int("slide", i+1),
				slog.String("layout_id", geom.LayoutID),
			)
		}

		// Use a high-start allocator to avoid colliding with template shape IDs.
		alloc := &pptx.ShapeIDAllocator{}
		alloc.SetMinID(200)
		// Build per-slide diagram context with the correct slide number.
		var slideDiagCtx *GridDiagramContext
		if diagCtx != nil {
			slideDiagCtx = &GridDiagramContext{
				TableStyleResolver: diagCtx.TableStyleResolver,
				ThemeColors:        diagCtx.ThemeColors,
				ColorMap:           diagCtx.ColorMap,
				DataPalette:        diagCtx.DataPalette,
				FontFamily:         diagCtx.FontFamily,
				TitleFont:          diagCtx.TitleFont,
				ViewingMode:        diagCtx.ViewingMode,
				SlideNum:           i + 1,
				Corners:            diagCtx.Corners,
				SeriesSlots:        diagCtx.SeriesSlots,
				// chart_output native reaches the charts of a pattern that
				// hosts one (chart-insights-split) and of a slide that is a
				// plain grid, which is what a regions slide compiles to; a
				// chart in any other pattern keeps its picture
				// (go-slide-creator-rcoe1).
				NativeChart:        diagCtx.ChartOutput == generator.ChartOutputNative && (slide.Pattern == nil || slide.Pattern.Name == "chart-insights-split"),
				NativeChartPattern: slide.Pattern != nil,
			}
		}
		gridResult, err := resolveShapeGrid(slide.ShapeGrid, alloc, overrideBounds, contentZone, slideWidth, slideHeight, slideDiagCtx)
		if err != nil {
			return generator.SlideSpec{}, nil, nil, cliSlideErrorAt(slidepath.ShapeGrid(i), "slide %d: shape_grid: %w", i+1, err)
		}
		if gridResult != nil {
			spec.RawShapeXML = gridResult.Shapes
			// ShapeSources carries slide-indexed paths only when the grid was
			// resolved with its slide number.
			if slideDiagCtx != nil {
				spec.RawShapeSources = nestedCells.ShapeSources(gridResult.ShapeSources)
			}
			spec.GridTextRoles = make(map[uint32][]tokens.TextRole)
			spec.GridFrameStep = slide.ShapeGrid.FrameStep
			for _, cell := range gridResult.Cells {
				if cell.FrameScale > 0 && cell.FrameScale != 1 {
					spec.GridFrameScale = cell.FrameScale
				}
				if roles := resolvedCellTextRoles(cell, patternCellReadabilityRole(slide, cell.RowIdx)); len(roles) > 0 {
					spec.GridTextRoles[cell.ID] = roles
				}
				if cell.ShapeSpec != nil && cell.ShapeSpec.Link != nil {
					spec.ShapeLinks = append(spec.ShapeLinks, generator.ShapeLink{
						Marker: fmt.Sprintf("json2pptx_shape_link_%d", cell.ID),
						Link:   generator.LinkSpec{URL: cell.ShapeSpec.Link.URL, Slide: cell.ShapeSpec.Link.Slide},
					})
				}
			}
			spec.IconInserts = gridResult.IconInserts
			spec.ImageInserts = gridResult.ImageInserts
			annotateImageInsertSources(spec.ImageInserts, imageSources)
			spec.PhotoScrim = heroPhotoScrim(slide, spec.ImageInserts)
			warnings = append(warnings, gridResult.Warnings...)
			slideFitFindings = append(slideFitFindings, gridResult.FitFindings...)
			if err := gridTableSourceLoss(gridResult.FitFindings); err != nil {
				return generator.SlideSpec{}, nil, nil, err
			}
		}

		// Slide-level overlays (arrows, lines, badges) render on top of the
		// grid. They may reference grid cells by (row, col) via anchor_cell.
		if len(slide.Overlays) > 0 {
			overlayAlloc := &pptx.ShapeIDAllocator{}
			overlayAlloc.SetMinID(400)
			var cells []shapegrid.ResolvedCell
			if gridResult != nil {
				cells = gridResult.Cells
			}
			overlayShapes, overlayFindings, err := resolveOverlays(slide.Overlays, cells, overlayAlloc, slideWidth, slideHeight, overlayEnvFor(i, slideDiagCtx))
			if err != nil {
				return generator.SlideSpec{}, nil, nil, cliSlideErrorAt(slidepath.SlideField(i, "overlays"), "slide %d: overlays: %w", i+1, err)
			}
			cornerOverlayShapes(overlayShapes, diagCtx)
			spec.OverlayShapeXML = append(spec.OverlayShapeXML, overlayShapes...)
			slideFitFindings = append(slideFitFindings, overlayFindings...)
		}
	} else if len(slide.Overlays) > 0 {
		// Allow overlays on slides without a shape_grid (purely floating shapes).
		overlayAlloc := &pptx.ShapeIDAllocator{}
		overlayAlloc.SetMinID(400)
		overlayShapes, _, err := resolveOverlays(slide.Overlays, nil, overlayAlloc, slideWidth, slideHeight, overlayEnvFor(i, diagCtx))
		if err != nil {
			return generator.SlideSpec{}, nil, nil, cliSlideErrorAt(slidepath.SlideField(i, "overlays"), "slide %d: overlays: %w", i+1, err)
		}
		cornerOverlayShapes(overlayShapes, diagCtx)
		spec.OverlayShapeXML = append(spec.OverlayShapeXML, overlayShapes...)
	}
	for idx, overlay := range slide.Overlays {
		if overlay != nil && overlay.Link != nil {
			spec.ShapeLinks = append(spec.ShapeLinks, generator.ShapeLink{
				Marker: fmt.Sprintf("json2pptx_overlay_link_%d", idx),
				Link:   generator.LinkSpec{URL: overlay.Link.URL, Slide: overlay.Link.Slide},
			})
		}
	}

	if err := checkSlideLinks(slide.Content, &spec, i, len(allSlides)); err != nil {
		return generator.SlideSpec{}, nil, nil, err
	}

	return spec, warnings, slideFitFindings, nil
}

// checkSlideLinks refuses a converted slide whose links the generator cannot
// write — a link naming no target or two, a URL that is not http(s), a slide
// number outside the deck, a link on a chart, table or image. The generator
// made these refusals while writing the file, as a generation failure no
// validation had predicted; they are made here, with the generator's own
// check, where validation reads them (go-slide-creator-9k5fh).
func checkSlideLinks(authored []ContentInput, spec *generator.SlideSpec, slideIdx, totalSlides int) error {
	if spec.SourceNote != "" {
		if err := generator.CheckLink(spec.SourceLink, totalSlides); err != nil {
			return cliSlideErrorAt(slidepath.SlideField(slideIdx, "source_link"), "slide %d: source_link: %w", slideIdx+1, err)
		}
	}
	// Content links are read from the authored items, so the finding names
	// the item the author wrote; the converted items are the same ones.
	for j, item := range authored {
		if item.Link == nil {
			continue
		}
		path := slidepath.ContentField(slideIdx, j, "link")
		switch item.Type {
		case "image", "chart", "diagram", "table":
			return cliSlideErrorAt(path, "slide %d, content %d: link: links require text content, not a %s", slideIdx+1, j+1, item.Type)
		}
		if err := generator.CheckLink(toGeneratorLink(item.Link), totalSlides); err != nil {
			return cliSlideErrorAt(path, "slide %d, content %d: link: %w", slideIdx+1, j+1, err)
		}
	}
	for _, shape := range spec.ShapeLinks {
		link := shape.Link
		if err := generator.CheckLink(&link, totalSlides); err != nil {
			field := "shape_grid"
			if strings.HasPrefix(shape.Marker, "json2pptx_overlay_link_") {
				field = "overlays"
			}
			return cliSlideErrorAt(slidepath.SlideField(slideIdx, field), "slide %d: %s link: %w", slideIdx+1, field, err)
		}
	}
	return nil
}

// buildSlideResolutions constructs per-slide resolution metadata from the original
// input slides and the resolved generator specs. It reports which layout was chosen,
// which placeholders received content, whether auto-selection or synthesis was involved,
// and a rough occupancy estimate.
func buildSlideResolutions(
	inputSlides []SlideInput,
	specs []generator.SlideSpec,
	layouts []types.LayoutMetadata,
	syntheticFiles map[string][]byte,
	droppedPlaceholders map[int]map[string]bool,
) []SlideResolution {
	// Build layout lookup
	layoutByID := make(map[string]types.LayoutMetadata, len(layouts))
	for _, l := range layouts {
		layoutByID[l.ID] = l
	}

	// Build set of synthetic layout IDs from the file paths in the manifest.
	// Synthetic files have paths like "ppt/slideLayouts/slideLayout99.xml".
	syntheticIDs := make(map[string]bool, len(syntheticFiles))
	for path := range syntheticFiles {
		// Extract ID from path: "ppt/slideLayouts/slideLayout99.xml" -> "slideLayout99"
		base := filepath.Base(path)
		id := strings.TrimSuffix(base, filepath.Ext(base))
		syntheticIDs[id] = true
	}

	resolutions := make([]SlideResolution, 0, len(specs))
	for i, spec := range specs {
		sr := SlideResolution{
			Index:            i,
			ResolvedLayoutID: spec.LayoutID,
		}

		// Determine if layout was auto-selected (input had empty layout_id)
		if i < len(inputSlides) && inputSlides[i].LayoutID == "" {
			sr.WasAutoSelected = true
		}

		// Check if synthesized layout
		if syntheticIDs[spec.LayoutID] {
			sr.WasSynthesized = true
		}

		// Collect placeholders that received content. A placeholder the
		// resolved layout does not declare never received anything — its
		// content was dropped — so it is reported under placeholders_dropped
		// instead of being claimed as used (go-slide-creator-lhq6).
		dropped := droppedPlaceholders[i]
		seen := make(map[string]bool)
		for _, ci := range spec.Content {
			if seen[ci.PlaceholderID] {
				continue
			}
			seen[ci.PlaceholderID] = true
			if dropped[ci.PlaceholderID] {
				sr.PlaceholdersDropped = append(sr.PlaceholdersDropped, ci.PlaceholderID)
				continue
			}
			sr.PlaceholdersUsed = append(sr.PlaceholdersUsed, ci.PlaceholderID)
		}

		// Compute occupancy: placeholders used / total placeholders in layout
		if lm, ok := layoutByID[spec.LayoutID]; ok && len(lm.Placeholders) > 0 {
			sr.OccupancyPct = len(sr.PlaceholdersUsed) * 100 / len(lm.Placeholders)
			if sr.OccupancyPct > 100 {
				sr.OccupancyPct = 100
			}
		}

		resolutions = append(resolutions, sr)
	}

	return resolutions
}

// convertPresentationContent converts typed ContentInput items to generator content items.
// Uses ContentInput.ResolveValue() to support both typed fields and legacy Value.
func convertPresentationContent(content []ContentInput, slideNum int, slideType types.SlideType) ([]generator.ContentItem, error) { //nolint:gocognit,gocyclo // one switch arm per content type, each a short conversion
	items := make([]generator.ContentItem, 0, len(content))

	for j, ci := range content {
		if ci.PlaceholderID == "" {
			return nil, cliSlideErrorAt(slidepath.ContentField(slideNum-1, j, "placeholder_id"), "slide %d, content %d: placeholder_id is required", slideNum, j+1)
		}
		if ci.Type == "" {
			return nil, cliSlideErrorAt(slidepath.ContentField(slideNum-1, j, "type"), "slide %d, content %d: type is required", slideNum, j+1)
		}

		if len([]rune(ci.Heading)) > deckinput.MaxHeadingRunes {
			return nil, cliSlideErrorAt(slidepath.ContentField(slideNum-1, j, "heading"), deckinput.HeadingLimitMessage)
		}
		item := generator.ContentItem{
			PlaceholderID: ci.PlaceholderID,
			Heading:       ci.Heading,
			Link:          toGeneratorLink(ci.Link),
		}

		// Apply font size override (convert points to hundredths of a point).
		if ci.FontSize != nil && *ci.FontSize > 0 {
			item.FontSize = tokens.WholeHPt(int(*ci.FontSize * 100))
		}

		if ci.ParagraphSpace != nil {
			if *ci.ParagraphSpace < 0 || *ci.ParagraphSpace > 36 {
				return nil, cliSlideErrorAt(slidepath.ContentField(slideNum-1, j, "paragraph_space"), "slide %d, content %d: paragraph_space must be between 0 and 36 points, got %v", slideNum, j+1, *ci.ParagraphSpace)
			}
			item.ParagraphSpace = int(*ci.ParagraphSpace * 100)
		}

		switch ci.VerticalAlign {
		case "", "top", "center", "bottom":
			item.VerticalAlign = ci.VerticalAlign
		default:
			return nil, cliSlideErrorAt(slidepath.ContentField(slideNum-1, j, "vertical_align"), "slide %d, content %d: vertical_align must be top, center or bottom, got %q", slideNum, j+1, ci.VerticalAlign)
		}

		resolved, err := ci.ResolveValue()
		if err != nil {
			return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: %w", slideNum, j+1, err)
		}

		switch ci.Type {
		case "text":
			// Section divider titles use ContentSectionTitle so the generator
			// preserves the template's large font size instead of capping it.
			// Check both the original virtual ID "title" and section slide type:
			// autoMapPlaceholders may have already resolved "title" to the actual
			// placeholder index (e.g., "13"), so we also accept any text item on
			// a section slide — section dividers only contain title text.
			//
			// Title slide titles use ContentTitleSlideTitle to preserve the
			// template's ctrTitle font size (typically 40-60pt) and centered
			// alignment instead of capping to 24pt body-text size.
			//
			// Section number aliases (section_number, section_no, large_number)
			// use ContentSectionTitle to preserve the template's large decorative
			// font size regardless of slide type.
			if slideType == types.SlideTypeSection {
				item.Type = generator.ContentSectionTitle
			} else if placeholderrole.IsSectionNumberAlias(ci.PlaceholderID) {
				item.Type = generator.ContentSectionTitle
			} else if slideType == types.SlideTypeTitle && (isTitlePlaceholderID(ci.PlaceholderID) || isLikelySubtitle(ci.PlaceholderID)) {
				item.Type = generator.ContentTitleSlideTitle
			} else {
				item.Type = generator.ContentText
			}
			text, ok := resolved.(string)
			if !ok {
				return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: text resolved to %T, want string", slideNum, j+1, resolved)
			}
			item.Value = text
			item.PullQuote = ci.PullQuote

		case "bullets":
			item.Type = generator.ContentBullets
			bullets, ok := resolved.([]string)
			if !ok {
				return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: bullets resolved to %T, want []string", slideNum, j+1, resolved)
			}
			item.Value = bullets
			item.Plain = ci.PlainList
			// A comparison slide's columns open with the option names: render
			// them as bold column headers (go-slide-creator-gndpw).
			item.ColumnHeader = slideType == types.SlideTypeComparison

		case "body_and_bullets":
			item.Type = generator.ContentBodyAndBullets
			input, ok := resolved.(*BodyAndBulletsInput)
			if !ok {
				return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: body_and_bullets resolved to %T, want *BodyAndBulletsInput", slideNum, j+1, resolved)
			}
			item.Value = generator.BodyAndBulletsContent{
				Body:         input.Body,
				Bullets:      input.Bullets,
				TrailingBody: input.TrailingBody,
				InheritLead:  input.InheritLead,
				Plain:        input.Plain,
			}

		case "body_and_lead":
			item.Type = generator.ContentBodyAndLead
			input, ok := resolved.(*BodyAndLeadInput)
			if !ok {
				return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: body_and_lead resolved to %T, want *BodyAndLeadInput", slideNum, j+1, resolved)
			}
			item.Value = generator.BodyAndLeadContent{
				Lead:    input.Lead,
				Bullets: input.Bullets,
			}

		case "bullet_groups":
			item.Type = generator.ContentBulletGroups
			input, ok := resolved.(*BulletGroupsInput)
			if !ok {
				return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: bullet_groups resolved to %T, want *BulletGroupsInput", slideNum, j+1, resolved)
			}
			if len(input.Groups) == 0 && strings.TrimSpace(input.Body) == "" && strings.TrimSpace(input.TrailingBody) == "" {
				return nil, cliSlideErrorAt(contentValuePath(&ci, slideNum-1, j)+"/groups", "bullet_groups requires at least one group or non-empty body/trailing_body")
			}
			item.Value = convertBulletGroupsInput(input)

		case "table":
			item.Type = generator.ContentTable
			input, ok := resolved.(*TableInput)
			if !ok {
				return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: table resolved to %T, want *TableInput", slideNum, j+1, resolved)
			}
			spec := input.ToTableSpec()
			if err := spec.CheckRowWidths(); err != nil {
				return nil, cliSlideErrorAt(contentTablePath(&ci, slideNum-1, j)+"/"+tableGridErrorField(spec), "slide %d, content %d: %w", slideNum, j+1, err)
			}
			item.Value = spec

		case "chart":
			item.Type = generator.ContentDiagram
			if resolved != nil {
				// Typed field path: ChartValue was set
				chart, ok := resolved.(*types.ChartSpec) //nolint:staticcheck // backward compatibility
				if !ok {
					return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: chart resolved to %T, want *types.ChartSpec", slideNum, j+1, resolved)
				}
				item.Value = chart.ToDiagramSpec()
			} else {
				// Legacy path: parse from Value json.RawMessage
				var chart types.ChartSpec //nolint:staticcheck // backward compatibility
				if err := json.Unmarshal(ci.Value, &chart); err != nil {
					return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: invalid chart value: %w", slideNum, j+1, err)
				}
				if chart.Type == "" {
					return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: chart type is required", slideNum, j+1)
				}
				item.Value = chart.ToDiagramSpec()
			}
			if err := checkDiagramData(item.Value, slideNum, j+1); err != nil {
				return nil, err
			}

		case "diagram":
			item.Type = generator.ContentDiagram
			if resolved != nil {
				// Typed field path: DiagramValue was set
				diagram, ok := resolved.(*types.DiagramSpec)
				if !ok {
					return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: diagram resolved to %T, want *types.DiagramSpec", slideNum, j+1, resolved)
				}
				item.Value = diagram
			} else {
				// Legacy path: parse from Value json.RawMessage
				var diagram types.DiagramSpec
				if err := json.Unmarshal(ci.Value, &diagram); err != nil {
					return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: invalid diagram value: %w", slideNum, j+1, err)
				}
				if diagram.Type == "" {
					return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: diagram type is required", slideNum, j+1)
				}
				item.Value = &diagram
			}
			if err := checkDiagramData(item.Value, slideNum, j+1); err != nil {
				return nil, err
			}

		case "image":
			item.Type = generator.ContentImage
			if resolved != nil {
				// Typed field path: ImageValue was set
				img, ok := resolved.(*ImageInput)
				if !ok {
					return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: image resolved to %T, want *ImageInput", slideNum, j+1, resolved)
				}
				if img.Path == "" {
					return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: image path is required", slideNum, j+1)
				}
				item.Value = generator.ImageContent{
					Path:       img.Path,
					Alt:        img.Alt,
					Fit:        img.Fit,
					FocalPoint: img.FocalPoint,
					Caption:    img.Caption,
				}
			} else {
				// Legacy path: parse from Value json.RawMessage
				var img struct {
					Path       string                 `json:"path"`
					Alt        string                 `json:"alt"`
					Fit        string                 `json:"fit,omitempty"`
					FocalPoint *types.ImageFocalPoint `json:"focal_point,omitempty"`
					Caption    string                 `json:"caption,omitempty"`
				}
				if err := json.Unmarshal(ci.Value, &img); err != nil {
					return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: invalid image value: %w", slideNum, j+1, err)
				}
				if img.Path == "" {
					return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: image path is required", slideNum, j+1)
				}
				item.Value = generator.ImageContent{
					Path:       img.Path,
					Alt:        img.Alt,
					Fit:        img.Fit,
					FocalPoint: img.FocalPoint,
					Caption:    img.Caption,
				}
			}

		default:
			return nil, cliSlideErrorAt(slidepath.ContentField(slideNum-1, j, "type"), "slide %d, content %d: %s", slideNum, j+1, deckinput.UnknownContentTypeMessage(ci.Type))
		}

		if image, ok := item.Value.(generator.ImageContent); ok {
			if err := generator.ValidateImageFit(image.Fit); err != nil {
				return nil, cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, j), "slide %d, content %d: %w", slideNum, j+1, err)
			}
		}
		items = append(items, item)
	}

	// Merge text items targeting the same placeholder (e.g., template_2 section
	// dividers where both "title" and "body" resolve to the same body placeholder).
	// Without merging, the second populateShapeText call overwrites the first.
	items = mergeTextItemsSamePlaceholder(items)
	items = routeDuplicateBodyToSecondColumn(items, slideType)

	return items, nil
}

// routeDuplicateBodyToSecondColumn moves a second non-text content block that
// targets "body" onto the free "body_2" column of a two-column / comparison
// slide. Without it the later block overwrote the first in the shared
// placeholder and the left column vanished with no finding
// (go-slide-creator-rioxd). Collisions it cannot route are left in place; the
// generator reports each one as CONTENT_DROPPED.
func routeDuplicateBodyToSecondColumn(items []generator.ContentItem, slideType types.SlideType) []generator.ContentItem {
	if slideType != types.SlideTypeTwoColumn && slideType != types.SlideTypeComparison {
		return items
	}
	for _, item := range items {
		if item.PlaceholderID == "body_2" {
			return items
		}
	}
	seenBody := false
	for i, item := range items {
		if item.PlaceholderID != "body" {
			continue
		}
		if !seenBody {
			seenBody = true
			continue
		}
		if item.Type == generator.ContentText || item.Type == generator.ContentSectionTitle {
			continue
		}
		items[i].PlaceholderID = "body_2"
		return items
	}
	return items
}

// mergeTextItemsSamePlaceholder combines text/section-title items that target
// the same placeholder ID. The first item's text becomes "first\nsecond".
// Non-text items and items with unique placeholder IDs are left unchanged.
func mergeTextItemsSamePlaceholder(items []generator.ContentItem) []generator.ContentItem {
	if len(items) <= 1 {
		return items
	}

	// Find placeholder IDs that appear more than once for text items
	seen := make(map[string]int) // placeholder_id -> index of first text item
	for i, item := range items {
		if item.Type != generator.ContentText && item.Type != generator.ContentSectionTitle {
			continue
		}
		if _, ok := seen[item.PlaceholderID]; !ok {
			seen[item.PlaceholderID] = i
		}
	}

	// Merge duplicates
	merged := make([]generator.ContentItem, 0, len(items))
	skip := make(map[int]bool)
	for i, item := range items {
		if skip[i] {
			continue
		}
		if item.Type != generator.ContentText && item.Type != generator.ContentSectionTitle {
			merged = append(merged, item)
			continue
		}
		firstIdx := seen[item.PlaceholderID]
		if firstIdx != i {
			// This is a duplicate — merge into the first occurrence
			continue
		}
		// Collect all text for this placeholder
		text, _ := item.Value.(string)
		for j := i + 1; j < len(items); j++ {
			if items[j].PlaceholderID == item.PlaceholderID &&
				(items[j].Type == generator.ContentText || items[j].Type == generator.ContentSectionTitle) {
				if addText, ok := items[j].Value.(string); ok && addText != "" {
					text += "\n" + addText
				}
				skip[j] = true
			}
		}
		item.Value = text
		merged = append(merged, item)
	}
	return merged
}

// convertBulletGroupsInput converts a BulletGroupsInput to generator.BulletGroupsContent.
func convertBulletGroupsInput(input *BulletGroupsInput) generator.BulletGroupsContent {
	groups := make([]generator.BulletGroup, len(input.Groups))
	for i, g := range input.Groups {
		groups[i] = generator.BulletGroup{
			Header:     g.Header,
			Body:       g.Body,
			Bullets:    g.Bullets,
			GroupLabel: g.GroupLabel,
		}
	}
	return generator.BulletGroupsContent{
		Body:         input.Body,
		Groups:       groups,
		TrailingBody: input.TrailingBody,
		Stacked:      input.Stacked,
	}
}
