package template

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A designer template whose Blank + Title is a native "Title Only" layout
// needs neither synthesis nor a mandatory-layout FAIL (go-slide-creator-ofxfi).
func TestTitleOnlyLayoutSatisfiesBlankTitleWithoutSynthesis(t *testing.T) {
	layout := types.LayoutMetadata{ID: "slideLayout6", Name: "Title Only", SlideLayoutType: "titleOnly", Placeholders: []types.PlaceholderInfo{
		{ID: "Title 1", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 300000, Width: 8000000, Height: 900000}},
	}}
	ClassifyLayout(&layout)
	layouts := []types.LayoutMetadata{layout}

	if missing := findMissingCapabilities(layouts); slices.Contains(missing, "blank-title") {
		t.Errorf("missing capabilities = %v, Title Only must supply blank-title", missing)
	}
	status, detail := mandatoryStatus(checkMandatoryLayouts(layouts), CanonicalRoleBlankTitle)
	if status != ConformanceStatusPass {
		t.Errorf("Blank + Title = %q (%s), want pass", status, detail)
	}
}
