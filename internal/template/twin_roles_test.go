package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A placeholder-less colour twin takes its twin's role: "Purple - Photo Intro
// Dark" is drawn as artwork alone, "Blue - Photo Intro Light" has a title and
// is the cover; one structure, one role (go-slide-creator-efyk9).
func TestInheritTwinRolesGivesAnArtTwinItsColourTwinsRole(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{Name: "Purple - Photo Intro Dark", CanonicalType: types.CanonicalLayoutBlank},
		{Name: "Blue - Photo Intro Light", CanonicalType: types.CanonicalLayoutTitleSlide, Placeholders: []types.PlaceholderInfo{{ID: "title"}}},
		{Name: "Purple - Blank 1", CanonicalType: types.CanonicalLayoutBlank},
		{Name: "Purple - Text Intro Dark", CanonicalType: types.CanonicalLayoutBlank},
	}
	InheritTwinRoles(layouts)
	if got := layouts[0].CanonicalType; got != types.CanonicalLayoutTitleSlide {
		t.Errorf("art twin role = %q, want Title Slide", got)
	}
	if got := layouts[2].CanonicalType; got != types.CanonicalLayoutBlank {
		t.Errorf("an unrelated blank changed role: %q", got)
	}
	if got := layouts[3].CanonicalType; got != types.CanonicalLayoutBlank {
		t.Errorf("a layout with no twin changed role: %q", got)
	}
}

// Twins that disagree on the role are no evidence of one.
func TestInheritTwinRolesLeavesAConflictAlone(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{Name: "Purple - Intro", CanonicalType: types.CanonicalLayoutBlank},
		{Name: "Blue - Intro", CanonicalType: types.CanonicalLayoutTitleSlide, Placeholders: []types.PlaceholderInfo{{ID: "title"}}},
		{Name: "Green - Intro", CanonicalType: types.CanonicalLayoutSectionDivider, Placeholders: []types.PlaceholderInfo{{ID: "title"}}},
	}
	InheritTwinRoles(layouts)
	if got := layouts[0].CanonicalType; got != types.CanonicalLayoutBlank {
		t.Errorf("role = %q, want Blank where twins disagree", got)
	}
}
