package generator

import (
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// applySmartAutofit uses font metrics to determine whether text overflows the
// placeholder and sets OOXML normAutofit with calculated fontScale and
// lnSpcReduction values. Falls back to basic normAutofit if shape dimensions
// are unavailable. When content overflows even at maximum scaling, trims
// trailing paragraphs to prevent clipped text.
// themeFontName is used as fallback when the shape has no explicit typeface.
// autofitOption configures applySmartAutofit behaviour.
type autofitOption func(*autofitConfig)

type autofitConfig struct {
	themeFontName       string
	readabilityMinScale int                    // override default 62500 (62.5%)
	minFontScalePct     int                    // override textfit min font scale floor (default 0 = use textfit default 60%)
	findings            *[]patterns.FitFinding // optional collector for render-time findings
	findingPath         string                 // JSON path prefix for findings (e.g. "slides[0].content.body")

	// inherited is the text style the placeholder inherits from the slide
	// master (size / caps / line spacing), used when the shape carries no
	// explicit value. nil = unknown (legacy defaults).
	inherited *template.InheritedTextStyle
	// inheritedFontName is the concrete font family for the inherited style
	// (theme tokens already resolved).
	inheritedFontName string
	// isTitle marks a title placeholder: overflow is reported as
	// TITLE_OVERFLOW and no paragraphs are trimmed.
	isTitle bool
	// sectionTitle applies the divider-specific 28pt floor and refuses a
	// title that would require smaller text or compressed line spacing.
	sectionTitle bool
	// overrideNoAutofit allows a content-populated display title to replace a
	// template's noAutofit directive with measured shrink-to-fit protection.
	// Layout placeholder copy is often short, while authored closing statements
	// can wrap upward out of a bottom-anchored box when noAutofit is preserved.
	overrideNoAutofit bool

	// viewingMode / textRole select the readability policy the final fit is
	// judged against (TEXT_BELOW_READABLE_MIN). Empty role = not checked.
	viewingMode tokens.ViewingMode
	textRole    tokens.TextRole
	// bodyTypography normalises template-native body sizes against the
	// paragraph density before measuring fit. Explicit author sizes opt out.
	bodyTypography bool
	bodySourceHPt  int
	bodyPolicy     BodySizePolicy
	bodyBaseHPt    int
	// typeScale is the deck's type_scale; it shifts the body target within
	// the density policy's range (BodySizeForScale).
	typeScale string
	// frame is the slide's frame scale (shapegrid.FrameScaleFor, 0 and 1 the
	// standard frame): the density policy's sizes are set for the standard
	// slide and scale with it (go-slide-creator-cm96b).
	frame float64
	// authoredFontSizeHPt is applied to generated runs before measurement,
	// so autofit uses the same size the output PPTX will actually render.
	authoredFontSizeHPt int
	// authoredSpaceHPt is the authored paragraph_space: the space before
	// every paragraph after the first, applied before measurement.
	authoredSpaceHPt int
	// leadParagraphs is the number of leading body_and_lead lead paragraphs
	// sized one scale step above the bullets (go-slide-creator-q4zjj).
	leadParagraphs int
	// contentTitle, when set, fits a content-slide title in the wrap regime:
	// second line, a little downward growth, then a smaller size to the 20pt
	// floor, never a block (go-slide-creator-soiwq).
	contentTitle *contentTitleCfg
}

// contentTitleCfg configures the wrap regime for one content title.
type contentTitleCfg struct {
	// cleared: the title box was moved off the layout's art (clearTitleShape).
	cleared bool
	// drawnHPt is the title size to write out where no style declares one.
	drawnHPt int
	// sideTitle marks a title standing in a side rail column.
	sideTitle bool
	// roomEMU is how far the title box may grow downward into the gap under it.
	roomEMU int64
	// yieldEMU is how much further it may grow by pushing the body under it
	// down, in a box drawn for one line (go-slide-creator-m92x9); yield is that
	// body and slide the slide holding it.
	yieldEMU int64
	yield    bodyYield
	slide    *slideXML
	// record receives the fitted title so the deck can share one size.
	record func(contentTitleRecord)
	// shapeID and slideNum identify the title for that record.
	shapeID  uint32
	slideNum int
}

func withContentTitleWrap(c *contentTitleCfg) autofitOption {
	return func(cfg *autofitConfig) { cfg.contentTitle = c }
}

func withLeadParagraphs(n int) autofitOption {
	return func(c *autofitConfig) { c.leadParagraphs = n }
}

func withFrameScale(k float64) autofitOption {
	return func(c *autofitConfig) { c.frame = k }
}

func withBodyTypeScale(scale string) autofitOption {
	return func(c *autofitConfig) { c.typeScale = scale }
}

func withBodyTypography() autofitOption {
	return func(c *autofitConfig) { c.bodyTypography = true }
}

func withAuthoredFontSize(sizeHPt int) autofitOption {
	return func(c *autofitConfig) { c.authoredFontSizeHPt = sizeHPt }
}

func withAuthoredParagraphSpace(spaceHPt int) autofitOption {
	return func(c *autofitConfig) { c.authoredSpaceHPt = spaceHPt }
}

// withInheritedTextStyle supplies the placeholder's inherited (master) text
// style so measured autofit uses the real rendered size, caps and line
// spacing (go-slide-creator-6cjs).
func withInheritedTextStyle(st template.InheritedTextStyle, fontName string) autofitOption {
	return func(c *autofitConfig) {
		c.inherited = &st
		c.inheritedFontName = fontName
	}
}

// withTitleRole marks the shape as a title placeholder.
func withTitleRole() autofitOption {
	return func(c *autofitConfig) { c.isTitle = true }
}

func withSectionTitleRole() autofitOption {
	return func(c *autofitConfig) {
		c.isTitle = true
		c.sectionTitle = true
		c.overrideNoAutofit = true
	}
}

func withNoAutofitOverride() autofitOption {
	return func(c *autofitConfig) { c.overrideNoAutofit = true }
}

// withThemeFont sets the theme font name for autofit calculations.
func withThemeFont(name string) autofitOption {
	return func(c *autofitConfig) { c.themeFontName = name }
}

// withReadabilityMinScale overrides the minimum font scale threshold below
// which paragraphs are trimmed for readability. Default is 62500 (62.5%).
// Use a lower value (e.g. 45000) for dense content like 4+ bullet groups
// where preserving all content is more important than larger font size.
func withReadabilityMinScale(scale int) autofitOption {
	return func(c *autofitConfig) { c.readabilityMinScale = scale }
}

// withMinFontScalePct overrides the textfit minimum font scale floor (default 60%).
// Use a lower value (e.g. 45) for dense content where fitting all items matters
// more than maintaining a large minimum font size.
func withMinFontScalePct(pct int) autofitOption {
	return func(c *autofitConfig) { c.minFontScalePct = pct }
}

// withFindingsCollector sets a collector for render-time FitFindings.
func withFindingsCollector(findings *[]patterns.FitFinding, path string) autofitOption {
	return func(c *autofitConfig) {
		c.findings = findings
		c.findingPath = path
	}
}

// applyAuthoredTypography writes the author's own font size and paragraph
// spacing, when given, before any fitting.
func applyAuthoredTypography(shape *shapeXML, cfg *autofitConfig) {
	if cfg.authoredFontSizeHPt > 0 {
		applyFontSizeOverride(shape, cfg.authoredFontSizeHPt)
	}
	if cfg.authoredSpaceHPt > 0 {
		applyParagraphSpace(shape, cfg.authoredSpaceHPt)
	}
}

// applySectionTitleFloor raises a divider title's minimum scale to its 28pt
// readability floor.
func applySectionTitleFloor(params *textfit.Params, cfg *autofitConfig) {
	if cfg.sectionTitle && params.FontSizeHPt > 0 {
		params.MinFontScalePct = int(math.Ceil(float64(SectionTitleMinHPt) / float64(params.FontSizeHPt) * 100))
	}
}

func applySmartAutofitWithOptions(shape *shapeXML, opts ...autofitOption) {
	cfg := autofitConfig{
		readabilityMinScale: 62500, // 62.5% default
	}
	for _, o := range opts {
		o(&cfg)
	}

	if shape.TextBody == nil || shape.TextBody.BodyProperties == nil {
		return
	}
	if cfg.isTitle && hiddenTitleShape(shape) {
		// The text stays for the outline; a frame off the slide is fitted to
		// nothing (go-slide-creator-du959).
		return
	}
	applyAuthoredTypography(shape, &cfg)
	normalizeBodyTypography(shape, &cfg)
	applyLeadParagraphSizes(shape, &cfg)

	bp := shape.TextBody.BodyProperties
	if handleNoAutofitDirective(bp, shape, &cfg) {
		if cfg.isTitle {
			raiseWrappedTitleLeading(shape, &cfg)
		}
		emitBodySizeFinding(&cfg, keepPinnedWordsWhole(shape, &cfg))
		return
	}
	// Strip any existing normAutofit from the template. Our content-aware
	// calculation (below) produces a more accurate fontScale for the authored
	// content than the template's generic normAutofit which was calibrated for
	// placeholder text. Without this strip, an early return would skip our
	// calculation and the template's normAutofit thresholds would be applied,
	// ignoring the caller's minFontScalePct / readabilityMinScale options,
	// which truncates dense bullet lists (≥10 items) aggressively.
	bp.Inner = normAutofitRegexp.ReplaceAllString(bp.Inner, "")

	// Extract placeholder dimensions from shape transform
	widthEMU, heightEMU := getShapeDimensions(shape)
	if widthEMU <= 0 || heightEMU <= 0 {
		applyZeroDimensionAutofit(bp, shape, &cfg)
		emitBodySizeFinding(&cfg, 100000)
		return
	}

	// Collect paragraph texts and font info
	texts := collectParagraphTexts(shape.TextBody.Paragraphs)
	if len(texts) == 0 {
		return
	}

	params := buildTextfitParams(shape, widthEMU, heightEMU, texts, &cfg)
	params.ViewingMode = cfg.viewingMode
	params.TextRole = cfg.textRole
	applySectionTitleFloor(&params, &cfg)

	if shape.growsWithText && !cfg.isTitle && growsOnOneLine(params) {
		// The layout's box grows with its text (spAutoFit) and this is one line:
		// keep it growing rather than shrink or refuse the line for the height
		// the layout drew (go-slide-creator-29tf7).
		bp.Inner += `<a:spAutoFit/>`
		emitBodySizeFinding(&cfg, 100000)
		return
	}

	if fitTitleBeforeSingleBox(shape, params, texts, &cfg) {
		return
	}

	result, err := textfit.Calculate(params)
	if err != nil {
		slog.Warn("textfit: font cache unavailable, skipping autofit", slog.String("err", err.Error()))
		bp.Inner += `<a:normAutofit/>`
		emitBodySizeFinding(&cfg, 100000)
		return
	}
	if cfg.isTitle {
		fitTitleShape(shape, params, result, texts, &cfg)
		return
	}

	// Prefer readability over completeness: when font would shrink below the
	// readability threshold and there are enough paragraphs to trim, remove
	// trailing paragraphs to keep text at a legible size.
	// Default threshold is 62500 (62.5% → ~12.5pt for 20pt base font).
	// Callers can lower this for dense content like 4+ bullet groups where
	// preserving all authored content is more important than larger font size.
	if result.FontScale > 0 && result.FontScale < cfg.readabilityMinScale && len(texts) > 6 {
		result = trimForReadability(shape, params, cfg.readabilityMinScale, &cfg)
	}

	// When content overflows even at maximum scaling, trim trailing paragraphs
	// so text is never clipped at the bottom of the placeholder.
	if result.Overflow {
		result = trimOverflowParagraphs(shape, params, &cfg)
	}

	// Always add normAutofit to prevent text clipping. Without it, the empty
	// <a:bodyPr/> overrides the slide master's normAutofit, disabling LibreOffice's
	// built-in shrink-to-fit. This is a safety net for cases where our height
	// estimate is slightly optimistic (e.g., bold text width, inherited marL).
	result, baked := keepBodyWordsWhole(shape, params, result, &cfg)
	judged, judgedParams := result, params
	if baked {
		// The size is in the runs now: judge them as written, not scaled twice.
		judged.FontScale = 100000
		judgedParams.FontSizeHPt = smallestRunHPt(shape, params.FontSizeHPt)
	}
	emitReadabilityFinding(&cfg, shape, judgedParams, judged, len(shape.TextBody.Paragraphs))
	emitBodySizeFinding(&cfg, result.FontScale)
	if baked {
		result.FontScale = 0 // the size is in the runs now
	}
	bp.Inner += buildNormAutofitElement(result)
}

// fitTitleShape fits a title: a single statement, so paragraphs are never
// trimmed. When the title cannot fit even at the minimum scale, the maximum
// reduction is kept and TITLE_OVERFLOW reported so the author shortens it.
func fitTitleShape(shape *shapeXML, params textfit.Params, result textfit.FitResult, texts []string, cfg *autofitConfig) {
	bp := shape.TextBody.BodyProperties
	// Every title keeps its words whole: one that cannot is shrunk, down to the
	// floor, then reported (a word never breaks inside; go-slide-creator-9fgdk).
	originalOverflow := result.Overflow
	result, brokenWord := capScaleForLongestWord(shape, params, result, cfg)
	if cfg.sectionTitle && brokenWord != "" {
		// Check the floor against the insets generation will actually write.
		// Preserve any overflow the full title had before the word check.
		before := titleInsetsEMU(bp)
		widenInsetsForStandIn(shape, params, result, texts, cfg)
		if titleInsetsEMU(bp) < before {
			result.Overflow = originalOverflow
			result, brokenWord = capScaleForLongestWord(shape, params, result, cfg)
		}
	}
	if cfg.findings != nil {
		if cfg.sectionTitle && (result.Overflow || result.LnSpcReduction > 0) {
			*cfg.findings = append(*cfg.findings, newSectionTitleFloorFinding(cfg.findingPath, strings.Join(texts, " "), params, brokenWord))
		} else if result.Overflow {
			*cfg.findings = append(*cfg.findings, newTitleOverflowFinding(cfg.findingPath, strings.Join(texts, " "), params, result))
		}
	}
	// Bake the fit into explicit sizes / line spacing. Ordinary titles
	// retain normAutofit as a safety net; divider titles disable further
	// renderer shrink so the 28pt floor remains stable.
	bakeTitleFit(shape, params, result)
	balanceTitleLines(shape, params, result, cfg)
	emitReadabilityFinding(cfg, shape, params, result, len(shape.TextBody.Paragraphs))
	if cfg.sectionTitle {
		// Keep the measured font size stable across renderers. A bare
		// normAutofit can silently shrink below the floor on re-open.
		bp.Inner += `<a:noAutofit/>`
		widenInsetsForStandIn(shape, params, result, texts, cfg)
	} else {
		bp.Inner += `<a:normAutofit/>`
	}
}

// widenInsetsForStandIn gives a divider title's widest word the room it needs
// in the Liberation Sans stand-in. The word is measured in the template's own
// face, but a renderer without that face (CI's LibreOffice has no Lora) draws a
// wider one, and a word that just fits the narrow rail box in the face wrapped
// as "befor" / "e" there. The size is already at its floor, so the side insets
// give the room instead: both shrink, to nothing at most, until the stand-in
// word plus StandInWordFitSlack fits one line (LibreOffice 24.2 draws it up to
// 16% wider than its font metrics, hinted at a coarse reference). A box that already holds it is left
// alone.
//
// Liberation Sans is only the measure. CI's LibreOffice has no Lora, so
// fontconfig hands the title to DejaVu Sans Bold, whose "before" is 20.0% wider
// than Liberation's: exactly StandInWordFitSlack, so the word filled the line
// to the point and wrapped as "befor" / "e". dividerStandInMargin keeps a word
// clear of that face's widths too.
func widenInsetsForStandIn(shape *shapeXML, p textfit.Params, res textfit.FitResult, texts []string, cfg *autofitConfig) {
	bp := shape.TextBody.BodyProperties
	if bp == nil || p.FontSizeHPt <= 0 || p.WidthEMU <= 0 {
		return
	}
	hpt := p.FontSizeHPt
	if res.FontScale > 0 {
		hpt = scaleHPt(hpt, res.FontScale)
	}
	ws := sectionTitleWordStyleFor(shape, cfg)
	left, right := bodyHorizontalInsetsEMU(bp)
	l, r := dividerTitleInsets(strings.Join(texts, " "), hpt, p.WidthEMU, left, right, ws)
	if l != left || r != right {
		bp.LIns, bp.RIns = &l, &r
	}
}

// dividerTitleInsets predicts the horizontal insets after making room for a
// divider's widest word in a fallback face.
func dividerTitleInsets(text string, hpt int, width, left, right int64, ws titleWordStyle) (int64, int64) {
	if ws.caps {
		text = strings.ToUpper(text)
	}
	var need int64
	for _, w := range wholeWords(text, ws) {
		raw, err := textfit.MeasureStyledLineWidth(w, "Liberation Sans", float64(hpt)/100, ws.bold)
		if err != nil {
			continue
		}
		raw += int64(len([]rune(w))*max(ws.spcHPt, 0)) * 127
		need = max(need, int64(math.Ceil(float64(raw)*pptx.StandInWordFitSlack*dividerStandInMargin)))
	}
	if need <= 0 || width-left-right >= need {
		return left, right
	}
	each := min(max((width-need)/2, 0), left, right)
	return each, each
}

// dividerStandInMargin is the extra room, over StandInWordFitSlack, a divider
// title's widest word keeps so DejaVu Sans Bold (the fallback fontconfig picks
// for a missing designer face on a host with fonts-dejavu-core) still holds it.
const dividerStandInMargin = 1.06

// letterSpacingRegexp finds the first spc (character spacing) attribute in a
// list style.
var letterSpacingRegexp = regexp.MustCompile(`\bspc="(-?\d+)"`)

// lstBoldRegexp finds the b attribute of a list style's run defaults.
var lstBoldRegexp = regexp.MustCompile(`<a:defRPr\b[^>]*\bb="([01]|true|false)"`)

// capScaleForLongestWord shrinks a title (any kind) until its longest word fits
// on one line. textfit counts a word wider than the box as wrapping by
// character, so a single long all-caps word ("PERFORMANCE") "fitted" as
// PERFORMAN / CE (go-slide-creator-csclk.96). The word is measured as it
// renders — inherited all-caps, weight and letter spacing — against the box's
// real insets, with the renderer slack the shape writer leaves its widest
// word (pptx.WordLineNeedEMU): Abstract's Tenorite is measured in a stand-in,
// and a 3% margin there still broke BOTTLENEC / K at 43.5pt
// (go-slide-creator-akues). When even the divider floor cannot hold the word,
// the result is marked as overflowing and the word that breaks is returned
// for the section-title floor finding.
func capScaleForLongestWord(shape *shapeXML, p textfit.Params, res textfit.FitResult, cfg *autofitConfig) (textfit.FitResult, string) {
	return capScaleForWords(shape, p, res, cfg, false)
}

// capScaleForWords is capScaleForLongestWord for a title (body false) or a body
// placeholder (body true). A body measures its words as a renderer breaks
// them (segments at hyphens and slashes, wholeWords) and never shrinks
// below the readable floor for one word: a token wider than the box then breaks
// inside and is reported, rather than costing the whole body its size.
func capScaleForWords(shape *shapeXML, p textfit.Params, res textfit.FitResult, cfg *autofitConfig, body bool) (textfit.FitResult, string) {
	if p.FontSizeHPt <= 0 || len(p.Paragraphs) == 0 {
		return res, ""
	}
	p = wordFitParams(shape, p)
	ws := sectionTitleWordStyleFor(shape, cfg)
	ws.segments = body
	text := strings.Join(p.Paragraphs, " ")
	if ws.caps {
		text = strings.ToUpper(text)
	}
	var marginPt float64
	for _, m := range p.LeftMarginsPt {
		marginPt = max(marginPt, m)
	}
	left, right := paragraphSideMarginsEMU(shape)
	left = max(left, int64(marginPt*types.EMUPerPoint))
	avail := p.WidthEMU - titleInsetsEMU(shape.TextBody.BodyProperties) - left - right
	scale := res.FontScale
	if scale == 0 {
		scale = 100000
	}
	floorPct := p.MinFontScalePct
	if floorPct <= 0 {
		floorPct = textfit.DefaultMinFontScalePct
	}
	floor := floorPct * 1000
	if body {
		// A body's word shrinks to the readable floor, the same floor
		// narrowTextBox judges a box by, so the two never disagree.
		if rf := readableFloorScale(cfg.viewingMode, tokens.TextRoleBody, cfg.frame, smallestRunHPt(shape, p.FontSizeHPt)); rf > 0 {
			floor = rf
		}
	}
	newScale, broken, changed := capWholeWordScale(text, p.FontSizeHPt, avail, p.FontName, ws, scale, floor)
	if !changed {
		return res, ""
	}
	if broken != "" {
		res.Overflow = true
	}
	if newScale != scale {
		res.FontScale = newScale
	}
	return res, broken
}

// smallestRunHPt is the size of the smallest populated run, or fallback when
// the runs state none: the size a shrink has to keep readable, since every run
// is scaled by the same factor.
func smallestRunHPt(shape *shapeXML, fallback int) int {
	smallest := fallback
	for _, para := range shape.TextBody.Paragraphs {
		for _, run := range para.Runs {
			if strings.TrimSpace(run.Text) == "" || run.RunProperties == nil {
				continue
			}
			if sz, err := strconv.Atoi(run.RunProperties.FontSize); err == nil && sz > 0 && sz < smallest {
				smallest = sz
			}
		}
	}
	return smallest
}

// readableFloorScale is the font scale (of baseHPt) below which a body of the
// slide's viewing mode is unreadable, rounded up to the whole point bakeTitleFit
// writes; 0 when the placeholder has no text role to judge.
func readableFloorScale(mode tokens.ViewingMode, role tokens.TextRole, frame float64, baseHPt int) int {
	if role == "" || baseHPt <= 0 {
		return 0
	}
	minHPt := (FramedMinReadableHPt(mode, role, frame) + 99) / 100 * 100
	return (minHPt*100000 + baseHPt - 1) / baseHPt
}

// capWholeWordScale lowers scale (thousandths of a percent of baseHPt) until the
// words of text each fit one line of avail, never below floor and never raising
// it. broken names the word that still does not fit at the size it ends on;
// changed is false when scale already holds every word (or cannot be judged).
func capWholeWordScale(text string, baseHPt int, avail int64, fontName string, ws titleWordStyle, scale, floor int) (newScale int, broken string, changed bool) {
	maxHPt := maxHPtForWholeWords(text, avail, fontName, ws)
	if maxHPt <= 0 || baseHPt*scale/100000 <= maxHPt {
		return scale, "", false
	}
	newScale = maxHPt * 100000 / baseHPt
	if newScale < floor {
		newScale = min(floor, scale)
		broken = wordBrokenAt(text, baseHPt*newScale/100000, avail, fontName, ws)
		if newScale == scale && broken == "" {
			return scale, "", false
		}
	}
	return newScale, broken, true
}

// titleWordStyle is what a title's words render with beyond face and size.
type titleWordStyle struct {
	caps, bold bool
	spcHPt     int
	// segments measures a body's words as renderers break them: a token with
	// a break opportunity is several words (wholeWords).
	segments bool
}

// sectionTitleWordStyleFor resolves the divider title's all-caps, weight and
// letter spacing: the shape's own list style over the inherited master style.
func sectionTitleWordStyleFor(shape *shapeXML, cfg *autofitConfig) titleWordStyle {
	var ws titleWordStyle
	if cfg.inherited != nil {
		ws = titleWordStyle{caps: cfg.inherited.CapsAll, bold: cfg.inherited.Bold, spcHPt: cfg.inherited.SpcHPt}
	}
	if shape.TextBody.ListStyle == nil {
		return ws
	}
	lst := shape.TextBody.ListStyle.Inner
	ws.caps = template.InheritedTextStyle{CapsAll: ws.caps}.OverrideFromListStyle(lst).CapsAll
	if m := lstBoldRegexp.FindStringSubmatch(lst); m != nil {
		ws.bold = m[1] == "1" || m[1] == "true"
	}
	if m := letterSpacingRegexp.FindStringSubmatch(lst); m != nil {
		if spc, err := strconv.Atoi(m[1]); err == nil {
			ws.spcHPt = spc
		}
	}
	return ws
}

// growsOnOneLine reports whether the text is a single paragraph that fits one
// line of the box's width at full size: a box that grows with its text (spAutoFit)
// takes that line whatever height the layout drew. The height probed is a line
// and a third, so a second line never passes.
func growsOnOneLine(p textfit.Params) bool {
	if len(p.Paragraphs) != 1 || p.FontSizeHPt <= 0 {
		return false
	}
	spacing := p.LineSpacing
	if spacing <= 0 {
		spacing = tokens.LineHeight
	}
	vertical := int64(2 * 45720)
	if in := p.InsetsEMU; in != nil {
		vertical = in[1] + in[3]
	}
	q := p
	q.HeightEMU = vertical + int64(float64(p.FontSizeHPt)/100*spacing*1.33*types.EMUPerPoint)
	res, err := textfit.Calculate(q)
	return err == nil && !res.Overflow && res.FontScale == 0
}

// fitTitleBeforeSingleBox handles the titles the single-box fit must not
// touch: one kept at the layout's size in a short box, and a content title in
// the wrap regime. It reports whether the title is done.
func fitTitleBeforeSingleBox(shape *shapeXML, params textfit.Params, texts []string, cfg *autofitConfig) bool {
	if keepTitleInShortBox(shape, params, cfg) {
		return true
	}
	return cfg.isTitle && cfg.contentTitle != nil && fitContentTitleShape(shape, params, texts, cfg)
}

// keepTitleInShortBox keeps a title that sets on one line at the layout's own
// size in a box the designer drew shorter than that line: shrinking the one
// line cannot give it fewer lines, only a smaller headline than the layout's.
// noAutofit pins the size so a renderer's own shrink does not undo that
// (go-slide-creator-it378). It reports whether it handled the title.
func keepTitleInShortBox(shape *shapeXML, params textfit.Params, cfg *autofitConfig) bool {
	if !cfg.isTitle || cfg.sectionTitle || !boxShorterThanOneLine(shape, params) || !growsOnOneLine(params) {
		return false
	}
	if cc := cfg.contentTitle; cc != nil && cc.cleared {
		// The art cut this box short, not the designer: fit the title to it.
		return false
	}
	shape.TextBody.BodyProperties.Inner += `<a:noAutofit/>`
	recordPinnedTitle(shape, params, cfg)
	return true
}

// boxShorterThanOneLine reports whether the shape's drawn box, less its
// insets, is shorter than one line at the measured size: a box whose height
// cannot be the fit's constraint because the designer's own sample text
// overflows it the same way.
func boxShorterThanOneLine(shape *shapeXML, p textfit.Params) bool {
	t := shape.ShapeProperties.Transform
	if t == nil || t.Extent.CY <= 0 || p.FontSizeHPt <= 0 {
		return false
	}
	spacing := p.LineSpacing
	if spacing <= 0 {
		spacing = tokens.LineHeight
	}
	vertical := int64(2 * 45720)
	if in := p.InsetsEMU; in != nil {
		vertical = in[1] + in[3]
	}
	line := int64(float64(p.FontSizeHPt) / 100 * spacing * types.EMUPerPoint)
	return t.Extent.CY-vertical < line
}

// declaredInsetsEMU is the left, top, right and bottom insets the bodyPr
// declares, the OOXML default on a side that declares none; nil when it
// declares none at all, so the fit keeps its default model.
func declaredInsetsEMU(bp *bodyPropertiesXML) *[4]int64 {
	if bp == nil || (bp.LIns == nil && bp.TIns == nil && bp.RIns == nil && bp.BIns == nil) {
		return nil
	}
	in := [4]int64{91440, 45720, 91440, 45720}
	for i, v := range []*int64{bp.LIns, bp.TIns, bp.RIns, bp.BIns} {
		if v != nil {
			in[i] = *v
		}
	}
	return &in
}

// titleInsetsEMU is the width a body's left and right insets take (the OOXML
// 0.1" default on a side that declares none).
func titleInsetsEMU(bp *bodyPropertiesXML) int64 {
	left, right := bodyHorizontalInsetsEMU(bp)
	return left + right
}

func bodyHorizontalInsetsEMU(bp *bodyPropertiesXML) (int64, int64) {
	const defaultInsetEMU = 91440
	l, r := int64(defaultInsetEMU), int64(defaultInsetEMU)
	if bp != nil && bp.LIns != nil {
		l = *bp.LIns
	}
	if bp != nil && bp.RIns != nil {
		r = *bp.RIns
	}
	return l, r
}

// wordBrokenAt returns the first word of text that does not fit one line of
// availEMU at hpt (hundredths of a point), or "" when all do or none can be
// measured.
func wordBrokenAt(text string, hpt int, availEMU int64, fontName string, ws titleWordStyle) string {
	if ws.caps {
		text = strings.ToUpper(text)
	}
	for _, w := range wholeWords(text, ws) {
		if need, ok := pptx.WordLineNeedEMU(w, fontName, float64(hpt)/100, ws.bold, ws.spcHPt); ok && need > availEMU {
			return w
		}
	}
	return ""
}

// maxHPtForWholeWords is the largest size (hundredths of a point) at which
// every word of text keeps to one line of availEMU, measured as
// pptx.WordLineNeedEMU measures it. 0 means it cannot be measured.
func maxHPtForWholeWords(text string, availEMU int64, fontName string, ws titleWordStyle) int {
	words := wholeWords(text, ws)
	if len(words) == 0 || availEMU <= 0 {
		return 0
	}
	fits := func(hpt int) (bool, bool) {
		for _, w := range words {
			need, ok := pptx.WordLineNeedEMU(w, fontName, float64(hpt)/100, ws.bold, ws.spcHPt)
			if !ok {
				return false, false
			}
			if need > availEMU {
				return false, true
			}
		}
		return true, true
	}
	lo, hi := 100, 50000 // 1pt .. 500pt
	if ok, measured := fits(lo); !measured {
		return 0
	} else if !ok {
		return lo
	}
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if ok, _ := fits(mid); ok {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// handleNoAutofitDirective respects an explicit <a:noAutofit/> in the template
// bodyPr. Returns true when the caller should bail out (the directive was set).
// Emits an ErrCodeNoAutofitOverflow finding when paragraph count is high enough
// that overflow is likely under the suppressed autofit.
func handleNoAutofitDirective(bp *bodyPropertiesXML, shape *shapeXML, cfg *autofitConfig) bool {
	if !strings.Contains(bp.Inner, "noAutofit") && !strings.Contains(bp.Inner, "noAutoFit") {
		return false
	}
	if cfg.overrideNoAutofit {
		bp.Inner = noAutofitRegexp.ReplaceAllString(bp.Inner, "")
		return false
	}
	if cfg.findings == nil {
		return true
	}
	paraCount := len(shape.TextBody.Paragraphs)
	if paraCount <= 6 {
		return true
	}
	*cfg.findings = append(*cfg.findings, patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path:    cfg.findingPath,
			Code:    patterns.ErrCodeNoAutofitOverflow,
			Message: fmt.Sprintf("noAutofit active: %d paragraphs may overflow placeholder (smart autofit suppressed by template)", paraCount),
			Fix:     &patterns.FixSuggestion{Kind: "reduce_text"},
		},
		Action: "review",
	})
	return true
}

// applyZeroDimensionAutofit handles the case where the shape has no usable
// width/height extent. Falls back to a paragraph-count heuristic, applies a
// conservative 70% floor (and an absolute 10pt floor at 20pt base size), and
// emits an ErrCodePlaceholderOverflow finding for dense content.
func applyZeroDimensionAutofit(bp *bodyPropertiesXML, shape *shapeXML, cfg *autofitConfig) {
	// A typical body placeholder (~4.5 inches tall) fits ~14 lines at default
	// font size (20pt + 1.2× line spacing + spcBef). When there are more
	// paragraphs, apply proportional scaling to prevent overflow that
	// rendering engines (LibreOffice) may not auto-shrink well enough.
	// The floor is 70% (not 60%) because this heuristic can't account for
	// actual text width/wrapping — being overly aggressive makes dense
	// content like 4-group bullet layouts illegibly small.
	paraCount := len(shape.TextBody.Paragraphs)
	const typicalFitLines = 14
	if paraCount <= typicalFitLines {
		bp.Inner += `<a:normAutofit/>`
		return
	}
	scalePct := (typicalFitLines * 100) / paraCount
	// Enforce absolute 10pt floor for dimensionless estimate.
	// Assume 20pt base font (typical body level 1) when unknown.
	absFloorPct := int(textfit.AbsMinFontPt / 20.0 * 100) // = 50%
	if scalePct < 70 {
		scalePct = 70 // conservative floor for dimensionless estimate
	}
	if scalePct < absFloorPct {
		scalePct = absFloorPct
	}
	bp.Inner += fmt.Sprintf(`<a:normAutofit fontScale="%d"/>`, scalePct*1000)
	if cfg.findings == nil {
		return
	}
	*cfg.findings = append(*cfg.findings, patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path:    cfg.findingPath,
			Code:    patterns.ErrCodePlaceholderOverflow,
			Message: fmt.Sprintf("placeholder has no dimensions: %d paragraphs estimated via heuristic (fits ~%d), fontScale=%d%%", paraCount, typicalFitLines, scalePct),
			Fix:     &patterns.FixSuggestion{Kind: "reduce_text"},
		},
		Action: "review",
	})
}

