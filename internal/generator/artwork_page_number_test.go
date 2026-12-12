package generator

import "testing"

func TestArtworkDrawsPageNumber(t *testing.T) {
	const head = `<p:sldMaster xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree>`
	const tail = `</p:spTree></p:cSld></p:sldMaster>`
	field := `<a:p><a:fld id="{1}" type="slidenum"><a:t>1</a:t></a:fld></a:p>`
	artwork := `<p:sp><p:nvSpPr><p:cNvPr id="2" name="n"/><p:cNvSpPr txBox="1"/><p:nvPr userDrawn="1"/></p:nvSpPr><p:txBody>` + field + `</p:txBody></p:sp>`
	placeholder := `<p:sp><p:nvSpPr><p:cNvPr id="3" name="Slide Number Placeholder"/><p:cNvSpPr/><p:nvPr><p:ph type="sldNum" idx="12"/></p:nvPr></p:nvSpPr><p:txBody>` + field + `</p:txBody></p:sp>`
	plain := `<p:sp><p:nvSpPr><p:cNvPr id="4" name="t"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:txBody><a:p><a:r><a:t>hi</a:t></a:r></a:p></p:txBody></p:sp>`

	cases := []struct {
		name string
		body string
		want bool
	}{
		{"artwork slide number", artwork, true},
		{"placeholder only", placeholder, false},
		{"plain text", plain, false},
		{"placeholder then artwork", placeholder + artwork, true},
		{"artwork then plain", plain + artwork + plain, true},
	}
	for _, c := range cases {
		if got := artworkDrawsPageNumber([]byte(head + c.body + tail)); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
