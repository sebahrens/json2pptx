package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// TestAutoMapPlaceholders_MetadataSlotNames: a layout_hints slot name works as
// placeholder_id and resolves to the placeholder with that OOXML idx (j0vue).
func TestAutoMapPlaceholders_MetadataSlotNames(t *testing.T) {
	layout := types.LayoutMetadata{
		ID: "slideLayout20", Name: "Stat Boxes",
		Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Index: 0},
			{ID: "body", Type: types.PlaceholderBody, Index: 11},
			{ID: "body_2", Type: types.PlaceholderBody, Index: 12},
		},
		Hint: &types.LayoutHint{Slots: map[string]types.LayoutSlotHint{
			"stat_1.value":   {Idx: 11},
			"stat_1.caption": {Idx: 12},
		}},
	}
	items := []ContentInput{
		{PlaceholderID: "stat_1.caption", Type: "text", TextValue: strPtr("c")},
		{PlaceholderID: "stat_1.value", Type: "text", TextValue: strPtr("v")},
	}
	if !usesLayoutSlotNames(items, &layout) {
		t.Fatal("slot names not detected")
	}
	mapped := autoMapPlaceholders(items, layout)
	if mapped[0].PlaceholderID != "body_2" || mapped[1].PlaceholderID != "body" {
		t.Errorf("mapped = %q, %q; want body_2, body", mapped[0].PlaceholderID, mapped[1].PlaceholderID)
	}
}
