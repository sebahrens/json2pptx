package main

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func rhythmContentLayout(id string, canonical types.CanonicalLayoutType, titleBottomY, bodyX, bodyY, bodyW int64, hint *types.LayoutHint) types.LayoutMetadata {
	return types.LayoutMetadata{
		ID:            id,
		CanonicalType: canonical,
		Hint:          hint,
		Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 838200, Y: 300000, Width: 10515600, Height: titleBottomY - 300000}},
			{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: bodyX, Y: bodyY, Width: bodyW, Height: 4200000}},
		},
	}
}

// TestExtractLayoutDefaultsFollowsContentLayouts pins go-slide-creator-wuqen:
// the grid rhythm defaults come from the content-role layouts (One / Two
// Content, auto-selectable), one sample per layout, so a catalog dominated by
// photo, statement and variant layouts leaves them unchanged.
func TestExtractLayoutDefaultsFollowsContentLayouts(t *testing.T) {
	base := []types.LayoutMetadata{
		rhythmContentLayout("slideLayout2", types.CanonicalLayoutOneContent, 1300000, 838200, 1825625, 10515600, nil),
		rhythmContentLayout("slideLayout3", types.CanonicalLayoutOneContent, 1300000, 838200, 1825625, 10515600, nil),
	}
	two := rhythmContentLayout("slideLayout4", types.CanonicalLayoutTwoContent, 1300000, 838200, 1825625, 5181600, nil)
	two.Placeholders = append(two.Placeholders, types.PlaceholderInfo{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 6172200, Y: 1825625, Width: 5181600, Height: 4200000}})
	base = append(base, two)

	tb, ct, lm, re := extractLayoutDefaults(base, 12192000, 6858000)
	if tb != 1300000 || ct != 1825625 || lm != 838200 || re != 11353800 {
		t.Fatalf("base defaults = %d %d %d %d", tb, ct, lm, re)
	}

	noisy := append([]types.LayoutMetadata(nil), base...)
	explicit := &types.LayoutHint{Selection: types.LayoutSelectionExplicitOnly}
	for i := 0; i < 8; i++ {
		// Photo / bio variants: a half-slide body, a low title; explicit only.
		noisy = append(noisy, rhythmContentLayout(fmt.Sprintf("slideLayout%d", 10+i), types.CanonicalLayoutOneContent, 3000000, 6400000, 900000, 5000000, explicit))
		// Statement layouts of another role: a title low on the slide.
		noisy = append(noisy, rhythmContentLayout(fmt.Sprintf("slideLayout%d", 30+i), types.CanonicalLayoutBlankTitle, 5000000, 3000000, 4000000, 4000000, nil))
	}
	tb2, ct2, lm2, re2 := extractLayoutDefaults(noisy, 12192000, 6858000)
	if tb2 != tb || ct2 != ct || lm2 != lm || re2 != re {
		t.Errorf("defaults moved with non-content layouts: %d %d %d %d, want %d %d %d %d", tb2, ct2, lm2, re2, tb, ct, lm, re)
	}

	// With no content-role layout at all, the fallback still yields a value.
	only := []types.LayoutMetadata{rhythmContentLayout("slideLayout9", types.CanonicalLayoutBlankTitle, 5000000, 3000000, 4000000, 4000000, nil)}
	if tb3, _, _, _ := extractLayoutDefaults(only, 12192000, 6858000); tb3 != 5000000 {
		t.Errorf("fallback title bottom = %d, want 5000000", tb3)
	}
}
