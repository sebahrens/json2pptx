package generator

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
	"github.com/sebahrens/json2pptx/svggen"
)

// Inherited text contrast (go-slide-creator-ucmgr).
//
// The contrast pass rewrote scheme colors it found in the SLIDE's own XML. Text
// that names no color at all was invisible to it, because there was nothing to
// rewrite: examples/basic-deck.json on a template with an inverted section divider put five white bullets on
// a white section divider and the pass emitted neither a fix nor a finding. The
// color came from the master's bodyStyle (schemeClr tx1) through the layout's
// clrMapOvr (tx1 -> lt1), two files the pass never opened.
//
// So the inherited color is resolved the way the renderer resolves it — slide
// lstStyle, then the LAYOUT's placeholder lstStyle, then the master's txStyles,
// each mapped through the layout's color map override — and when the answer
// fails WCAG against the background the slide actually shows, an explicit color
// is written onto the slide's runs. A swap is recorded either way, so the deck
// reports what it did.

// inheritedColorSource names where a resolved inherited color came from, for the
// swap record an agent reads.
const (
	inheritedSourceLayout = types.StyleSourceLayout
	inheritedSourceMaster = types.StyleSourceMaster
)

// The inherited colour, size and weight of one list level come from
// template.InheritedTextStyles, the one resolution the validate-time preflight
// reads too (go-slide-creator-kd29a); this pass only judges the answer.

// layoutPlaceholderSolidFill resolves a placeholder's own area fill. That
// fill is painted above the slide background, so contrast against <p:bg>
// alone can produce the opposite text color from the one the viewer needs.
func layoutPlaceholderSolidFill(styles *template.InheritedTextStyles, ph *placeholderXML, themeColors []types.ThemeColor, slideBackground string, override map[string]string) string {
	if own := layoutPlaceholderOwnFill(styles, ph, themeColors, slideBackground, override); own != "" {
		return own
	}
	// No fill of its own: the text sits on whatever the layout or master draws
	// behind the placeholder, a title band for one (go-slide-creator-dkqrg).
	return bandUnderPlaceholder(styles, ph, themeColors, slideBackground, override)
}

// layoutPlaceholderOwnFill is the placeholder's own solid area fill, "" when it
// has none.
func layoutPlaceholderOwnFill(styles *template.InheritedTextStyles, ph *placeholderXML, themeColors []types.ThemeColor, slideBackground string, override map[string]string) string {
	if ph == nil {
		return ""
	}
	sp := styles.PlaceholderShape(ph.Type, ph.Index)
	if sp == "" {
		return ""
	}
	fill := extractShapeFillHex([]byte(sp), themeColors, canvasOf(slideBackground))
	if fill == "" || len(override) == 0 {
		return fill
	}
	// Scheme colors on a layout shape obey its clrMapOvr just like
	// inherited text. Resolve the mapped base before applying tint/alpha.
	spPr := []byte(sp)
	if end := bytes.Index(spPr, []byte("</p:spPr>")); end >= 0 {
		spPr = spPr[:end]
	}
	if m := shapeFillSchemeRegexp.FindSubmatch(spPr); len(m) > 1 {
		return applyShapeFillModifiers(resolveSchemeColorMapped(string(m[1]), override, themeColors), spPr, themeColors, canvasOf(slideBackground))
	}
	return fill
}

// layoutPlaceholderGradientFill reports whether the layout paints the
// placeholder with a gradient area fill. Text on it is not judged against the
// slide canvas: the preflight reads the gradient's own stops and never
// predicts a single-colour swap there (go-slide-creator-al1t5), so the render
// passes leave such text alone too.
func layoutPlaceholderGradientFill(styles *template.InheritedTextStyles, ph *placeholderXML) bool {
	if styles == nil || ph == nil {
		return false
	}
	sp := []byte(styles.PlaceholderShape(ph.Type, ph.Index))
	start, end := bytes.Index(sp, []byte("<p:spPr>")), bytes.Index(sp, []byte("</p:spPr>"))
	if start < 0 || end <= start {
		return false
	}
	spPr := sp[start:end]
	if line := shapeLineStartRegexp.FindIndex(spPr); line != nil {
		spPr = spPr[:line[0]]
	}
	return bytes.Contains(spPr, []byte("<a:gradFill"))
}

// inheritedColorFromRef resolves a colour reference of a resolved level style
// (a scheme name or a "#RRGGBB" literal) to hex, scheme names going through the
// layout's colour map.
func inheritedColorFromRef(ref string, override map[string]string, themeColors []types.ThemeColor) string {
	switch {
	case ref == "":
		return ""
	case strings.HasPrefix(ref, "#"):
		return ref
	}
	return resolveSchemeColorMapped(ref, override, themeColors)
}

