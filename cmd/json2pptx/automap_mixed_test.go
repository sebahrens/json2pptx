package main

import (
	"strings"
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

func TestPlaceholderByID_IdxAddressing(t *testing.T) {
	layout := mixedPicBodyLayout()
	for id, want := range map[string]string{"idx:13": "image", "idx:20": "body_4", "body_2": "body_2", "idx:0": "title"} {
		ph, ok := placeholderByID(layout.Placeholders, id)
		if !ok || ph.ID != want {
			t.Errorf("%s resolved to %q (%v), want %q", id, ph.ID, ok, want)
		}
	}
	for _, id := range []string{"idx:99", "idx:", "idx:x"} {
		if _, ok := placeholderByID(layout.Placeholders, id); ok {
			t.Errorf("%s unexpectedly resolved", id)
		}
	}
	if got := findPlaceholderByID("idx:17", layout.Placeholders); got == nil || got.ID != "body" {
		t.Errorf("findPlaceholderByID(idx:17) = %v, want body", got)
	}
}

func TestValidateContentPlaceholder_IdxAcceptedAndUnknownListsValidIdx(t *testing.T) {
	layout := mixedPicBodyLayout()
	slide := SlideInput{LayoutID: layout.ID}
	_, ds := validateContentPlaceholder(ContentInput{PlaceholderID: "idx:17", Type: "text"}, slide, 0, 0, layout, true, true, nil, nil)
	if len(ds) != 0 {
		t.Fatalf("idx:17 rejected: %+v", ds)
	}
	_, ds = validateContentPlaceholder(ContentInput{PlaceholderID: "idx:99", Type: "text"}, slide, 0, 0, layout, true, true, nil, nil)
	if len(ds) != 1 || !strings.Contains(ds[0].Message, "idx:13") || !strings.Contains(ds[0].Message, "idx:20") {
		t.Fatalf("unknown idx should list valid idx values, got %+v", ds)
	}
}

func TestAutoMapPlaceholders_TableUsesTablePlaceholder(t *testing.T) {
	layout := types.LayoutMetadata{ID: "slideLayout8", Name: "Agenda", Placeholders: []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle},
		{ID: "table", Type: types.PlaceholderTable, Index: 13},
	}}
	got := autoMapPlaceholders([]ContentInput{{Type: "table"}}, layout)
	if got[0].PlaceholderID != "table" {
		t.Errorf("table resolved to %q, want table", got[0].PlaceholderID)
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
