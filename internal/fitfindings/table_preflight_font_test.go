package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A placeholder table is measured in the placeholder's own font, else the
// layout theme's body font, as slot_router.go renders it
// (go-slide-creator-jb5nd).
func TestTablePreflightFontFollowsRenderer(t *testing.T) {
	body := func(id string) string { return "Georgia-" + id }
	layout := &types.LayoutMetadata{ID: "L1", Placeholders: []types.PlaceholderInfo{
		{ID: "body", Type: types.PlaceholderBody, FontFamily: "+mn-lt"},
		{ID: "body_2", Type: types.PlaceholderBody, FontFamily: "Courier New"},
	}}
	if got := tablePreflightFont("body", layout, body); got != "Georgia-L1" {
		t.Errorf("theme-referencing placeholder font = %q, want the layout theme body font", got)
	}
	if got := tablePreflightFont("body_2", layout, body); got != "Courier New" {
		t.Errorf("explicit placeholder font = %q, want Courier New", got)
	}
	if got := tablePreflightFont("body", layout, nil); got != "" {
		t.Errorf("no theme = %q, want the engine default (empty)", got)
	}
	if got := tablePreflightFont("body", nil, body); got != "" {
		t.Errorf("no layout = %q, want empty", got)
	}
}