// levelNamesNoColor reports whether a shape leaves the text color of one list
// level (1-based) entirely inherited. A level that names a color — in the
// shape's list style or on one of its runs — is the existing pass's job:
// rewriting it here would double-fix it and record two swaps for one change.
//
// The question is asked per level because a list style may state a colour on
// one level a shape uses and leave another to the layout or master: the
// lstStyle pass fixes the first, and the second still needs resolving here
// (go-slide-creator-50xzk). A colour the slide states on a level no paragraph
// uses colours nothing, and the lstStyle pass skips it too
// (go-slide-creator-6s2w4).
func levelNamesNoColor(shape *shapeXML, level int) bool {
	if shape.TextBody == nil {
		return false
	}
	if shape.TextBody.ListStyle != nil && listStyleNamesColorOnUsedLevel(shape.TextBody.ListStyle.Inner, map[int]bool{level: true}) {
		return false
	}
	for pi := range shape.TextBody.Paragraphs {
		para := &shape.TextBody.Paragraphs[pi]
		if paragraphListLevel(para) != level {
			continue
		}
		for ri := range para.Runs {
			rPr := para.Runs[ri].RunProperties
			if rPr != nil && strings.Contains(rPr.Inner, "<a:solidFill>") {
				return false
			}
		}
	}
	return true
}

// shapeHasText reports whether a shape carries any run text worth colouring.
func shapeHasText(shape *shapeXML) bool {
	if shape.TextBody == nil {
		return false
	}
	for pi := range shape.TextBody.Paragraphs {
		for ri := range shape.TextBody.Paragraphs[pi].Runs {
			if strings.TrimSpace(shape.TextBody.Paragraphs[pi].Runs[ri].Text) != "" {
				return true
			}
		}
	}
	return false
}

// pinRunColors writes an explicit solid fill onto every run of a shape that
// sits on the given list level (1-based). The color goes on the runs rather
// than the shape's lstStyle so the slide states exactly what was checked: the
// paragraphs of one level, at that level's inherited colour.
func pinRunColors(shape *shapeXML, level int, hex string) {
	fill := fmt.Sprintf(`<a:solidFill><a:srgbClr val="%s"/></a:solidFill>`, strings.TrimPrefix(strings.ToUpper(hex), "#"))
	for pi := range shape.TextBody.Paragraphs {
		para := &shape.TextBody.Paragraphs[pi]
		if paragraphListLevel(para) != level {
			continue
		}
		for ri := range para.Runs {
			run := &para.Runs[ri]
			if run.RunProperties == nil {
				run.RunProperties = &runPropertiesXML{}
			}
			// solidFill precedes the font elements in the rPr child order, and a
			// run this pass touches carries no fill of its own, so prepending is
			// both correct and enough.
			run.RunProperties.Inner = fill + run.RunProperties.Inner
		}
	}
}

// enforceInheritedTextContrastExcept fixes the inherited text colour of the
// slide's placeholders against the background each sits on. env carries the
// slide background (bgHex), the theme and the layout's colour map; styles is
// the resolved inherited text style of the slide's layout and master.
func enforceInheritedTextContrastExcept(slide *slideXML, styles *template.InheritedTextStyles, env contrastEnv, slideIndex int, excluded map[int]bool) []ContrastSwap {
	if slide == nil || styles == nil {
		return nil
	}

	var swaps []ContrastSwap
	for i := range slide.CommonSlideData.ShapeTree.Shapes {
		if excluded[i] {
			continue
		}
		shape := &slide.CommonSlideData.ShapeTree.Shapes[i]
		ph := shape.NonVisualProperties.NvPr.Placeholder
		if ph == nil || !shapeHasText(shape) {
			continue
		}
		effectiveBG := env.bgHex
		fillOf := layoutPlaceholderSolidFill
		if env.grounded {
			fillOf = layoutPlaceholderOwnFill
		}
		if ownFill := fillOf(styles, ph, env.theme, env.bgHex, env.override); ownFill != "" {
			effectiveBG = ownFill
		} else if layoutPlaceholderGradientFill(styles, ph) {
			continue
		}
		bg, bgErr := svggen.ParseColor(effectiveBG)
		if bgErr != nil {
			continue
		}
		// Each level the text sits on is resolved and judged on its own: its
		// colour and size come from that level's fragment. One colour fixed the
		// same way on several levels is one decision, recorded once.
		used := usedListLevels(shape)
		recorded := map[string]bool{}
		for level := 1; level <= 9; level++ {
			if !used[level] || !levelNamesNoColor(shape, level) {
				continue
			}
			swap, ok := inheritedLevelSwap(styles, ph, level, bg, env)
			if !ok {
				continue
			}
			pinRunColors(shape, level, swap.ReplacedColor)
			key := swap.OriginalColor + ">" + swap.ReplacedColor + "@" + swap.Source
			if recorded[key] {
				continue
			}
			recorded[key] = true
			swap.SlideIndex = slideIndex
			swap.Path = slidepath.Slide(slideIndex)
			swaps = append(swaps, swap)
		}
	}
	return swaps
}

