package template

import (
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Per-level placeholder text colour (go-slide-creator-50xzk)
//
// PlaceholderInfo's FontColor / InheritedFontColor describe list level 0 only.
// A nested bullet renders at a deeper level, whose colour the layout's
// lstStyle or the master's text style may state separately; the render-time
// contrast passes check each level a paragraph sits on
// (internal/generator/text_contrast.go, inherited_text_contrast.go), so the
// validate-time preflight needs the same per-level colour or it stays silent
// about a swap generate goes on to make.

var (
	masterBodyStyleRe = regexp.MustCompile(`(?s)<p:bodyStyle>(.*?)</p:bodyStyle>`)
	listLevelElemRe   = regexp.MustCompile(`(?s)<a:lvl([1-9])pPr\b(?:[^>]*/>|[^>]*>(.*?)</a:lvl[1-9]pPr>)`)
)

// FirstBulletLevel returns the first level of a slide master's bodyStyle that
// draws a bullet marker (0-based: lvl1pPr is 0), which is the a:pPr lvl the
// generator writes a top-level bullet at. A level that carries <a:buNone/> is
// a heading level without a marker. It returns -1 when the master has no
// bodyStyle or every level it defines is unmarked.
func FirstBulletLevel(masterXML []byte) int {
	m := masterBodyStyleRe.FindSubmatch(masterXML)
	if m == nil {
		return -1
	}
	first := -1
	for _, lvl := range listLevelElemRe.FindAllSubmatch(m[1], -1) {
		level := int(lvl[1][0] - '1')
		if strings.Contains(string(lvl[2]), "buNone") {
			continue
		}
		if first < 0 || level < first {
			first = level
		}
	}
	return first
}

// placeholderLevelText derives the text colour of every list level below the
// first that the layout placeholder or its master states a colour for, from the
// resolved per-level styles (levels 1-9, 1-based).
//
// The size and weight recorded with a colour are the ones the render-time
// pass reads its WCAG threshold from: the layout's own level element when the
// layout defines that level (whether or not it states a size), else the
// master's.
func placeholderLevelText(levels []types.ResolvedLevelStyle, clrMapOvr map[string]string) []types.PlaceholderLevelText {
	var out []types.PlaceholderLevelText
	for _, st := range levels {
		if st.Level < 2 || st.ColorRef == "" {
			continue
		}
		out = append(out, types.PlaceholderLevelText{
			Level:      st.Level - 1,
			Color:      inheritedPlaceholderColor(st.ColorRef, clrMapOvr),
			ColorMods:  st.ColorMods,
			FontSize:   st.SizeHundredthsPt,
			Bold:       st.Bold,
			FromMaster: st.ColorSource == types.StyleSourceMaster,
		})
	}
	return out
}
