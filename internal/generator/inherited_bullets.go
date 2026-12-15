package generator

import (
	"strings"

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
