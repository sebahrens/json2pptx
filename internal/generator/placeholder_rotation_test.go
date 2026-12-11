package generator

import (
	"strings"
	"testing"
)

// TestGenerate_PlaceholderRotationKept covers go-slide-creator-y2le2: a
// placeholder's rot / flip survive on the slide, whether the xfrm comes from
// the layout or is inherited from the master.
func TestGenerate_PlaceholderRotationKept(t *testing.T) {
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout4.xml": func(s string) string {
			return strings.Replace(s, `<a:xfrm><a:off x="838200" y="1268413"/>`, `<a:xfrm rot="16200000" flipH="1"><a:off x="838200" y="1268413"/>`, 1)
		},
		"ppt/slideMasters/slideMaster1.xml": func(s string) string {
			return strings.Replace(s, `<a:xfrm><a:off x="838200" y="1825625"/>`, `<a:xfrm rot="5400000"><a:off x="838200" y="1825625"/>`, 1)
		},
	})
	parts := generateSynthetic(t, tpl, "slideLayout4", []ContentItem{
		{PlaceholderID: "title", Type: ContentText, Value: "Side"},
	})
	s := parts["ppt/slides/slide1.xml"]
	if !strings.Contains(s, `rot="16200000"`) || !strings.Contains(s, `flipH="true"`) {
		t.Errorf("layout rot/flip lost on the slide:\n%s", s)
	}
	parts = generateSynthetic(t, tpl, "slideLayout2", []ContentItem{
		{PlaceholderID: "title", Type: ContentText, Value: "T"},
		{PlaceholderID: "body", Type: ContentText, Value: "Body"},
	})
	if s := parts["ppt/slides/slide1.xml"]; !strings.Contains(s, `rot="5400000"`) {
		t.Errorf("master-inherited rot lost on the slide:\n%s", s)
	}
}

func TestGetShapeDimensions_QuarterTurnSwapsExtents(t *testing.T) {
	for rot, swapped := range map[int64]bool{0: false, 5400000: true, 16200000: true, 10800000: false, 2000000: false} {
		shape := &shapeXML{ShapeProperties: shapePropertiesXML{Transform: &transformXML{Rot: rot, Extent: extentXML{CX: 300, CY: 100}}}}
		w, h := getShapeDimensions(shape)
		if swapped && (w != 100 || h != 300) || !swapped && (w != 300 || h != 100) {
			t.Errorf("rot %d: got %dx%d", rot, w, h)
		}
	}
}
