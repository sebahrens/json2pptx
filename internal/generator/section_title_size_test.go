package generator

import (
	"strings"
	"testing"
)

func sectionTitleShape(cx int64, text string) *shapeXML {
	return &shapeXML{
		NonVisualProperties: nonVisualPropertiesXML{NvPr: nvPrXML{Placeholder: &placeholderXML{Type: "title"}}},
		ShapeProperties:     shapePropertiesXML{Transform: &transformXML{Extent: extentXML{CX: cx, CY: 2852737}}},
		TextBody: &textBodyXML{BodyProperties: &bodyPropertiesXML{},
			ListStyle:  &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="6000"/></a:lvl1pPr>`},
			Paragraphs: []paragraphXML{{Runs: []runXML{{Text: text}}}}},
	}
}

// A section title that measures one line at the layout's 60pt keeps it: the
// character-count estimate must not cap it (go-slide-creator-tru6j).
func TestSectionTitleKeepsLayoutSizeWhenItMeasuresOneLine(t *testing.T) {
	shape := sectionTitleShape(10515600, "Here is your section title")
	fitSectionTitle(shape, "Here is your section title", true)
	if got := shape.TextBody.ListStyle.Inner; !strings.Contains(got, `sz="6000"`) {
		t.Errorf("section title shrunk below the layout's 60pt: %s", got)
	}
}

// A title that really wraps at the layout size is still capped to one line.
func TestSectionTitleStillCappedWhenItWraps(t *testing.T) {
	shape := sectionTitleShape(6400800, "Section title goes here")
	fitSectionTitle(shape, "Section title goes here", true)
	if got := shape.TextBody.ListStyle.Inner; strings.Contains(got, `sz="6000"`) {
		t.Errorf("section title not capped when it wraps: %s", got)
	}
}
