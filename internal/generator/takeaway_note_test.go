package generator

import (
	"github.com/sebahrens/json2pptx/internal/template"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// TestGenerateTakeawayShape verifies the slide takeaway is the shared
// takeaway component (go-slide-creator-7b5o6): a flush 3pt accent1 bar and
// 14pt bold dk1 text inset 12pt from it, top-anchored, with no fill and no
// outline — not the old peach wash framed by a 1pt accent rule.
func TestGenerateTakeawayShape(t *testing.T) {
	bounds := pptx.RectEmu{X: 838200, Y: 5700000, CX: 10515600, CY: 514350}
	xml := generateTakeawayShapesInBounds("Revenue doubled year over year.", 100, bounds, takeawayStyle{})
	if xml == "" {
		t.Fatal("generateTakeawayShapesInBounds returned empty string")
	}

	wants := []string{
		"Revenue doubled year over year.",
		`name="Takeaway Bar"`,
		`name="Takeaway"`,
		`sz="1400"`,                       // 14pt
		`b="1"`,                           // bold
		`<a:schemeClr val="dk1"`,          // theme ink, not a hex
		`<a:schemeClr val="accent1"`,      // the bar
		`<a:ext cx="38100"`,               // 3pt bar
		`<a:off x="838200" y="5700000"/>`, // bar flush at the band's left edge
		`lIns="190500"`,                   // bar (3pt) + 12pt to the text
		`anchor="t"`,                      // top-anchored
	}
	for _, want := range wants {
		if !strings.Contains(xml, want) {
			t.Errorf("generateTakeawayShapesInBounds() missing %q in:\n%s", want, xml)
		}
	}
	for _, reject := range []string{"lumMod", "lumOff", "1F1F1F", `<a:ln w="12700"`} {
		if strings.Contains(xml, reject) {
			t.Errorf("takeaway must carry no tint, rule or hex ink; found %q in:\n%s", reject, xml)
		}
	}
	// One line of text: the band shrinks to the words instead of running the
	// bar the whole reserved rectangle.
	if h := takeawayBandHeight("Revenue doubled year over year.", bounds, takeawayStyle{}); h >= bounds.CY {
		t.Errorf("one-line band height = %d, want < reserved %d", h, bounds.CY)
	}
	if !strings.Contains(generateTakeawayShapesInBounds("x", 1, bounds, takeawayStyle{InkHex: "#F0F0F0"}), `srgbClr val="F0F0F0"`) {
		t.Error("a dark layout's measured ink must replace dk1")
	}
}

// TestInsertTakeaway verifies that insertTakeaway places the shape inside
// the spTree (before its closing tag) without corrupting the surrounding XML.
func TestInsertTakeaway(t *testing.T) {
	const slide = `<?xml version="1.0"?><p:sld xmlns:p="x"><p:cSld><p:spTree><p:sp/></p:spTree></p:cSld></p:sld>`
	out, err := insertStyledTakeaway([]byte(slide), "Hello world", pptx.RectEmu{X: 1, Y: 2, CX: 3, CY: 4}, takeawayStyle{})
	if err != nil {
		t.Fatalf("insertTakeaway error: %v", err)
	}
	got := string(out)
	if !strings.Contains(got, "Hello world") {
		t.Errorf("inserted slide missing takeaway text:\n%s", got)
	}
	if !strings.Contains(got, "</p:spTree>") || !strings.Contains(got, "</p:sld>") {
		t.Errorf("inserted slide missing closing tags:\n%s", got)
	}
	// The takeaway shape must appear before the spTree closes.
	idxTakeaway := strings.Index(got, "Hello world")
	idxClose := strings.Index(got, "</p:spTree>")
	if idxTakeaway < 0 || idxClose < 0 || idxTakeaway >= idxClose {
		t.Errorf("takeaway shape not inside spTree: takeaway@%d, close@%d", idxTakeaway, idxClose)
	}
}

// A takeaway beside the exhibit is centred on what the slide draws in the
// exhibit column, not on the content area (go-slide-creator-7m8fu): a short
// table leaves the area half empty and the callout must not hang below it.
func TestBesideTakeawayBoundsCentreOnTheExhibit(t *testing.T) {
	frame := template.ChromeFrame{
		Content:        template.ChromeRect{X: 800000, Y: 1500000, CX: 7500000, CY: 4000000},
		Takeaway:       template.ChromeRect{X: 8554000, Y: 1500000, CX: 2600000, CY: 4000000},
		TakeawayBeside: true,
	}
	const text = "EMEA is now the cheapest region to serve."
	slide := []byte(`<p:sp><p:spPr><a:xfrm><a:off x="800000" y="300000"/><a:ext cx="9000000" cy="900000"/></a:xfrm></p:spPr></p:sp>` + // title: above the content rows
		`<p:graphicFrame><p:xfrm><a:off x="800000" y="1500000"/><a:ext cx="7500000" cy="1200000"/></p:xfrm></p:graphicFrame>`) // a three-row table
	got := besideTakeawayBounds(slide, text, frame, takeawayStyle{})
	if got.X != frame.Takeaway.X || got.CX != frame.Takeaway.CX {
		t.Errorf("callout x/width = %d/%d, want the side panel %d/%d", got.X, got.CX, frame.Takeaway.X, frame.Takeaway.CX)
	}
	if got.CY >= frame.Takeaway.CY {
		t.Errorf("callout height %d fills the panel; it should be the text's height", got.CY)
	}
	centre, want := got.Y+got.CY/2, int64(1500000+1200000/2)
	if diff := centre - want; diff < -1 || diff > 1 {
		t.Errorf("callout centre y = %d, want the table's centre %d", centre, want)
	}

	// Nothing measurable in the column: the content area's centre.
	empty := besideTakeawayBounds(nil, text, frame, takeawayStyle{})
	if centre, want := empty.Y+empty.CY/2, int64(1500000+4000000/2); centre < want-1 || centre > want+1 {
		t.Errorf("with no exhibit shapes the callout centre is %d, want %d", centre, want)
	}

	// Never outside the content rows.
	low := []byte(`<a:off x="800000" y="5400000"/><a:ext cx="7500000" cy="100000"/>`)
	if b := besideTakeawayBounds(low, text, frame, takeawayStyle{}); b.Y+b.CY > frame.Content.Bottom() || b.Y < frame.Content.Y {
		t.Errorf("callout %+v leaves the content rows %+v", b, frame.Content)
	}
}
