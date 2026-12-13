package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A boardroom master paints soft radial glows (6 to 14% opaque) over the left
// of the page and a tall white sheet whose top edge sits under a coloured title
// band. The glows are not artwork to keep content clear of; the sheet's edge is
// (go-slide-creator-xa1a7).
func TestChromeFrameKeepsBelowSheetEdgeNotGlows(t *testing.T) {
	const w, h = 12192000, 6858000
	glow := `<p:sp><p:nvSpPr><p:cNvPr id="3" name="Oval 12"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="2667000"/><a:ext cx="4191000" cy="4191000"/></a:xfrm><a:prstGeom prst="ellipse"/><a:gradFill><a:gsLst><a:gs pos="0"><a:schemeClr val="accent5"><a:alpha val="11000"/></a:schemeClr></a:gs><a:gs pos="75000"><a:schemeClr val="accent5"><a:alpha val="0"/></a:schemeClr></a:gs></a:gsLst></a:gradFill></p:spPr></p:sp>`
	panel := `<p:sp><p:nvSpPr><p:cNvPr id="4" name="Panel"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="2667000"/><a:ext cx="4191000" cy="4191000"/></a:xfrm><a:prstGeom prst="rect"/><a:gradFill><a:gsLst><a:gs pos="0"><a:schemeClr val="accent5"/></a:gs><a:gs pos="100000"><a:schemeClr val="accent5"><a:alpha val="90000"/></a:schemeClr></a:gs></a:gsLst></a:gradFill></p:spPr></p:sp>`
	wrap := func(inner string) []byte {
		return []byte(`<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree>` + inner + `</p:spTree></p:cSld></p:sld>`)
	}
	if got, err := parseDecorRegions(wrap(glow), "master"); err != nil || len(got) != 0 {
		t.Fatalf("a 11%% glow is decor: %+v (%v)", got, err)
	}
	if got, err := parseDecorRegions(wrap(panel), "master"); err != nil || len(got) != 1 {
		t.Fatalf("a mostly opaque gradient panel must stay decor: %+v (%v)", got, err)
	}

	title := types.PlaceholderInfo{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 1154954, Y: 973668, Width: 8761413, Height: 706964}}
	sheet := types.DecorRegion{Source: "master", Name: "Freeform 5", X: 459506, Y: 1866405, Width: 11277600, Height: 4533900}
	card := types.DecorRegion{Source: "master", Name: "Card", X: 459506, Y: 300000, Width: 11277600, Height: 5800000}
	short := types.DecorRegion{Source: "master", Name: "Ribbon", X: 0, Y: 2000000, Width: 12192000, Height: 300000}
	for _, tc := range []struct {
		name  string
		decor []types.DecorRegion
		clear bool
	}{
		{"sheet under a title band", []types.DecorRegion{sheet}, true},
		{"card the title sits inside", []types.DecorRegion{card}, false},
		{"short ribbon", []types.DecorRegion{short}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			layout := &types.LayoutMetadata{ID: "slideLayout6", Name: "Title Only", DecorRegions: tc.decor, Placeholders: []types.PlaceholderInfo{title}}
			frame := ResolveChromeFrame(layout, nil, w, h, false, false)
			if tc.clear && frame.Content.Y < sheet.Y {
				t.Errorf("content top %d is above the sheet edge %d", frame.Content.Y, sheet.Y)
			}
			if !tc.clear && frame.Content.Y >= sheet.Y {
				t.Errorf("content top %d moved to the %s", frame.Content.Y, tc.name)
			}
			if frame.Content.X != title.Bounds.X {
				t.Errorf("content left %d, want the title's %d", frame.Content.X, title.Bounds.X)
			}
		})
	}
}
