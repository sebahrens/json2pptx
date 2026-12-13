package generator

import (
	"testing"
)

// parseArt reads one layout shape tree's artwork.
func parseArt(t *testing.T, shapes string) []footerObstacle {
	t.Helper()
	xml := `<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree>` + shapes + `</p:spTree></p:cSld></p:sldLayout>`
	art, err := parseFooterObstacles([]byte(xml), 12192000, 6858000)
	if err != nil {
		t.Fatal(err)
	}
	return art
}

func artShape(name, xfrmAttrs, geom string) string {
	return `<p:sp><p:nvSpPr><p:cNvPr id="2" name="` + name + `"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm` + xfrmAttrs +
		`><a:off x="8932333" y="3048000"/><a:ext cx="3259667" cy="3810000"/></a:xfrm>` + geom + `<a:solidFill><a:srgbClr val="00AA00"/></a:solidFill></p:spPr></p:sp>`
}

func drawnBox(x, y, cx, cy int64) footerObstacle {
	return footerObstacle{name: "Table", kind: footerArtFrameKind, box: transformXML{Offset: offsetXML{X: x, Y: y}, Extent: extentXML{CX: cx, CY: cy}}}
}

// Content that stops before a triangle's visible ink raises no crossing even
// where it overlaps the triangle's bounding box; content on the ink does
// (go-slide-creator-mjyw4).
func TestArtworkCrossingUsesTheTriangleInk(t *testing.T) {
	ctx := &singlePassContext{SlideContext: SlideContext{slideWidth: 12192000, slideHeight: 6858000}}
	for _, tc := range []struct {
		name, xfrmAttrs, geom string
		drawn                 footerObstacle
		want                  bool
	}{
		// Triangle ink at x=9.27M reaches only 0.8M EMU up from the bottom.
		{"content above the slope", "", `<a:prstGeom prst="triangle"><a:avLst/></a:prstGeom>`, drawnBox(677334, 1700000, 8596668, 4000000), false},
		{"content on the slope", "", `<a:prstGeom prst="triangle"><a:avLst/></a:prstGeom>`, drawnBox(677334, 1700000, 9600000, 5000000), true},
		{"flipped right triangle moves the ink", ` flipH="1"`, `<a:prstGeom prst="rtTriangle"><a:avLst/></a:prstGeom>`, drawnBox(9000000, 3200000, 1000000, 1000000), false},
		{"unflipped right triangle straddles it", "", `<a:prstGeom prst="rtTriangle"><a:avLst/></a:prstGeom>`, drawnBox(9000000, 3200000, 1000000, 1000000), true},
		{"right triangle: empty upper right", "", `<a:prstGeom prst="rtTriangle"><a:avLst/></a:prstGeom>`, drawnBox(10600000, 3200000, 1400000, 1200000), false},
		{"right triangle: ink at the left", "", `<a:prstGeom prst="rtTriangle"><a:avLst/></a:prstGeom>`, drawnBox(9000000, 3200000, 1400000, 3500000), true},
		{"unknown preset keeps the box", "", `<a:prstGeom prst="star5"><a:avLst/></a:prstGeom>`, drawnBox(677334, 1700000, 9600000, 4000000), true},
		{"custom triangle path", "", `<a:custGeom><a:pathLst><a:path w="100" h="100"><a:moveTo><a:pt x="0" y="100"/></a:moveTo><a:lnTo><a:pt x="100" y="100"/></a:lnTo><a:lnTo><a:pt x="100" y="0"/></a:lnTo><a:close/></a:path></a:pathLst></a:custGeom>`, drawnBox(8932333, 3100000, 1500000, 1000000), false},
		{"curved custom path keeps the box", "", `<a:custGeom><a:pathLst><a:path w="100" h="100"><a:moveTo><a:pt x="0" y="100"/></a:moveTo><a:arcTo wR="100" hR="100" stAng="0" swAng="5400000"/><a:close/></a:path></a:pathLst></a:custGeom>`, drawnBox(677334, 3100000, 9000000, 1000000), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			art := parseArt(t, artShape("Art", tc.xfrmAttrs, tc.geom))
			if len(art) != 1 {
				t.Fatalf("artwork = %d, want 1", len(art))
			}
			_, got := ctx.artworkCrossing(tc.drawn, art[0], "shape")
			if got != tc.want {
				t.Errorf("crossing = %v, want %v", got, tc.want)
			}
		})
	}
}
