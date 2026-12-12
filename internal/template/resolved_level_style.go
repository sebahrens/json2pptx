package template

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Resolved inherited text style (go-slide-creator-kd29a)
//
// A placeholder's text inherits its colour, size and weight from the layout
// placeholder's lstStyle, then from the slide master's txStyles. Two passes
// need the answer: the validate-time preflight (PlaceholderInfo) and the
// generator's render pass, which rewrites a failing colour onto the slide. They
// share one resolution so preflight/render parity cannot drift.
//
// InheritedTextStyles is the one resolution, built with the semantics of the
// render pass because that pass decides output bytes:
//
//   - size and weight come from the fragment that styles the level (the
//     layout's level element when it defines one, else the master's); the
//     colour falls back to the master's only when that fragment names none;
//   - the master's titleStyle / bodyStyle / otherStyle are read at every level
//     1-9;
//   - a layout lstStyle without a level-1 element styles level 1 through
//     whatever it states outside the level elements, and the other levels'
//     elements are not read as level 1; a master style without one answers
//     level 1 with its whole body;
//   - a slide placeholder is matched to its layout placeholder by idx, else by
//     type, title and ctrTitle being one type.

var (
	resPhAttrsRe   = regexp.MustCompile(`<p:ph\s*([^/>]*)/?>`)
	resListLevelRe = regexp.MustCompile(`(?s)<a:lvl([1-9])pPr\b(?:[^>]*/>|[^>]*>.*?</a:lvl[1-9]pPr>)`)
	resTypeAttrRe  = regexp.MustCompile(`\btype="([^"]*)"`)
	resIdxAttrRe   = regexp.MustCompile(`\bidx="([^"]*)"`)

	resFillSchemeRe = regexp.MustCompile(`<a:solidFill>\s*<a:schemeClr val="([^"]+)"`)
	resFillSRGBRe   = regexp.MustCompile(`<a:solidFill>\s*<a:srgbClr val="([0-9A-Fa-f]{6})"`)
	resSizeRe       = regexp.MustCompile(`<a:defRPr[^>]*\bsz="(\d+)"`)
	resBoldRe       = regexp.MustCompile(`<a:defRPr[^>]*\bb="([01])"`)

	resMasterStyleRes = [3]*regexp.Regexp{
		regexp.MustCompile(`(?s)<p:titleStyle>(.*?)</p:titleStyle>`),
		regexp.MustCompile(`(?s)<p:bodyStyle>(.*?)</p:bodyStyle>`),
		regexp.MustCompile(`(?s)<p:otherStyle>(.*?)</p:otherStyle>`),
	}
)

// masterTextStyle indexes the three master text styles.
type masterTextStyle int

const (
	masterTitleStyle masterTextStyle = iota
	masterBodyStyle
	masterOtherStyle
)

// masterTextStyleFor maps a slide placeholder's type to the master text style
// that supplies its defaults.
func masterTextStyleFor(phType string) masterTextStyle {
	switch phType {
	case "title", "ctrTitle":
		return masterTitleStyle
	case "body", "subTitle", "":
		return masterBodyStyle
	default:
		return masterOtherStyle
	}
}

// levelFragment is what one styling fragment (a layout or master level
// element) states.
type levelFragment struct {
	present  bool
	colorRef string
	mods     types.BackgroundColorModifiers
	size     int
	bold     bool
}

type layoutPlaceholderStyle struct {
	typ, idx string
	// xml is the whole layout shape, for the consumers that read more of it
	// than its text style (the placeholder's own area fill).
	xml    string
	levels [9]levelFragment
}

// InheritedTextStyles holds the raw per-level styling of one layout's
// placeholders and of its slide master, and resolves a placeholder level from
// them.
type InheritedTextStyles struct {
	// layoutXML and masterXML are the parts the styles were read from, kept
	// so a caller can ask what shape paints behind a placeholder.
	layoutXML, masterXML []byte
	placeholders         []layoutPlaceholderStyle
	master               [3][9]levelFragment
}

// ParseInheritedTextStyles reads the text styling a layout and its slide
// master declare. Either may be nil: a missing layout styles nothing and the
// master answers alone; a missing master leaves only the layout's own styling.
func ParseInheritedTextStyles(layoutXML, masterXML []byte) *InheritedTextStyles {
	s := &InheritedTextStyles{layoutXML: layoutXML, masterXML: masterXML}
	for _, sp := range pptx.ShapeElementRE.FindAllString(string(layoutXML), -1) {
		m := resPhAttrsRe.FindStringSubmatch(sp)
		if m == nil {
			continue
		}
		ph := layoutPlaceholderStyle{typ: attrText(resTypeAttrRe, m[1]), idx: attrText(resIdxAttrRe, m[1]), xml: sp}
		if body := pptx.ListStyleRE.FindStringSubmatch(sp); body != nil {
			for level := 1; level <= 9; level++ {
				ph.levels[level-1] = parseFragment(layoutLevelFragment(body[1], level))
			}
		}
		s.placeholders = append(s.placeholders, ph)
	}
	for style, re := range resMasterStyleRes {
		m := re.FindSubmatch(masterXML)
		if m == nil {
			continue
		}
		for level := 1; level <= 9; level++ {
			s.master[style][level-1] = parseFragment(masterLevelFragment(string(m[1]), level))
		}
	}
	return s
}

