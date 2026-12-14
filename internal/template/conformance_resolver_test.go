package template

import (
	"testing"

	layoutpkg "github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/types"
)

func resolverPH(id string, t types.PlaceholderType, x, y, w, h int64) types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: id, Type: t, Bounds: types.BoundingBox{X: x, Y: y, Width: w, Height: h}}
}

// Generation, the profile's role binding and template-check name the same
// One Content and Two Content layout, also when a title-at-bottom "Title and
// Content" and an agenda carry a lower layout number (go-slide-creator-mbyvl).
func TestMandatoryLayoutResolversAgree(t *testing.T) {
	top := resolverPH("title", types.PlaceholderTitle, 500000, 300000, 11000000, 800000)
	left := resolverPH("l", types.PlaceholderBody, 500000, 1400000, 5400000, 4500000)
	right := resolverPH("r", types.PlaceholderBody, 6300000, 1400000, 5400000, 4500000)
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout3", Name: "Title and Content", Tags: []string{"content", "title-at-bottom"},
			CanonicalType: types.CanonicalLayoutOneContent, CanonicalConfidence: 0.9,
			Placeholders: []types.PlaceholderInfo{
				resolverPH("title", types.PlaceholderTitle, 500000, 4000000, 11000000, 800000),
				resolverPH("b", types.PlaceholderBody, 6000000, 500000, 5000000, 3000000),
			}},
		{ID: "slideLayout18", Name: "Agenda 4", Tags: []string{"two-column", "agenda"},
			CanonicalType: types.CanonicalLayoutTwoContent, CanonicalConfidence: 0.9,
			Placeholders: []types.PlaceholderInfo{top, left, right}},
		{ID: "slideLayout19", Name: "One Content", Tags: []string{"content"},
			CanonicalType: types.CanonicalLayoutOneContent, CanonicalConfidence: 0.9,
			Placeholders: []types.PlaceholderInfo{top, resolverPH("b", types.PlaceholderBody, 500000, 1400000, 11000000, 4500000)}},
		{ID: "slideLayout21", Name: "Two Content", Tags: []string{"two-column", "content"},
			CanonicalType: types.CanonicalLayoutTwoContent, CanonicalConfidence: 0.9,
			Placeholders: []types.PlaceholderInfo{top, left, right}},
	}
	cases := []struct {
		role, name, want string
		canonical        types.CanonicalLayoutType
	}{
		{CanonicalRoleOneContent, "content", "slideLayout19", types.CanonicalLayoutOneContent},
		{CanonicalRoleTwoContent, "two-column", "slideLayout21", types.CanonicalLayoutTwoContent},
	}
	for _, c := range cases {
		gen, _ := layoutpkg.ResolveCanonicalLayoutID(c.name, layouts)
		var ml MandatoryLayout
		for _, m := range MandatoryLayouts {
			if m.Role == c.role {
				ml = m
			}
		}
		found, chk := findMandatoryLayout(layouts, ml)
		if !found || gen != c.want || chk.ID != c.want {
			t.Fatalf("%s: generation %q, template-check %q (found %v), want %q", c.role, gen, chk.ID, found, c.want)
		}
	}
	if ref := ChromeReferenceLayout(layouts); ref == nil || ref.ID != "slideLayout19" {
		t.Fatalf("profile One Content binding = %v, want slideLayout19", ref)
	}
}
