package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The synthesized Blank + Title layout is cloned from a content layout of the
// primary master even when another master holds a bigger body
// (go-slide-creator-ff73t).
func TestFindBestContentLayoutIndexPrefersPrimaryMaster(t *testing.T) {
	content := func(id, master string, w int64) types.LayoutMetadata {
		return types.LayoutMetadata{
			ID: id, MasterPath: master, Tags: []string{"content"},
			Placeholders: []types.PlaceholderInfo{{Type: types.PlaceholderBody, Bounds: types.BoundingBox{Width: w, Height: 1000}}},
		}
	}
	layouts := []types.LayoutMetadata{
		content("slideLayout1", "", 100),
		content("slideLayout2", "ppt/slideMasters/slideMaster2.xml", 900),
	}
	if got := findBestContentLayoutIndex(layouts); got != 0 {
		t.Errorf("base = %d, want 0 (the primary master's layout)", got)
	}
	// No content layout on the primary master: another master's is used.
	layouts[0].Tags = nil
	if got := findBestContentLayoutIndex(layouts); got != 1 {
		t.Errorf("base = %d, want 1 (only content layout)", got)
	}
}
