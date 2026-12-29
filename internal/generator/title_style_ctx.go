package generator

import (
	"regexp"
	"strconv"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// TitleFitContext holds the state for measured title fitting: the theme's
// heading font and a per-master cache of inherited title styles.
type TitleFitContext struct {
	titleFontName   string                                 // theme major (heading) font
	titleStyleCache map[string]template.InheritedTextStyle // masterPath -> inherited title style (lazy)
	bodyStyleCache  map[string]template.InheritedTextStyle // masterPath -> inherited body style (lazy)
	viewingMode     tokens.ViewingMode                     // readability policy mode (go-slide-creator-vbic)
	typeScale       string                                 // deck type_scale: shifts the body target (go-slide-creator-a527w)
	// masterXMLCache holds raw master XML per path, for the inherited-color
	// resolution the contrast pass needs (go-slide-creator-ucmgr).
	masterXMLCache map[string][]byte
	// darkCanvasCache memoises darkCanvasForLayout per layout.
	darkCanvasCache map[string]*patterns.DarkCanvas
	// bgBandsCache memoises backgroundBandsForLayout per layout.
	bgBandsCache map[string][]types.BackgroundBand
	// layoutArtCache memoises layoutArtForLayout per layout.
	layoutArtCache map[string]*template.LayoutArt
	// textScrims are the panels planned for text over mixed pictures, by slide
	// number (text_scrim.go).
	textScrims map[int][]textScrim
	// pictureInk are the regions the ink over a picture must read across, by
	// slide and shape index.
	pictureInk map[int]map[int]*inkRegion
	// groundCache holds each layout's composited ground (ground_contrast.go).
	groundCache map[string]*template.Ground
}

// masterPathForLayout returns the ZIP path of the slide master a layout
// inherits from, or "" when it cannot be resolved.
func (ctx *singlePassContext) masterPathForLayout(layoutID string) string {
	masterPath, err := template.MasterPathForLayout(ctx.readFileWithSyntheticFallback, layoutID)
	if err != nil {
		return ""
	}
	return masterPath
}

// inheritedTitleStyle returns the title text style (size, caps, line spacing,
// typeface) the layout's title placeholder inherits from its slide master.
// Results are cached per master. ok is false when the master has no usable
// title style.
func (ctx *singlePassContext) inheritedTitleStyle(layoutID string) (template.InheritedTextStyle, bool) {
	masterPath := ctx.masterPathForLayout(layoutID)
	if masterPath == "" {
		return template.InheritedTextStyle{}, false
	}
	if ctx.titleStyleCache == nil {
		ctx.titleStyleCache = make(map[string]template.InheritedTextStyle)
	}
	st, cached := ctx.titleStyleCache[masterPath]
	if !cached {
		if data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, masterPath); err == nil {
			st = template.ParseMasterTitleStyle(data)
		}
		ctx.titleStyleCache[masterPath] = st
	}
	return st, st.SizeHPt > 0
}

// titleAutofitOptions returns the autofit options for a title placeholder on
// the given layout: the inherited master title style (so measured fit uses the
// real size / caps / line spacing) and the title role (TITLE_OVERFLOW instead
// of paragraph trimming).
func (ctx *singlePassContext) titleAutofitOptions(layoutID string) []autofitOption {
	opts := []autofitOption{withTitleRole()}
	if st, ok := ctx.inheritedTitleStyle(layoutID); ok {
		if align := ctx.layoutTitleAlign(layoutID); align != "" {
			st.Align = align // the layout placeholder's lstStyle overrides the master
		}
		fontName := resolveStyleFontName(st.Typeface, ctx.themeForLayout(layoutID).titleFont, ctx.themeForLayout(layoutID).bodyFont)
		if fontName == "" {
			fontName = ctx.themeForLayout(layoutID).titleFont
		}
		opts = append(opts, withInheritedTextStyle(st, fontName))
	}
	return opts
}

// inheritedBodyStyle returns the body text style (size, line spacing,
// space-before, typeface) the layout's body placeholders inherit from their
// slide master. Cached per master alongside the title style.
//
// Without it the body autofit guessed: no size (textfit fell back to its own
// default) and a flat 12pt of per-paragraph spacing where midnight-blue's
// master declares 8pt. The guess is what made validate and generate predict
// different font scales for the same fourteen bullets (go-slide-creator-nlrg).
func (ctx *singlePassContext) inheritedBodyStyle(layoutID string) (template.InheritedTextStyle, bool) {
	masterPath := ctx.masterPathForLayout(layoutID)
	if masterPath == "" {
		return template.InheritedTextStyle{}, false
	}
	if ctx.bodyStyleCache == nil {
		ctx.bodyStyleCache = make(map[string]template.InheritedTextStyle)
	}
	st, cached := ctx.bodyStyleCache[masterPath]
	if !cached {
		if data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, masterPath); err == nil {
			st = template.ParseMasterBodyStyle(data)
		}
		ctx.bodyStyleCache[masterPath] = st
	}
	// A master's bodyStyle often declares spacing and line height without a
	// size, and the spacing alone changes the measured fit.
	return st, st.SizeHPt > 0 || st.SpcBefPt > 0 || st.LineSpacingPct > 0
}

