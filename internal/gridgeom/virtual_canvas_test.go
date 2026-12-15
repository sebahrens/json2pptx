package gridgeom

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func TestResolveVirtualLayoutPrefersAPlainCanvas(t *testing.T) {
	mk := func(id string, frames int) types.LayoutMetadata {
		return types.LayoutMetadata{
			ID: id, Name: "Title Only " + id, Tags: []string{"blank-title"},
			CanonicalType: types.CanonicalLayoutBlankTitle, StaticGraphicFrames: frames,
			SlideWidth: 12192000, SlideHeight: 6858000,
			Placeholders: []types.PlaceholderInfo{
				{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 600000, Y: 400000, Width: 9000000, Height: 900000}},
			},
		}
	}
	// The sample-chart layout comes last, where the last blank-title layout
	// used to win.
	layouts := []types.LayoutMetadata{mk("slideLayout2", 0), mk("slideLayout3", 4)}
	vl := ResolveVirtualLayout(layouts, 12192000, 6858000)
	if vl == nil || vl.LayoutID != "slideLayout2" {
		t.Fatalf("resolved %+v, want the plain slideLayout2", vl)
	}
	// Among equally plain layouts the last one still wins.
	layouts = []types.LayoutMetadata{mk("slideLayout2", 0), mk("slideLayout3", 0)}
	if vl := ResolveVirtualLayout(layouts, 12192000, 6858000); vl == nil || vl.LayoutID != "slideLayout3" {
		t.Fatalf("resolved %+v, want slideLayout3 (last of equals)", vl)
	}
}

// A companion master's equally plain Title Only must not take over the base
// layout from the primary master's: a light deck's blank grid slides would
// otherwise flip to the dark master's page.
func TestResolveVirtualLayoutPrefersThePrimaryMasterAmongEquals(t *testing.T) {
	mk := func(id, master string) types.LayoutMetadata {
		return types.LayoutMetadata{
			ID: id, Name: "Title Only " + id, Tags: []string{"blank-title"}, MasterPath: master,
			CanonicalType: types.CanonicalLayoutBlankTitle,
			SlideWidth:    12192000, SlideHeight: 6858000,
			Placeholders: []types.PlaceholderInfo{
				{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 600000, Y: 400000, Width: 9000000, Height: 900000}},
			},
		}
	}
	layouts := []types.LayoutMetadata{mk("slideLayout2", ""), mk("slideLayout9", "ppt/slideMasters/slideMaster2.xml")}
	if vl := ResolveVirtualLayout(layouts, 12192000, 6858000); vl == nil || vl.LayoutID != "slideLayout2" {
		t.Fatalf("resolved %+v, want the primary master's slideLayout2", vl)
	}
}
