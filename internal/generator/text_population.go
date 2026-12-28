package generator

import (
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

// populateShapeText sets text content in a shape based on the content item type.
// Returns an error if the content value is invalid for the specified type.
// masterBulletLevel specifies the first level with bullets from the slide master (-1 to auto-detect).
// themeFontName is the template's theme font used for text fitting measurements
// (e.g., "Franklin Gothic Book"). Pass "" to fall back to built-in metrics.
func populateShapeText(shape *shapeXML, item ContentItem, masterBulletLevel int, themeFontName string, autofitOpts ...autofitOption) error {
	ensureTextBody(shape)

	var err error
	// Template body styles vary widely (14pt to 32pt for identical bullets).
	// Let the authored content density choose the base size unless the author
	// supplied an explicit override. Titles and lead/evidence layouts carry
	// their own intentional hierarchy.
	if shouldNormalizeBodyTypography(shape, item) {
		autofitOpts = append(autofitOpts, withBodyTypography())
	}
	if item.FontSize > 0 {
		autofitOpts = append(autofitOpts, withAuthoredFontSize(item.FontSize))
	}
	if item.ParagraphSpace > 0 {
		autofitOpts = append(autofitOpts, withAuthoredParagraphSpace(item.ParagraphSpace))
	}
	switch item.Type {
	case ContentText:
		if isTitleShape(shape) || isTitlePlaceholder(item.PlaceholderID) {
			autofitOpts = append(autofitOpts, withTitleRole())
		}
		err = setTextParagraph(shape, item.PlaceholderID, item.Value, 2400, themeFontName, autofitOpts...) // 24pt cap (only if layout has no explicit sz)
	case ContentSectionTitle:
		if isTitleShape(shape) || isTitlePlaceholder(item.PlaceholderID) {
			autofitOpts = append(autofitOpts, withSectionTitleRole())
		}
		err = setTextParagraph(shape, item.PlaceholderID, item.Value, 0, themeFontName, autofitOpts...) // no ordinary-text cap; divider titles use the measured 28pt floor
	case ContentTitleSlideTitle:
		err = setTitleSlideTitle(shape, item.PlaceholderID, item.Value, themeFontName, autofitOpts...) // preserve template styling, add overflow protection
	case ContentBullets:
		value := item.Value
		if lines, isList := value.([]string); isList && item.Plain {
			value = plainBullets{Bullets: lines}
		}
		err = setBulletParagraphs(shape, item.PlaceholderID, value, masterBulletLevel, autofitOpts...)
	case ContentBodyAndBullets:
		err = setBodyAndBulletsParagraphs(shape, item.PlaceholderID, item.Value, masterBulletLevel, autofitOpts...)
	case ContentBodyAndLead:
		err = setBodyAndLeadParagraphs(shape, item.PlaceholderID, item.Value, masterBulletLevel, autofitOpts...)
	case ContentBulletGroups:
		err = setBulletGroupsParagraphs(shape, item.PlaceholderID, item.Value, masterBulletLevel, autofitOpts...)
	default:
		return fmt.Errorf("unsupported content type %s for placeholder %s", item.Type, item.PlaceholderID)
	}
	if err != nil {
		return err
	}
	if item.TextColor != "" {
		applyTextSchemeColor(shape, item.TextColor)
	}
	applyAuthoredAnchor(shape, item.VerticalAlign)
	if item.PullQuote {
		applyAttributionStyle(shape)
	}

	if item.linkMarker != "" {
		addLinkClick(shape, item)
	}

	return nil
}

// attributionSizeHPt and attributionAlpha set a pull quote's attribution line
// apart from the quotation: smaller, and the text colour at 70% so it reads as
// secondary on light and dark layouts alike (go-slide-creator-f3kp9).
const (
	attributionSizeHPt = "1600"
	attributionAlpha   = `<a:solidFill><a:schemeClr val="tx1"><a:alpha val="70000"/></a:schemeClr></a:solidFill>`
)

// applyAttributionStyle restyles the last of two or more paragraphs.
func applyAttributionStyle(shape *shapeXML) {
	if shape.TextBody == nil || len(shape.TextBody.Paragraphs) < 2 {
		return
	}
	last := &shape.TextBody.Paragraphs[len(shape.TextBody.Paragraphs)-1]
	for i := range last.Runs {
		r := &last.Runs[i]
		props := runPropertiesXML{Lang: "en-US"}
		if r.RunProperties != nil {
			props = *r.RunProperties // runs may share the template's properties
		}
		props.FontSize = attributionSizeHPt
		props.Inner = withRunFill(props.Inner, attributionAlpha)
		r.RunProperties = &props
	}
}

// ensureTextBody gives the shape a text body with its body properties and
// list style, keeping what the template already has.
func ensureTextBody(shape *shapeXML) {
	if shape.TextBody == nil {
		shape.TextBody = &textBodyXML{
			BodyProperties: &bodyPropertiesXML{},
			ListStyle:      &listStyleXML{},
			Paragraphs:     []paragraphXML{emptyParagraph()},
		}
		return
	}
	// Ensure required elements exist even if TextBody was already set
	if shape.TextBody.BodyProperties == nil {
		shape.TextBody.BodyProperties = &bodyPropertiesXML{}
	}
	if shape.TextBody.ListStyle == nil {
		shape.TextBody.ListStyle = &listStyleXML{}
	}
}

// addLinkClick makes every run of the shape a hyperlink to the item's link
// marker (a slide jump when the link names a slide).
func addLinkClick(shape *shapeXML, item ContentItem) {
	for i := range shape.TextBody.Paragraphs {
		for j := range shape.TextBody.Paragraphs[i].Runs {
			run := &shape.TextBody.Paragraphs[i].Runs[j]
			if run.RunProperties == nil {
				run.RunProperties = &runPropertiesXML{Lang: "en-US"}
			}
			click := `<a:hlinkClick r:id="` + item.linkMarker + `"`
			if item.Link != nil && item.Link.Slide > 0 {
				click += ` action="ppaction://hlinksldjump"`
			}
			run.RunProperties.Inner += click + `/>`
		}
	}
}

var textSolidFillPattern = regexp.MustCompile(`(?s)<a:solidFill>.*?</a:solidFill>`)

// applyTextSchemeColor pins a theme color to populated runs. Existing run
// fills must be removed first: OOXML permits only one fill child per rPr.
func applyTextSchemeColor(shape *shapeXML, scheme string) {
	if shape.TextBody == nil {
		return
	}
	fill := `<a:solidFill><a:schemeClr val="` + scheme + `"/></a:solidFill>`
	for pi := range shape.TextBody.Paragraphs {
		for ri := range shape.TextBody.Paragraphs[pi].Runs {
			run := &shape.TextBody.Paragraphs[pi].Runs[ri]
			if run.RunProperties == nil {
				run.RunProperties = &runPropertiesXML{Lang: "en-US"}
			}
			run.RunProperties.Inner = fill + textSolidFillPattern.ReplaceAllString(run.RunProperties.Inner, "")
		}
	}
}

// applyFontSizeOverride sets the sz attribute on all runs in the shape's text body
// and overrides lstStyle font sizes. fontSizeHPt is in hundredths of a point (e.g., 7200 = 72pt).
func applyFontSizeOverride(shape *shapeXML, fontSizeHPt int) {
	if shape.TextBody == nil {
		return
	}
	sz := fmt.Sprintf("%d", fontSizeHPt)
	for i := range shape.TextBody.Paragraphs {
		for j := range shape.TextBody.Paragraphs[i].Runs {
			r := &shape.TextBody.Paragraphs[i].Runs[j]
			if r.RunProperties == nil {
				r.RunProperties = &runPropertiesXML{Lang: "en-US"}
			}
			r.RunProperties.FontSize = sz
		}
	}
	// Also override lstStyle so inherited sizes don't compete.
	if shape.TextBody.ListStyle != nil && shape.TextBody.ListStyle.Inner != "" {
		replacement := fmt.Sprintf(`sz="%d"`, fontSizeHPt)
		shape.TextBody.ListStyle.Inner = szRegexp.ReplaceAllString(shape.TextBody.ListStyle.Inner, replacement)
	}
}

// setTextParagraph sets text paragraph(s) in the shape.
// It preserves paragraph and run properties from the layout template.
// Supports inline tag formatting: <b>bold</b>, <i>italic</i>, <u>underline</u>.
// If text contains "\n" (from blank-line-separated paragraphs),
// each segment is rendered as a separate OOXML paragraph.
//
// maxFontSizeHPt is the maximum allowed lstStyle font size in hundredths of a point.
// Pass 0 to skip the ordinary-text cap (section titles have their own fit policy).
// themeFontName is the template's theme font for text fitting measurements.
func setTextParagraph(shape *shapeXML, placeholderID string, value interface{}, maxFontSizeHPt int, themeFontName string, autofitOpts ...autofitOption) error {
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("invalid text value for placeholder %s", placeholderID)
	}
	if text == "" {
		shape.TextBody.Paragraphs = []paragraphXML{emptyParagraph()}
		return nil
	}

	// Extract template styling from existing paragraphs
	templatePProps, templateRProps := extractTemplateTextStyle(shape.TextBody.Paragraphs)

	// For body-only text (ContentText), ensure no bullet marker is shown.
	// Programmatic templates define bullet chars (buChar/buFont) in the body
	// placeholder's lstStyle which get inherited even at level 0. We must add
	// explicit buNone to suppress the bullet, similar to setBulletGroupsParagraphs.
	textPProps := templatePProps
	if !isTitleShape(shape) && !isTitlePlaceholder(placeholderID) && shape.levelDrawsBullet(templatePProps, 0) {
		textPProps = suppressBulletInParagraphProps(templatePProps)
	}

	// Alignment is never stated here: an explicit paragraph override of the
	// template is kept, an absent one inherits the layout/list/master's own.

	// Weight is inherited from the layout and master; only all-caps is stripped.
	if textPProps != nil && textPProps.Inner != "" {
		textPProps.Inner = stripDefRPrCaps(textPProps.Inner)
	}

	// Create paragraph(s) with preserved template styling.
	// Body text may contain multiple paragraphs separated by "\n".
	// A title or subtitle keeps the case of its number-unit tokens on
	// templates that set titles in capitals (go-slide-creator-3rg5f).
	headline := isHeadlineShape(shape, placeholderID)
	var paras []paragraphXML
	for _, seg := range strings.Split(text, "\n") {
		if seg == "" {
			continue
		}
		runs := createFormattedRuns(seg, templateRProps)
		if headline {
			runs = authoredCaseRuns(runs)
		}
		paras = append(paras, paragraphXML{
			Properties: textPProps,
			Runs:       runs,
		})
	}
	if len(paras) == 0 {
		shape.TextBody.Paragraphs = []paragraphXML{emptyParagraph()}
		return nil
	}
	shape.TextBody.Paragraphs = paras

	// Strip inherited all-caps from lstStyle (weight stays the template's own).
	stripLstStyleCaps(shape)

	if classifyShapeRole(shape) != RoleDisclosure {
		floorLstStyleFontSize(shape, 1200) // 12pt min for ordinary text
	}

	if maxFontSizeHPt == 0 {
		fitSectionTitle(shape, text, isTitleShape(shape) || isTitlePlaceholder(placeholderID))
	}

	// Replace spAutoFit (grow-box-to-fit-text) with nothing so normAutofit can be applied.
	// Decorative placeholders (e.g. section header layouts with
	// 350pt font) use spAutoFit which causes text to overflow below the slide boundary.
	replaceSpAutoFitWithNorm(shape)

	// Enforce text wrapping within placeholder bounds (prevents overflow into adjacent columns)
	enforceTextWrap(shape)

	// Enable autofit if text overflows (e.g. title routed to large-font body placeholder)
	opts := append([]autofitOption{withThemeFont(themeFontName)}, autofitOpts...)
	if isTitlePlaceholder(placeholderID) {
		// A content-layout title is authored text, not the template's short
		// prompt. Some templates explicitly set noAutofit on that prompt; keeping
		// it lets a long title spill into the pattern even when the boxes do not
		// overlap. Match the title-slide path's overflow protection.
		opts = append(opts, withNoAutofitOverride())
	}
	applySmartAutofitWithOptions(shape, opts...)

	return nil
}

