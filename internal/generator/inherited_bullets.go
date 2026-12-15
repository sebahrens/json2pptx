package generator

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
)

// A placeholder inherits its bullets: from the paragraph, then the layout's
// list style, then the master's bodyStyle. The engine writes a bullet marker
// only where an authored list needs one the inheritance chain does not give
// (a layout that sets buNone on a level the designer then bullets by hand),
// and then it takes the template's own glyph, never one of its own.

// levelDrawsBullet reports whether a paragraph at level renders a bullet glyph
// through inheritance alone. pProps are the paragraph's own properties. When
// the master is unknown (nil), a level that no layer declares counts as
// bulleted, the long-standing assumption.
func (s *shapeXML) levelDrawsBullet(pProps *paragraphPropertiesXML, level int) bool {
	if pProps != nil {
		if state := levelMarkerState(pProps.Inner); state != "" {
			return state == "marked"
		}
	}
	if s.TextBody != nil && s.TextBody.ListStyle != nil {
		if state := levelMarkerState(listStyleLevelBlock(s.TextBody.ListStyle.Inner, level)); state != "" {
			return state == "marked"
		}
	}
	if s.masterBullets == nil {
		return true
	}
	_, ok := s.masterBullets[level]
	return ok
}

// masterBulletFor returns the master's bullet style for a level: the level's
// own, else the nearest bulleted level above it, else the first below.
func (s *shapeXML) masterBulletFor(level int) (template.MasterBulletLevel, bool) {
	if len(s.masterBullets) == 0 {
		return template.MasterBulletLevel{}, false
	}
	for l := level; l >= 0; l-- {
		if b, ok := s.masterBullets[l]; ok {
			return b, true
		}
	}
	for l := level + 1; l < 9; l++ {
		if b, ok := s.masterBullets[l]; ok {
			return b, true
		}
	}
	return template.MasterBulletLevel{}, false
}

// markListParagraph gives a list paragraph at level the template's bullet when
// inheritance would draw none. Paragraphs that already inherit or state a
// bullet are returned unchanged.
func markListParagraph(shape *shapeXML, pProps *paragraphPropertiesXML, level int) *paragraphPropertiesXML {
	return hangListParagraph(shape, markListGlyph(shape, pProps, level), level)
}

// listDefaultHangEMU is the hanging width (0.3125in) a list level gets when its
// template gives none usable: the glyph at the box edge, the text one step in.
const listDefaultHangEMU = 285750

// hangListParagraph makes a list paragraph's bullet hang inside its box
// (go-slide-creator-ufkrg). Layouts and masters of public decks carry
// marL/indent pairs with no hanging indent (marL=228600 indent=0: the glyph
// and every wrapped line start at the same x), pairs that put the glyph left
// of the box (marL=0 indent=-285750), and body styles with no glyph at all, so
// a list reads as plain unmarked lines. Where the effective pair does not
// hang, the paragraph states one that does, keeping the template's own text
// edge where it has one; a level with no glyph anywhere gets a round one.
// Auto-numbered paragraphs are left to hangAutoNumbering.
func hangListParagraph(shape *shapeXML, pProps *paragraphPropertiesXML, level int) *paragraphPropertiesXML {
	if pProps != nil && strings.Contains(pProps.Inner, "<a:buAutoNum") {
		return pProps
	}
	var cloned paragraphPropertiesXML
	if pProps != nil {
		cloned = *pProps
	}
	glyphAdded := false
	if !shape.levelDrawsBullet(&cloned, level) {
		if _, hasMaster := shape.masterBulletFor(level); hasMaster || shape.masterBullets == nil {
			return pProps // markListGlyph's choice (or an unknown master) stands
		}
		cloned.Inner = insertBulletMarkers(bulletMarkerElemRegexp.ReplaceAllString(cloned.Inner, ""),
			`<a:buFont typeface="`+pptx.DefaultBulletFont+`"/><a:buChar char="`+pptx.DefaultBulletChar+`"/>`)
		glyphAdded = true
	}
	block := ""
	if shape.TextBody != nil && shape.TextBody.ListStyle != nil {
		block = listStyleLevelBlock(shape.TextBody.ListStyle.Inner, level)
	}
	marL, haveMarL := effectiveEMU(cloned.MarL, lvlMarginRe, block)
	indent, haveIndent := effectiveEMU(cloned.Indent, lvlIndentRe, block)
	if m, ok := shape.masterBullets[level]; ok {
		if !haveMarL && m.MarL != nil {
			marL, haveMarL = *m.MarL, true
		}
		if !haveIndent && m.Indent != nil {
			indent, haveIndent = *m.Indent, true
		}
	}
	if !haveMarL && !haveIndent && !glyphAdded {
		return pProps // nothing is stated anywhere: the template's own default stands
	}
	if indent < 0 && marL >= -indent {
		if !glyphAdded {
			return pProps // already a hanging pair inside the box
		}
		cloned.MarL, cloned.Indent = &marL, &indent
		cloned.Level = levelOr(cloned.Level, level)
		return &cloned
	}
	hang := listDefaultHangEMU
	switch {
	case indent < 0:
		hang = -indent // the glyph hung left of the box: keep the width, move the text in
	case marL > 0 && marL < hang:
		hang = marL // text edge already set: hang the glyph into it
	}
	marL = max(marL, hang)
	indent = -hang
	cloned.MarL, cloned.Indent = &marL, &indent
	cloned.Level = levelOr(cloned.Level, level)
	return &cloned
}

func levelOr(l *int, level int) *int {
	if l != nil {
		return l
	}
	return &level
}

// markListGlyph is the glyph step of markListParagraph: the template's bullet
// where inheritance would draw none.
func markListGlyph(shape *shapeXML, pProps *paragraphPropertiesXML, level int) *paragraphPropertiesXML {
	if shape.levelDrawsBullet(pProps, level) {
		return pProps
	}
	b, ok := shape.masterBulletFor(level)
	if !ok {
		return pProps
	}
	var cloned paragraphPropertiesXML
	if pProps != nil {
		cloned = *pProps
	}
	cloned.Inner = insertBulletMarkers(bulletMarkerElemRegexp.ReplaceAllString(cloned.Inner, ""), b.Markers)
	if cloned.MarL == nil && b.MarL != nil {
		v := *b.MarL
		cloned.MarL = &v
	}
	if cloned.Indent == nil && b.Indent != nil {
		v := *b.Indent
		cloned.Indent = &v
	}
	if cloned.Level == nil {
		l := level
		cloned.Level = &l
	}
	return &cloned
}

// insertBulletMarkers adds bullet markup in schema order: after spacing,
// before tabLst / defRPr / extLst.
func insertBulletMarkers(inner, markers string) string {
	pos := len(inner)
	for _, tag := range []string{"<a:tabLst", "<a:defRPr", "<a:extLst"} {
		if i := strings.Index(inner, tag); i >= 0 && i < pos {
			pos = i
		}
	}
	return inner[:pos] + markers + inner[pos:]
}
