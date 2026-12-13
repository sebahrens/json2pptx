package rhythm_test

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/rhythm"
	"github.com/sebahrens/json2pptx/internal/types"
)

func classLayout(id string, bodyX int64, extra ...types.PlaceholderInfo) types.LayoutMetadata {
	phs := []types.PlaceholderInfo{
		{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 300000, Width: 8000000, Height: 900000}},
		{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: bodyX, Y: 1500000, Width: 4000000, Height: 4000000}},
	}
	return types.LayoutMetadata{ID: id, Placeholders: append(phs, extra...)}
}

// Layouts of one placeholder geometry are one design (go-slide-creator-u2xzy):
// colour variants collapse, a moved or extra box does not, and utility
// placeholders (date, footer, number) are not part of the design.
func TestLayoutClassesGroupByGeometry(t *testing.T) {
	footer := types.PlaceholderInfo{Type: types.PlaceholderOther, Bounds: types.BoundingBox{X: 1, Y: 6500000, Width: 100, Height: 100}}
	extraBody := types.PlaceholderInfo{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 5000000, Y: 1500000, Width: 3000000, Height: 4000000}}
	got := rhythm.LayoutClasses([]types.LayoutMetadata{
		classLayout("a", 500000),
		classLayout("b-colour-variant", 500000, footer),
		classLayout("c-nudged", 560000),
		classLayout("d-moved", 4500000),
		classLayout("e-three-boxes", 500000, extraBody),
	})
	for _, id := range []string{"a", "b-colour-variant", "c-nudged"} {
		if got[id] != "a" {
			t.Errorf("%s class = %q, want a", id, got[id])
		}
	}
	for _, id := range []string{"d-moved", "e-three-boxes"} {
		if got[id] != id {
			t.Errorf("%s class = %q, want its own", id, got[id])
		}
	}
}