// buildTextfitParams assembles the textfit.Params for the autofit calculation,
// including font lookup with theme fallback and master-spacing compensation.
func buildTextfitParams(shape *shapeXML, widthEMU, heightEMU int64, texts []string, cfg *autofitConfig) textfit.Params {
	fontSizeHPt := extractFontSizeFromShape(shape)
	if n := cfg.leadParagraphs; n > 0 && n < len(shape.TextBody.Paragraphs) {
		// Measure at the bullets' size, not the larger lead's: the lead is
		// one paragraph and normAutofit scales both uniformly.
		body := *shape.TextBody
		body.Paragraphs = body.Paragraphs[n:]
		rest := *shape
		rest.TextBody = &body
		fontSizeHPt = extractFontSizeFromShape(&rest)
	}
	fontName := extractFontNameFromShape(shape)
	if strings.HasPrefix(fontName, "+") {
		fontName = "" // theme token, not a family — resolve below
	}

	// Inherited (master) style: the shape's own lstStyle overrides the master.
	var style *template.InheritedTextStyle
	if cfg.inherited != nil {
		st := *cfg.inherited
		if shape.TextBody.ListStyle != nil {
			st = st.OverrideFromListStyle(shape.TextBody.ListStyle.Inner)
		}
		style = &st
		if fontName == "" && cfg.inheritedFontName != "" {
			fontName = cfg.inheritedFontName
		}
	}
	if fontName == "" && cfg.themeFontName != "" {
		fontName = cfg.themeFontName // Use theme font when shape has no explicit typeface
	}

	// When the font size is inherited from the slide master (not explicit in the shape),
	// the master's bodyStyle typically adds spcBef + spcAft (~10pt + 2pt = 12pt per paragraph).
	// Account for this extra spacing in the height estimate. When the inherited
	// style is known, use its real size and space-before instead.
	var extraSpacingPt float64
	if fontSizeHPt == 0 {
		if style != nil && style.SizeHPt > 0 {
			fontSizeHPt = style.SizeHPt
		}
		// A known style speaks for itself, including when it declares no
		// space-before. Only an unknown style falls back to the typical value.
		if style != nil {
			extraSpacingPt = style.SpcBefPt
		} else {
			extraSpacingPt = defaultParagraphSpacingPt
		}
	}
	// Normalising the runs makes their size explicit, but must not discard the
	// inherited paragraph spacing that still renders from the master.
	if cfg.bodyTypography && style != nil && extraSpacingPt == 0 {
		extraSpacingPt = style.SpcBefPt
	}

	// Extract per-paragraph spacings from explicit spcBef values in paragraph properties.
	// Bullet group headers (spcBef=12pt) and trailing body paragraphs (spcBef=24pt) add
	// extra height that the uniform ExtraSpacingPt doesn't account for.
	perParaSpacings := extractParagraphSpacings(shape.TextBody.Paragraphs, extraSpacingPt)

	// Extract per-paragraph left margins from bullet levels (marL in lstStyle).
	// Bullet paragraphs inherit left margins that reduce the available width for wrapping.
	leftMargins := extractParagraphLeftMargins(shape.TextBody.Paragraphs, shape.TextBody.ListStyle)

	params := textfit.Params{
		WidthEMU:        widthEMU,
		HeightEMU:       heightEMU,
		FontSizeHPt:     fontSizeHPt,
		FontName:        fontName,
		Paragraphs:      texts,
		ExtraSpacingPt:  extraSpacingPt,
		ExtraSpacingsPt: perParaSpacings,
		LeftMarginsPt:   leftMargins,
		MinFontScalePct: cfg.minFontScalePct,
		// Titles keep the legacy model their budgets are calibrated to.
		PlaceholderInsets: !cfg.isTitle,
		InsetsEMU:         declaredInsetsEMU(shape.TextBody.BodyProperties),
	}
	if style != nil {
		applyInheritedStyleToParams(&params, *style)
		if cfg.isTitle {
			applyWrappedTitleLeading(&params, style.CapsAll)
		}
	}
	if cfg.isTitle {
		floorTitleHeightToOneLine(&params)
	}
	return params
}