// fitSectionTitle establishes prominence before applying the final width cap.
// Keeping this separate also makes the section-specific sizing order explicit:
// a later prominence boost must never undo the safe fit calculation.
func fitSectionTitle(shape *shapeXML, text string, isTitle bool) {
	boostSectionTitleFont(shape)

	widthEMU, _ := getShapeDimensions(shape)
	fontSizeHPt := extractFontSizeFromShape(shape)
	if widthEMU <= 0 || fontSizeHPt <= 0 {
		return
	}

	safeMax := maxFontForWordFit(text, widthEMU)
	// The shipped divider layouts reserve the other column for a large section
	// number. When the full heading fits at the 32pt readability floor, keep it
	// on one line so LibreOffice does not shift that adjacent number off-slide.
	// A heading that measures one line at the layout's size keeps that size: the
	// cap is for a heading that would wrap (go-slide-creator-tru6j).
	if singleLine := maxFontForSingleLineFit(text, widthEMU); singleLine >= 3200 && singleLine < safeMax && !sectionTitleFitsOneLine(shape, text, widthEMU, fontSizeHPt) {
		safeMax = singleLine
	}
	if isTitle && safeMax < SectionTitleMinHPt {
		safeMax = SectionTitleMinHPt
	}
	if safeMax <= 0 || fontSizeHPt <= safeMax {
		return
	}

	slog.Info("capping section title font to fit placeholder width",
		slog.Int("original_hpt", fontSizeHPt),
		slog.Int("capped_hpt", safeMax),
		slog.Int64("width_emu", widthEMU))
	capLstStyleFontSize(shape, safeMax)
}

