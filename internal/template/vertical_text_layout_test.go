package template

import (
	"encoding/xml"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func parseShapesForTest(t *testing.T, body string) []shapeXML {
	t.Helper()
	src := `<sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><cSld name="X"><spTree>` + body + `</spTree></cSld></sldLayout>`
	var l slideLayoutXML
	if err := xml.Unmarshal([]byte(src), &l); err != nil {
		t.Fatal(err)
	}
	return l.CommonSlideData.ShapeTree.Shapes
}

// A layout is vertical-text by its placeholders, not only by its type
// attribute (go-slide-creator-i15ke).
func TestHasVerticalTextPlaceholder(t *testing.T) {
	sp := func(ph, spPr, bodyPr string) string {
		return `<p:sp><p:nvSpPr><p:cNvPr id="2" name="s"/><p:cNvSpPr/><p:nvPr>` + ph + `</p:nvPr></p:nvSpPr><p:spPr>` + spPr + `</p:spPr><p:txBody><a:bodyPr ` + bodyPr + `/></p:txBody></p:sp>`
	}
	for _, tc := range []struct {
		name string
		xml  string
		want bool
	}{
		{"orient vert, bodyPr eaVert", sp(`<p:ph type="body" orient="vert" idx="1"/>`, ``, `vert="eaVert"`), true},
		{"orient vert, no bodyPr vert", sp(`<p:ph type="body" orient="vert" idx="1"/>`, ``, ``), true},
		{"orient vert but bodyPr says horz (Muenster)", sp(`<p:ph type="body" orient="vert" idx="13"/>`, ``, `vert="horz"`), false},
		{"title turned a quarter", sp(`<p:ph type="title"/>`, `<a:xfrm rot="5400000"><a:off x="0" y="0"/><a:ext cx="10" cy="10"/></a:xfrm>`, ``), true},
		{"body turned 270", sp(`<p:ph type="obj" idx="1"/>`, `<a:xfrm rot="16200000"><a:off x="0" y="0"/><a:ext cx="10" cy="10"/></a:xfrm>`, ``), true},
		{"slide number rotated only", sp(`<p:ph type="sldNum" idx="4"/>`, `<a:xfrm rot="5400000"><a:off x="0" y="0"/><a:ext cx="10" cy="10"/></a:xfrm>`, ``), false},
		{"upside-down decor 180", sp(`<p:ph type="title"/>`, `<a:xfrm rot="10800000"><a:off x="0" y="0"/><a:ext cx="10" cy="10"/></a:xfrm>`, ``), false},
		{"plain", sp(`<p:ph type="title"/>`, ``, `vert="horz"`), false},
	} {
		if got := hasVerticalTextPlaceholder(parseShapesForTest(t, tc.xml)); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Only the title or the main (largest) body decides: a rotated side label or
// thin rule next to a horizontal body leaves the layout selectable
// (go-slide-creator-mhj11).
func TestHasVerticalTextPlaceholderMainBodyOnly(t *testing.T) {
	sp := func(ph, w, h, rot, bodyPr string) string {
		return `<p:sp><p:nvSpPr><p:cNvPr id="2" name="s"/><p:cNvSpPr/><p:nvPr>` + ph + `</p:nvPr></p:nvSpPr><p:spPr><a:xfrm` + rot + `><a:off x="0" y="0"/><a:ext cx="` + w + `" cy="` + h + `"/></a:xfrm></p:spPr><p:txBody><a:bodyPr ` + bodyPr + `/></p:txBody></p:sp>`
	}
	title := sp(`<p:ph type="title"/>`, "8000000", "800000", "", "")
	mainBody := sp(`<p:ph type="body" idx="1"/>`, "8000000", "4000000", "", "")
	rotRule := sp(`<p:ph type="body" idx="2"/>`, "91440", "1463040", ` rot="5400000"`, "")
	vertLabel := sp(`<p:ph type="body" idx="3"/>`, "500000", "2000000", "", `vert="vert270"`)
	vertMain := sp(`<p:ph type="body" idx="1"/>`, "8000000", "4000000", "", `vert="eaVert"`)
	vertTitle := sp(`<p:ph type="title"/>`, "800000", "4000000", "", `vert="eaVert"`)
	horzSide := sp(`<p:ph type="body" idx="4"/>`, "500000", "500000", "", "")
	for _, tc := range []struct {
		name string
		xml  string
		want bool
	}{
		{"rotated thin rule beside horizontal body", title + mainBody + rotRule, false},
		{"rotated row label beside horizontal body", title + mainBody + vertLabel, false},
		{"main body vertical", title + vertMain + horzSide, true},
		{"title vertical", vertTitle + mainBody, true},
		{"vertical main body plus rotated rule", title + vertMain + rotRule, true},
	} {
		if got := hasVerticalTextPlaceholder(parseShapesForTest(t, tc.xml)); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestVerticalTextLayoutIsNotContent(t *testing.T) {
	ph := []types.PlaceholderInfo{
		{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 300000, Width: 8000000, Height: 800000}},
		{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 500000, Y: 1300000, Width: 8000000, Height: 4000000}},
	}
	l := types.LayoutMetadata{Name: "Blank", Placeholders: ph, VerticalText: true}
	if !IsVerticalTextLayout(&l) {
		t.Fatal("VerticalText layout not recognised")
	}
	ClassifyLayout(&l)
	for _, tag := range l.Tags {
		if tag == "content" {
			t.Errorf("vertical layout tagged content: %v", l.Tags)
		}
	}
}