// raiseWrappedTitleLeading writes the wrapped-title leading floor on a title
// the template pins with noAutofit: its size stays, but a mixed-case title
// that wraps there under a leading tighter than the floor would still set its
// lines on top of each other (go-slide-creator-vxnfu).
func raiseWrappedTitleLeading(shape *shapeXML, cfg *autofitConfig) {
	widthEMU, heightEMU := getShapeDimensions(shape)
	texts := collectParagraphTexts(shape.TextBody.Paragraphs)
	if widthEMU <= 0 || heightEMU <= 0 || len(texts) == 0 {
		return
	}
	params := buildTextfitParams(shape, widthEMU, heightEMU, texts, cfg)
	params.MinFontScalePct = 100 // measure at the pinned size only
	res, err := textfit.Calculate(params)
	if err != nil || !res.LineSpacingRaised {
		return
	}
	bakeTitleFit(shape, params, textfit.FitResult{LineSpacingRaised: true})
}

// defaultParagraphSpacingPt is the per-paragraph space a slide master
// typically adds (spcBef + spcAft) when it declares none we can read.
const defaultParagraphSpacingPt = 12.0

// InheritedParagraphSpacingPt is the per-paragraph extra spacing a measured fit
// budgets: the master's declared space-before when there is one, else the
// typical value. Exported so the preflight predictor applies the same rule —
// the two sides disagreeing on this is what made validate predict a 70% font
// scale where the render applied 50% (go-slide-creator-nlrg).
func InheritedParagraphSpacingPt(declaredSpcBefPt float64) float64 {
	if declaredSpcBefPt > 0 {
		return declaredSpcBefPt
	}
	return defaultParagraphSpacingPt
}

