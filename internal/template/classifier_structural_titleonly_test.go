package template

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout holding one short title near the top and nothing else is a Title
// Only canvas whatever it is called ("3_Title and Content" on nasa-helio); a
// cover, an ending or a statement layout is not (go-slide-creator-i15ke).
func TestClassifyLayout_StructuralTitleOnly(t *testing.T) {
	title := func(y, h int64) []types.PlaceholderInfo {
		return []types.PlaceholderInfo{{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 300000, Y: y, Width: 10000000, Height: h}}}
	}
	for _, tc := range []struct {
		name, layoutName string
		phs              []types.PlaceholderInfo
		want             bool
	}{
		{"unnamed top title", "3_Title and Content", title(230000, 760000), true},
		{"two content copy", "Two Content", title(230000, 760000), true},
		{"cover name", "Title Slide", title(230000, 760000), false},
		{"ending name", "01 - Ending Slide", title(230000, 760000), false},
		{"section name", "Section Divider", title(230000, 760000), false},
		{"centred statement", "MAIN_POINT", title(450000, 4000000), false},
		{"low title", "Custom", title(3000000, 760000), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			layout := &types.LayoutMetadata{Name: tc.layoutName, Placeholders: tc.phs}
			ClassifyLayout(layout)
			if got := slices.Contains(layout.Tags, "title-only") && slices.Contains(layout.Tags, "blank-title"); got != tc.want {
				t.Errorf("tags = %v, title-only+blank-title = %v, want %v", layout.Tags, got, tc.want)
			}
			if tc.want && slices.Contains(layout.Tags, "title-slide") {
				t.Errorf("tags = %v, a title-only canvas is no cover", layout.Tags)
			}
		})
	}
}
