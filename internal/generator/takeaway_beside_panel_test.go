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

// Beside the exhibit the takeaway is a "what it means" panel with the
// template's device (a tint and an accent rule), sized to its text and centred
// on the exhibit; it is never a half-empty tall box (go-slide-creator-gh5tj).
func TestBesideTakeawayPanelIsContentSizedAndCentredOnTheExhibit(t *testing.T) {
	frame := besideTestFrame()
	const text = "EMEA is now the cheapest region to serve."
	want := template.LayoutBesidePanel(text, "", frame.Takeaway.CX, 1).HeightEMU

	// A tall exhibit: the panel keeps the text's height and sits on its middle.
	tall := besideTakeawayBounds(exhibitXML(4000000), text, frame, takeawayStyle{})
	if tall.CY != want {
		t.Errorf("panel height = %d on a tall exhibit, want the text's %d", tall.CY, want)
	}
	if mid := tall.Y + tall.CY/2; mid < 3490000 || mid > 3510000 {
		t.Errorf("panel centre = %d, want the exhibit's 3500000", mid)
	}
	if tall.CY > frame.Content.CY/2 {
		t.Errorf("panel height %d fills over half the content rows for one sentence", tall.CY)
	}
	// A short exhibit gets the same panel, centred on it.
	short := besideTakeawayBounds(exhibitXML(1200000), text, frame, takeawayStyle{})
	if short.CY != want {
		t.Errorf("panel height = %d on a short exhibit, want %d", short.CY, want)
	}
	if mid := short.Y + short.CY/2; mid < 2090000 || mid > 2110000 {
		t.Errorf("panel centre = %d, want the exhibit's 2100000", mid)
	}

	xml := generateBesideTakeawayShapes(text, 100, tall, takeawayStyle{})
	for _, want := range []string{`name="Takeaway"`, `name="Takeaway Bar"`, `<a:alpha val="5000"/>`, `anchor="ctr"`, `schemeClr val="accent1"`, text, `sz="1800"`} {
		if !strings.Contains(xml, want) {
			t.Errorf("panel XML missing %q", want)
		}
	}
}

// A takeaway of several lines is a lead at the lead size and the other lines as
// support points at the body size, and the panel grows with them.
func TestBesideTakeawayPanelFillsWithSupportPoints(t *testing.T) {
	frame := besideTestFrame()
	const one = "Labour savings drive the case."
	const many = one + "\nMaintenance adds EUR 2m a year.\nPayback comes in year four.\nThe risk is the 2027 tender."
	xml := generateBesideTakeawayShapes(many, 100, besideTakeawayBounds(exhibitXML(3000000), many, frame, takeawayStyle{}), takeawayStyle{})
	for _, want := range []string{`sz="1800"`, `sz="1200"`, `Maintenance adds EUR 2m a year.`, `Payback comes in year four.`, `The risk is the 2027 tender.`, `<a:buChar char="`} {
		if !strings.Contains(xml, want) {
			t.Errorf("panel XML missing %q", want)
		}
	}
	if strings.Count(xml, `<a:buChar`) != 3 {
		t.Errorf("want 3 support bullets, got %d", strings.Count(xml, `<a:buChar`))
	}
	oneH := besideTakeawayBounds(exhibitXML(3000000), one, frame, takeawayStyle{}).CY
	manyH := besideTakeawayBounds(exhibitXML(3000000), many, frame, takeawayStyle{}).CY
	if manyH <= oneH {
		t.Errorf("a lead with 3 points is %d tall, not taller than the lead alone (%d)", manyH, oneH)
	}
	// The points are not the panel's emptiness: the text fills most of the panel.
	if manyH > frame.Content.CY {
		t.Errorf("panel %d taller than the content area %d", manyH, frame.Content.CY)
	}
}
