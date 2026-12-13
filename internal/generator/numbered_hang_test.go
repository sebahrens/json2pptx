package generator

import "testing"

// Auto-numbered paragraphs in a list whose body style has no hanging indent get
// one, so the number is not run into the text ("1.Agree"); a list whose level
// states a hang, or inherits the master's, is left alone (go-slide-creator-3om4i).
func TestHangAutoNumberingGivesAFlatListARoomForTheNumber(t *testing.T) {
	lvl := 0
	flat := &listStyleXML{Inner: `<a:lvl1pPr marL="0" indent="0"><a:buNone/><a:defRPr sz="2000"/></a:lvl1pPr>`}
	paras := []paragraphXML{{Properties: &paragraphPropertiesXML{Level: &lvl}}}
	hangAutoNumbering(paras, flat)
	p := paras[0].Properties
	if p.MarL == nil || p.Indent == nil || *p.MarL <= 0 || *p.Indent != -*p.MarL {
		t.Fatalf("flat list: marL=%v indent=%v, want a positive hang and the opposite indent", p.MarL, p.Indent)
	}
	if want := 2000 * 127 * 19 / 10; *p.MarL != want {
		t.Errorf("hang = %d EMU, want 1.9 ems of the 20pt level = %d", *p.MarL, want)
	}

	// A level that already hangs keeps its margins.
	hung := &listStyleXML{Inner: `<a:lvl1pPr marL="342900" indent="-342900"><a:buChar char="x"/></a:lvl1pPr>`}
	paras = []paragraphXML{{Properties: &paragraphPropertiesXML{Level: &lvl}}}
	hangAutoNumbering(paras, hung)
	if paras[0].Properties.MarL != nil || paras[0].Properties.Indent != nil {
		t.Errorf("a list that hangs was rewritten: %+v", paras[0].Properties)
	}

	// A level that states nothing inherits the master: not guessed at.
	paras = []paragraphXML{{Properties: &paragraphPropertiesXML{Level: &lvl}}}
	hangAutoNumbering(paras, &listStyleXML{Inner: `<a:lvl1pPr><a:buNone/></a:lvl1pPr>`})
	if paras[0].Properties.MarL != nil {
		t.Errorf("an inherited margin was overridden: %+v", paras[0].Properties)
	}

	// A paragraph's own margins win over the list style's.
	zero := 0
	paras = []paragraphXML{{Properties: &paragraphPropertiesXML{Level: &lvl, MarL: &zero, Indent: &zero}}}
	hangAutoNumbering(paras, hung)
	if paras[0].Properties.MarL == nil || *paras[0].Properties.MarL == 0 {
		t.Errorf("a paragraph stating marL=0 indent=0 kept it: %+v", paras[0].Properties)
	}
}