// resolvedInheritedColor is the colour one list level inherits, as hex, with
// where it came from: the layout's colour, or the master's when the layout
// names none (or names one the theme cannot resolve).
func resolvedInheritedColor(st types.ResolvedLevelStyle, override map[string]string, themeColors []types.ThemeColor) (hex, source string) {
	hex, source = inheritedColorFromRef(st.ColorRef, override, themeColors), st.ColorSource
	if hex == "" && source == inheritedSourceLayout {
		hex = inheritedColorFromRef(st.MasterColorRef, override, themeColors)
		if hex != "" {
			source = inheritedSourceMaster
		}
	}
	return hex, source
}

// inheritedLevelSwap resolves the colour one list level (1-based) of a
// placeholder inherits and, when it fails WCAG on bg, the replacement for it.
func inheritedLevelSwap(styles *template.InheritedTextStyles, ph *placeholderXML, level int, bg svggen.Color, env contrastEnv) (ContrastSwap, bool) {
	st := styles.Level(ph.Type, ph.Index, level)
	hex, source := resolvedInheritedColor(st, env.override, env.theme)
	if hex == "" && env.grounded {
		hex, source = resolveSchemeColorMapped("tx1", env.override, env.theme), inheritedSourceMaster
	}
	if hex == "" {
		return ContrastSwap{}, false
	}
	current, perr := svggen.ParseColor(hex)
	if perr != nil {
		return ContrastSwap{}, false
	}
	threshold := inheritedTextThreshold(st)
	before := current.ContrastWith(bg)
	if inkKept(current, before, threshold, env.region) {
		return ContrastSwap{}, false
	}
	// pickThemeTextColor ends in a tonal shade of the background, so it
	// always has an answer; a pick that is no better than what it replaces
	// would be a change for nothing, so leave the slide alone. Over a picture
	// region the pick is the verified ink and is written whenever the current
	// one does not read across the region.
	pick := pickThemeTextColor(bg, env.theme, regionThreshold(threshold, env.region))
	after := pick.Color.ContrastWith(bg)
	if env.region == nil && after <= before {
		return ContrastSwap{}, false
	}
	return ContrastSwap{
		OriginalColor:   strings.ToUpper(current.Hex()),
		ReplacedColor:   pick.Hex,
		BackgroundColor: strings.ToUpper(bg.Hex()),
		RatioBefore:     before,
		RatioAfter:      after,
		Source:          source,
	}, true
}

// inheritedTextThreshold returns the WCAG threshold for text at the size and
// weight a resolved level style declares.
func inheritedTextThreshold(st types.ResolvedLevelStyle) float64 {
	pt := 0.0
	if st.SizeHundredthsPt > 0 {
		pt = float64(st.SizeHundredthsPt) / 100.0
	}
	return contrastThresholdFor(pt, st.Bold)
}

// masterXMLForLayout reads the slide master a layout inherits from. It returns
// nil when the master cannot be resolved, which leaves inherited-color checking
// to whatever the layout itself declares.
func (ctx *singlePassContext) masterXMLForLayout(layoutID string) []byte {
	path := ctx.masterPathForLayout(layoutID)
	if path == "" {
		return nil
	}
	if ctx.masterXMLCache == nil {
		ctx.masterXMLCache = map[string][]byte{}
	}
	if data, ok := ctx.masterXMLCache[path]; ok {
		return data
	}
	data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, path)
	if err != nil {
		data = nil
	}
	ctx.masterXMLCache[path] = data
	return data
}

// inheritedTextStylesForLayout resolves, once per layout, the text style its
// placeholders inherit from the layout's lstStyle and the slide master.
func (ctx *singlePassContext) inheritedTextStylesForLayout(layoutID string, layoutData []byte) *template.InheritedTextStyles {
	if styles, ok := ctx.inheritedStyleCache[layoutID]; ok {
		return styles
	}
	if ctx.inheritedStyleCache == nil {
		ctx.inheritedStyleCache = map[string]*template.InheritedTextStyles{}
	}
	styles := template.ParseInheritedTextStyles(layoutData, ctx.masterXMLForLayout(layoutID))
	ctx.inheritedStyleCache[layoutID] = styles
	return styles
}