// sectionTitleFitsOneLine reports whether text sets on one line at fontSizeHPt
// in the shape's width, measured: the single-line cap below is a character-count
// estimate and must not shrink a heading that really fits the layout's size.
func sectionTitleFitsOneLine(shape *shapeXML, text string, widthEMU int64, fontSizeHPt int) bool {
	m, err := textfit.MeasureRun(text, extractFontNameFromShape(shape), float64(fontSizeHPt)/100, widthEMU-2*91440, 0)
	return err == nil && m.Lines == 1
}

// setTitleSlideTitle replaces the text in a title slide's title/ctrTitle or
// subtitle placeholder while preserving the template's font size, alignment, and
// bold styling. Unlike setTextParagraph (used for body text), this function does NOT:
//   - Cap the font size (ctrTitle typically uses 40-60pt by design)
//   - Force left alignment (ctrTitle/subtitle use the template's alignment)
//   - Strip bold/caps from lstStyle (template styling is intentional)
//
// It DOES apply overflow protection so a long title or subtitle scales (and, for
// the subtitle role, truncates) to stay within its placeholder band instead of
// overflowing and overlapping the adjacent title/subtitle:
//   - normAutofit shrink-to-fit, which is non-destructive when the text already
//     fits (fontScale stays at 100%), so the template's large title font is
//     preserved for normal-length titles.
//   - For the subtitle role (a non-title placeholder), wrap-aware truncation to
//     maxSubtitleLines, since subtitle bands are short.
//
// Run-property font sizes are preserved so the autofit pass measures the same
// size that is rendered (see go-slide-creator-waic); extractFontSizeFromShape
// falls back to the lstStyle size when the run carries no explicit sz.
//
// Supports inline tag formatting: <b>bold</b>, <i>italic</i>, <u>underline</u>.
func setTitleSlideTitle(shape *shapeXML, placeholderID string, value interface{}, themeFontName string, autofitOpts ...autofitOption) error {
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("invalid text value for placeholder %s", placeholderID)
	}
	if text == "" {
		shape.TextBody.Paragraphs = []paragraphXML{emptyParagraph()}
		return nil
	}

	// Extract template styling from existing paragraphs
	templatePProps, templateRProps := extractTemplateTextStyle(shape.TextBody.Paragraphs)

	// Subtitle role: the placeholder is not the title/ctrTitle. Subtitle bands are
	// short (~1 line tall), so truncate a long subtitle to a small line budget at
	// its own font size so it does not push past its band and collide with the
	// title. The title/ctrTitle is left untruncated; its large font is instead
	// scaled to fit by the autofit pass below.
	if !isTitlePlaceholder(placeholderID) {
		widthEMU, _ := getShapeDimensions(shape)
		fontSizeHPt := extractFontSizeFromShape(shape)
		if fontSizeHPt == 0 {
			fontSizeHPt = 2400 // 24pt typical subtitle default
		}
		// The autofit pass below shrinks the subtitle down to its floor, so cut
		// words only when the text would not fit the line budget even there;
		// an ellipsis on a subtitle that autofit could have drawn in full is
		// silent content loss (go-slide-creator-ssrus).
		floorHPt := fontSizeHPt * textfit.DefaultMinFontScalePct / 100
		truncated := truncateTextToMaxLines(text, widthEMU, floorHPt, themeFontName)
		if truncated != text {
			slog.Info("truncated long title-slide subtitle to fit max lines",
				slog.String("placeholder", placeholderID),
				slog.Int("max_lines", maxSubtitleLines),
				slog.Int("original_runes", len([]rune(text))),
				slog.Int("truncated_runes", len([]rune(truncated))))
			text = truncated
		}
	}

	// Preserve the template's paragraph properties (alignment, spacing, etc.)
	// without forcing left alignment. ctrTitle placeholders don't have bullets,
	// so buNone is unnecessary there; a subtitle placeholder that declares no
	// bullet choice of its own inherits the master's body bullet, which a
	// cover line must not show (go-slide-creator-t9e8b).
	// A subtitle remapped onto a body placeholder (the layout has no subTitle
	// slot) is a one-line cover text, not a list item: the body's own declared
	// bullet and hanging indent belong to its list role, so they are removed
	// as well (go-slide-creator-gyl94).
	remappedToBody := !isTitlePlaceholder(placeholderID) && isBodyHostPlaceholder(shape)
	if !isTitlePlaceholder(placeholderID) && (remappedToBody || !declaresBulletChoice(templatePProps, shape.TextBody.ListStyle)) {
		algn := ""
		if templatePProps != nil {
			algn = templatePProps.Algn
		}
		if remappedToBody && templatePProps != nil {
			cloned := *templatePProps
			cloned.Inner = bulletMarkupRe.ReplaceAllString(cloned.Inner, "")
			templatePProps = &cloned
		}
		templatePProps = suppressBulletInParagraphProps(templatePProps)
		templatePProps.Algn = algn
	}
	var paras []paragraphXML
	for _, seg := range strings.Split(text, "\n") {
		if seg == "" {
			continue
		}
		// "€2.2m" must not become "€2.2M" on an all-caps title
		// (go-slide-creator-3rg5f).
		runs := authoredCaseRuns(createFormattedRuns(seg, templateRProps))
		paras = append(paras, paragraphXML{
			Properties: templatePProps,
			Runs:       runs,
		})
	}
	if len(paras) == 0 {
		shape.TextBody.Paragraphs = []paragraphXML{emptyParagraph()}
		return nil
	}
	shape.TextBody.Paragraphs = paras

	// Do NOT strip bold, caps, or cap font size — preserve template styling.
	//
	// DO add overflow protection: strip grow-to-fit (spAutoFit), enforce wrapping,
	// and apply smart autofit so a long title or subtitle scales down to fit its
	// band instead of overflowing into the adjacent placeholder. normAutofit is
	// non-destructive when the text already fits, and applySmartAutofit respects an
	// explicit template <a:noAutofit/> directive.
	replaceSpAutoFitWithNorm(shape)
	enforceTextWrap(shape)
	opts := append([]autofitOption{withThemeFont(themeFontName)}, autofitOpts...)
	if isTitlePlaceholder(placeholderID) {
		// Closing layouts commonly declare noAutofit for their short prompt text.
		// Authored statements can wrap above a bottom-anchored title box and cross
		// the template's top band, so populated display titles always get measured
		// overflow protection. A short title measures at 100% and stays unchanged.
		opts = append(opts, withNoAutofitOverride())
	}
	applySmartAutofitWithOptions(shape, opts...)

	return nil
}

// maxBulletNestingLevel is the deepest OOXML level an authored indent maps to.
// The slide master defines nine, but past the fourth the glyphs and sizes stop
// being distinguishable on a projected slide, and BULLET_NESTING_DEEP has
// already told the author that two is the readable limit.
const maxBulletNestingLevel = 4

