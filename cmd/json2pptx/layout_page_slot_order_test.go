package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The layout_page slot listing is in reading order, not name order, and says
// which box is a stat layout's figure and which picture a caption sits under
// (go-slide-creator-bf54o).
func TestLayoutPageSlotsListInReadingOrderWithHints(t *testing.T) {
	const e = 914400
	at := func(id string, ty types.PlaceholderType, x, y, w, h float64, pt int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: ty, FontSize: pt * 100,
			Bounds: types.BoundingBox{X: int64(x * e), Y: int64(y * e), Width: int64(w * e), Height: int64(h * e)}}
	}
	lm := &types.LayoutMetadata{Name: "Photos", ID: "slideLayout9", Placeholders: []types.PlaceholderInfo{
		at("body", types.PlaceholderBody, 0.5, 6.5, 3.8, 0.4, 16),
		at("body_2", types.PlaceholderBody, 0.5, 3.9, 3.8, 0.4, 16),
		at("image_2", types.PlaceholderImage, 0.5, 1.9, 3.8, 1.9, 20),
		at("image", types.PlaceholderImage, 0.5, 4.5, 3.8, 1.9, 20),
		at("title", types.PlaceholderTitle, 0.5, 0.6, 8.5, 0.6, 32),
	}}
	slots := layoutPageSlots(lm)
	raw, err := json.Marshal(layoutPageEntry{Layout: lm.Name, ID: lm.ID, Slots: slots})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, n := range []string{"title", "image_2", "body_2", "image", "body"} {
		names = append(names, `"`+n+`":`)
	}
	last := -1
	for _, n := range names {
		i := strings.Index(string(raw), n)
		if i < last {
			t.Fatalf("slots are not in reading order (title, image_2, body_2, image, body): %s", raw)
		}
		last = i
	}
	if got := slots.takes["body_2"]; !strings.Contains(got, "caption of image_2") || !strings.Contains(got, "16pt") {
		t.Errorf("body_2 = %q, want its size and the picture it captions", got)
	}
	if got := slots.takes["body"]; !strings.Contains(got, "caption of image") || strings.Contains(got, "image_2") {
		t.Errorf("body = %q, want a caption of image", got)
	}
}