// buildNormAutofitElement renders the OOXML <a:normAutofit/> element from a
// textfit result, omitting attributes that have a zero (default) value.
func buildNormAutofitElement(result textfit.FitResult) string {
	var attrs []string
	if result.FontScale > 0 {
		attrs = append(attrs, fmt.Sprintf(`fontScale="%d"`, result.FontScale))
	}
	if result.LnSpcReduction > 0 {
		attrs = append(attrs, fmt.Sprintf(`lnSpcReduction="%d"`, result.LnSpcReduction))
	}
	if len(attrs) == 0 {
		return `<a:normAutofit/>`
	}
	return fmt.Sprintf(`<a:normAutofit %s/>`, strings.Join(attrs, " "))
}

// trimmedFitParams returns params measuring the first keep paragraphs of texts
// followed by the "…" truncation indicator, which uses the base paragraph
// spacing and no extra left margin.
func trimmedFitParams(params textfit.Params, texts []string, keep int) textfit.Params {
	trimmedTexts := make([]string, keep+1)
	copy(trimmedTexts, texts[:keep])
	trimmedTexts[keep] = "\u2026" // ellipsis character

	var trimmedSpacings []float64
	if params.ExtraSpacingsPt != nil {
		trimmedSpacings = make([]float64, keep+1)
		copy(trimmedSpacings, params.ExtraSpacingsPt[:min(keep, len(params.ExtraSpacingsPt))])
		trimmedSpacings[keep] = params.ExtraSpacingPt // "…" uses base spacing
	}

	var trimmedMargins []float64
	if params.LeftMarginsPt != nil {
		trimmedMargins = make([]float64, keep+1)
		copy(trimmedMargins, params.LeftMarginsPt[:min(keep, len(params.LeftMarginsPt))])
		// "…" indicator has no extra margin
	}

	trimmed := params
	trimmed.Paragraphs = trimmedTexts
	trimmed.ExtraSpacingsPt = trimmedSpacings
	trimmed.LeftMarginsPt = trimmedMargins
	return trimmed
}

