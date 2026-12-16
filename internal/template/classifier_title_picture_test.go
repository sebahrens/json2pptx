package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout declared type="title" that holds a title, a subtitle and one
// picture slot is the cover, as a design-tool export's TITLE layout is; with
// two picture slots it is a picture layout (go-slide-creator-2lzcn).
func TestClassifyCanonicalRole_DeclaredTitleLayoutWithOnePictureIsTheCover(t *testing.T) {
	phs := func(images int) []types.PlaceholderInfo {
		out := []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 1000000, Width: 5000000, Height: 1200000}},
			{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 500000, Y: 2400000, Width: 5000000, Height: 600000}},
		}
		for i := 0; i < images; i++ {
			out = append(out, types.PlaceholderInfo{ID: "image", Type: types.PlaceholderImage, Bounds: types.BoundingBox{X: 6000000, Y: 0, Width: 3000000, Height: 5143500}})
		}
		return out
	}
	one := &types.LayoutMetadata{Name: "TITLE", SlideLayoutType: "title", Placeholders: phs(1)}
	if role, _, _ := ClassifyCanonicalRole(one); role != CanonicalRoleTitleSlide {
		t.Errorf("type=title with one picture: role %q, want Title Slide", role)
	}
	two := &types.LayoutMetadata{Name: "TITLE", SlideLayoutType: "title", Placeholders: phs(2)}
	if role, _, _ := ClassifyCanonicalRole(two); role == CanonicalRoleTitleSlide {
		t.Errorf("type=title with two pictures classified as Title Slide")
	}
}
