package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// mixedPicBodyLayout mirrors "Four Content Four Images": four picture
// placeholders with idx 13-16 precede four content placeholders with idx 17-20.
func mixedPicBodyLayout() types.LayoutMetadata {
	l := types.LayoutMetadata{ID: "slideLayout40", Name: "Four Content Four Images"}
	l.Placeholders = append(l.Placeholders, types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Index: 0})
	for i, id := range []string{"image", "image_2", "image_3", "image_4"} {
		l.Placeholders = append(l.Placeholders, types.PlaceholderInfo{ID: id, Type: types.PlaceholderImage, Index: 13 + i})
	}
	for i, id := range []string{"body", "body_2", "body_3", "body_4"} {
		l.Placeholders = append(l.Placeholders, types.PlaceholderInfo{ID: id, Type: types.PlaceholderBody, Index: 17 + i})
	}
	return l
}

func TestAutoMapPlaceholders_BodyNSkipsPicturePlaceholders(t *testing.T) {
	items := []ContentInput{
		{PlaceholderID: "body", Type: "text"},
		{PlaceholderID: "body_2", Type: "text"},
		{PlaceholderID: "body_3", Type: "text"},
		{PlaceholderID: "body_4", Type: "text"},
		{PlaceholderID: "image_2", Type: "image"},
	}
	got := autoMapPlaceholders(items, mixedPicBodyLayout())
	want := []string{"body", "body_2", "body_3", "body_4", "image_2"}
	for i, w := range want {
		if got[i].PlaceholderID != w {
			t.Errorf("item %d resolved to %q, want %q", i, got[i].PlaceholderID, w)
		}
	}
}

func TestAutoMapPlaceholders_TextSlotNIsNthBodyOnMixedLayout(t *testing.T) {
	items := []ContentInput{
		{PlaceholderID: "slot1", Type: "text"},
		{PlaceholderID: "slot3", Type: "bullets"},
		{PlaceholderID: "slot1", Type: "image"}, // typed slots keep idx order
	}
	got := autoMapPlaceholders(items, mixedPicBodyLayout())
	want := []string{"body", "body_3", "image"}
	for i, w := range want {
		if got[i].PlaceholderID != w {
			t.Errorf("item %d resolved to %q, want %q", i, got[i].PlaceholderID, w)
		}
	}
}
