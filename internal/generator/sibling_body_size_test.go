package generator

import "testing"

func siblingBox(name string, cx int64, sourceHPt int, sz string) shapeXML {
	s := makeShape(name, "body", nil, 0, 0, cx, 3000000)
	s.bodySourceHPt = sourceHPt
	s.TextBody = &textBodyXML{
		BodyProperties: &bodyPropertiesXML{},
		Paragraphs: []paragraphXML{{Runs: []runXML{{
			RunProperties: &runPropertiesXML{FontSize: sz}, Text: "text",
		}}}},
	}
	return s
}

func siblingSizes(shapes []shapeXML) []string {
	var out []string
	for _, s := range shapes {
		out = append(out, s.TextBody.Paragraphs[0].Runs[0].RunProperties.FontSize)
	}
	return out
}

// Peer body boxes of one frame and template size settle on the smallest size
// any of them holds (go-slide-creator-0iw1z); a box of another frame or another
// template size, or one the fit shrank, keeps its own.
func TestEqualizeSiblingBodySizes(t *testing.T) {
	shapes := []shapeXML{
		siblingBox("body", 1600000, 1200, "1800"),
		siblingBox("body_2", 1600000, 1200, "2000"),
		siblingBox("body_3", 1600000, 1200, "2000"),
		siblingBox("body_4", 1900000, 1200, "2000"),
		siblingBox("body_5", 1600000, 1600, "2400"),
		siblingBox("body_6", 1600000, 1200, "2000"),
	}
	shapes[5].TextBody.BodyProperties.Inner = `<a:normAutofit fontScale="85000"/>`
	var content []ContentItem
	for _, s := range shapes {
		content = append(content, ContentItem{PlaceholderID: s.NonVisualProperties.ConnectionNonVisual.Name, Type: ContentText, Value: "text"})
	}
	slide := &slideXML{}
	slide.CommonSlideData.ShapeTree.Shapes = shapes
	equalizeSiblingBodySizes(slide, content, "")
	got := siblingSizes(slide.CommonSlideData.ShapeTree.Shapes)
	want := []string{"1800", "1800", "1800", "2000", "2400", "2000"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sizes = %v, want %v", got, want)
		}
	}
}
