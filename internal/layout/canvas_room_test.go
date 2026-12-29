package layout

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func TestBlankTitleSkipsNarrowCanvas(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout1", Tags: []string{"blank-title"}, ContentAreaPt2: 100_000},
		{ID: "slideLayout2", Tags: []string{"blank-title"}, ContentAreaPt2: 210_000},
	}
	if id, ok := ResolveCanonicalLayoutID("blank-title", layouts); !ok || id != "slideLayout2" {
		t.Errorf("blank-title = %q, %v; want the roomy slideLayout2", id, ok)
	}
	// An unknown frame is not ruled out.
	layouts[0].ContentAreaPt2 = 0
	if id, _ := ResolveCanonicalLayoutID("blank-title", layouts); id != "slideLayout1" {
		t.Errorf("blank-title = %q, want slideLayout1", id)
	}
}

// A bare Blank is roomier than any titled canvas; it must not displace the
// Blank + Title that hosts the slide's title.
func TestBlankKeepsTitledCanvasBesideRoomierBlank(t *testing.T) {
	title := []types.PlaceholderInfo{{ID: "title", Type: types.PlaceholderTitle}}
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout6", Name: "Blank", Tags: []string{"blank"}, ContentAreaPt2: 480_000},
		{ID: "slideLayout7", Name: "Blank + Title", Tags: []string{"blank-title"}, Placeholders: title, ContentAreaPt2: 300_000},
	}
	if id, ok := ResolveCanonicalLayoutID("blank", layouts); !ok || id != "slideLayout7" {
		t.Errorf("blank = %q, %v; want the titled slideLayout7", id, ok)
	}
}
