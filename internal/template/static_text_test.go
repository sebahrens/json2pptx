package template

import (
	"strings"
	"testing"
)

// staticLayoutFixture is a tiny art layout: a headline-sized box, a tagline,
// an empty decoration, a slide-number field and a real placeholder.
const staticLayoutFixture = `<?xml version="1.0"?><p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld name="Art"><p:spTree>
<p:sp><p:nvSpPr><p:cNvPr id="3" name="Tagline"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="100" y="5000000"/><a:ext cx="2000000" cy="600000"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr sz="1400"/><a:t>Stand for it.</a:t></a:r></a:p></p:txBody></p:sp>
<p:sp><p:nvSpPr><p:cNvPr id="2" name="Big Word"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="100" y="1000000"/><a:ext cx="6000000" cy="2000000"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr sz="8800"/><a:t>Thank you.</a:t></a:r></a:p></p:txBody></p:sp>
<p:sp><p:nvSpPr><p:cNvPr id="4" name="Rect"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="10" cy="10"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr/></a:p></p:txBody></p:sp>
<p:sp><p:nvSpPr><p:cNvPr id="5" name="Number"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="10" cy="10"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:fld type="slidenum"><a:t>7</a:t></a:fld></a:p></p:txBody></p:sp>
<p:sp><p:nvSpPr><p:cNvPr id="6" name="Title 1"/><p:cNvSpPr/><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:t>Click</a:t></a:r></a:p></p:txBody></p:sp>
</p:spTree></p:cSld></p:sldLayout>`

func TestStaticTextBoxesFindsNamedBoxesInReadingOrder(t *testing.T) {
	got := StaticTextBoxes([]byte(staticLayoutFixture), nil)
	if len(got) != 2 {
		t.Fatalf("want the two text boxes (not the empty rectangle, the field or the placeholder), got %+v", got)
	}
	if got[0].Slot != "big_word" || got[0].Role != "title" || got[0].Text != "Thank you." || got[0].Index != 900 {
		t.Errorf("first box = %+v, want big_word / title / Thank you. / 900", got[0])
	}
	if got[1].Slot != "tagline" || got[1].Role != "label" || got[1].Bounds.Y != 5000000 {
		t.Errorf("second box = %+v, want tagline / label at y 5000000", got[1])
	}
}

// A run that sets no size takes the list style's: the headline of a designer
// layout is often a bare run under a large lstStyle.
func TestStaticTextBoxSizeFallsBackToTheListStyle(t *testing.T) {
	bare := strings.Replace(staticLayoutFixture, `<a:lstStyle/><a:p><a:r><a:rPr sz="8800"/>`, `<a:lstStyle><a:lvl1pPr><a:defRPr sz="6000"/></a:lvl1pPr></a:lstStyle><a:p><a:r><a:rPr/>`, 1)
	got := StaticTextBoxes([]byte(bare), nil)
	if len(got) < 1 || got[0].FontSize != 6000 || got[0].Role != "title" {
		t.Fatalf("size not read from the list style: %+v", got)
	}
}

func TestStaticTextBoxesDisambiguatesSharedNames(t *testing.T) {
	two := strings.Replace(staticLayoutFixture, `name="Big Word"`, `name="Tagline"`, 1)
	got := StaticTextBoxes([]byte(two), nil)
	if len(got) != 2 || got[0].Slot != "tagline_2" || got[1].Slot != "tagline_3" {
		t.Fatalf("two boxes named alike must be told apart by shape id, got %+v", got)
	}
}
