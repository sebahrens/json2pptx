package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

// A lower tile row the band cut would reduce to a sliver keeps the frame its
// layout gives it; a body that merely runs on to the footer is still clamped
// (go-slide-creator-wf9da: showeet-dashboards "Template 5" tiles were cut to
// 114641 EMU and their text rendered at 4-9pt).
func TestClampContentPlaceholdersKeepsLowerTileRow(t *testing.T) {
	mk := func(y, cy int64) shapeXML {
		var s shapeXML
		s.NonVisualProperties.NvPr.Placeholder = &placeholderXML{Type: "body"}
		s.ShapeProperties.Transform = &transformXML{Offset: offsetXML{X: 838200, Y: y}, Extent: extentXML{CX: 3000000, CY: cy}}
		return s
	}
	slide := &slideXML{}
	slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{
		mk(4653136, 1957112), // tile row: the cut at 4767777 keeps 6%
		mk(1825625, 4351338), // tall body: keeps 68%
		mk(3000000, 2000000), // keeps exactly half
	}
	frame := template.ChromeFrame{Content: template.ChromeRect{X: 838200, Y: 1738694, CX: 10515600, CY: 3029083}, Fits: true}
	clampContentPlaceholdersToChrome(slide, frame)
	cy := func(i int) int64 {
		return slide.CommonSlideData.ShapeTree.Shapes[i].ShapeProperties.Transform.Extent.CY
	}
	if got := cy(0); got != 1957112 {
		t.Errorf("tile row height = %d, want the layout's 1957112", got)
	}
	if got, want := cy(1), frame.Content.Bottom()-1825625; got != want {
		t.Errorf("tall body height = %d, want clamped to %d", got, want)
	}
	if got, want := cy(2), frame.Content.Bottom()-3000000; got != want {
		t.Errorf("half-kept box height = %d, want clamped to %d", got, want)
	}
}