// bulletNestingLevels reads each bullet's leading-whitespace depth and returns
// the depths alongside the bullet text with that whitespace removed.
func bulletNestingLevels(bullets []string) ([]int, []string) {
	depths := make([]int, len(bullets))
	stripped := make([]string, len(bullets))
	for i, b := range bullets {
		depths[i], stripped[i] = pptx.BulletIndentDepth(b)
	}
	return depths, stripped
}

// bulletParagraphLevel maps an authored indent depth onto an OOXML paragraph
// level, starting from the first bullet-enabled level of the layout.
func bulletParagraphLevel(baseLevel, depth int) int {
	level := baseLevel + depth
	if level > maxBulletNestingLevel {
		return maxBulletNestingLevel
	}
	if level < 0 {
		return 0
	}
	return level
}

// resolveBulletLevel picks the level bullets are written at:
//  1. masterBulletLevel when valid (>=0), from the slide master;
//  2. otherwise the first bullet-enabled level of the layout's styles;
//  3. otherwise level 0.
func resolveBulletLevel(templateStyles []bulletLevelStyle, masterBulletLevel int) int {
	bulletLevel := masterBulletLevel
	if bulletLevel < 0 {
		bulletLevel = findFirstBulletLevel(templateStyles)
	}
	if bulletLevel < 0 {
		bulletLevel = 0
	}
	return bulletLevel
}

// bulletListParagraphs builds one paragraph per bullet text at the level its
// indent depth asks for, with auto/typed numbering or plain-list handling
// applied as setBulletParagraphs decided.
func bulletListParagraphs(shape *shapeXML, texts []string, depths []int, templateStyles []bulletLevelStyle, bulletLevel int, hasHeader, plain, numbered bool, numberStart int) []paragraphXML {
	paragraphs := make([]paragraphXML, len(texts))
	for i, bullet := range texts {
		// Each bullet renders at the level its indent asks for, so a nested
		// bullet picks up the master's smaller size and secondary glyph
		// instead of the parent's.
		pProps, rProps := getBulletStyleForLevel(templateStyles, bulletParagraphLevel(bulletLevel, depths[i]))
		switch {
		case numbered && numberStart == 1:
			applyAutoNumbering(pProps)
		case numbered:
			applyTypedNumbering(pProps)
		}
		lvl := bulletParagraphLevel(bulletLevel, depths[i])
		// One flat line is not a list the author asked for: where its layout
		// level draws no glyph the line stays plain, as the layout set it
		// (go-slide-creator-woreu).
		singleLine := len(texts) == 1 && depths[i] == 0 && !hasHeader
		if plain {
			pProps = plainListParagraph(pProps, depths[i])
		} else if (!numbered || numberStart == 1) && !(singleLine && !shape.levelDrawsBullet(pProps, lvl)) {
			// A typed-number paragraph asked for no glyph: marking it would
			// put the template's bullet back beside the author's number.
			pProps = markListParagraph(shape, pProps, bulletParagraphLevel(bulletLevel, depths[i]))
		}

		// Parse inline tag formatting and create runs
		runs := createFormattedRuns(bullet, rProps)

		paragraphs[i] = paragraphXML{
			Properties: pProps,
			Runs:       runs,
		}
	}
	return paragraphs
}

// setBulletParagraphs sets multiple bullet paragraphs in the shape.
// It preserves paragraph and run properties from the layout template.
// masterBulletLevel specifies the first level with bullets from the slide master (-1 to auto-detect).
func setBulletParagraphs(shape *shapeXML, placeholderID string, value interface{}, masterBulletLevel int, autofitOpts ...autofitOption) error {
	header := ""
	plain := false
	if p, isPlain := value.(plainBullets); isPlain {
		plain, value = true, p.Bullets
	}
	if headed, isHeaded := value.(columnHeaderBullets); isHeaded {
		header, value = headed.Header, headed.Bullets
	}
	bullets, ok := value.([]string)
	if !ok {
		return fmt.Errorf("invalid bullets value for placeholder %s", placeholderID)
	}
	if len(bullets) == 0 {
		shape.TextBody.Paragraphs = []paragraphXML{emptyParagraph()}
		return nil
	}

	// Extract template styling from existing paragraphs (one per level)
	templateStyles := extractBulletTemplateStyles(shape.TextBody.Paragraphs)

	bulletLevel := resolveBulletLevel(templateStyles, masterBulletLevel)

	// Leading whitespace is the author asking for a sub-bullet. Read the depth
	// and strip the whitespace BEFORE anything else looks at the text, so the
	// numbered-list detector sees "1. Step" rather than "\t1. Step"
	// (go-slide-creator-gyfl).
	depths, stripped := bulletNestingLevels(bullets)

	// An ordered list the author typed as "1. …", "2. …" is rendered with OOXML
	// auto-numbering and the typed prefixes removed, so it shows one marker
	// rather than the layout's glyph beside the author's number
	// (go-slide-creator-6or2).
	// An ordered list that starts above 1 (steps continued from the previous
	// slide) keeps its typed numbers and drops the layout's glyph instead
	// (go-slide-creator-zdzk2).
	texts, numberStart, numbered := NumberedListStart(stripped)
	if plain {
		// plain: true asks for the lines as typed, with no glyph or number.
		numbered = false
	}
	if !numbered || numberStart != 1 {
		texts = stripped
	}

	paragraphs := bulletListParagraphs(shape, texts, depths, templateStyles, bulletLevel, header != "", plain, numbered, numberStart)
	if numbered && numberStart == 1 {
		hangAutoNumbering(paragraphs, shape.TextBody.ListStyle)
	}
	unmarkNestedUnderUnmarkedBase(paragraphs, shape.TextBody.ListStyle, bulletLevel)
	if header != "" {
		paragraphs = append([]paragraphXML{columnHeaderParagraph(header, templateStyles, bulletLevel)}, paragraphs...)
	}
	shape.TextBody.Paragraphs = paragraphs

	// Strip inherited all-caps from lstStyle (weight stays the template's own).
	stripLstStyleCaps(shape)

	// Set a minimum base font size so normAutofit scaling doesn't produce
	// illegibly small text. Dense lists (12+) use 10pt floor instead of 12pt
	// to give the autofit algorithm more room, while keeping the effective
	// minimum (base × fontScale) above the ~10pt readability threshold.
	if len(bullets) >= 12 {
		floorLstStyleFontSize(shape, 1000) // 10pt min for very dense lists
	} else {
		floorLstStyleFontSize(shape, 1200) // 12pt min
	}

	// Replace spAutoFit (grow-box-to-fit-text) with nothing so normAutofit can be applied.
	replaceSpAutoFitWithNorm(shape)

	// Enforce text wrapping within placeholder bounds (prevents overflow into adjacent columns)
	enforceTextWrap(shape)

	// Enable autofit for dense content to prevent overflow.
	// For dense bullet lists (10+ items), use a reduced readability threshold
	// but still enforce a floor that keeps text above ~10pt effective size.
	// Previous thresholds (25%/35% for 12+ items) allowed text to shrink to
	// ~8-9pt which is near the projection readability limit. The raised
	// thresholds trigger trimForReadability to drop trailing bullets with "…"
	// rather than rendering all bullets at an illegibly small size.
	if floor, minPct := AutofitDensityPolicy(len(bullets)); minPct > 0 {
		opts := append([]autofitOption{withReadabilityMinScale(floor), withMinFontScalePct(minPct)}, autofitOpts...)
		applySmartAutofitWithOptions(shape, opts...)
	} else {
		applySmartAutofitWithOptions(shape, autofitOpts...)
	}

	// Preserve native vertical alignment: paragraph count does not measure ink
	// height or the intended relationship between the title and body.

	return nil
}