// largestFittingPrefix returns the largest keep in [minKeep, maxKeep] for
// which accept(Calculate(first keep paragraphs + "…")) holds, with that
// result. Keeping fewer paragraphs never makes the text harder to fit, so the
// predicate is monotone in keep and a binary search finds the same answer the
// old drop-one-paragraph-per-iteration loop did, in O(log n) measurements
// instead of O(n). The linear loop re-measured every remaining paragraph on
// each iteration, so a 2000-bullet placeholder took minutes
// (go-slide-creator-8hg02).
//
// ok is false when no prefix is accepted or the font cache is unavailable.
func largestFittingPrefix(params textfit.Params, texts []string, minKeep, maxKeep int, accept func(textfit.FitResult) bool) (keep int, result textfit.FitResult, ok bool) {
	lo, hi := minKeep, maxKeep
	for lo <= hi {
		mid := lo + (hi-lo)/2
		r, err := textfit.Calculate(trimmedFitParams(params, texts, mid))
		if err != nil {
			return 0, textfit.FitResult{}, false // font cache unavailable
		}
		if accept(r) {
			keep, result, ok = mid, r, true
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	return keep, result, ok
}

// appendEllipsisParagraph truncates the shape to paras and appends the "…"
// indicator paragraph, reusing the first paragraph's run properties.
func appendEllipsisParagraph(shape *shapeXML, paras []paragraphXML) {
	shape.TextBody.Paragraphs = paras
	var rProps *runPropertiesXML
	if len(paras) > 0 && len(paras[0].Runs) > 0 {
		rProps = paras[0].Runs[0].RunProperties
	}
	shape.TextBody.Paragraphs = append(shape.TextBody.Paragraphs, paragraphXML{
		Properties: noBulletParagraphProps(""),
		Runs: []runXML{{
			RunProperties: rProps,
			Text:          "\u2026",
		}},
	})
}

// trimOverflowParagraphs removes trailing paragraphs from the shape until the
// content fits within the placeholder at minimum font scale. Adds a "..." indicator
// to show content was truncated. Returns the recalculated FitResult.
func trimOverflowParagraphs(shape *shapeXML, params textfit.Params, cfg *autofitConfig) textfit.FitResult {
	paras := shape.TextBody.Paragraphs

	// Need at least 2 paragraphs to trim (keep >= 2, drop >= 1, add "...").
	if len(paras) > 2 {
		texts := collectParagraphTexts(paras)
		keep, result, ok := largestFittingPrefix(params, texts, 2, len(paras)-1, func(r textfit.FitResult) bool {
			return !r.Overflow
		})
		if ok {
			// Content fits after trimming — update shape paragraphs
			paras = paras[:keep]
			appendEllipsisParagraph(shape, paras)

			slog.Info("trimmed overflow: removed paragraphs to fit placeholder",
				slog.Int("original", len(params.Paragraphs)),
				slog.Int("remaining", len(paras)+1)) // +1 for "..." indicator

			// Site 2: emit finding when paragraphs are trimmed to fit.
			if cfg.findings != nil {
				removed := len(params.Paragraphs) - len(paras)
				*cfg.findings = append(*cfg.findings, patterns.FitFinding{
					ValidationError: patterns.ValidationError{
						Path:    cfg.findingPath,
						Code:    patterns.ErrCodeTextTrimmed,
						Message: fmt.Sprintf("trimmed %d trailing paragraphs to fit placeholder (%d remaining including ellipsis); removed source content is absent from the deck, split it across slides", removed, len(paras)+1),
					},
					Action: "refuse",
				})
			}

			return result
		}
	}

	// Even 2 paragraphs don't fit — apply maximum scaling and accept overflow.
	// Enforce the absolute 10pt floor: never emit a fontScale that would
	// produce text smaller than 10pt.
	fontSizePt := float64(params.FontSizeHPt) / 100.0
	if fontSizePt <= 0 {
		fontSizePt = 20.0
	}
	floorScale := int(textfit.AbsMinFontPt / fontSizePt * 100)
	if floorScale > 100 {
		floorScale = 100
	}
	if floorScale < 50 {
		floorScale = 50 // never go below 50% in the hard-overflow path
	}

	slog.Warn("text overflow: content does not fit even after trimming",
		slog.Int("paragraphs", len(params.Paragraphs)))

	// Site 3: emit error when content overflows even at maximum scaling.
	if cfg.findings != nil {
		*cfg.findings = append(*cfg.findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    cfg.findingPath,
				Code:    patterns.ErrCodeTextOverflow,
				Message: fmt.Sprintf("text overflow: %d paragraphs do not fit even after trimming and maximum font scaling", len(params.Paragraphs)),
				Fix:     &patterns.FixSuggestion{Kind: "split_at_row"},
			},
			Action: "refuse",
		})
	}

	return textfit.FitResult{
		FontScale:      floorScale * 1000,
		LnSpcReduction: 20000,
		Overflow:       true,
	}
}

