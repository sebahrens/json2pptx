package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout with a subtitle box takes the lead line as that box's content; a
// layout without one keeps it for the drawn line (go-slide-creator-f99vp).
func TestBindLeadToSubtitleBox(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "withSub", Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle}, {ID: "sub1", Type: types.PlaceholderSubtitle}, {ID: "body", Type: types.PlaceholderBody},
		}},
		{ID: "plain", Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle}, {ID: "body", Type: types.PlaceholderBody},
		}},
	}
	got := bindLeadToSubtitleBox(SlideInput{LayoutID: "withSub", Subtitle: "A **lead** line"}, layouts)
	if got.Subtitle != "" || len(got.Content) != 1 || got.Content[0].PlaceholderID != "sub1" || got.Content[0].TextValue == nil || *got.Content[0].TextValue != "A <b>lead</b> line" {
		t.Errorf("bound = %+v", got)
	}
	got = bindLeadToSubtitleBox(SlideInput{LayoutID: "plain", Subtitle: "A lead line"}, layouts)
	if got.Subtitle != "A lead line" || len(got.Content) != 0 {
		t.Errorf("plain layout changed the slide: %+v", got)
	}
}
