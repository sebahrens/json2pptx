package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A four-picture layout given one photo reports the empty slots once, with the
// filled-versus-slots count, the blank area and a swap_layout to a sibling
// layout without the slots (go-slide-creator-g5v2f).
func TestUnfilledPictureSlotsProjectedAtValidateTime(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	box := func(x, cx int64) types.BoundingBox {
		return types.BoundingBox{X: x, Y: 1500000, Width: cx, Height: 4000000}
	}
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{Width: w, Height: 900000}}
	body := types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, Bounds: box(0, w)}
	pic := func(id string, x int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: types.PlaceholderImage, Bounds: box(x, 2800000)}
	}
	layouts := []types.LayoutMetadata{
		{ID: "team", Name: "Four Team Images", Placeholders: []types.PlaceholderInfo{title, pic("pic1", 0), pic("pic2", 3000000), pic("pic3", 6000000), pic("pic4", 9000000)}},
		{ID: "plain", Name: "Title and Content", Placeholders: []types.PlaceholderInfo{title, body}},
	}
	text := "Words"
	in := &deckinput.PresentationInput{Slides: []deckinput.SlideInput{{LayoutID: "team", SlideType: "content", Content: []deckinput.ContentInput{
		{PlaceholderID: "title", Type: "text", TextValue: &text},
		{PlaceholderID: "pic1", Type: "image", ImageValue: &deckinput.ImageInput{Path: "a.png"}},
	}}}}
	fs := CollectUnfilledSlotFindings(in, layouts, w, h)
	if len(fs) != 1 || fs[0].Code != patterns.ErrCodePlaceholderUnfilled {
		t.Fatalf("want one PLACEHOLDER_UNFILLED for the slide, got %+v", fs)
	}
	p := fs[0].Fix.Params
	if p["unfilled"] != 3 || p["slots"] != 4 {
		t.Errorf("filled-versus-slots count = %v of %v, want 3 of 4", p["unfilled"], p["slots"])
	}
	if a, _ := p["area_pct"].(float64); a < 20 {
		t.Errorf("area_pct = %v, want the blank share of the slide", p["area_pct"])
	}
	// The plain layout has no picture slot but the slide fills one: not a sibling.
	if fs[0].Fix.Kind != "review" {
		t.Errorf("a slide that fills a picture has no slot-free sibling, fix = %q", fs[0].Fix.Kind)
	}

	// Nothing filled but the title: the plain layout carries the slide.
	in.Slides[0].Content = in.Slides[0].Content[:1]
	fs = CollectUnfilledSlotFindings(in, layouts, w, h)
	if len(fs) != 1 || fs[0].Fix.Kind != "swap_layout" || fs[0].Fix.Params["layout_id"] != "plain" {
		t.Errorf("want swap_layout to plain, got %+v", fs)
	}
	// An optional picture slot is silent.
	in.Slides[0].OptionalPictureSlots = true
	if fs = CollectUnfilledSlotFindings(in, layouts, w, h); len(fs) != 0 {
		t.Errorf("optional picture slots reported: %+v", fs)
	}
}
