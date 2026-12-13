package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/svggen"
)

// A placeholder whose text colour is a literal sRGB value is repaired like one
// naming a scheme slot: white sRGB on a white page used to ship untouched while
// contrast_predicted announced the swap (go-slide-creator-zeqce).
func TestEnforceTextContrastInShapeRepairsSrgbText(t *testing.T) {
	slide := bodySlide("Visible")
	shape := &slide.CommonSlideData.ShapeTree.Shapes[0]
	const white = `<a:solidFill><a:srgbClr val="FFFFFF"></a:srgbClr></a:solidFill>`
	shape.TextBody.ListStyle.Inner = `<a:lvl1pPr><a:defRPr sz="1200">` + white + `</a:defRPr></a:lvl1pPr>`
	shape.TextBody.Paragraphs[0].Runs[0].RunProperties = &runPropertiesXML{FontSize: "1200", Inner: white}
	swaps := enforceTextContrastInShape(shape, svggen.MustParseColor("#FFFFFF"), "#FFFFFF", modernLikeTheme(), 0, nil, false)
	if len(swaps) != 2 {
		t.Fatalf("want a swap for the list style and the run, got %+v", swaps)
	}
	for _, s := range swaps {
		if s.RatioBefore >= 4.5 || s.RatioAfter < 4.5 {
			t.Errorf("swap does not repair to AA: %+v", s)
		}
	}
	if strings.Contains(shape.TextBody.ListStyle.Inner, `FFFFFF`) || strings.Contains(shape.TextBody.Paragraphs[0].Runs[0].RunProperties.Inner, `FFFFFF`) {
		t.Error("white sRGB text survived on a white page")
	}
}
