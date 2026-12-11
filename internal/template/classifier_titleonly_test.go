package template

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A native "Title Only" layout (type="titleOnly") is the designer-catalog
// spelling of Blank + Title. The classifier must honour the sldLayout type and
// the name, not just names containing "blank" (go-slide-creator-ofxfi).
func TestClassifyLayout_TitleOnlyIsBlankTitle(t *testing.T) {
	title := types.PlaceholderInfo{ID: "Title 1", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 300000, Width: 8000000, Height: 900000}}
	for _, tc := range []struct {
		name, layoutName, slType string
	}{
		{"type attribute", "Heading Slide", "titleOnly"},
		{"name only", "Title Only", ""},
		{"type and name", "Title Only", "titleOnly"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			layout := &types.LayoutMetadata{Name: tc.layoutName, SlideLayoutType: tc.slType, Placeholders: []types.PlaceholderInfo{title}}
			ClassifyLayout(layout)
			if !slices.Contains(layout.Tags, "blank-title") {
				t.Errorf("tags = %v, want blank-title", layout.Tags)
			}
			if slices.Contains(layout.Tags, "title-slide") {
				t.Errorf("tags = %v, a Title Only layout must not be a title-slide", layout.Tags)
			}
			if role, _, conf := ClassifyCanonicalRole(layout); role != CanonicalRoleBlankTitle || conf < CanonicalConfidenceThreshold {
				t.Errorf("canonical role = %q (%.2f), want Blank + Title", role, conf)
			}
		})
	}
}

// type="titleOnly" does not turn a layout with other content slots into
// Blank + Title.
func TestClassifyLayout_TitleOnlyTypeWithBodyIsNotBlankTitle(t *testing.T) {
	layout := &types.LayoutMetadata{Name: "Odd", SlideLayoutType: "titleOnly", Placeholders: []types.PlaceholderInfo{
		{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{Y: 300000, Width: 8000000, Height: 900000}},
		{Type: types.PlaceholderBody, Bounds: types.BoundingBox{Y: 1500000, Width: 8000000, Height: 4000000}},
	}}
	ClassifyLayout(layout)
	if slices.Contains(layout.Tags, "blank-title") {
		t.Errorf("tags = %v, want no blank-title", layout.Tags)
	}
}

func TestClassifyLayout_SectionHeaderTypePrior(t *testing.T) {
	layout := &types.LayoutMetadata{Name: "Chapter", SlideLayoutType: "secHead", Placeholders: []types.PlaceholderInfo{
		{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{Y: 2000000, Width: 8000000, Height: 900000}},
	}}
	ClassifyLayout(layout)
	if !slices.Contains(layout.Tags, "section-header") {
		t.Errorf("tags = %v, want section-header from type=secHead", layout.Tags)
	}
}
