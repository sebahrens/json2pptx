package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout on a second master with the same theme but another colour map must
// hand the grid that map: a light layout under a dark first master drew its
// table text in the dark map's light ink, blank on the white page
// (go-slide-creator-unhnw).
func TestGridDiagramContextForLayoutFollowsLayoutColorMap(t *testing.T) {
	colors := []types.ThemeColor{{Name: "dk1", RGB: "000000"}, {Name: "lt1", RGB: "FFFFFF"}}
	dark := map[string]string{"bg1": "dk1", "tx1": "lt1", "bg2": "dk2", "tx2": "lt2"}
	ctx := &GridDiagramContext{ThemeColors: colors, ColorMap: dark}
	layouts := []types.LayoutMetadata{{ID: "light", Theme: types.ThemeInfo{Colors: colors}}}
	got := ctx.forLayout(layouts, "light", nil)
	if got.ColorMap["bg1"] == "dk1" {
		t.Fatalf("grid context for a light-map layout kept bg1=%q, want the identity map", got.ColorMap["bg1"])
	}
}
