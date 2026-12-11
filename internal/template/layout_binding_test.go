package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func oneContentLayout(id string, titleY, bodyY int64, extraSlots int) types.LayoutMetadata {
	l := types.LayoutMetadata{
		ID:                  id,
		Name:                "One Content " + id,
		CanonicalType:       types.CanonicalLayoutOneContent,
		CanonicalConfidence: 0.9,
		Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: titleY, Width: 9000000, Height: 800000}},
			{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 500000, Y: bodyY, Width: 9000000, Height: 3000000}},
		},
	}
	for i := 0; i < extraSlots; i++ {
		l.Placeholders = append(l.Placeholders, types.PlaceholderInfo{ID: "pic", Type: types.PlaceholderImage, Bounds: types.BoundingBox{Width: 1000, Height: 1000}})
	}
	return l
}

// TestChromeReferenceLayoutTieBreakIsNumericAndGeometryAware pins
// go-slide-creator-tbavq: at equal confidence slideLayout10 (title at the
// bottom) must not beat slideLayout2 because "slideLayout10" sorts first as a
// string, and BuildProfile's role binding must agree.
func TestChromeReferenceLayoutTieBreakIsNumericAndGeometryAware(t *testing.T) {
	plain := oneContentLayout("slideLayout2", 300000, 1300000, 0)
	bottom := oneContentLayout("slideLayout10", 5000000, 300000, 0)
	photo := oneContentLayout("slideLayout3", 300000, 1300000, 2)
	plain11 := oneContentLayout("slideLayout11", 300000, 1300000, 0)

	for _, layouts := range [][]types.LayoutMetadata{
		{bottom, plain}, {plain, bottom}, {photo, bottom, plain11, plain}, {plain11, plain},
	} {
		got := ChromeReferenceLayout(layouts)
		if got == nil || got.ID != "slideLayout2" {
			t.Errorf("ChromeReferenceLayout = %v, want slideLayout2", got)
		}
	}

	// Numeric order alone (both plain): 2 before 10.
	a := oneContentLayout("slideLayout10", 300000, 1300000, 0)
	b := oneContentLayout("slideLayout2", 300000, 1300000, 0)
	if got := ChromeReferenceLayout([]types.LayoutMetadata{a, b}); got.ID != "slideLayout2" {
		t.Errorf("numeric tie-break = %s, want slideLayout2", got.ID)
	}
}
