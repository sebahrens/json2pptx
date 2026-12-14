package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

// TestClampKeepsBodyDrawnInTheReservedColumn covers go-slide-creator-ywevq.
// dstk-253 slideLayout102 draws a title panel down the left half and a 22pt body
// under it, 584200..6096000 wide. The content frame starts at 5717283, right
// of the panel, so the horizontal clamp cut the body to the 378717 EMU
// (30pt) strip beyond it; "Regional" then scaled to 60% and was refused as
// TEXT_BELOW_READABLE_MIN. A box that keeps under a quarter of its width
// inside the frame keeps the frame the template drew; one that keeps more is
// still cut.
func TestClampKeepsBodyDrawnInTheReservedColumn(t *testing.T) {
	frame := template.ChromeFrame{Content: template.ChromeRect{X: 5717283, Y: 500000, CX: 6474717, CY: 5800000}}
	mk := func(x, cx int64) *slideXML {
		var s shapeXML
		s.NonVisualProperties.NvPr.Placeholder = &placeholderXML{Type: "body"}
		s.ShapeProperties.Transform = &transformXML{Offset: offsetXML{X: x, Y: 3962400}, Extent: extentXML{CX: cx, CY: 338554}}
		slide := &slideXML{}
		slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{s}
		return slide
	}

	slide := mk(584200, 5511800)
	clampContentPlaceholdersToChrome(slide, frame)
	got := slide.CommonSlideData.ShapeTree.Shapes[0].ShapeProperties.Transform
	if got.Offset.X != 584200 || got.Extent.CX != 5511800 {
		t.Fatalf("body drawn in the reserved column was cut to x=%d cx=%d, want its own 584200 x 5511800", got.Offset.X, got.Extent.CX)
	}
	res, err := textfit.Calculate(textfit.Params{WidthEMU: got.Extent.CX, HeightEMU: got.Extent.CY, FontSizeHPt: 2200, Paragraphs: []string{"Regional"}, PlaceholderInsets: true, InsetsEMU: &[4]int64{}})
	if err != nil {
		t.Fatal(err)
	}
	if res.FontScale != 0 || res.Overflow {
		t.Errorf("one word in the box keeps 22pt: scale=%d overflow=%v", res.FontScale, res.Overflow)
	}

	// Half of the box inside the frame: still cut to it.
	slide = mk(4717283, 2000000)
	clampContentPlaceholdersToChrome(slide, frame)
	got = slide.CommonSlideData.ShapeTree.Shapes[0].ShapeProperties.Transform
	if got.Offset.X != 5717283 || got.Extent.CX != 1000000 {
		t.Errorf("a box half inside the frame = x=%d cx=%d, want cut to 5717283 x 1000000", got.Offset.X, got.Extent.CX)
	}
}
