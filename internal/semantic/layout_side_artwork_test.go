package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A kind is not bound onto a layout whose body placeholder sits under narrow
// side artwork: the CHROME_COLLISION it would raise is one the author cannot
// clear, because the kind picked the layout (blue-corporate "One Content").
func TestBodyUnderSideArtwork(t *testing.T) {
	const slideW int64 = 12192000
	body := types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 600000, Y: 1600000, Width: 11000000, Height: 4400000}}
	side := types.DecorRegion{Name: "Graphic 5", Source: "layout", X: 10800000, Y: 1000000, Width: 1392000, Height: 5000000}
	clear := types.DecorRegion{Name: "Bar", Source: "layout", X: 0, Y: 6500000, Width: 12192000, Height: 358000}

	if !bodyUnderSideArtwork(&types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{body}, DecorRegions: []types.DecorRegion{side}}, slideW) {
		t.Error("side artwork crossing the body's right edge should be reported")
	}
	if bodyUnderSideArtwork(&types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{body}, DecorRegions: []types.DecorRegion{clear}}, slideW) {
		t.Error("a full-width footer bar is not side artwork")
	}
	title := body
	title.Type = types.PlaceholderTitle
	if bodyUnderSideArtwork(&types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{title}, DecorRegions: []types.DecorRegion{side}}, slideW) {
		t.Error("only body and content placeholders count")
	}
}