// bodyParagraphs renders the lead body text of a body_and_bullets value as
// bold paragraphs without a bullet marker.
func bodyParagraphs(content BodyAndBulletsContent, templateStyles []bulletLevelStyle) []paragraphXML {
	var paragraphs []paragraphXML
	// Add body text as paragraph(s) (using level 0 style without bullet).
	// Body may contain multiple paragraphs separated by "\n" (from blank lines
	// in the source markdown). Each is rendered as a separate OOXML paragraph.
	if content.Body != "" {
		for _, bodyPara := range strings.Split(content.Body, "\n") {
			if bodyPara == "" {
				continue
			}
			_, rProps := getBulletStyleForLevel(templateStyles, 0)
			runs := createFormattedRuns(bodyPara, rProps)
			// Body text acts as a section header: render bold in the
			// template's body (minor) font. Any latin typeface on the
			// template's level-0 run style is kept; otherwise the font is
			// inherited from the placeholder / theme (+mn-lt). Never force a
			// literal font family here — it breaks template fidelity.
			for i := range runs {
				if runs[i].RunProperties == nil {
					runs[i].RunProperties = &runPropertiesXML{Lang: "en-US"}
				}
				if !content.InheritLead {
					runs[i].RunProperties.Bold = "1"
				}
			}
			paragraphs = append(paragraphs, paragraphXML{
				// Suppress bullet marker and hanging indent on body text.
				Properties: noBulletParagraphProps(""),
				Runs:       runs,
			})
		}
	}
	return paragraphs
}

// bodyBulletParagraphs renders the bullets of a body_and_bullets value, each at
// the level its own indent asks for.
func bodyBulletParagraphs(shape *shapeXML, content BodyAndBulletsContent, templateStyles []bulletLevelStyle, bulletLevel int) []paragraphXML {
	var paragraphs []paragraphXML
	// Add bullet paragraphs, each at the level its own indent asks for.
	for _, bullet := range content.Bullets {
		depth, text := pptx.BulletIndentDepth(bullet)
		pProps, rProps := getBulletStyleForLevel(templateStyles, bulletParagraphLevel(bulletLevel, depth))
		// A list the author asked for shows the template's bullet where its
		// level draws none (a designer layout set in plain paragraphs);
		// plain: true keeps the lines glyph-free.
		if content.Plain {
			pProps = plainListParagraph(pProps, depth)
		} else {
			pProps = markListParagraph(shape, pProps, bulletParagraphLevel(bulletLevel, depth))
		}
		// Parse inline tag formatting and create runs
		runs := createFormattedRuns(text, rProps)
		paragraphs = append(paragraphs, paragraphXML{
			Properties: pProps,
			Runs:       runs,
		})
	}
	return paragraphs
}

// trailingBodyParagraphs renders the text after the bullets of a
// body_and_bullets value as paragraphs without a bullet marker.
func trailingBodyParagraphs(trailing string, templateStyles []bulletLevelStyle) []paragraphXML {
	var paragraphs []paragraphXML
	// Add trailing body text after bullets (using level 0 style without bullet).
	// TrailingBody may contain multiple paragraphs separated by "\n".
	if trailing != "" {
		for j, trailingPara := range strings.Split(trailing, "\n") {
			if trailingPara == "" {
				continue
			}
			_, rProps := getBulletStyleForLevel(templateStyles, 0)
			runs := createFormattedRuns(trailingPara, rProps)
			// First trailing paragraph gets extra spcBef for visual separation
			// from preceding bullets. Subsequent paragraphs use no extra spacing.
			extraInner := ""
			if j == 0 {
				extraInner = `<a:spcBef><a:spcPts val="2400"/></a:spcBef>`
			}
			paragraphs = append(paragraphs, paragraphXML{
				Properties: noBulletParagraphProps(extraInner),
				Runs:       runs,
			})
		}
	}
	return paragraphs
}

// setBodyAndBulletsParagraphs sets a body paragraph followed by bullet paragraphs.
// The body text appears without a bullet marker, followed by bullet points.
// It preserves paragraph and run properties from the layout template.
// masterBulletLevel specifies the first level with bullets from the slide master (-1 to auto-detect).
func setBodyAndBulletsParagraphs(shape *shapeXML, placeholderID string, value interface{}, masterBulletLevel int, autofitOpts ...autofitOption) error {
	content, ok := value.(BodyAndBulletsContent)
	if !ok {
		return fmt.Errorf("invalid body_and_bullets value for placeholder %s", placeholderID)
	}

	// Extract template styling from existing paragraphs
	templateStyles := extractBulletTemplateStyles(shape.TextBody.Paragraphs)

	bulletLevel := resolveBulletLevel(templateStyles, masterBulletLevel)

	paragraphs := bodyParagraphs(content, templateStyles)
	paragraphs = append(paragraphs, bodyBulletParagraphs(shape, content, templateStyles, bulletLevel)...)
	paragraphs = append(paragraphs, trailingBodyParagraphs(content.TrailingBody, templateStyles)...)

	unmarkNestedUnderUnmarkedBase(paragraphs, shape.TextBody.ListStyle, bulletLevel)
	shape.TextBody.Paragraphs = paragraphs

	// Strip inherited all-caps from lstStyle (weight stays the template's own).
	stripLstStyleCaps(shape)

	// Set a minimum base font size for dense lists (see setBulletParagraphs).
	totalBullets := len(content.Bullets)
	if totalBullets >= 12 {
		floorLstStyleFontSize(shape, 1000) // 10pt min for very dense lists
	} else {
		floorLstStyleFontSize(shape, 1200) // 12pt min
	}

	// Replace spAutoFit (grow-box-to-fit-text) with nothing so normAutofit can be applied.
	replaceSpAutoFitWithNorm(shape)

	// Enforce text wrapping within placeholder bounds (prevents overflow into adjacent columns)
	enforceTextWrap(shape)

	// Enable autofit for dense content to prevent overflow.
	// Raised readability thresholds (from 25%/35%) to keep effective font
	// size above ~10pt — prefer trimming trailing bullets over tiny text.
	if totalBullets >= 12 {
		opts := append([]autofitOption{withReadabilityMinScale(45000), withMinFontScalePct(45)}, autofitOpts...)
		applySmartAutofitWithOptions(shape, opts...)
	} else if totalBullets >= 10 {
		opts := append([]autofitOption{withReadabilityMinScale(50000), withMinFontScalePct(50)}, autofitOpts...)
		applySmartAutofitWithOptions(shape, opts...)
	} else {
		applySmartAutofitWithOptions(shape, autofitOpts...)
	}

	// Keep the template's vertical anchor for the complete heading/body group.

	return nil
}

