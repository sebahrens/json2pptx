package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// TestRouteNarrowBodiesPredictsGeneration covers go-slide-creator-kyo6b: with a
// chip as the first text slot, validate moves the block to the wide slot (as
// generation does) and, when no slot holds the text, names the drop at the
// block with CONTENT_DROPPED (a warning, not info) instead of an overflow.
func TestRouteNarrowBodiesPredictsGeneration(t *testing.T) {
	text := "Jane Doe | Programme lead"
	layout := types.LayoutMetadata{ID: "L", Placeholders: []types.PlaceholderInfo{
		{ID: "body", Type: types.PlaceholderContent, Bounds: types.BoundingBox{Width: 355188, Height: 1429534}, FontFamily: "Arial"},
		{ID: "body_2", Type: types.PlaceholderBody, Bounds: types.BoundingBox{Width: 10000000, Height: 500000}, FontFamily: "Arial"},
	}}
	deck := func() *PresentationInput {
		return &PresentationInput{Slides: []SlideInput{{LayoutID: "L", Content: []ContentInput{{PlaceholderID: "body", Type: "text", TextValue: &text}}}}}
	}
	in := deck()
	fs := RouteNarrowBodies(in, []types.LayoutMetadata{layout}, 24384000, 13716000)
	if got := in.Slides[0].Content[0].PlaceholderID; got != "body_2" {
		t.Errorf("placeholder_id = %q, want body_2", got)
	}
	if len(fs) != 1 || fs[0].Code != "placeholder_remapped" {
		t.Errorf("findings = %+v, want one placeholder_remapped", fs)
	}
	only := types.LayoutMetadata{ID: "L", Placeholders: layout.Placeholders[:1]}
	in = deck()
	fs = RouteNarrowBodies(in, []types.LayoutMetadata{only}, 24384000, 13716000)
	if len(fs) != 1 || fs[0].Code != "CONTENT_DROPPED" || fs[0].Path != "/slides/0/content/0" || fs[0].Severity() != "warning" {
		t.Errorf("findings = %+v, want a warning CONTENT_DROPPED at /slides/0/content/0", fs)
	}
}
