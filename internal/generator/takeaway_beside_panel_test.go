package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

// Beside the exhibit the takeaway is a tinted panel with the accent bar down
// its left edge, as tall as the exhibit and never shorter than its text
// (go-slide-creator-3bjk7): the old callout was a hairline bar next to a few
// words, with most of the column empty.
func TestBesideTakeawayIsATintedPanelAsTallAsTheExhibit(t *testing.T) {
	frame := template.ChromeFrame{
		Content:        template.ChromeRect{X: 800000, Y: 1500000, CX: 7500000, CY: 4000000},
		Takeaway:       template.ChromeRect{X: 8554000, Y: 1500000, CX: 2600000, CY: 4000000},
		TakeawayBeside: true,
	}
	const text = "EMEA is now the cheapest region to serve."
	exhibit := []byte(`<p:graphicFrame><p:xfrm><a:off x="800000" y="1500000"/><a:ext cx="7500000" cy="1200000"/></p:xfrm></p:graphicFrame>`)
	panel := besideTakeawayBounds(exhibit, text, frame, takeawayStyle{})
	if panel.Y != 1500000 || panel.CY != 1200000 {
		t.Errorf("panel y/height = %d/%d, want the exhibit's 1500000/1200000", panel.Y, panel.CY)
	}
	// A tall exhibit does not turn a short text into a wall of tint.
	tall := []byte(`<p:graphicFrame><p:xfrm><a:off x="800000" y="1500000"/><a:ext cx="7500000" cy="4000000"/></p:xfrm></p:graphicFrame>`)
	if b := besideTakeawayBounds(tall, text, frame, takeawayStyle{}); b.CY >= 4000000 {
		t.Errorf("panel height %d fills the content rows for a short text", b.CY)
	}
	// A short exhibit still gives the text room.
	short := []byte(`<p:graphicFrame><p:xfrm><a:off x="800000" y="1500000"/><a:ext cx="7500000" cy="100000"/></p:xfrm></p:graphicFrame>`)
	if b := besideTakeawayBounds(short, text, frame, takeawayStyle{}); b.CY < besidePanelTextHeight(text, frame.Takeaway.Rect(), takeawayStyle{}) {
		t.Errorf("panel height %d is under what the text needs", b.CY)
	}

	xml := generateBesideTakeawayShapes(text, 100, panel, takeawayStyle{})
	for _, want := range []string{`name="Takeaway"`, `name="Takeaway Bar"`, `<a:alpha val="5000"/>`, `anchor="ctr"`, `schemeClr val="accent1"`, text} {
		if !strings.Contains(xml, want) {
			t.Errorf("panel XML missing %q", want)
		}
	}
}
