package gridgeom

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout whose tags call it a title, closing or section page still hosts a
// pattern when it has no content slot and leaves a real canvas free: a title
// band over artwork, or no placeholder at all (go-slide-creator-a4kcs,
// go-slide-creator-pjtvk).
func TestHostsCompositionCanvas(t *testing.T) {
	const sw, sh int64 = 12192000, 6858000
	ph := func(typ types.PlaceholderType, x, y, w, h int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: string(typ), Type: typ, Bounds: types.BoundingBox{X: x, Y: y, Width: w, Height: h}}
	}
	tests := []struct {
		name   string
		layout types.LayoutMetadata
		decor  *types.DecorRegion
		want   bool
	}{
		{"title band at the top", types.LayoutMetadata{ID: "a", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{
			ph(types.PlaceholderTitle, 600000, 400000, 10900000, 900000)}}, nil, true},
		{"artwork with no placeholder", types.LayoutMetadata{ID: "b", Tags: []string{"blank", "closing"}}, nil, true},
		{"title in the middle of the page", types.LayoutMetadata{ID: "c", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{
			ph(types.PlaceholderTitle, 600000, 2800000, 10900000, 1800000)}}, nil, false},
		{"layout with a body slot", types.LayoutMetadata{ID: "d", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{
			ph(types.PlaceholderTitle, 600000, 400000, 10900000, 900000),
			ph(types.PlaceholderBody, 600000, 1500000, 10900000, 4000000)}}, nil, false},
		{"wordmark picture across the canvas", withArt(titleBand("e"), types.DecorRegion{Source: "layout", Name: "Picture 3", X: 2286000, Y: 675842, Width: 7620000, Height: 3810000}), nil, false},
		{"master logo in the canvas corner", withArt(titleBand("f"), types.DecorRegion{Source: "master", Name: "Logo", X: 10400000, Y: 1500000, Width: 1400000, Height: 1400000}), nil, false},
		{"picture below the canvas, in the footer", withArt(titleBand("g"), types.DecorRegion{Source: "layout", Name: "Logo", X: 600000, Y: 6500000, Width: 1400000, Height: 300000}), nil, true},
		{"filled panel across the canvas", titleBand("h"), &types.DecorRegion{Source: "layout", Name: "Panel", X: 600000, Y: 1500000, Width: 5000000, Height: 4000000}, false},
		{"full-slide background rectangle is the page", titleBand("i"), &types.DecorRegion{Source: "layout", Name: "Background", X: 0, Y: 0, Width: sw, Height: sh}, true},
		{"busy photo background", func() types.LayoutMetadata { l := titleBand("j"); l.BusyBackground = true; return l }(), nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			layout := tt.layout
			if tt.decor != nil {
				layout.DecorRegions = append(layout.DecorRegions, *tt.decor)
			}
			if got := HostsCompositionCanvas(&layout, sw, sh); got != tt.want {
				t.Errorf("HostsCompositionCanvas = %v, want %v", got, tt.want)
			}
		})
	}
	if HostsCompositionCanvas(nil, sw, sh) {
		t.Error("nil layout must not host a composition")
	}
}

func titleBand(id string) types.LayoutMetadata {
	return types.LayoutMetadata{ID: id, Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 600000, Y: 400000, Width: 10900000, Height: 900000}}}}
}

// withArt gives the layout a picture the layout or its master draws. The test
// table's "decor" column is nil for these: the picture rides PictureRegions.
func withArt(l types.LayoutMetadata, r types.DecorRegion) types.LayoutMetadata {
	l.PictureRegions = append(l.PictureRegions, r)
	return l
}
