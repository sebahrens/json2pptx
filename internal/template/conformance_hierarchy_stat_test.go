package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A display numeral slot (role stat) is not first-level body text: a 28pt
// title over a 150pt stat plus a 14pt body slot is a sound hierarchy
// (go-slide-creator-fp84f).
func TestContentTitleBodyHierarchyIgnoresDisplayNumeral(t *testing.T) {
	box := types.BoundingBox{X: 1, Y: 1, Width: 1000, Height: 1000}
	mk := func(statRole types.PlaceholderRole) []types.LayoutMetadata {
		return []types.LayoutMetadata{{ID: "l1", Name: "Two Content", Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, FontSize: 2800, Bounds: box, Role: types.PlaceholderRoleTitle},
			{ID: "body_1", Type: types.PlaceholderBody, FontSize: 15000, Bounds: box, Role: statRole},
			{ID: "body_2", Type: types.PlaceholderBody, FontSize: 1400, Bounds: box, Role: types.PlaceholderRoleBody},
		}}}
	}
	if got := checkContentTitleBodyHierarchy(mk(types.PlaceholderRoleBody)); len(got) != 1 {
		t.Fatalf("control: an oversized body slot must warn, got %d checks", len(got))
	}
	if got := checkContentTitleBodyHierarchy(mk(types.PlaceholderRoleStat)); len(got) != 0 {
		t.Errorf("a stat numeral counted as body text: %+v", got)
	}
}
