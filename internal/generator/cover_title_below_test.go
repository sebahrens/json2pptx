package generator

import "testing"

// A cover whose title is set below its subtitle puts the byline under the
// title, not across it (go-slide-creator-qoirm).
func TestBylineStacksUnderTitleSetBelowSubtitle(t *testing.T) {
	ph := func(typ string, y, h int64, text string) shapeXML {
		x := transformXML{Offset: offsetXML{X: 381000, Y: y}, Extent: extentXML{CX: 8458200, CY: h}}
		return shapeXML{
			NonVisualProperties: nonVisualPropertiesXML{NvPr: nvPrXML{Placeholder: &placeholderXML{Type: typ}}},
			ShapeProperties:     shapePropertiesXML{Transform: &x},
			TextBody:            &textBodyXML{Paragraphs: []paragraphXML{{Runs: []runXML{{Text: text}}}}},
		}
	}
	ctx := &singlePassContext{SlideContext: SlideContext{slideWidth: 12192000, slideHeight: 6858000}}
	spec := SlideSpec{Byline: "Director of People and Places"}
	above := []shapeXML{ph("title", 1000000, 900000, "Where our staff work"), ph("subTitle", 2200000, 600000, "Position paper")}
	below := []shapeXML{ph("subTitle", 1000000, 600000, "Position paper"), ph("title", 2200000, 900000, "Where our staff work")}
	a, ok := ctx.bylineBelowSubtitle(above, spec)
	if !ok {
		t.Fatal("byline dropped on a title-above-subtitle cover")
	}
	b, ok := ctx.bylineBelowSubtitle(below, spec)
	if !ok {
		t.Fatal("byline dropped on a title-below-subtitle cover")
	}
	titleBox := below[1].ShapeProperties.Transform
	if b.rect.Y < titleBox.Offset.Y+titleBox.Extent.CY/2 {
		t.Errorf("byline at y=%d starts inside the title box (%d..%d)", b.rect.Y, titleBox.Offset.Y, titleBox.Offset.Y+titleBox.Extent.CY)
	}
	if b.rect.Y <= a.rect.Y-1500000 {
		t.Errorf("byline under a lower title (y=%d) is not below the subtitle (y=%d)", b.rect.Y, a.rect.Y)
	}
}