// trimForReadability removes trailing paragraphs from the shape until the font
// scale meets the desired minimum (e.g., 70000 = 70%). Unlike trimOverflowParagraphs
// which only runs on overflow, this proactively trims dense content to keep text
// at a presentation-legible size. Adds a "…" indicator when paragraphs are removed.
func trimForReadability(shape *shapeXML, params textfit.Params, targetMinFontScale int, cfg *autofitConfig) textfit.FitResult {
	paras := shape.TextBody.Paragraphs

	// Need at least 4 paragraphs to consider trimming for readability
	// (keep at least 4 visible, drop at least 1, add the "…" indicator).
	if len(paras) > 4 {
		texts := collectParagraphTexts(paras)
		keep, result, ok := largestFittingPrefix(params, texts, 4, len(paras)-1, func(r textfit.FitResult) bool {
			return !r.Overflow && (r.FontScale == 0 || r.FontScale >= targetMinFontScale)
		})
		if ok {
			// Content fits at an acceptable font scale — update shape
			paras = paras[:keep]
			appendEllipsisParagraph(shape, paras)

			slog.Info("trimmed for readability: removed paragraphs to improve font scale",
				slog.Int("original", len(params.Paragraphs)),
				slog.Int("remaining", len(paras)+1),
				slog.Int("fontScale", result.FontScale))

			// Site 4: emit hint when paragraphs trimmed for readability.
			if cfg.findings != nil {
				removed := len(params.Paragraphs) - len(paras)
				*cfg.findings = append(*cfg.findings, patterns.FitFinding{
					ValidationError: patterns.ValidationError{
						Path:    cfg.findingPath,
						Code:    patterns.ErrCodeReadabilityTrimmed,
						Message: fmt.Sprintf("trimmed %d paragraphs for readability (fontScale improved to %d%%); removed source content is absent from the deck, split it across slides", removed, result.FontScale/1000),
					},
					Action: "refuse",
				})
			}

			return result
		}
	}

	// Couldn't achieve target — return original calculation
	result, _ := textfit.Calculate(params)
	return result
}