// setBodyAndLeadParagraphs renders a lead-in paragraph (thesis) followed by
// supporting bullets (evidence). The bullets follow the same density policy
// as plain bullets (BodySizeForDensity, go-slide-creator-q4zjj); the lead is
// bold, has no bullet marker and sits one scale step (2pt, never under 16pt)
// above the bullets. Autofit scales both uniformly, keeping the ratio.
func setBodyAndLeadParagraphs(shape *shapeXML, placeholderID string, value interface{}, masterBulletLevel int, autofitOpts ...autofitOption) error {
	content, ok := value.(BodyAndLeadContent)
	if !ok {
		return fmt.Errorf("invalid body_and_lead value for placeholder %s", placeholderID)
	}

	// Extract template styling from existing paragraphs
	templateStyles := extractBulletTemplateStyles(shape.TextBody.Paragraphs)

	// Determine the bullet level to use
	bulletLevel := masterBulletLevel
	if bulletLevel < 0 {
		bulletLevel = findFirstBulletLevel(templateStyles)
	}
	if bulletLevel < 0 {
		bulletLevel = 0
	}

	var paragraphs []paragraphXML

	// Lead-in paragraph: bold, no bullet. Its size is set from the bullets'
	// resolved size during autofit (applyLeadParagraphSizes).
	leadParagraphs := 0
	if content.Lead != "" {
		_, rProps := getBulletStyleForLevel(templateStyles, 0)
		runs := createFormattedRuns(content.Lead, rProps)
		for i := range runs {
			if runs[i].RunProperties == nil {
				runs[i].RunProperties = &runPropertiesXML{Lang: "en-US"}
			}
			runs[i].RunProperties.Bold = "1"
			runs[i].RunProperties.FontSize = ""
		}
		leadParagraphs = 1
		paragraphs = append(paragraphs, paragraphXML{
			Properties: noBulletParagraphProps(`<a:spcAft><a:spcPts val="600"/></a:spcAft>`),
			Runs:       runs,
		})
	}

	// Supporting bullets with bullet markers, each at the level its own
	// indent asks for, sized by the body density policy.
	for _, bullet := range content.Bullets {
		depth, text := pptx.BulletIndentDepth(bullet)
		pProps, rProps := getBulletStyleForLevel(templateStyles, bulletParagraphLevel(bulletLevel, depth))
		runs := createFormattedRuns(text, rProps)
		paragraphs = append(paragraphs, paragraphXML{
			Properties: pProps,
			Runs:       runs,
		})
	}

	unmarkNestedUnderUnmarkedBase(paragraphs, shape.TextBody.ListStyle, bulletLevel)
	shape.TextBody.Paragraphs = paragraphs

	// Strip inherited all-caps from lstStyle
	stripLstStyleCaps(shape)

	// 12pt floor
	floorLstStyleFontSize(shape, 1200)

	// Replace spAutoFit with normAutofit
	replaceSpAutoFitWithNorm(shape)
	enforceTextWrap(shape)
	opts := append([]autofitOption{withLeadParagraphs(leadParagraphs)}, autofitOpts...)
	applySmartAutofitWithOptions(shape, opts...)

	return nil
}

// setBulletGroupsParagraphs sets paragraphs for grouped bullets with section headers.
// Each group's header is rendered at level 0 (no bullet marker), and bullets at level 1+.
// This preserves the hierarchical structure where bold text serves as section headers.
// masterBulletLevel specifies the first level with bullets from the slide master (-1 to auto-detect).
func setBulletGroupsParagraphs(shape *shapeXML, placeholderID string, value interface{}, masterBulletLevel int, autofitOpts ...autofitOption) error {
	content, ok := value.(BulletGroupsContent)
	if !ok {
		return fmt.Errorf("invalid bullet_groups value for placeholder %s", placeholderID)
	}

	if len(content.Groups) == 0 && content.Body == "" {
		shape.TextBody.Paragraphs = []paragraphXML{emptyParagraph()}
		return nil
	}

	// Extract template styling from existing paragraphs
	templateStyles := extractBulletTemplateStyles(shape.TextBody.Paragraphs)

	bulletLevel := resolveBulletLevel(templateStyles, masterBulletLevel)

	var paragraphs []paragraphXML

	// For dense layouts (≥3 groups), merge group body into header to reduce
	// paragraph count and prevent excessive font scaling. Spacing is explicit
	// on every group paragraph (go-slide-creator-b1vkj) so groups read by
	// proximity whatever the master declares: see bulletGroupSpacingFor.
	denseGroups := len(content.Groups) >= 3 && !content.Stacked
	spacing := bulletGroupSpacingFor(len(content.Groups))
	// An authored paragraph_space widens the space before each group, so a
	// short summary in a tall placeholder fills it (go-slide-creator-rb3e5).
	var authored autofitConfig
	for _, o := range autofitOpts {
		o(&authored)
	}
	spacing.GroupBef = max(spacing.GroupBef, authored.authoredSpaceHPt)

	// Add intro body paragraph(s) before groups.
	// Body is always the text preceding the first section header/bullets in the
	// markdown source (populated by extractBodySplit), so it renders first.
	// Body may contain multiple paragraphs separated by "\n".
	if content.Body != "" {
		for _, bodyPara := range strings.Split(content.Body, "\n") {
			if bodyPara == "" {
				continue
			}
			_, rProps := getBulletStyleForLevel(templateStyles, 0)
			runs := createFormattedRuns(bodyPara, rProps)
			paragraphs = append(paragraphs, paragraphXML{
				Properties: noBulletParagraphProps(""),
				Runs:       runs,
			})
		}
	}

	for i, group := range content.Groups {
		// The first group opens the box flush unless an intro body precedes it.
		first := i == 0 && len(paragraphs) == 0
		paragraphs = append(paragraphs, buildGroupParagraphs(group, denseGroups, spacing, first, bulletLevel, templateStyles)...)
	}

	// Add trailing body paragraph(s) if present (rendered without bullet marker).
	// TrailingBody may contain multiple paragraphs separated by "\n".
	if content.TrailingBody != "" {
		for j, trailingPara := range strings.Split(content.TrailingBody, "\n") {
			if trailingPara == "" {
				continue
			}
			_, rProps := getBulletStyleForLevel(templateStyles, 0)
			runs := createFormattedRuns(trailingPara, rProps)
			extraInner := ""
			if j == 0 {
				extraInner = `<a:spcBef><a:spcPts val="2400"/></a:spcBef>`
			}
			paragraphs = append(paragraphs, paragraphXML{
				Properties: noBulletParagraphProps(extraInner),
				Runs:       runs,
			})
		}
	}

	shape.TextBody.Paragraphs = paragraphs

	// Strip inherited all-caps from lstStyle (weight stays the template's own).
	stripLstStyleCaps(shape)

	floorLstStyleFontSize(shape, 1200) // 12pt min

	// Replace spAutoFit (grow-box-to-fit-text) with nothing so normAutofit can be applied.
	replaceSpAutoFitWithNorm(shape)

	// Enforce text wrapping within placeholder bounds (prevents overflow into adjacent columns)
	enforceTextWrap(shape)

	// Enable autofit for dense content to prevent overflow.
	// For bullet groups, use a much lower readability threshold to preserve
	// all authored groups rather than trimming for larger font.
	// The user explicitly created N groups; losing one is worse than smaller text.
	// 5+ groups: effectively disable readability trimming (20%), allow font down to 40%.
	// 4 groups: moderate threshold (35%), allow font down to 45%.
	if len(content.Groups) >= 5 {
		opts := append([]autofitOption{withReadabilityMinScale(20000), withMinFontScalePct(40)}, autofitOpts...)
		applySmartAutofitWithOptions(shape, opts...)
	} else if len(content.Groups) >= 4 {
		opts := append([]autofitOption{withReadabilityMinScale(35000), withMinFontScalePct(45)}, autofitOpts...)
		applySmartAutofitWithOptions(shape, opts...)
	} else {
		applySmartAutofitWithOptions(shape, autofitOpts...)
	}

	return nil
}