func attrText(re *regexp.Regexp, attrs string) string {
	if m := re.FindStringSubmatch(attrs); m != nil {
		return m[1]
	}
	return ""
}

// listLevelElement returns the <a:lvlNpPr> element of a list style for a
// 1-based level, "" when the style does not define that level.
func listLevelElement(lstStyleInner string, level int) string {
	for _, loc := range resListLevelRe.FindAllStringSubmatchIndex(lstStyleInner, -1) {
		if lstStyleInner[loc[2]:loc[3]] == strconv.Itoa(level) {
			return lstStyleInner[loc[0]:loc[1]]
		}
	}
	return ""
}

// layoutLevelFragment is the styling fragment of one level (1-based) of a
// layout placeholder's list style. A list style that defines no first level
// styles it through whatever it states outside the level elements; the other
// levels' elements are not the first level's style.
func layoutLevelFragment(lstStyleInner string, level int) string {
	if lvl := listLevelElement(lstStyleInner, level); lvl != "" {
		return lvl
	}
	if level == 1 {
		return strings.TrimSpace(resListLevelRe.ReplaceAllString(lstStyleInner, ""))
	}
	return ""
}

// masterLevelFragment is the styling fragment of one level (1-based) of a
// master text style; a style that defines no first level answers level 1 with
// its whole body.
func masterLevelFragment(styleBody string, level int) string {
	if lvl := listLevelElement(styleBody, level); lvl != "" {
		return lvl
	}
	if level == 1 {
		return styleBody
	}
	return ""
}

// parseFragment reads the colour, size and weight a styling fragment states.
// The colour is the first solid fill, a scheme reference taking precedence over
// a literal one.
func parseFragment(fragment string) levelFragment {
	f := levelFragment{present: fragment != ""}
	if !f.present {
		return f
	}
	if loc := resFillSchemeRe.FindStringSubmatchIndex(fragment); loc != nil {
		f.colorRef = fragment[loc[2]:loc[3]]
		f.mods = fillModifiers(fragment[loc[0]:])
	} else if loc := resFillSRGBRe.FindStringSubmatchIndex(fragment); loc != nil {
		f.colorRef = "#" + strings.ToUpper(fragment[loc[2]:loc[3]])
		f.mods = fillModifiers(fragment[loc[0]:])
	}
	if m := resSizeRe.FindStringSubmatch(fragment); m != nil {
		if hundredths, err := strconv.Atoi(m[1]); err == nil && hundredths > 0 {
			f.size = hundredths
		}
	}
	if m := resBoldRe.FindStringSubmatch(fragment); m != nil {
		f.bold = m[1] == "1"
	}
	return f
}

// fillModifiers reads the colour transforms of the solid fill that starts the
// given text.
func fillModifiers(fromFill string) types.BackgroundColorModifiers {
	end := strings.Index(fromFill, "</a:solidFill>")
	if end < 0 {
		end = len(fromFill)
	}
	return parseColorModifiers([]byte(fromFill[:end]))
}

// match returns the first layout placeholder a slide placeholder inherits
// from. A placeholder is identified by idx when it has one (several body
// placeholders differ only by index) and by type otherwise; a title is spelled
// either way across templates. A layout may repeat one idx on shapes of
// different types (a subtitle and a body both at idx 1), so an idx match whose
// type is compatible with the slide placeholder's wins over the first shape
// sharing the idx, and the idx alone is the fallback (go-slide-creator-cgye5).
func (s *InheritedTextStyles) match(phType string, phIdx *int) *layoutPlaceholderStyle {
	if s == nil {
		return nil
	}
	if phIdx != nil {
		idx := strconv.Itoa(*phIdx)
		var byIdx *layoutPlaceholderStyle
		for i := range s.placeholders {
			p := &s.placeholders[i]
			if p.idx != idx {
				continue
			}
			if placeholderTypesCompatible(phType, p.typ) {
				return p
			}
			if byIdx == nil {
				byIdx = p
			}
		}
		return byIdx
	}
	for i := range s.placeholders {
		p := &s.placeholders[i]
		switch {
		case phType != "":
			if isTitlePlaceholderType(phType) {
				if isTitlePlaceholderType(p.typ) {
					return p
				}
			} else if p.typ == phType && p.idx == "" {
				return p
			}
		default:
			if p.typ == "" && p.idx == "" {
				return p
			}
		}
	}
	return nil
}