// getShapeDimensions returns the width and height of a shape in EMUs.
// Returns (0, 0) if the shape has no transform.
func getShapeDimensions(shape *shapeXML) (width, height int64) {
	if shape.ShapeProperties.Transform == nil {
		return 0, 0
	}
	t := shape.ShapeProperties.Transform
	// A placeholder turned a quarter turn lays its text along the swapped
	// axes (a 270-degree side label is tall and thin on the slide but wide
	// and short for its text).
	if r := ((t.Rot % 21600000) + 21600000) % 21600000; (r >= 2700000 && r < 8100000) || (r >= 13500000 && r < 18900000) {
		return t.Extent.CY, t.Extent.CX
	}
	return t.Extent.CX, t.Extent.CY
}

// spAutoFitRegexp matches <a:spAutoFit/> or <spAutoFit/> elements in bodyPr inner XML,
// including variants with namespace declarations (e.g., xmlns:a="...").
// This element tells renderers to grow the text box to fit text (used by decorative
// placeholders like section numbers). We strip it when populating body text so that
// normAutofit (shrink text to fit box) can be applied instead.
var spAutoFitRegexp = regexp.MustCompile(`<(?:a:)?spAutoFit\b[^>]*/>|<(?:a:)?spAutoFit\b[^>]*>.*?</(?:a:)?spAutoFit>`)

