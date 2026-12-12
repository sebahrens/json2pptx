package layout

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func titleSlot() types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 400000, Y: 500000, Width: 8000000, Height: 900000}}
}

func bodySlot(id string) types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: id, Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 400000, Y: 2000000, Width: 8000000, Height: 900000}}
}

// A cover named "Title Slide" beats a title-only art layout that carries the
// same tag but no name (go-slide-creator-uwqwp).
func TestTitleResolvesToNamedCoverOverTitleOnlyArt(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout14", Name: "Purple - Charts", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{titleSlot()}},
		{ID: "slideLayout5", Name: "Purple - Title Slide", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{titleSlot(), bodySlot("body")}},
	}
	if id, ok := ResolveCanonicalLayoutID("title", layouts); !ok || id != "slideLayout5" {
		t.Errorf("title = %q, %v; want the layout that names itself the cover", id, ok)
	}
}

// A closing layout with no text slot (logo art only) cannot host the closing
// heading; the role then falls through instead of choosing it.
func TestClosingSkipsLayoutWithoutTextSlot(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout17", Name: "Closing logo slide", Tags: []string{"blank", "closing"}},
		{ID: "slideLayout9", Name: "Thank you", Tags: []string{"closing"}, Placeholders: []types.PlaceholderInfo{titleSlot()}},
	}
	if id, ok := ResolveCanonicalLayoutID("closing", layouts); !ok || id != "slideLayout9" {
		t.Errorf("closing = %q, %v; want the layout with a title slot", id, ok)
	}
	if id, ok := ResolveCanonicalLayoutID("closing", layouts[:1]); ok {
		t.Errorf("closing = %q on a template whose only closing layout has no text slot, want unresolved", id)
	}
}

// A template with no title-tagged layout still resolves title to its nearest
// usable layout (a section divider here), and blank-title to any title-bearing
// layout; with no title placeholder anywhere both stay unresolved
// (go-slide-creator-8pc3c).
func TestTitleFallsBackToNearestUsableLayout(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout6", Name: "Cover_and_Section_divider", Tags: []string{"section-header"}, Placeholders: []types.PlaceholderInfo{titleSlot(), bodySlot("body")}},
		{ID: "slideLayout7", Name: "Content", Tags: []string{"content"}, Placeholders: []types.PlaceholderInfo{titleSlot(), bodySlot("body")}},
	}
	if id, ok := ResolveCanonicalLayoutID("title", layouts); !ok || id != "slideLayout6" {
		t.Errorf("title = %q, %v; want the divider cover", id, ok)
	}
	if id, ok := ResolveCanonicalLayoutID("blank-title", layouts); !ok || id == "" {
		t.Errorf("blank-title = %q, %v; want a title-bearing layout", id, ok)
	}
	if _, ok := ResolveCanonicalLayoutIDStrict("title", layouts); ok {
		t.Error("the strict resolver must not use the fallback")
	}

	bare := []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "1_Title Slide", Tags: []string{"blank"}},
		{ID: "slideLayout3", Name: "Two Content", Tags: []string{"blank"}},
	}
	for _, role := range []string{"title", "blank-title"} {
		if id, ok := ResolveCanonicalLayoutID(role, bare); ok {
			t.Errorf("%s = %q on a template with no title placeholder, want unresolved", role, id)
		}
	}
}

// A deck stays on the primary master: the title role resolves there even when a
// later master has a layout that sorts first (go-slide-creator-ff73t).
func TestCanonicalRolesStayOnPrimaryMaster(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout2", Name: "Title Slide", MasterPath: "ppt/slideMasters/slideMaster2.xml", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{titleSlot()}},
		{ID: "slideLayout12", Name: "Title Slide", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{titleSlot()}},
	}
	if id, ok := ResolveCanonicalLayoutID("title", layouts); !ok || id != "slideLayout12" {
		t.Errorf("title = %q, %v; want the primary master's layout (empty MasterPath)", id, ok)
	}
	named := []types.LayoutMetadata{layouts[0], layouts[1]}
	named[1].MasterPath = "ppt/slideMasters/slideMaster1.xml"
	if id, ok := ResolveCanonicalLayoutID("title", named); !ok || id != "slideLayout12" {
		t.Errorf("title = %q, %v; want slideMaster1's layout over slideMaster2's", id, ok)
	}
}