// placeholderTypesCompatible reports whether two ph types name the same kind of
// shape: title and ctrTitle are one, and an absent type, "body" and "obj" are
// the content placeholder (the OOXML default type is obj).
func placeholderTypesCompatible(a, b string) bool {
	return placeholderTypeClass(a) == placeholderTypeClass(b)
}

func placeholderTypeClass(t string) string {
	switch t {
	case "title", "ctrTitle":
		return "title"
	case "", "body", "obj":
		return "body"
	}
	return t
}

func isTitlePlaceholderType(t string) bool { return t == "title" || t == "ctrTitle" }

// own returns the layout placeholder written with exactly this type and idx
// text, counting from zero among those that repeat it (a layout can carry a
// subtitle and a body at the same idx). nil when the layout has no such shape.
func (s *InheritedTextStyles) own(phType string, phIdx *int, nth int) *layoutPlaceholderStyle {
	if s == nil {
		return nil
	}
	idx := ""
	if phIdx != nil {
		idx = strconv.Itoa(*phIdx)
	}
	for i := range s.placeholders {
		p := &s.placeholders[i]
		if p.typ == phType && p.idx == idx {
			if nth == 0 {
				return p
			}
			nth--
		}
	}
	return nil
}

// PlaceholderShape returns the XML of the first layout shape a slide
// placeholder matches, "" when there is none.
func (s *InheritedTextStyles) PlaceholderShape(phType string, phIdx *int) string {
	if p := s.match(phType, phIdx); p != nil {
		return p.xml
	}
	return ""
}

// Parts returns the layout and master XML the styles were read from.
func (s *InheritedTextStyles) Parts() (layoutXML, masterXML []byte) {
	if s == nil {
		return nil, nil
	}
	return s.layoutXML, s.masterXML
}

// Level resolves the text style a slide placeholder (its ph type and idx)
// inherits at one list level (1-based, 1-9), through the first layout
// placeholder it matches. The master text style is chosen by the slide
// placeholder's type, as the renderer does.
func (s *InheritedTextStyles) Level(phType string, phIdx *int, level int) types.ResolvedLevelStyle {
	return s.resolve(s.match(phType, phIdx), masterTextStyleFor(phType), level)
}

// resolve combines one layout placeholder's level fragment (nil: the layout
// states nothing) with the master text style's.
func (s *InheritedTextStyles) resolve(p *layoutPlaceholderStyle, style masterTextStyle, level int) types.ResolvedLevelStyle {
	r := types.ResolvedLevelStyle{Level: level}
	if s == nil || level < 1 || level > 9 {
		return r
	}
	var layout levelFragment
	if p != nil {
		layout = p.levels[level-1]
	}
	master := s.master[style][level-1]

	frag, source := master, types.StyleSourceMaster
	if layout.present {
		frag, source = layout, types.StyleSourceLayout
	} else if !master.present {
		return r
	}
	r.SizeHundredthsPt, r.Bold, r.SizeSource = frag.size, frag.bold, source
	switch {
	case frag.colorRef != "":
		r.ColorRef, r.ColorMods, r.ColorSource = frag.colorRef, frag.mods, source
		if source == types.StyleSourceLayout {
			r.MasterColorRef, r.MasterColorMods = master.colorRef, master.mods
		}
	case source == types.StyleSourceLayout && master.colorRef != "":
		// A layout can override only the size or weight; its colourless level
		// must not mask the colour the master supplies.
		r.ColorRef, r.ColorMods, r.ColorSource = master.colorRef, master.mods, types.StyleSourceMaster
	}
	return r
}

// OwnLevels resolves all nine list levels of one layout placeholder, found by
// its own type and idx (nth counts repeats of the same pair). The validate-time
// preflight describes each layout placeholder separately; the render pass
// reaches a layout placeholder through Level instead, which stops at the first
// shape sharing an idx.
func (s *InheritedTextStyles) OwnLevels(phType string, phIdx *int, nth int) []types.ResolvedLevelStyle {
	p := s.own(phType, phIdx, nth)
	out := make([]types.ResolvedLevelStyle, 0, 9)
	for level := 1; level <= 9; level++ {
		out = append(out, s.resolve(p, masterTextStyleFor(phType), level))
	}
	return out
}

// ownLevelWithMaster is one level of OwnLevels read against a chosen master
// text style: the preflight takes a content placeholder's first level from
// bodyStyle whatever its ph type.
func (s *InheritedTextStyles) ownLevelWithMaster(phType string, phIdx *int, nth, level int, style masterTextStyle) types.ResolvedLevelStyle {
	return s.resolve(s.own(phType, phIdx, nth), style, level)
}
