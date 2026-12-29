package generator

import (
	"github.com/sebahrens/json2pptx/internal/template"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// TestGenerateTakeawayShape verifies the slide takeaway is the shared
// takeaway component (go-slide-creator-7b5o6, go-slide-creator-kcqsd): 14pt
// bold dk1 text on the 5% tint, top-anchored, with no accent bar and no
// outline, the slab's edges on the column's.
func TestGenerateTakeawayShape(t *testing.T) {
	bounds := pptx.RectEmu{X: 838200, Y: 5700000, CX: 10515600, CY: 514350}
	xml := generateTakeawayShapesInBounds("Revenue doubled year over year.", 100, bounds, takeawayStyle{})
	if xml == "" {
		t.Fatal("generateTakeawayShapesInBounds returned empty string")
	}

	wants := []string{
		"Revenue doubled year over year.",
		`name="Takeaway"`,
		`sz="1400"`,                       // 14pt
		`b="1"`,                           // bold
		`<a:schemeClr val="dk1"`,          // theme ink, not a hex
		`<a:off x="838200" y="5700000"/>`, // the slab starts on the column
		`lIns="127000"`,
		`tIns="76200"`,
		`<a:alpha val="5000"/>`,
		`anchor="ctr"`, // centred on the band (go-slide-creator-kt9b4)
	}
	for _, want := range wants {
		if !strings.Contains(xml, want) {
			t.Errorf("generateTakeawayShapesInBounds() missing %q in:\n%s", want, xml)
		}
	}
	for _, reject := range []string{"Takeaway Bar", "accent1", "lumMod", "lumOff", "1F1F1F", `<a:ln w="12700"`} {
		if strings.Contains(xml, reject) {
			t.Errorf("takeaway must carry no accent, rule or hex ink; found %q in:\n%s", reject, xml)
		}
	}
	// One line of text: the band shrinks to the words instead of running the
	// whole reserved rectangle.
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

// A takeaway beside the exhibit is level with the top of what the slide draws
// in the exhibit column (go-slide-creator-7m8fu, go-slide-creator-kcqsd).
func TestBesideTakeawayBoundsAlignWithTheExhibit(t *testing.T) {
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
	if got.CY != 1200000 {
		t.Errorf("callout height %d, want the table's 1200000", got.CY)
	}
	if got.Y != 1500000 {
		t.Errorf("callout top = %d, want the table's 1500000", got.Y)
	}

	// Nothing measurable in the column: the content area's top.
	if empty := besideTakeawayBounds(nil, text, frame, takeawayStyle{}); empty.Y != frame.Content.Y {
		t.Errorf("with no exhibit shapes the callout top is %d, want %d", empty.Y, frame.Content.Y)
	}

	// Never outside the content rows.
	low := []byte(`<a:off x="800000" y="5400000"/><a:ext cx="7500000" cy="100000"/>`)
	if b := besideTakeawayBounds(low, text, frame, takeawayStyle{}); b.Y+b.CY > frame.Content.Bottom() || b.Y < frame.Content.Y {
		t.Errorf("callout %+v leaves the content rows %+v", b, frame.Content)
	}
}
