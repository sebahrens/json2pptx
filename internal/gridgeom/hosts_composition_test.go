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
		want   bool
	}{
		{"title band at the top", types.LayoutMetadata{ID: "a", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{
			ph(types.PlaceholderTitle, 600000, 400000, 10900000, 900000)}}, true},
		{"artwork with no placeholder", types.LayoutMetadata{ID: "b", Tags: []string{"blank", "closing"}}, true},
		{"title in the middle of the page", types.LayoutMetadata{ID: "c", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{
			ph(types.PlaceholderTitle, 600000, 2800000, 10900000, 1800000)}}, false},
		{"layout with a body slot", types.LayoutMetadata{ID: "d", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{
			ph(types.PlaceholderTitle, 600000, 400000, 10900000, 900000),
			ph(types.PlaceholderBody, 600000, 1500000, 10900000, 4000000)}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := HostsCompositionCanvas(&tt.layout, sw, sh); got != tt.want {
				t.Errorf("HostsCompositionCanvas = %v, want %v", got, tt.want)
			}
		})
	}
	if HostsCompositionCanvas(nil, sw, sh) {
		t.Error("nil layout must not host a composition")
	}
}
