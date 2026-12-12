package generator

import (
	"strings"
	"testing"
)

// paragraph_space sets the space before every paragraph after the first, keeps
// a paragraph's own spacing, and sits after lnSpc where one exists
// (go-slide-creator-l5o31).
func TestApplyParagraphSpace(t *testing.T) {
	shape := &shapeXML{TextBody: &textBodyXML{Paragraphs: []paragraphXML{
		{Properties: &paragraphPropertiesXML{Inner: `<a:buNone/>`}},
		{Properties: &paragraphPropertiesXML{Inner: `<a:buChar char="x"/>`}},
		{Properties: &paragraphPropertiesXML{Inner: `<a:lnSpc><a:spcPct val="90000"/></a:lnSpc><a:buChar char="x"/>`}},
		{Properties: &paragraphPropertiesXML{Inner: `<a:spcBef><a:spcPts val="1200"/></a:spcBef>`}},
		{},
	}}}
	applyParagraphSpace(shape, 1800)
	ps := shape.TextBody.Paragraphs
	const spc = `<a:spcBef><a:spcPts val="1800"/></a:spcBef>`
	if strings.Contains(ps[0].Properties.Inner, "spcBef") {
		t.Errorf("first paragraph spaced: %q", ps[0].Properties.Inner)
	}
	if !strings.HasPrefix(ps[1].Properties.Inner, spc) {
		t.Errorf("second paragraph = %q", ps[1].Properties.Inner)
	}
	if !strings.Contains(ps[2].Properties.Inner, `</a:lnSpc>`+spc) {
		t.Errorf("lnSpc paragraph = %q: spcBef must follow lnSpc", ps[2].Properties.Inner)
	}
	if strings.Contains(ps[3].Properties.Inner, "1800") {
		t.Errorf("a paragraph's own spacing was replaced: %q", ps[3].Properties.Inner)
	}
	if ps[4].Properties == nil || ps[4].Properties.Inner != spc {
		t.Errorf("paragraph with no properties = %+v", ps[4].Properties)
	}
}
