package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

// go-slide-creator-ufkrg: an authored list's bullet hangs inside its box
// whatever the layout or master states, and carries a glyph.
func TestHangListParagraph(t *testing.T) {
	glyph := template.MasterBulletLevel{Markers: `<a:buChar char="•"/>`}
	cases := []struct {
		name         string
		list         string
		master       map[int]template.MasterBulletLevel
		wantMarL     int
		wantIndent   int
		wantUnchaged bool
	}{
		{name: "no hanging indent", list: `<a:lvl1pPr marL="228600" indent="0"><a:buChar char="•"/></a:lvl1pPr>`,
			master: map[int]template.MasterBulletLevel{0: glyph}, wantMarL: 228600, wantIndent: -228600},
		{name: "glyph left of the box", list: `<a:lvl1pPr marL="0" indent="-285750"><a:buChar char="•"/></a:lvl1pPr>`,
			master: map[int]template.MasterBulletLevel{0: glyph}, wantMarL: 285750, wantIndent: -285750},
		{name: "already hanging", list: `<a:lvl1pPr marL="342900" indent="-342900"><a:buChar char="•"/></a:lvl1pPr>`,
			master: map[int]template.MasterBulletLevel{0: glyph}, wantUnchaged: true},
		{name: "no glyph anywhere", list: `<a:lvl1pPr marL="0" indent="0"/>`,
			master: map[int]template.MasterBulletLevel{1: glyph}, wantMarL: 285750, wantIndent: -285750},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			shape := &shapeXML{TextBody: &textBodyXML{ListStyle: &listStyleXML{Inner: c.list}}, masterBullets: c.master}
			got := markListParagraph(shape, &paragraphPropertiesXML{}, 0)
			if c.wantUnchaged {
				if got.MarL != nil || got.Indent != nil {
					t.Fatalf("a hanging pair was rewritten: %v/%v", got.MarL, got.Indent)
				}
				return
			}
			if got.MarL == nil || got.Indent == nil || *got.MarL != c.wantMarL || *got.Indent != c.wantIndent {
				t.Fatalf("pair = %v/%v, want %d/%d", got.MarL, got.Indent, c.wantMarL, c.wantIndent)
			}
			if *got.MarL < -*got.Indent {
				t.Errorf("the bullet sits outside the box")
			}
		})
	}

	// A body style with no glyph at any level gets a round one.
	shape := &shapeXML{TextBody: &textBodyXML{ListStyle: &listStyleXML{Inner: `<a:lvl1pPr marL="0" indent="0"/>`}}, masterBullets: map[int]template.MasterBulletLevel{}}
	got := hangListParagraph(shape, markListGlyph(shape, nil, 0), 0)
	if got == nil || !strings.Contains(got.Inner, "<a:buChar") {
		t.Fatalf("no glyph written for a list on a template without one: %+v", got)
	}
}

// go-slide-creator-woreu: a single flat line on a level that draws no glyph
// stays unmarked; a two-line list gets the template's glyph.
func TestSingleLineSlotListGetsNoGlyph(t *testing.T) {
	glyph := template.MasterBulletLevel{Markers: `<a:buChar char="•"/>`}
	shape := &shapeXML{TextBody: &textBodyXML{ListStyle: &listStyleXML{Inner: `<a:lvl1pPr marL="0" indent="0"><a:buNone/></a:lvl1pPr>`}}, masterBullets: map[int]template.MasterBulletLevel{0: glyph}}
	if err := setBulletParagraphs(shape, "body", []string{"Role line"}, 0); err != nil {
		t.Fatal(err)
	}
	if p := shape.TextBody.Paragraphs[0].Properties; p != nil && strings.Contains(p.Inner, "buChar") {
		t.Errorf("single line got a glyph: %s", p.Inner)
	}
	shape2 := &shapeXML{TextBody: &textBodyXML{ListStyle: &listStyleXML{Inner: `<a:lvl1pPr marL="0" indent="0"><a:buNone/></a:lvl1pPr>`}}, masterBullets: map[int]template.MasterBulletLevel{0: glyph}}
	if err := setBulletParagraphs(shape2, "body", []string{"One", "Two"}, 0); err != nil {
		t.Fatal(err)
	}
	if p := shape2.TextBody.Paragraphs[0].Properties; p == nil || !strings.Contains(p.Inner, "buChar") {
		t.Errorf("a two-line list lost its glyph: %+v", p)
	}
}

// go-slide-creator-woreu: plain: true writes a multi-line list without glyph
// or hanging indent, numbered-looking lines included, nested lines stepping in.
func TestPlainListWritesNoGlyphOrHang(t *testing.T) {
	glyph := template.MasterBulletLevel{Markers: `<a:buChar char="•"/>`}
	mk := func() *shapeXML {
		return &shapeXML{TextBody: &textBodyXML{ListStyle: &listStyleXML{Inner: `<a:lvl1pPr marL="285750" indent="-285750"><a:buChar char="•"/></a:lvl1pPr>`}}, masterBullets: map[int]template.MasterBulletLevel{0: glyph}}
	}
	shape := mk()
	if err := setBulletParagraphs(shape, "body", plainBullets{Bullets: []string{"1. One", "Two", "  Sub"}}, 0); err != nil {
		t.Fatal(err)
	}
	for i, p := range shape.TextBody.Paragraphs {
		pp := p.Properties
		if pp == nil || !strings.Contains(pp.Inner, "<a:buNone/>") || strings.Contains(pp.Inner, "buChar") || strings.Contains(pp.Inner, "buAutoNum") {
			t.Errorf("paragraph %d carries a glyph: %+v", i, pp)
			continue
		}
		if pp.Indent == nil || *pp.Indent != 0 {
			t.Errorf("paragraph %d keeps a hanging indent: %+v", i, pp)
		}
	}
	if got := shape.TextBody.Paragraphs[0].Runs[0].Text; got != "1. One" {
		t.Errorf("typed number rewritten: %q", got)
	}
	if m := shape.TextBody.Paragraphs[2].Properties.MarL; m == nil || *m == 0 {
		t.Errorf("sub-line does not step in")
	}
	// The default is unchanged: the same lines without the switch keep the glyph.
	def := mk()
	if err := setBulletParagraphs(def, "body", []string{"One", "Two"}, 0); err != nil {
		t.Fatal(err)
	}
	if p := def.TextBody.Paragraphs[0].Properties; p == nil || strings.Contains(p.Inner, "buNone") {
		t.Errorf("default list lost its glyph: %+v", p)
	}
}
