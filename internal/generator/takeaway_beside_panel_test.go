package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

func besideTestFrame() template.ChromeFrame {
	return template.ChromeFrame{
		Content:        template.ChromeRect{X: 800000, Y: 1500000, CX: 7500000, CY: 4000000},
		Takeaway:       template.ChromeRect{X: 8554000, Y: 1500000, CX: 2600000, CY: 4000000},
		TakeawayBeside: true,
	}
}

func exhibitXML(cy int64) []byte {
	return []byte(`<p:graphicFrame><p:xfrm><a:off x="800000" y="1500000"/><a:ext cx="7500000" cy="` + itoa(cy) + `"/></p:xfrm></p:graphicFrame>`)
}

func itoa(n int64) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{digits[n%10]}, b...)
	}
	return string(b)
}

// Beside the exhibit the takeaway is one tinted panel on the exhibit's top and
// bottom edges, its text centred (go-slide-creator-d4qrt).
func TestBesideTakeawayPanelSpansTheExhibit(t *testing.T) {
	frame := besideTestFrame()
	const text = "EMEA is now the cheapest region to serve."
	for _, cy := range []int64{3600000, 2400000} {
		p := besideTakeawayBounds(exhibitXML(cy), text, frame, takeawayStyle{})
		if p.Y != 1500000 || p.CY != cy {
			t.Errorf("panel = %+v, want the exhibit's 1500000 + %d", p, cy)
		}
	}

	// An exhibit shorter than the words: the panel still holds them.
	want := template.LayoutBesidePanel(text, "", frame.Takeaway.CX, 1).HeightEMU
	if p := besideTakeawayBounds(exhibitXML(200000), text, frame, takeawayStyle{}); p.CY != want {
		t.Errorf("panel height %d, want the text's %d", p.CY, want)
	}

	xml := generateBesideTakeawayShapes(text, 100, besideTakeawayBounds(exhibitXML(3000000), text, frame, takeawayStyle{}), takeawayStyle{})
	for _, want := range []string{`name="Takeaway"`, `<a:alpha val="5000"/>`, `anchor="ctr"`, text, `sz="1800"`} {
		if !strings.Contains(xml, want) {
			t.Errorf("panel XML missing %q", want)
		}
	}
}

// An unfilled text box paints only its lines, a filled one its whole box, and a
// backdrop reaching into the side panel's column is not the exhibit.
func TestBesideTakeawayPanelFollowsPaintedEdges(t *testing.T) {
	frame := besideTestFrame()
	sp := func(y, cx, cy int64, fill, body string) string {
		return `<p:sp><p:spPr><a:xfrm><a:off x="800000" y="` + itoa(y) + `"/><a:ext cx="` + itoa(cx) + `" cy="` + itoa(cy) + `"/></a:xfrm>` + fill +
			`</p:spPr>` + body + `</p:sp>`
	}
	const solid = `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill>`
	label := `<p:txBody><a:bodyPr anchor="ctr" tIns="0" bIns="0"/><a:p><a:r><a:rPr sz="1000"/><a:t>Q1</a:t></a:r></a:p></p:txBody>`
	slide := []byte(sp(1500000, 10400000, 4000000, solid, "") + sp(1800000, 1000000, 2000000, solid, "") + sp(3800000, 1000000, 600000, `<a:solidFill><a:schemeClr val="lt1"><a:alpha val="0"/></a:schemeClr></a:solidFill>`, label))
	got := besideTakeawayBounds(slide, "Short.", frame, takeawayStyle{})
	const line = int64(10 * 1.2 * 12700)
	wantBottom := 3800000 + (600000-line)/2 + line
	if got.Y != 1800000 || got.Y+got.CY != wantBottom {
		t.Errorf("panel rows %d..%d, want 1800000..%d", got.Y, got.Y+got.CY, wantBottom)
	}
}

// A takeaway of several lines is a bold lead and the other lines as support
// points, all at the takeaway size, and the panel grows with them.
func TestBesideTakeawayPanelFillsWithSupportPoints(t *testing.T) {
	frame := besideTestFrame()
	const one = "Labour savings drive the case."
	const many = one + "\nMaintenance adds EUR 2m a year.\nPayback comes in year four.\nThe risk is the 2027 tender."
	xml := generateBesideTakeawayShapes(many, 100, besideTakeawayBounds(exhibitXML(3000000), many, frame, takeawayStyle{}), takeawayStyle{})
	for _, want := range []string{`sz="1600"`, `Maintenance adds EUR 2m a year.`, `Payback comes in year four.`, `The risk is the 2027 tender.`, `<a:buChar char="`} {
		if !strings.Contains(xml, want) {
			t.Errorf("panel XML missing %q", want)
		}
	}
	if strings.Count(xml, `<a:buChar`) != 3 {
		t.Errorf("want 3 support bullets, got %d", strings.Count(xml, `<a:buChar`))
	}
	oneH := template.LayoutBesidePanel(one, "", frame.Takeaway.CX, 1).HeightEMU
	manyH := template.LayoutBesidePanel(many, "", frame.Takeaway.CX, 1).HeightEMU
	if manyH <= oneH {
		t.Errorf("a lead with 3 points is %d tall, not taller than the lead alone (%d)", manyH, oneH)
	}
	if strings.Contains(xml, `sz="1800"`) || strings.Count(xml, `sz="1600"`) != 4 {
		t.Errorf("the panel must use one size:\n%s", xml)
	}
	if manyH > frame.Content.CY {
		t.Errorf("panel %d taller than the content area %d", manyH, frame.Content.CY)
	}
}
