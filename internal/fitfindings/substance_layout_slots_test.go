package fitfindings

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout's own shape decides what the slide is expected to carry: a
// title-only layout used as designed is not a heading with nothing under it
// (go-slide-creator-giizb), and a layout with no title placeholder cannot be
// scored as missing its title (go-slide-creator-pjtvk).
func TestSubstanceFollowsTheLayoutsSlots(t *testing.T) {
	ph := func(id string, typ types.PlaceholderType) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: typ, Bounds: types.BoundingBox{X: 500000, Y: 400000, Width: 10000000, Height: 900000}}
	}
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout1", Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle), ph("body", types.PlaceholderBody)}},
		{ID: "slideLayout2", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle)}},
		{ID: "slideLayout3", Placeholders: []types.PlaceholderInfo{ph("body", types.PlaceholderBody)}},
	}
	const raw = `{"slides":[
		{"layout_id":"slideLayout2","slide_type":"content","content":[{"placeholder_id":"title","type":"text","text_value":"Where the year went"}]},
		{"layout_id":"slideLayout1","slide_type":"content","content":[{"placeholder_id":"title","type":"text","text_value":"Where the year went"}]},
		{"layout_id":"slideLayout3","slide_type":"content","content":[{"placeholder_id":"body","type":"text","text_value":"A paragraph with enough words to count as the substance of this slide."}]},
		{"layout_id":"slideLayout1","slide_type":"content","content":[{"placeholder_id":"body","type":"text","text_value":"A paragraph with enough words to count as the substance of this slide."}]}
	]}`
	var in deckinput.PresentationInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	empty, untitled := map[string]bool{}, map[string]bool{}
	for _, f := range CollectSlideSubstanceFindings(&in, layouts...) {
		switch f.Code {
		case patterns.ErrCodeSlideNearlyEmpty:
			empty[f.Path] = true
		case patterns.ErrCodeMissingTitle:
			untitled[f.Path] = true
		}
	}
	if empty["/slides/0"] || !empty["/slides/1"] {
		t.Errorf("SLIDE_NEARLY_EMPTY paths = %v, want /slides/1 only (a title-only layout is used as designed)", empty)
	}
	if untitled["/slides/2"] || !untitled["/slides/3"] {
		t.Errorf("MISSING_TITLE paths = %v, want /slides/3 only (slideLayout3 has no title slot)", untitled)
	}
}
