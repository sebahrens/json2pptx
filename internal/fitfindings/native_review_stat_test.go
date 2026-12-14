package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A display numeral (role stat) beside a 28pt title is not body text: it must
// not raise TYPE_HIERARCHY_FLAT (go-slide-creator-fp84f).
func TestTypeHierarchyIgnoresDisplayNumeral(t *testing.T) {
	layout := &types.LayoutMetadata{ID: "stat", Placeholders: []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle, FontSize: 2800, Role: types.PlaceholderRoleTitle},
		{ID: "body_1", Type: types.PlaceholderBody, FontSize: 15000, Role: types.PlaceholderRoleStat},
		{ID: "body_2", Type: types.PlaceholderBody, FontSize: 1400, Role: types.PlaceholderRoleBody},
	}}
	s := func(v string) *string { return &v }
	count := func(role types.PlaceholderRole) int {
		layout.Placeholders[1].Role = role
		slide := deckinput.SlideInput{LayoutID: "stat", Content: []deckinput.ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: s("A title")},
			{PlaceholderID: "body_1", Type: "text", TextValue: s("42")},
			{PlaceholderID: "body_2", Type: "text", TextValue: s("Caption text")},
		}}
		n := 0
		for _, f := range nativeSlideLayoutReview(0, slide, layout, []types.LayoutMetadata{*layout}, 12192000, 6858000) {
			if f.Code == patterns.ErrCodeTypeHierarchyFlat {
				n++
			}
		}
		return n
	}
	if got := count(types.PlaceholderRoleBody); got != 1 {
		t.Fatalf("control: a 150pt body slot over a 28pt title must be flagged, got %d", got)
	}
	if got := count(types.PlaceholderRoleStat); got != 0 {
		t.Errorf("a stat-role numeral counted as body text: %d TYPE_HIERARCHY_FLAT findings", got)
	}
}