// bodyAutofitOptions returns the autofit options for a body placeholder on the
// given layout: the inherited master body style, so the measured fit uses the
// real size, line spacing and space-before instead of defaults.
func (ctx *singlePassContext) bodyAutofitOptions(layoutID string, shape *shapeXML) []autofitOption {
	st, ok := ctx.inheritedBodyStyle(layoutID)
	if !ok {
		return nil
	}
	// The layout placeholder's own level-1 style (size, line spacing, face)
	// wins over the master's: a 20pt kicker box on a master whose body is
	// 36pt was measured at 36pt and refused at 50% (go-slide-creator-s1f4t).
	if lst := ctx.layoutPlaceholderListStyle(layoutID, shape); lst != "" {
		st = st.OverrideFromListStyle(lst)
	}
	fontName := resolveStyleFontName(st.Typeface, ctx.themeForLayout(layoutID).bodyFont, ctx.themeForLayout(layoutID).bodyFont)
	return []autofitOption{withInheritedTextStyle(st, fontName)}
}

// layoutPlaceholderListStyle returns the inner XML of the <a:lstStyle> of the
// layout placeholder the slide shape instantiates (matched on idx, else on
// type), or "" when the layout declares none or the shape is no placeholder.
func (ctx *singlePassContext) layoutPlaceholderListStyle(layoutID string, shape *shapeXML) string {
	if shape == nil {
		return ""
	}
	ph := shape.NonVisualProperties.NvPr.Placeholder
	if ph == nil {
		return ""
	}
	data, err := ctx.readFileWithSyntheticFallback(LayoutPath(layoutID))
	if err != nil {
		return ""
	}
	for _, sp := range pptx.ShapeElementRE.FindAllString(string(data), -1) {
		tag := layoutPhTagRE.FindString(sp)
		if tag == "" || !layoutPhMatches(tag, ph) {
			continue
		}
		if m := pptx.ListStyleRE.FindStringSubmatch(sp); m != nil {
			return m[1]
		}
		return ""
	}
	return ""
}

var (
	layoutPhTagRE  = regexp.MustCompile(`<p:ph\b[^>]*>`)
	layoutPhIdxRE  = regexp.MustCompile(`\bidx="(\d+)"`)
	layoutPhTypeRE = regexp.MustCompile(`\btype="([A-Za-z]+)"`)
)

// layoutPhMatches reports whether a layout's <p:ph> tag is the placeholder ph
// of a slide shape inherits from.
func layoutPhMatches(tag string, ph *placeholderXML) bool {
	if ph.Index != nil {
		m := layoutPhIdxRE.FindStringSubmatch(tag)
		return m != nil && m[1] == strconv.Itoa(*ph.Index)
	}
	m := layoutPhTypeRE.FindStringSubmatch(tag)
	return m != nil && m[1] == ph.Type
}

// isTitleShape reports whether a slide shape is a title placeholder
// (type="title" or "ctrTitle").
func isTitleShape(shape *shapeXML) bool {
	ph := shape.NonVisualProperties.NvPr.Placeholder
	if ph == nil {
		return false
	}
	return ph.Type == "title" || ph.Type == "ctrTitle"
}

var (
	titlePlaceholderShapeRE = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)
	titlePlaceholderTypeRE  = regexp.MustCompile(`<p:ph\b[^>]*\btype="title"`)
	runSizeRE               = regexp.MustCompile(`<a:(?:rPr|endParaRPr|defRPr)\b[^>]*\bsz="(\d+)"`)
)

// drawnTitleSizeHPt is the size a template that declares no title style draws
// its titles at: the size written on the text of the layout's title
// placeholder, else the master's (an exported LibreOffice template has no
// txStyles). 0 when neither names one.
func (ctx *singlePassContext) drawnTitleSizeHPt(layoutID string) int {
	layoutData, err := ctx.readLayoutFile(layoutID)
	if err != nil {
		layoutData = nil
	}
	for _, part := range [][]byte{layoutData, ctx.masterXMLForLayout(layoutID)} {
		for _, sp := range titlePlaceholderShapeRE.FindAll(part, -1) {
			if !titlePlaceholderTypeRE.Match(sp) {
				continue
			}
			if m := runSizeRE.FindSubmatch(sp); m != nil {
				if n, err := strconv.Atoi(string(m[1])); err == nil && n > 0 {
					return n
				}
			}
		}
	}
	return 0
}