// normAutofitRegexp matches <a:normAutofit .../> elements in bodyPr inner XML.
// We strip existing normAutofit before computing our own content-aware autofit
// values, since the template's normAutofit was calibrated for placeholder text,
// not for the authored content we are populating.
var normAutofitRegexp = regexp.MustCompile(`<(?:a:)?normAutofit\b[^>]*/>|<(?:a:)?normAutofit\b[^>]*>.*?</(?:a:)?normAutofit>`)

var noAutofitRegexp = regexp.MustCompile(`(?i)<(?:a:)?noautofit\b[^>]*/>|<(?:a:)?noautofit\b[^>]*>.*?</(?:a:)?noautofit>`)

// replaceSpAutoFitWithNorm strips <a:spAutoFit/> from the shape's bodyPr Inner XML.
// In OOXML, spAutoFit means "grow the text box to fit the text" — the opposite of what
// we want for content text. When a layout placeholder (like a section header
// layout's decorative placeholder) has spAutoFit, populating it with long body text causes overflow
// because the text box tries to grow beyond the slide boundary. By stripping spAutoFit,
// the subsequent applySmartAutofit call can add normAutofit (which shrinks text to fit).
func replaceSpAutoFitWithNorm(shape *shapeXML) {
	if shape.TextBody == nil || shape.TextBody.BodyProperties == nil {
		return
	}
	bp := shape.TextBody.BodyProperties
	if bp.Inner == "" {
		return
	}
	cleaned := spAutoFitRegexp.ReplaceAllString(bp.Inner, "")
	if cleaned != bp.Inner {
		shape.growsWithText = true
		slog.Info("replaced spAutoFit with normAutofit-eligible bodyPr",
			slog.String("original_inner", bp.Inner))
		bp.Inner = cleaned
	}
}

// enforceTextWrap ensures the shape's bodyPr has wrap="square" to constrain text
// within the placeholder boundary. Without this, text in two-column or narrow
// placeholders can visually overflow into adjacent shapes (e.g., a chart column).
//
// In OOXML, wrap="square" is the default, but when <a:bodyPr/> is empty and the
// layout is round-tripped through XML parsing, the attribute can be lost.
// Setting it explicitly guarantees rendering engines (PowerPoint, LibreOffice)
// wrap text at the placeholder width defined in <a:xfrm>.
func enforceTextWrap(shape *shapeXML) {
	if shape.TextBody == nil || shape.TextBody.BodyProperties == nil {
		return
	}
	bp := shape.TextBody.BodyProperties
	// Only enforce wrap="square" if not already explicitly set.
	// Respect wrap="none" if explicitly configured by the template.
	if bp.Wrap == "" {
		bp.Wrap = "square"
	}
}

// recordPinnedTitle adds a content title kept at the layout's size to the
// deck's title family, so it shrinks with the rest (equalizeContentTitles).
func recordPinnedTitle(shape *shapeXML, params textfit.Params, cfg *autofitConfig) {
	cc := cfg.contentTitle
	t := shape.ShapeProperties.Transform
	if cc == nil || t == nil || params.FontSizeHPt <= 0 {
		return
	}
	cc.record(contentTitleRecord{
		slideNum: cc.slideNum, shapeID: cc.shapeID, sizeHPt: params.FontSizeHPt, startHPt: params.FontSizeHPt,
		sideTitle: cc.sideTitle, boxCY: t.Extent.CY, used: params, cfg: *cfg,
	})
}
