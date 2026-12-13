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

// A template with no title placeholder in any layout gives its true blank
// canvases no title to miss either, but one layout of the template that has a
// title keeps the blank canvas's requirement (go-slide-creator-pjtvk).
func TestBlankCanvasOfATitleLessTemplateIsNotMissingATitle(t *testing.T) {
	body := types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 500000, Y: 400000, Width: 10000000, Height: 900000}}
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Bounds: body.Bounds}
	blank := types.LayoutMetadata{ID: "slideLayout9", CanonicalType: types.CanonicalLayoutBlank}
	const raw = `{"slides":[{"layout_id":"slideLayout9","slide_type":"blank","shape_grid":{"rows":[]}}]}`
	var in deckinput.PresentationInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	missing := func(layouts ...types.LayoutMetadata) bool {
		for _, f := range CollectSlideSubstanceFindings(&in, layouts...) {
			if f.Code == patterns.ErrCodeMissingTitle {
				return true
			}
		}
		return false
	}
	if missing(blank, types.LayoutMetadata{ID: "slideLayout2", Placeholders: []types.PlaceholderInfo{body}}) {
		t.Error("MISSING_TITLE on a blank canvas of a template with no title placeholder anywhere")
	}
	// A title layout the engine synthesized is not the template's own.
	if missing(blank, types.LayoutMetadata{ID: "slideLayout57", Synthesized: true, Placeholders: []types.PlaceholderInfo{title}}) {
		t.Error("a synthesized Blank + Title layout made a title-less template look titled")
	}
	if !missing(blank, types.LayoutMetadata{ID: "slideLayout2", Placeholders: []types.PlaceholderInfo{title, body}}) {
		t.Error("a blank canvas of a template that has title layouts must keep its title requirement")
	}
}
