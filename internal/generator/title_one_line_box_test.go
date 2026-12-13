package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

// A template whose title box is a hair shorter than one line of its own size
// (24pt in a 0.46in box, anchored centre) means one line at that size: a
// short title is not shrunk to the 60% floor (go-slide-creator-z4t3s).
func TestShortTitleKeepsItsSizeInAOneLineBox(t *testing.T) {
	in := TitleFitInput{
		Title:     "Team",
		WidthEMU:  8238319,
		HeightEMU: 418645, // 0.458in
		Style:     template.InheritedTextStyle{SizeHPt: 2400},
		FontName:  "Arial",
	}
	res, err := MeasureTitleFit(in)
	if err != nil {
		t.Skipf("font cache unavailable: %v", err)
	}
	if res.Overflow || res.FontScale != 0 {
		t.Fatalf("a 4-character title in a one-line box: overflow=%v scale=%d, want it at full size", res.Overflow, res.FontScale)
	}
	if m := TitleNeedsShortening(res, in.Style.SizeHPt); m {
		t.Error("a title at full size needs no shortening")
	}

	// A title that wraps keeps the box's real height and still shrinks.
	in.Title = strings.Repeat("A four-week DD tests the two risks ", 3)
	res, err = MeasureTitleFit(in)
	if err != nil {
		t.Fatal(err)
	}
	if res.FontScale == 0 && !res.Overflow {
		t.Error("a three-line title in a one-line box must still shrink or overflow")
	}
}

func TestDeclaresBulletChoice(t *testing.T) {
	cases := []struct {
		name string
		p    *paragraphPropertiesXML
		l    *listStyleXML
		want bool
	}{
		{"nothing", nil, nil, false},
		{"layout lvl1 without a bullet choice", nil, &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="2400"/></a:lvl1pPr>`}, false},
		{"layout lvl1 buNone", nil, &listStyleXML{Inner: `<a:lvl1pPr><a:buNone/></a:lvl1pPr>`}, true},
		{"paragraph buChar", &paragraphPropertiesXML{Inner: `<a:buChar char="x"/>`}, nil, true},
		{"only a lower level declares one", nil, &listStyleXML{Inner: `<a:lvl1pPr/><a:lvl2pPr><a:buNone/></a:lvl2pPr>`}, false},
	}
	for _, c := range cases {
		if got := declaresBulletChoice(c.p, c.l); got != c.want {
			t.Errorf("%s: declaresBulletChoice = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestTitleSlideSubtitleWithoutBulletChoiceShowsNoBullet(t *testing.T) {
	shape := shapeXML{
		NonVisualProperties: nonVisualPropertiesXML{
			ConnectionNonVisual: connectionNonVisualXML{ID: 9, Name: "subtitle"},
			NvPr:                nvPrXML{Placeholder: &placeholderXML{Type: "subTitle"}},
		},
		ShapeProperties: shapePropertiesXML{Transform: &transformXML{Extent: extentXML{CX: 5933759, CY: 622300}}},
		TextBody: &textBodyXML{
			ListStyle:  &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="2400"/></a:lvl1pPr>`},
			Paragraphs: []paragraphXML{emptyParagraph()},
		},
	}
	if err := setTitleSlideTitle(&shape, "subtitle", "Board paper", "Arial"); err != nil {
		t.Fatal(err)
	}
	props := shape.TextBody.Paragraphs[0].Properties
	if props == nil || !strings.Contains(props.Inner, "<a:buNone/>") {
		t.Fatalf("subtitle paragraph properties = %+v, want buNone so it does not inherit the body bullet", props)
	}
}

// go-slide-creator-gyl94: a subtitle remapped onto a body placeholder whose own
// paragraph declares a bullet and hanging indent shows neither.
func TestTitleSlideSubtitleOnBodyHostDropsDeclaredBullet(t *testing.T) {
	marL, indent := 432000, -324000
	shape := shapeXML{
		NonVisualProperties: nonVisualPropertiesXML{
			ConnectionNonVisual: connectionNonVisualXML{ID: 9, Name: "body"},
			NvPr:                nvPrXML{Placeholder: &placeholderXML{Type: ""}},
		},
		ShapeProperties: shapePropertiesXML{Transform: &transformXML{Extent: extentXML{CX: 5933759, CY: 622300}}},
		TextBody: &textBodyXML{
			ListStyle: &listStyleXML{Inner: `<a:lvl1pPr marL="432000" indent="-324000"><a:buFont typeface="Wingdings"/><a:buChar char="x"/></a:lvl1pPr>`},
			Paragraphs: []paragraphXML{{Properties: &paragraphPropertiesXML{
				MarL: &marL, Indent: &indent, Algn: "l",
				Inner: `<a:buFont typeface="Wingdings" charset="2"></a:buFont><a:buChar char="x"></a:buChar>`,
			}}},
		},
	}
	if err := setTitleSlideTitle(&shape, "subtitle", "Prepared by finance", "Arial"); err != nil {
		t.Fatal(err)
	}
	props := shape.TextBody.Paragraphs[0].Properties
	if props == nil || strings.Contains(props.Inner, "buChar") || strings.Contains(props.Inner, "buFont") || !strings.Contains(props.Inner, "<a:buNone/>") {
		t.Fatalf("subtitle paragraph properties = %+v, want buNone only", props)
	}
	if props.MarL == nil || *props.MarL != 0 || props.Indent == nil || *props.Indent != 0 {
		t.Fatalf("subtitle keeps the body's hanging indent: %+v", props)
	}
}
