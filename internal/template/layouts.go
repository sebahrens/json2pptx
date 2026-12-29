package template

import (
	"encoding/xml"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/layoutvocab"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ParseLayouts extracts layout metadata from a PPTX template.
// It resolves placeholder transforms from slide masters when layouts inherit positioning.
// It also resolves font properties from the hierarchy: shape → layout → master → theme.
func ParseLayouts(reader *Reader) ([]types.LayoutMetadata, error) {
	// List all slide layout files
	layoutFiles, err := reader.ListFiles("ppt/slideLayouts/slideLayout*.xml")
	if err != nil {
		return nil, fmt.Errorf("failed to list layout files: %w", err)
	}

	if len(layoutFiles) == 0 {
		return nil, fmt.Errorf("no slide layouts found in template")
	}

	// Create a master position resolver for transform inheritance
	masterResolver := NewMasterPositionResolver(reader)

	// Parse theme for font resolution
	theme := ParseTheme(reader)

	// Create a master font resolver for font inheritance
	fontResolver := NewMasterFontResolver(reader, &theme)

	// A layout whose master names a different theme part than the primary
	// master resolves colours and fonts through its own theme
	// (go-slide-creator-m6wue); layouts on the primary theme keep theme.
	themes := newLayoutThemeResolver(readerParts{reader})

	// The template's own layout_keywords (metadata part or sidecar) extend the
	// layout-name vocabulary for every layout read from it
	// (go-slide-creator-d6d1i); the layouts carry TemplatePath to find them.
	md, mdErr := ParseMetadata(reader)
	if mdErr != nil {
		md = nil
	}
	if md != nil {
		layoutvocab.SetTemplateKeywords(reader.Path(), md.LayoutKeywords)
	} else {
		layoutvocab.SetTemplateKeywords(reader.Path(), nil)
	}

	var layouts []types.LayoutMetadata
	for i, layoutFile := range layoutFiles {
		layoutColors, baseColorMap := theme.Colors, theme.ColorMap
		master, themePath, own, differs := themes.forLayout(extractLayoutID(layoutFile))
		if differs {
			layoutColors, baseColorMap = own.Colors, own.ColorMap
		}
		layout, err := parseLayoutFile(reader, layoutFile, i, masterResolver, fontResolver, layoutColors, baseColorMap)
		if err != nil {
			// Log warning but continue - lenient parsing
			slog.Debug("failed to parse layout file",
				slog.String("file", layoutFile),
				slog.String("error", err.Error()),
			)
			continue
		}
		if differs {
			layout.MasterPath, layout.ThemePath, layout.Theme = master, themePath, own
			layout.BodyFont = own.BodyFont
		}
		layouts = append(layouts, layout)
	}

	if len(layouts) == 0 {
		return nil, fmt.Errorf("failed to parse any layouts from template")
	}

	// The template-level grid (go-slide-creator-5ms8c) rides on every layout,
	// so generation, preflight and previews — which all start from the parsed
	// layouts — read the same margins, gutter and title gap.
	if md != nil {
		if grid := md.Grid.Sanitized(); grid != nil {
			for i := range layouts {
				layouts[i].TemplateGrid = grid
			}
		}
	}
	for i := range layouts {
		layouts[i].TemplatePath = reader.Path()
		if layouts[i].ThemePath == "" {
			layouts[i].BodyFont = theme.BodyFont
		}
	}
	types.MarkOffDesign(layouts, theme)

	slideW, slideH := ParseSlideDimensions(reader)
	AnnotateTitleBeside(layouts, slideW, slideH)
	InheritTwinRoles(layouts)
	// Title-only layouts read the body column through this, so their title,
	// takeaway and source sit on the same edges as their grid content
	// (go-slide-creator-xf18a).
	AnnotateBodySpan(layouts)
	for i := range layouts {
		c := ResolveChromeFrame(&layouts[i], nil, slideW, slideH, false, false).Content
		layouts[i].ContentAreaPt2 = max(c.CX, 0) / int64(types.EMUPerPoint) * (max(c.CY, 0) / int64(types.EMUPerPoint))
	}
	return layouts, nil
}

// layoutMasterPart is the path and content of the master a layout names; the
// content is nil when the part cannot be read.
func layoutMasterPart(reader *Reader, layoutID string) (string, []byte) {
	masterPath, _, err := resolveLayoutRelationships(reader, layoutID)
	if err != nil || masterPath == "" {
		return "", nil
	}
	data, err := reader.ReadFile(masterPath)
	if err != nil {
		return masterPath, nil
	}
	return masterPath, data
}

// parseLayoutFile parses a single slideLayout XML file.
// masterResolver is used to resolve placeholder transforms inherited from slide masters.
// fontResolver is used to resolve placeholder fonts inherited from slide masters.
func parseLayoutFile(reader *Reader, filename string, index int, masterResolver *MasterPositionResolver, fontResolver *MasterFontResolver, themeColors []types.ThemeColor, baseColorMap map[string]string) (types.LayoutMetadata, error) {
	parsed := reader.parsedLayoutPart(filename)
	if parsed.readErr != nil {
		return types.LayoutMetadata{}, fmt.Errorf("failed to read %s: %w", filename, parsed.readErr)
	}
	if parsed.parseErr != nil {
		return types.LayoutMetadata{}, fmt.Errorf("failed to parse %s: %w", filename, parsed.parseErr)
	}
	data, xmlLayout := parsed.data, parsed.layout

	// Extract layout name from cSld
	name := "Unknown"
	if xmlLayout.CommonSlideData.Name != "" {
		name = xmlLayout.CommonSlideData.Name
	}

	// Get the layout ID for master resolution
	layoutID := extractLayoutID(filename)

	// Get master positions for this layout (nil if not available)
	var masterPositions map[string]*MasterTransform
	if masterResolver != nil {
		masterPositions = masterResolver.GetMasterPositionsForLayout(layoutID)
	}

	// Get master font styles for this layout (nil if not available)
	var masterFonts *MasterFontStyles
	if fontResolver != nil {
		masterFonts = fontResolver.GetMasterFontsForLayout(layoutID)
	}

	// The slide master's clrMap is the base scheme-slot mapping a layout's
	// clrMapOvr overrides (go-slide-creator-xuqbu).
	masterPartPath, masterData := layoutMasterPart(reader, layoutID)
	colorMap := EffectiveColorMap(data, masterData)

	// Extract placeholders from shape tree with master position and font fallback
	placeholders := extractPlaceholders(xmlLayout.CommonSlideData.ShapeTree.Shapes, name, masterPositions, masterFonts, fontResolver, ParseInheritedTextStyles(data, masterData), colorMap)

	// Calculate capacity estimate
	capacity := estimateCapacity(placeholders)

	slideW, slideH := ParseSlideDimensions(reader)
	layoutMeta := types.LayoutMetadata{
		SlideWidth:           slideW,
		SlideHeight:          slideH,
		TemplatePath:         reader.Path(),
		ID:                   layoutID,
		Name:                 name,
		Index:                index,
		Placeholders:         placeholders,
		Capacity:             capacity,
		Tags:                 []string{},
		SlideLayoutType:      xmlLayout.Type,
		VerticalText:         hasVerticalTextPlaceholder(xmlLayout.CommonSlideData.ShapeTree.Shapes),
		StaticGraphicFrames:  countStaticGraphicFrames(xmlLayout.CommonSlideData.ShapeTree.GraphicFrames),
		StaticText:           StaticTextBoxes(data, placeholderIDSet(placeholders)),
		FooterRegions:        resolveFooterRegions(xmlLayout.CommonSlideData.ShapeTree.Shapes, masterPositions, name),
		BackgroundRef:        ResolveBackgroundRefMapped(data, colorMap),
		BackgroundMods:       ResolveLayoutBackgroundModifiers(data),
		ChromeBackgroundRef:  ResolveBackgroundRefMapped(data, colorMap),
		ChromeBackgroundMods: ResolveLayoutBackgroundModifiers(data),
		ChromeTextRef:        ApplyColorMapOverride("tx1", colorMap),
	}
	if !maps.Equal(colorMap, baseColorMap) {
		layoutMeta.ColorMap, layoutMeta.HasColorMap = colorMap, true
	}
	var err error
	if layoutMeta.DecorRegions, err = parseDecorRegions(data, "layout"); err != nil {
		return types.LayoutMetadata{}, err
	}
	layoutMeta.RuleRegions, _ = parseRuleRegions(data, "layout")
	layoutMeta.ShapeRegions, _ = parseShapeRegions(data, "layout")
	layoutMeta.PictureRegions = layoutPictureRegions(reader, layoutID, data, xmlLayout.ShowMasterShapes)
	if masterPath, _, relErr := resolveLayoutRelationships(reader, layoutID); relErr == nil && masterPath != "" && xmlLayout.ShowMasterShapes != "0" && !strings.EqualFold(xmlLayout.ShowMasterShapes, "false") {
		masterData, readErr := reader.ReadFile(masterPath)
		if readErr == nil {
			w, h := ParseSlideDimensions(reader)
			layoutMeta.BusyBackground = reader.layoutBusyBackground(filename, data, masterPath, masterData, true, w, h)
			if layoutMeta.BusyBackground {
				layoutMeta.ArtRegions = pageArtRegions(data, masterData)
			}
			if masterRules, rulesErr := parseRuleRegions(masterData, "master"); rulesErr == nil {
				layoutMeta.RuleRegions = append(layoutMeta.RuleRegions, masterRules...)
			}
			masterDecor, decorErr := parseDecorRegions(masterData, "master")
			if decorErr == nil {
				layoutMeta.DecorRegions = append(layoutMeta.DecorRegions, masterDecor...)
				w, h := ParseSlideDimensions(reader)
				if art, ok := reader.backgroundArtRegion(filename, data, masterPath, masterData, w, h); ok {
					layoutMeta.DecorRegions = append(layoutMeta.DecorRegions, art)
				}
			} else {
				slog.Debug("decorative master unavailable", slog.String("master", masterPath), slog.String("error", decorErr.Error()))
			}
		}
	}
	// The canvas is the topmost of a full-bleed layout/master shape, the
	// layout's <p:bg> and the master's. A gradient, photo, translucent or
	// bgRef-into-non-solid canvas is unknown and must not fall through to a
	// colour underneath (go-slide-creator-6td35).
	art := NewLayoutArt(data, masterData, filename, masterPartPath, reader.ReadFile, themeColors, slideW, slideH)
	layoutMeta.ArtShare = art.ArtworkShare(slideW, slideH)
	layoutMeta.ArtInk = art.Ink(slideW, slideH)
	switch canvas := ResolveCanvas(data, masterData, slideW, slideH); canvas.Kind {
	case BackgroundUnknown:
		layoutMeta.BackgroundRef, layoutMeta.BackgroundMods = "", types.BackgroundColorModifiers{}
		layoutMeta.BackgroundUnknown = true
		layoutMeta.BackgroundBands = SampleCanvasBands(data, masterData, filename, masterPartPath, reader.ReadFile, themeColors, slideW, slideH)
	case BackgroundSolid:
		layoutMeta.BackgroundRef, layoutMeta.BackgroundMods = canvas.Ref, canvas.Mods
		// A picture drawn by a group of layout shapes under the title leaves
		// the page colour no description of what the text sits on
		// (go-slide-creator-0mosv).
		if art.TitleOnPicture(layoutMeta.Placeholders) {
			layoutMeta.BackgroundRef, layoutMeta.BackgroundMods = "", types.BackgroundColorModifiers{}
			layoutMeta.BackgroundUnknown = true
		}
	}
	// A gradient shape over most of a page that declares no background of its
	// own leaves the page colour no description either (go-slide-creator-v577l).
	if canvas := ResolveCanvas(data, masterData, slideW, slideH); canvas.Kind == BackgroundNone {
		if bands := SampleCanvasBands(data, masterData, filename, masterPartPath, reader.ReadFile, themeColors, slideW, slideH); bands != nil {
			layoutMeta.BackgroundRef, layoutMeta.BackgroundMods = "", types.BackgroundColorModifiers{}
			layoutMeta.BackgroundUnknown, layoutMeta.BackgroundBands = true, bands
		}
	}
	layoutMeta.BackgroundHex = ResolveBackgroundRefHexWithMods(layoutMeta.BackgroundRef, layoutMeta.BackgroundMods, themeColors)

	// Classify layout to populate tags
	ClassifyLayout(&layoutMeta)

	// Assign canonical roles so all consumers share one classification source:
	// per-placeholder intent role, then the layout's canonical type.
	for i := range layoutMeta.Placeholders {
		role, conf := ClassifyPlaceholderRole(layoutMeta.Placeholders[i], &layoutMeta)
		layoutMeta.Placeholders[i].Role = role
		layoutMeta.Placeholders[i].RoleConfidence = conf
	}
	layoutMeta.CanonicalType, layoutMeta.CanonicalConfidence = ClassifyLayoutCanonical(&layoutMeta)

	return layoutMeta, nil
}

// hasVerticalTextPlaceholder reports a layout whose title or main body carries
// rotated text: orient="vert", a bodyPr vert other than horz, or an xfrm turned
// a quarter turn. The layout's type attribute (vertTx, vertTitleAndTx) is not
// required: a template can draw the same thing under any name
// (go-slide-creator-i15ke). Only the title and the main body (the largest text
// placeholder) decide: a rotated side label, row label or thin rule that is a
// small text placeholder leaves the layout horizontal
// (go-slide-creator-mhj11). Footer chrome (date, footer, slide number) may be
// rotated without making the layout vertical.
func hasVerticalTextPlaceholder(shapes []shapeXML) bool {
	var largest *shapeXML
	var largestArea int64 = -1
	for i := range shapes {
		sp := &shapes[i]
		ph := sp.NonVisualProperties.Placeholder
		if ph == nil || !isTextContentPlaceholder(ph.Type) {
			continue
		}
		vertical := shapeTextIsVertical(sp)
		if vertical && (ph.Type == "title" || ph.Type == "ctrTitle") {
			return true
		}
		if area := shapeArea(sp); area > largestArea || (area == largestArea && vertical && !shapeTextIsVertical(largest)) {
			largest, largestArea = sp, area
		}
	}
	return largest != nil && shapeTextIsVertical(largest)
}

func isTextContentPlaceholder(t string) bool {
	switch t {
	case "title", "ctrTitle", "subTitle", "body", "obj", "":
		return true
	}
	return false
}

// shapeArea is the layout xfrm area of a shape; a shape that inherits its
// geometry from the master has no area to compare and ranks as the largest, so
// a rotated one is never ignored on missing data.
func shapeArea(sp *shapeXML) int64 {
	t := sp.ShapeProperties.Transform
	if t == nil || t.Extents == nil {
		return math.MaxInt64
	}
	return t.Extents.CX * t.Extents.CY
}

// shapeTextIsVertical reports rotated text on one placeholder shape.
func shapeTextIsVertical(sp *shapeXML) bool {
	ph := sp.NonVisualProperties.Placeholder
	// An explicit bodyPr vert decides the text direction; orient="vert" is
	// only the placeholder's declared kind (Muenster names a "Vertikaler
	// Textplatzhalter" whose bodyPr says vert="horz").
	explicitVert := ""
	if sp.TextBody != nil && sp.TextBody.BodyPr != nil {
		explicitVert = sp.TextBody.BodyPr.Vert
	}
	if explicitVert != "" && explicitVert != "horz" {
		return true
	}
	if explicitVert == "" && ph.Orient == "vert" {
		return true
	}
	if t := sp.ShapeProperties.Transform; t != nil {
		rot := ((t.Rot % 21600000) + 21600000) % 21600000
		return rot == 5400000 || rot == 16200000
	}
	return false
}

// footerChromeTypes are the OOXML placeholder types that make up a slide's
// footer chrome, in left-to-right reading order.
var footerChromeTypes = []string{"dt", "ftr", "sldNum"}

// resolveFooterRegions resolves the dt/ftr/sldNum chrome rectangles for a
// layout. A footer placeholder declared on the layout wins (its own xfrm, or
// the master's when it inherits); types the layout does not declare fall back
// to the slide master's placeholder of the same type, which is where the
// generator injects footers for such layouts. Regions with no usable extent
// are dropped.
func resolveFooterRegions(shapes []shapeXML, masterPositions map[string]*MasterTransform, layoutName string) []types.ChromeRegion {
	var regions []types.ChromeRegion
	for _, t := range footerChromeTypes {
		var bounds types.BoundingBox
		var rot int64
		found := false
		for i := range shapes {
			ph := shapes[i].NonVisualProperties.Placeholder
			if ph == nil || ph.Type != t {
				continue
			}
			bounds = ResolvePlaceholderBounds(shapes[i].ShapeProperties.Transform, ph, masterPositions, layoutName, i)
			rot = placeholderRot(shapes[i].ShapeProperties.Transform, ph, masterPositions)
			found = true
			break
		}
		if !found {
			if mt, ok := masterPositions["type:"+t]; ok && mt != nil {
				bounds = mt.ToBoundingBox()
				rot = mt.Rot
				found = true
			}
		}
		bounds = quarterTurnBounds(bounds, rot)
		if found && bounds.Width > 0 && bounds.Height > 0 {
			regions = append(regions, types.ChromeRegion{Type: t, X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: bounds.Height})
		}
	}
	return regions
}

// quarterTurnBounds returns the box a shape drawn rotated by rot (60000ths of
// a degree) covers: a 90 or 270 degree turn swaps width and height about the
// centre, so a footer rotated into a side strip reads as the tall narrow box
// it is rather than as a wide one at the stored offset (go-slide-creator-ktwr9).
func quarterTurnBounds(b types.BoundingBox, rot int64) types.BoundingBox {
	deg := ((rot/60000)%360 + 360) % 360
	if deg < 45 || deg >= 315 || (deg > 135 && deg < 225) {
		return b
	}
	cx, cy := b.X+b.Width/2, b.Y+b.Height/2
	return types.BoundingBox{X: cx - b.Height/2, Y: cy - b.Width/2, Width: b.Height, Height: b.Width}
}

// placeholderRot is the rotation (60000ths of a degree) a placeholder is drawn
// with: its own xfrm's, else the slide master's placeholder of that type.
func placeholderRot(tr *transformXML, ph *placeholderXML, masterPositions map[string]*MasterTransform) int64 {
	if tr != nil {
		return tr.Rot
	}
	if mt := LookupMasterPosition(masterPositions, ph); mt != nil {
		return mt.Rot
	}
	return 0
}

// extractLayoutID extracts the layout ID from the filename.
func extractLayoutID(filename string) string {
	// Extract slideLayoutN.xml -> N
	parts := strings.Split(filename, "/")
	if len(parts) > 0 {
		name := parts[len(parts)-1]
		return strings.TrimSuffix(name, ".xml")
	}
	return filename
}

// extractPlaceholders extracts placeholder information from shapes.
// layoutName is used for logging context when transform data is missing.
// masterPositions provides fallback transforms for placeholders that inherit from the master.
// masterFonts provides fallback font styles from the master's txStyles.
// fontResolver is used to resolve fonts from shapes and master.
func extractPlaceholders(shapes []shapeXML, layoutName string, masterPositions map[string]*MasterTransform, masterFonts *MasterFontStyles, fontResolver *MasterFontResolver, styles *InheritedTextStyles, clrMapOvr map[string]string) []types.PlaceholderInfo {
	var placeholders []types.PlaceholderInfo
	// Body/content placeholders written without an idx attribute default to
	// idx 0, colliding with the title and sorting ahead of the real first body.
	// Slot mapping orders content placeholders by idx, so an idx-less body_2
	// made "body_2" resolve onto "body" and silently overwrite the left column
	// (go-slide-creator-csclk.38). They are renumbered past the highest idx.
	var idxLess []int
	// Layout placeholders that repeat a type and idx, counted so each gets its
	// own inherited text style.
	seen := map[string]int{}

	for i, shape := range shapes {
		// Skip shapes without placeholder properties
		if shape.NonVisualProperties.Placeholder == nil {
			continue
		}

		ph := shape.NonVisualProperties.Placeholder

		// Determine placeholder type
		phType := determinePlaceholderType(ph.Type)

		// Extract bounds from transform with master position fallback
		bounds := ResolvePlaceholderBounds(
			shape.ShapeProperties.Transform,
			ph,
			masterPositions,
			layoutName,
			i,
		)
		bounds = quarterTurnBounds(bounds, placeholderRot(shape.ShapeProperties.Transform, ph, masterPositions))

		// Resolve font properties from shape → master hierarchy. Font size must
		// be known before estimating capacity so estimateMaxChars can scale by it.
		var fontFamily string
		var fontSize int
		var fontColor string
		var fontColorMods types.BackgroundColorModifiers
		if fontResolver != nil {
			if fontStyle := fontResolver.ResolvePlaceholderFonts(&shape, phType, masterFonts); fontStyle != nil {
				fontFamily = fontStyle.FontFamily
				fontSize = fontStyle.FontSize
				fontColor = fontStyle.FontColor
				fontColorMods = fontStyle.ColorMods
			}
		}

		// Estimate character capacity for text placeholders, scaled by font size.
		maxChars := 0
		if phType == types.PlaceholderTitle || phType == types.PlaceholderSubtitle || phType == types.PlaceholderBody || phType == types.PlaceholderContent {
			maxChars = estimateMaxChars(bounds, fontSize)
		}

		// Get placeholder index (defaults to 0 if not specified)
		idx := 0
		if ph.Index != nil {
			idx = *ph.Index
		}

		info := types.PlaceholderInfo{
			ID:            shape.NonVisualProperties.ConnectionNonVisual.Name,
			Type:          phType,
			Index:         idx,
			Bounds:        bounds,
			MaxChars:      maxChars,
			FontFamily:    fontFamily,
			FontSize:      fontSize,
			FontColor:     fontColor,
			FontColorMods: fontColorMods,
			FillStops:     placeholderFillStops(&shape, clrMapOvr),
			FillSolid:     shape.ShapeProperties.SolidFill != nil,
			FillGradient:  shape.ShapeProperties.GradientFill != nil,
		}
		applyInheritedPlaceholderText(&info, &shape, ph, phType, masterFonts)
		key := ph.Type + "|" + strconv.Itoa(idx) + "|" + strconv.FormatBool(ph.Index != nil)
		applyInheritedLevelStyles(&info, ph, seen[key], styles, clrMapOvr)
		seen[key]++
		if masterFonts != nil {
			info.BulletBaseLevel = masterFonts.FirstBulletLevel
		}
		if ph.Index == nil && (phType == types.PlaceholderBody || phType == types.PlaceholderContent) {
			idxLess = append(idxLess, len(placeholders))
		}
		placeholders = append(placeholders, info)
	}

	renumberIdxLess(placeholders, idxLess)

	return placeholders
}

// applyInheritedPlaceholderText fills a placeholder's title or body text
// defaults from the shape and the master text styles.
func applyInheritedPlaceholderText(info *types.PlaceholderInfo, shape *shapeXML, ph *placeholderXML, phType types.PlaceholderType, masterFonts *MasterFontStyles) {
	switch phType {
	case types.PlaceholderTitle:
		applyInheritedTitleText(info, shape, masterFonts, ph.Type != "ctrTitle")
	case types.PlaceholderSubtitle:
		if shape.TextBody != nil {
			info.InsetsEMU = declaredBodyInsets(shape.TextBody.BodyPr)
			info.SubtitleParagraphSizeHPt = subtitleParagraphSize(shape.TextBody.Paragraphs)
		}
	case types.PlaceholderBody, types.PlaceholderContent:
		applyInheritedBodyText(info, shape, masterFonts)
		info.NoAutofit = shape.TextBody != nil && shape.TextBody.BodyPr != nil &&
			(shape.TextBody.BodyPr.NoAutofit != nil || shape.TextBody.BodyPr.NoAutoFit != nil)
		if shape.TextBody != nil {
			info.InsetsEMU = declaredBodyInsets(shape.TextBody.BodyPr)
			info.GrowsWithText = shape.TextBody.BodyPr != nil && shape.TextBody.BodyPr.SpAutoFit != nil
			if ls := shape.TextBody.ListStyle; ls != nil && ls.Lvl1pPr != nil {
				info.BodyMarginLPt = float64(xmlInt64Attr(ls.Lvl1pPr.MarL)) / types.EMUPerPoint
			}
		}
	}
}

// renumberIdxLess gives each idx-less body placeholder a distinct idx past the
// highest one in use, in document order.
func renumberIdxLess(placeholders []types.PlaceholderInfo, idxLess []int) {
	if len(idxLess) > 0 {
		next := 0
		for _, ph := range placeholders {
			next = max(next, ph.Index)
		}
		for _, pos := range idxLess {
			next++
			placeholders[pos].Index = next
		}
	}
}

// determinePlaceholderType maps XML placeholder type to our type system.
func determinePlaceholderType(phType string) types.PlaceholderType {
	switch phType {
	case "title", "ctrTitle":
		return types.PlaceholderTitle
	case "subTitle":
		// Subtitle placeholder, typically used on title slides
		return types.PlaceholderSubtitle
	case "body":
		return types.PlaceholderBody
	case "pic":
		return types.PlaceholderImage
	case "chart":
		return types.PlaceholderChart
	case "tbl":
		return types.PlaceholderTable
	case "dt", "ftr", "sldNum", "hdr":
		// Non-content utility placeholders: date, footer, slide number, header
		return types.PlaceholderOther
	default:
		// Generic content placeholder for unlabeled or unknown types
		// This includes placeholders with no type attribute (idx only)
		return types.PlaceholderContent
	}
}

// estimateMaxChars estimates character capacity based on placeholder dimensions
// and the resolved font size (hundredths of a point; 0 means "unknown").
//
// Formula: MaxChars = (Width / CharWidthEMU) * (Height / LineHeightEMU) * 0.4
//
// The base constants assume an 18pt body font. Glyph width and line height both
// scale linearly with point size, so when fontSize is known both denominators
// are scaled by fontSize/1800. Without this, a decorative number frame rendered
// at ~200pt (e.g. a "Section Number" placeholder) is reported as fitting ~200
// characters instead of the ~2 it actually holds.
func estimateMaxChars(bounds types.BoundingBox, fontSize int) int {
	const (
		// Both constants derive from the same 18pt baseline: average glyph
		// advance ≈ 0.5em (9pt = 114300 EMU) and line height ≈ 1.2em
		// (21.6pt = 274320 EMU). Keeping them consistent matters once they are
		// scaled by font size below — a mismatched glyph-width model leaves
		// oversized decorative frames reporting several characters too many.
		baseCharWidthEMU  = 114300 // 0.5em (9pt) glyph advance at an 18pt font
		baseLineHeightEMU = 274320 // 1.2em (21.6pt) line height at an 18pt font
		baseFontSize      = 1800   // 18pt in hundredths-of-a-point (the constants' baseline)
		safetyFactor      = 0.4    // Safety factor for margins and padding
	)

	if bounds.Width == 0 || bounds.Height == 0 {
		return 0
	}

	charWidthEMU := float64(baseCharWidthEMU)
	lineHeightEMU := float64(baseLineHeightEMU)
	if fontSize > 0 {
		scale := float64(fontSize) / float64(baseFontSize)
		charWidthEMU *= scale
		lineHeightEMU *= scale
	}

	charsPerLine := float64(bounds.Width) / charWidthEMU
	lines := float64(bounds.Height) / lineHeightEMU

	maxChars := int(charsPerLine * lines * safetyFactor)

	// Sanity check - avoid unrealistic values
	if maxChars < 0 {
		return 0
	}
	if maxChars > 10000 {
		return 10000
	}

	return maxChars
}

// estimateCapacity calculates capacity estimates for a layout.
// Note: PlaceholderOther (date, footer, slide number) is excluded from capacity calculations.
func estimateCapacity(placeholders []types.PlaceholderInfo) types.CapacityEstimate {
	capacity := types.CapacityEstimate{}

	for _, ph := range placeholders {
		switch ph.Type {
		case types.PlaceholderImage:
			capacity.HasImageSlot = true
		case types.PlaceholderChart:
			capacity.HasChartSlot = true
		case types.PlaceholderBody, types.PlaceholderContent:
			// Both Body and Content placeholders can hold bullets/text
			// PlaceholderContent is used for templates with non-standard types (type="unknown")
			// Estimate bullets: roughly 1 bullet per 100 characters
			if ph.MaxChars > 0 {
				bullets := ph.MaxChars / 100
				if bullets > capacity.MaxBullets {
					capacity.MaxBullets = bullets
				}
			}
			// Estimate text lines: roughly 50 characters per line
			if ph.MaxChars > 0 {
				lines := ph.MaxChars / 50
				if lines > capacity.MaxTextLines {
					capacity.MaxTextLines = lines
				}
			}
			// PlaceholderOther (dt, ftr, sldNum, hdr) - intentionally excluded
		}
	}

	// Determine if text-heavy or visual-focused
	// Note: PlaceholderOther is excluded from this count as well
	textPlaceholders := 0
	visualPlaceholders := 0

	for _, ph := range placeholders {
		// Include PlaceholderContent as text placeholder since it often represents body content
		// Exclude PlaceholderOther (utility placeholders like date/footer/slide number)
		if ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderTitle || ph.Type == types.PlaceholderContent {
			textPlaceholders++
		}
		if ph.Type == types.PlaceholderImage || ph.Type == types.PlaceholderChart {
			visualPlaceholders++
		}
	}

	capacity.TextHeavy = textPlaceholders > 0 && visualPlaceholders == 0
	capacity.VisualFocused = visualPlaceholders > 0 && visualPlaceholders >= textPlaceholders

	return capacity
}

// XML structure definitions for parsing PPTX slide layouts

type slideLayoutXML struct {
	XMLName          xml.Name           `xml:"sldLayout"`
	Type             string             `xml:"type,attr"`
	ShowMasterShapes string             `xml:"showMasterSp,attr"`
	CommonSlideData  commonSlideDataXML `xml:"cSld"`
}

type commonSlideDataXML struct {
	Name      string       `xml:"name,attr"`
	ShapeTree shapeTreeXML `xml:"spTree"`
}

type shapeTreeXML struct {
	Shapes        []shapeXML        `xml:"sp"`
	GraphicFrames []graphicFrameXML `xml:"graphicFrame"`
}

// graphicFrameXML is a chart, table or diagram frame; only its placeholder
// marker is read.
type graphicFrameXML struct {
	Placeholder *placeholderXML `xml:"nvGraphicFramePr>nvPr>ph"`
}

// countStaticGraphicFrames counts the frames that are not placeholders.
func countStaticGraphicFrames(frames []graphicFrameXML) int {
	n := 0
	for _, f := range frames {
		if f.Placeholder == nil {
			n++
		}
	}
	return n
}

type shapeXML struct {
	NonVisualProperties nonVisualPropertiesXML `xml:"nvSpPr"`
	ShapeProperties     shapePropertiesXML     `xml:"spPr"`
	TextBody            *textBodyXML           `xml:"txBody"`
}

// textBodyXML represents the text body of a shape: body properties and the
// list styles used for font and paragraph extraction.
type textBodyXML struct {
	BodyPr     *bodyPrXML         `xml:"bodyPr"`
	ListStyle  *listStyleXML      `xml:"lstStyle"`
	Paragraphs []paragraphSizeXML `xml:"p"`
}

// paragraphSizeXML retains the sizes of the runs and the paragraph default
// in the same order that the generator looks up explicit subtitle sizes.
type paragraphSizeXML struct {
	Runs []struct {
		Properties struct {
			Size string `xml:"sz,attr"`
		} `xml:"rPr"`
	} `xml:"r"`
	Default struct {
		Size string `xml:"sz,attr"`
	} `xml:"pPr>defRPr"`
}

func subtitleParagraphSize(paragraphs []paragraphSizeXML) int {
	for _, paragraph := range paragraphs {
		for _, run := range paragraph.Runs {
			if size := xmlIntAttr(run.Properties.Size); size > 0 {
				return size
			}
		}
		if size := xmlIntAttr(paragraph.Default.Size); size > 0 {
			return size
		}
	}
	return 0
}

// bodyPrXML carries the text-body attributes the template analysis reads. The
// insets stay strings (see xmlInt64Attr) so a malformed value never fails a
// whole layout parse.
type bodyPrXML struct {
	Anchor string `xml:"anchor,attr"`
	LIns   string `xml:"lIns,attr"`
	TIns   string `xml:"tIns,attr"`
	RIns   string `xml:"rIns,attr"`
	BIns   string `xml:"bIns,attr"`
	Vert   string `xml:"vert,attr"`
	// NoAutofit / NoAutoFit mark a body that the layout fixes at its size: the
	// renderer never shrinks it (both spellings occur in the wild; the
	// generator honours both).
	NoAutofit *struct{} `xml:"noAutofit"`
	NoAutoFit *struct{} `xml:"noAutoFit"`
	SpAutoFit *struct{} `xml:"spAutoFit"`
}

// declaredBodyInsets is the left, top, right and bottom insets a layout bodyPr
// declares, the OOXML default on a side it leaves out; nil when it declares none.
func declaredBodyInsets(bp *bodyPrXML) *[4]int64 {
	if bp == nil || (bp.LIns == "" && bp.TIns == "" && bp.RIns == "" && bp.BIns == "") {
		return nil
	}
	in := [4]int64{91440, 45720, 91440, 45720}
	for i, v := range []string{bp.LIns, bp.TIns, bp.RIns, bp.BIns} {
		if strings.TrimSpace(v) != "" {
			in[i] = xmlInt64Attr(v)
		}
	}
	return &in
}

// listStyleXML represents list style with level paragraph properties.
// Used for font extraction from placeholder lstStyle.
type listStyleXML struct {
	Lvl1pPr *levelParagraphPropsXML `xml:"lvl1pPr"`
	Lvl2pPr *levelParagraphPropsXML `xml:"lvl2pPr"`
	Lvl3pPr *levelParagraphPropsXML `xml:"lvl3pPr"`
	Lvl4pPr *levelParagraphPropsXML `xml:"lvl4pPr"`
	Lvl5pPr *levelParagraphPropsXML `xml:"lvl5pPr"`
	Lvl6pPr *levelParagraphPropsXML `xml:"lvl6pPr"`
	Lvl7pPr *levelParagraphPropsXML `xml:"lvl7pPr"`
	Lvl8pPr *levelParagraphPropsXML `xml:"lvl8pPr"`
	Lvl9pPr *levelParagraphPropsXML `xml:"lvl9pPr"`
}

// levelParagraphPropsXML represents level paragraph properties with default run properties.
// Shared by layout parsing, style extraction and master font resolution.
type levelParagraphPropsXML struct {
	MarL    string              `xml:"marL,attr"`
	Indent  string              `xml:"indent,attr"`
	LnSpc   *spacingXML         `xml:"lnSpc"`
	SpcBef  *spacingXML         `xml:"spcBef"`
	SpcAft  *spacingXML         `xml:"spcAft"`
	BuNone  *struct{}           `xml:"buNone"`
	BuChar  *buCharXML          `xml:"buChar"`
	BuClr   *solidFillXML       `xml:"buClr"`
	BuSzPct *percentValXML      `xml:"buSzPct"`
	DefRPr  *defaultRunPropsXML `xml:"defRPr"`
}

// buCharXML is a bullet character.
type buCharXML struct {
	Char string `xml:"char,attr"`
}

// percentValXML is an element carrying one thousandths-of-a-percent val.
type percentValXML struct {
	Val int `xml:"val,attr"`
}

// defaultRunPropsXML represents default run properties with font attributes.
type defaultRunPropsXML struct {
	Size      int           `xml:"sz,attr"`
	Cap       string        `xml:"cap,attr"`
	Bold      string        `xml:"b,attr"`
	Italic    string        `xml:"i,attr"`
	Spc       string        `xml:"spc,attr"`
	Latin     *latinFontXML `xml:"latin"`
	SolidFill *solidFillXML `xml:"solidFill"`
}

// latinFontXML represents a Latin font typeface.
type latinFontXML struct {
	Typeface string `xml:"typeface,attr"`
}

// solidFillXML represents a solid fill with color.
type solidFillXML struct {
	SRGBColor   *srgbColorXML   `xml:"srgbClr"`
	SchemeColor *schemeColorXML `xml:"schemeClr"`
	InnerXML    []byte          `xml:",innerxml"`
}

// srgbColorXML represents an sRGB color value.
type srgbColorXML struct {
	Val string `xml:"val,attr"`
}

// schemeColorXML represents a scheme color reference.
type schemeColorXML struct {
	Val string `xml:"val,attr"`
}

type nonVisualPropertiesXML struct {
	ConnectionNonVisual connectionNonVisualXML `xml:"cNvPr"`
	Placeholder         *placeholderXML        `xml:"nvPr>ph"`
}

type connectionNonVisualXML struct {
	Name string `xml:"name,attr"`
}

type placeholderXML struct {
	Type   string `xml:"type,attr"`
	Index  *int   `xml:"idx,attr"`
	Orient string `xml:"orient,attr"`
}

type shapePropertiesXML struct {
	Transform    *transformXML    `xml:"xfrm"`
	SolidFill    *solidFillXML    `xml:"solidFill"`
	GradientFill *gradientFillXML `xml:"gradFill"`
}

type gradientFillXML struct {
	Stops []gradientStopXML `xml:"gsLst>gs"`
}

type gradientStopXML struct {
	Position    int             `xml:"pos,attr"`
	SRGBColor   *srgbColorXML   `xml:"srgbClr"`
	SchemeColor *schemeColorXML `xml:"schemeClr"`
	InnerXML    []byte          `xml:",innerxml"`
}

type transformXML struct {
	// Rot (60000ths of a degree), FlipH and FlipV are read from slide masters.
	Rot     int64       `xml:"rot,attr"`
	FlipH   bool        `xml:"flipH,attr"`
	FlipV   bool        `xml:"flipV,attr"`
	Offset  *offsetXML  `xml:"off"`
	Extents *extentsXML `xml:"ext"`
}

type offsetXML struct {
	X int64 `xml:"x,attr"`
	Y int64 `xml:"y,attr"`
}

type extentsXML struct {
	CX int64 `xml:"cx,attr"`
	CY int64 `xml:"cy,attr"`
}

// xmlInt64Attr parses an integer attribute, reading a malformed or empty one as 0.
func xmlInt64Attr(v string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
