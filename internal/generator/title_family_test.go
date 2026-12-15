package generator

import (
	"strconv"
	"testing"
)

// Titles of one layout family that only shrank (none needed the wrap regime)
// still share one size: the smallest any of them was fitted to, so a deck does
// not run 30.5pt, 33pt and 39.5pt titles on one layout (go-slide-creator-0amle).
func TestShrunkContentTitlesShareOneFamilySize(t *testing.T) {
	ctx := &singlePassContext{}
	ctx.templateSlideData = map[int]*slideXML{}
	titles := []string{
		"Three reasons point the same way",
		"We should become a neighbourhood-first employer",
		"Four risks, each with a named response",
		"What we are not proposing",
	}
	for i, title := range titles {
		slideNum := i + 1
		shape := shapeXML{
			NonVisualProperties: nonVisualPropertiesXML{
				ConnectionNonVisual: connectionNonVisualXML{ID: 10, Name: "title"},
				NvPr:                nvPrXML{Placeholder: &placeholderXML{Type: "title"}},
			},
			ShapeProperties: shapePropertiesXML{Transform: &transformXML{Offset: offsetXML{X: 671173, Y: 596385}, Extent: extentXML{CX: 8229600, CY: 1143000}}},
			TextBody: &textBodyXML{
				BodyProperties: &bodyPropertiesXML{},
				ListStyle:      &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="4400"/></a:lvl1pPr>`},
				Paragraphs:     []paragraphXML{{}},
			},
		}
		slide := &slideXML{}
		slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{shape}
		ctx.templateSlideData[slideNum] = slide
		cc := &contentTitleCfg{roomEMU: TitleGrowRoomEMU(0, nil), record: ctx.recordContentTitle, shapeID: 10, slideNum: slideNum}
		if err := populateShapeText(&slide.CommonSlideData.ShapeTree.Shapes[0], ContentItem{PlaceholderID: "title", Type: ContentText, Value: title}, 0, "Arial",
			withTitleRole(), withContentTitleWrap(cc)); err != nil {
			t.Fatal(err)
		}
	}
	own := map[int]int{}
	smallest := 1 << 30
	for _, r := range ctx.contentTitles {
		own[r.slideNum] = r.sizeHPt
		smallest = min(smallest, r.sizeHPt)
	}
	if smallest >= 4400 {
		t.Fatalf("no title shrank (%v): the fixture needs a longer title", own)
	}
	ctx.equalizeContentTitles()
	for n := 1; n <= len(titles); n++ {
		rp := ctx.templateSlideData[n].CommonSlideData.ShapeTree.Shapes[0].TextBody.Paragraphs[0].Runs[0].RunProperties
		if rp == nil || rp.FontSize != strconv.Itoa(smallest) {
			t.Errorf("slide %d: run properties = %+v, want size %d (own sizes %v)", n, rp, smallest, own)
		}
	}
}
