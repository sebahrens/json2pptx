package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Designer cover and closing layouts across colour twins
// (go-slide-creator-qcknr).

// A "Title Slide" layout is a title and a small text box (a byline strip). The
// strict title-slide fingerprint (no body at all) misses it; the layout's name
// and its title say it is the cover, in every colour of the family.
func TestClassifyCanonicalRole_TitleSlideWithBylineBoxIsTheCoverInEveryColour(t *testing.T) {
	for _, colour := range []string{"Purple", "Blue", "Green", "Orange"} {
		layout := &types.LayoutMetadata{
			Name: colour + " - Title Slide",
			Placeholders: []types.PlaceholderInfo{
				{ID: "title", Type: types.PlaceholderTitle, MaxChars: 39, Bounds: types.BoundingBox{X: 437557, Y: 2078174, Width: 4711107, Height: 2144681}},
				{ID: "body", Type: types.PlaceholderBody, MaxChars: 9, Bounds: types.BoundingBox{X: 437557, Y: 4574585, Width: 4711107, Height: 746125}},
			},
		}
		if role, _, conf := ClassifyCanonicalRole(layout); role != CanonicalRoleTitleSlide || conf < CanonicalConfidenceThreshold {
			t.Errorf("%s: role=%q conf=%.2f, want Title Slide above the threshold", layout.Name, role, conf)
		}
	}
}

// A "Thank You Slide" drawn as artwork alone has no placeholder; it is still
// the closing page, not a blank canvas, so the template has a closing layout.
func TestClassifyCanonicalRole_ThankYouArtLayoutIsTheClosing(t *testing.T) {
	for _, name := range []string{"Purple - Thank You Slide", "Blue -Thank You Slide"} {
		layout := &types.LayoutMetadata{Name: name}
		if role, _, _ := ClassifyCanonicalRole(layout); role != CanonicalRoleClosing {
			t.Errorf("%s: role=%q, want %q", name, role, CanonicalRoleClosing)
		}
	}
	if role, _, _ := ClassifyCanonicalRole(&types.LayoutMetadata{Name: "Blank"}); role != CanonicalRoleBlank {
		t.Errorf("a layout named Blank is no closing: %q", role)
	}
}