// bulletGroupSpacing is the explicit paragraph spacing (hundredths of a
// point) of a bullet_groups body. Gestalt proximity: the space before a
// group (GroupBef) is at least 1.5x the space between bullets (BulletBef),
// and the space between a header and its first bullet (FirstBef) is less
// than the space between bullets, so each header binds to the group below it
// (go-slide-creator-b1vkj). Every group paragraph carries spcAft 0 so a
// master's lvl1 spcAft cannot push the first bullet away from its header.
type bulletGroupSpacing struct {
	GroupBef  int
	BulletBef int
	FirstBef  int
}

// bulletGroupSpacingFor returns the spacing for n groups: dense layouts
// tighten every gap proportionally so all groups still fit.
func bulletGroupSpacingFor(n int) bulletGroupSpacing {
	switch {
	case n >= 5:
		return bulletGroupSpacing{GroupBef: 600, BulletBef: 300, FirstBef: 100}
	case n >= 3:
		return bulletGroupSpacing{GroupBef: 1200, BulletBef: 400, FirstBef: 200}
	default:
		return bulletGroupSpacing{GroupBef: 1800, BulletBef: 600, FirstBef: 300}
	}
}

// bulletGroupSubMarL is the cap on a group sub-bullet's text indent from the
// header's left edge (24pt); bulletGroupDepthMarL is the extra indent per
// nested depth; the glyph hangs bulletGroupHang to the left of the text.
const (
	bulletGroupSubMarL   = 304800
	bulletGroupDepthMarL = 228600
	bulletGroupHang      = 177800
)

// spacingXML returns explicit spcBef / spcAft elements.
func spacingXML(bef, aft int) string {
	return fmt.Sprintf(`<a:spcBef><a:spcPts val="%d"/></a:spcBef><a:spcAft><a:spcPts val="%d"/></a:spcAft>`, bef, aft)
}

var (
	spcBefElemRegexp = regexp.MustCompile(`(?s)<a:spcBef>.*?</a:spcBef>|<a:spcBef/>`)
	spcAftElemRegexp = regexp.MustCompile(`(?s)<a:spcAft>.*?</a:spcAft>|<a:spcAft/>`)
)

// setParagraphSpacing replaces any spcBef / spcAft in a paragraph's
// properties with explicit values, keeping the CT_TextParagraphProperties
// child order (lnSpc, spcBef, spcAft, bullet properties ...).
func setParagraphSpacing(props *paragraphPropertiesXML, bef, aft int) {
	inner := spcBefElemRegexp.ReplaceAllString(props.Inner, "")
	inner = spcAftElemRegexp.ReplaceAllString(inner, "")
	sp := spacingXML(bef, aft)
	if i := strings.Index(inner, "</a:lnSpc>"); i >= 0 {
		i += len("</a:lnSpc>")
		inner = inner[:i] + sp + inner[i:]
	} else {
		inner = sp + inner
	}
	props.Inner = inner
}

// buildGroupParagraphs converts a single BulletGroup into paragraphs with
// optional dense-mode header merging, body text, and indented sub-bullets.
// first marks the opening group of an otherwise empty body (no space before).
func buildGroupParagraphs(group BulletGroup, denseGroups bool, spacing bulletGroupSpacing, first bool, bulletLevel int, templateStyles []bulletLevelStyle) []paragraphXML {
	var paragraphs []paragraphXML
	groupBef := spacing.GroupBef
	if first {
		groupBef = 0
	}

	// Build header text, optionally merging group body for dense layouts.
	headerText := group.Header
	groupBodyRendered := false
	if denseGroups && group.Body != "" && headerText != "" {
		bodyLines := strings.Split(group.Body, "\n")
		if len(bodyLines) > 0 && bodyLines[0] != "" {
			headerText += " — " + bodyLines[0]
			groupBodyRendered = len(bodyLines) == 1
		}
	}

	// Group label (accent text above the header)
	if group.GroupLabel != "" {
		_, rProps := getBulletStyleForLevel(templateStyles, 0)
		runs := createFormattedRuns(group.GroupLabel, rProps)
		for i := range runs {
			if runs[i].RunProperties == nil {
				runs[i].RunProperties = &runPropertiesXML{Lang: "en-US"}
			}
			runs[i].RunProperties.FontSize = "1000" // 10pt
			// Authored case: cap="none" overrides any inherited small-caps.
			// Font family is inherited from the template (theme minor font).
			runs[i].RunProperties.Caps = "none"
		}
		paragraphs = append(paragraphs, paragraphXML{
			Properties: noBulletParagraphProps(spacingXML(groupBef, 0)),
			Runs:       runs,
		})
	}

	// Section header (no bullet marker, forced bold for visual hierarchy)
	if headerText != "" {
		_, rProps := getBulletStyleForLevel(templateStyles, 0)
		runs := createFormattedRuns(headerText, rProps)
		for i := range runs {
			runs[i].RunProperties.Bold = "1"
		}
		// When there's a group label above, use tighter spacing before the header
		hSpcBef := groupBef
		if group.GroupLabel != "" {
			hSpcBef = 200 // 2pt — tight coupling between label and header
		}
		paragraphs = append(paragraphs, paragraphXML{
			Properties: noBulletParagraphProps(spacingXML(hSpcBef, 0)),
			Runs:       runs,
		})
	}
	// The paragraph after the group's opening line sits close to it.
	nextBef := spacing.FirstBef
	if len(paragraphs) == 0 {
		nextBef = groupBef
	}

	// Group-level body text (skipped if already merged into header)
	if group.Body != "" && !groupBodyRendered {
		bodyText := group.Body
		if denseGroups && headerText != group.Header {
			bodyLines := strings.Split(group.Body, "\n")
			if len(bodyLines) > 1 {
				bodyText = strings.Join(bodyLines[1:], "\n")
			} else {
				bodyText = ""
			}
		}
		for _, bodyPara := range strings.Split(bodyText, "\n") {
			if bodyPara == "" {
				continue
			}
			_, rProps := getBulletStyleForLevel(templateStyles, 0)
			runs := createFormattedRuns(bodyPara, rProps)
			paragraphs = append(paragraphs, paragraphXML{
				Properties: noBulletParagraphProps(spacingXML(nextBef, 0)),
				Runs:       runs,
			})
			nextBef = spacing.BulletBef
		}
		nextBef = spacing.FirstBef
	}

	return append(paragraphs, groupSubBulletParagraphs(group.Bullets, spacing, nextBef, bulletLevel, templateStyles)...)
}

