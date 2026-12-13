package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Footer slots parked mid-page (a 20 x 11.25 in Google Slides export keeping
// the master's 10 x 7.5 in coordinates) are not the footer band
// (go-slide-creator-cdieo).
func TestFooterTopIgnoresFooterParkedMidPage(t *testing.T) {
	const h = 10287000
	parked := types.ChromeRegion{Type: "sldNum", X: 6553200, Y: 6356350, Width: 2133600, Height: 365125}
	layout := &types.LayoutMetadata{
		Name:          "Title and Body",
		FooterRegions: []types.ChromeRegion{parked},
		Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 800000, Y: 600000, Width: 16600000, Height: 1200000}},
			{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 800000, Y: 2782020, Width: 16600000, Height: 5141407}},
		},
	}
	if top, ok := FooterTop(layout, h); ok {
		t.Errorf("mid-page footer taken as the footer band at %d", top)
	}

	// A footer where footers belong still counts, body above it.
	layout.FooterRegions = []types.ChromeRegion{{Type: "sldNum", X: 15000000, Y: 9500000, Width: 2000000, Height: 400000}}
	if top, ok := FooterTop(layout, h); !ok || top != 9500000 {
		t.Errorf("bottom footer = %d, %v", top, ok)
	}

	// A footer at 70% of the height with the body running well below it.
	layout.Placeholders[1].Bounds.Height = 6300000
	layout.FooterRegions = []types.ChromeRegion{{Type: "sldNum", X: 6553200, Y: 7200000, Width: 2133600, Height: 365125}}
	if _, ok := FooterTop(layout, h); ok {
		t.Error("footer under the body's own span taken as the footer band")
	}

	// Mid-page by position even when no body placeholder lies over it.
	layout.Placeholders = layout.Placeholders[:1]
	layout.FooterRegions = []types.ChromeRegion{parked}
	if _, ok := FooterTop(layout, h); ok {
		t.Error("footer at 62% of the page height taken as the footer band")
	}
	if got := checkFooterParkedMidPage([]types.LayoutMetadata{*layout}, h); len(got) != 1 || got[0].Status != ConformanceStatusWarn {
		t.Errorf("template-check did not warn: %+v", got)
	}
	layout.FooterRegions = nil
	if got := checkFooterParkedMidPage([]types.LayoutMetadata{*layout}, h); len(got) != 0 {
		t.Errorf("warned without footers: %+v", got)
	}
}