// groupSubBulletParagraphs renders a group's sub-bullets, indented one level
// deeper than the base bullet level plus whatever depth the bullet's own
// leading whitespace asks for. firstBef is the space before the first one.
func groupSubBulletParagraphs(bullets []string, spacing bulletGroupSpacing, firstBef, bulletLevel int, templateStyles []bulletLevelStyle) []paragraphXML {
	var paragraphs []paragraphXML
	nextBef := firstBef
	subBulletLevel := bulletLevel + 1
	for _, bullet := range bullets {
		depth, text := pptx.BulletIndentDepth(bullet)
		pProps, rProps := getBulletStyleForLevel(templateStyles, bulletParagraphLevel(subBulletLevel, depth))
		runs := createFormattedRuns(text, rProps)
		if pProps == nil {
			pProps = &paragraphPropertiesXML{}
		}
		// Cap the indent under the flush-left header: a master's deep
		// level-2 margin (54-60pt) would waste a sixth of the column. A
		// template margin already inside the cap is kept.
		if pProps.MarL == nil || *pProps.MarL <= 0 || *pProps.MarL > bulletGroupSubMarL || depth > 0 {
			marL := bulletGroupSubMarL + depth*bulletGroupDepthMarL
			indent := -bulletGroupHang
			pProps.MarL = &marL
			pProps.Indent = &indent
		}
		setParagraphSpacing(pProps, nextBef, 0)
		nextBef = spacing.BulletBef
		paragraphs = append(paragraphs, paragraphXML{
			Properties: pProps,
			Runs:       runs,
		})
	}

	return paragraphs
}

// prependEyebrowParagraph inserts a small-caps eyebrow paragraph before the
// existing title text in a shape. Its alignment and horizontal offsets follow
// the title paragraph (including a template lstStyle when values are omitted).
func prependEyebrowParagraph(shape *shapeXML, eyebrow string, fontSizeHPt int) {
	if shape.TextBody == nil || len(shape.TextBody.Paragraphs) == 0 {
		return
	}
	if fontSizeHPt < 1200 {
		fontSizeHPt = 1200
	}
	alignment := ""
	var marginLeft, indent *int
	if props := shape.TextBody.Paragraphs[0].Properties; props != nil {
		alignment = props.Algn
		marginLeft = props.MarL
		indent = props.Indent
	}

	eyebrowRun := runXML{
		Text: eyebrow,
		RunProperties: &runPropertiesXML{
			Lang:     "en-US",
			FontSize: fmt.Sprintf("%d", fontSizeHPt),
			Caps:     "none",
			// Theme minor (body) font: the eyebrow sits inside a title
			// placeholder whose default is the major font.
			Inner: `<a:latin typeface="+mn-lt"/>`,
		},
	}

	eyebrowPara := paragraphXML{
		Properties: &paragraphPropertiesXML{
			MarL:   marginLeft,
			Indent: indent,
			Algn:   alignment,
			Inner:  `<a:buNone/><a:spcAft><a:spcPts val="200"/></a:spcAft>`,
		},
		Runs: []runXML{eyebrowRun},
	}

	// Prepend eyebrow before existing paragraphs
	shape.TextBody.Paragraphs = append([]paragraphXML{eyebrowPara}, shape.TextBody.Paragraphs...)
}

// declaresBulletChoice reports whether a paragraph's own properties or its
// shape's list style (level 1) set a bullet marker, bullet or none.
func declaresBulletChoice(pProps *paragraphPropertiesXML, list *listStyleXML) bool {
	has := func(inner string) bool {
		return strings.Contains(inner, "<a:buNone") || strings.Contains(inner, "<a:buChar") || strings.Contains(inner, "<a:buAutoNum")
	}
	if pProps != nil && has(pProps.Inner) {
		return true
	}
	if list != nil {
		if i := strings.Index(list.Inner, "<a:lvl1pPr"); i >= 0 {
			rest := list.Inner[i:]
			if k := strings.Index(rest, ">"); k > 0 && rest[k-1] == '/' {
				return false // an empty level declares nothing
			}
			if j := strings.Index(rest, "</a:lvl1pPr>"); j >= 0 {
				rest = rest[:j]
			}
			return has(rest)
		}
	}
	return false
}

// spcBefRegexp matches a paragraph's space-before element.
var spcBefRegexp = regexp.MustCompile(`<a:spcBef>.*?</a:spcBef>`)

// applyParagraphSpace sets the space before every paragraph after the first
// (spaceHPt in hundredths of a point) where the paragraph declares none: a
// short list in a tall placeholder then fills it the way a designer would
// space it, not with a larger type size. Paragraphs that carry their own
// spacing (a bullet group's header) keep it.
func applyParagraphSpace(shape *shapeXML, spaceHPt int) {
	if shape.TextBody == nil {
		return
	}
	spc := fmt.Sprintf(`<a:spcBef><a:spcPts val="%d"/></a:spcBef>`, spaceHPt)
	for i := 1; i < len(shape.TextBody.Paragraphs); i++ {
		para := &shape.TextBody.Paragraphs[i]
		if para.Properties == nil {
			para.Properties = &paragraphPropertiesXML{}
		}
		inner := para.Properties.Inner
		switch {
		case spcBefRegexp.MatchString(inner):
			continue
		case strings.Contains(inner, "</a:lnSpc>"):
			para.Properties.Inner = strings.Replace(inner, "</a:lnSpc>", "</a:lnSpc>"+spc, 1)
		default:
			para.Properties.Inner = spc + inner
		}
	}
}

// applyAuthoredAnchor sets the body's text anchor from an authored vertical_align.
func applyAuthoredAnchor(shape *shapeXML, align string) {
	if anchor := authoredAnchor(align); anchor != "" {
		shape.TextBody.BodyProperties.Anchor = anchor
	}
}

// authoredAnchor is the bodyPr anchor value of an authored vertical_align.
func authoredAnchor(align string) string {
	switch align {
	case "top":
		return "t"
	case "center":
		return "ctr"
	case "bottom":
		return "b"
	}
	return ""
}
