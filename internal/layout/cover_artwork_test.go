package layout

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func artLayouts() []types.LayoutMetadata {
	ph := []types.PlaceholderInfo{{ID: "title", Type: types.PlaceholderTitle}, {ID: "subtitle", Type: types.PlaceholderSubtitle}}
	return []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Title Slide", Tags: []string{"title-slide"}, Placeholders: ph, BackgroundHex: "#FFFFFF"},
		{ID: "slideLayout2", Name: "Title Slide", MasterPath: "ppt/slideMasters/slideMaster2.xml", Tags: []string{"title-slide"}, Placeholders: ph, ArtShare: 0.5},
		{ID: "slideLayout3", Name: "Section Header", Tags: []string{"section-header"}, Placeholders: ph, BackgroundHex: "#FFFFFF"},
		{ID: "slideLayout4", Name: "Section Header", MasterPath: "ppt/slideMasters/slideMaster2.xml", Tags: []string{"section-header"}, Placeholders: ph, ArtShare: 0.3},
		{ID: "slideLayout5", Name: "Content", Tags: []string{"content"}, Placeholders: ph, BackgroundHex: "#FFFFFF"},
	}
}

// A cover and a divider bind to the title-type layout with the most template
// artwork, even on another master (go-slide-creator-qoirm).
func TestCoverAndDividerBindToTheLayoutWithArtwork(t *testing.T) {
	layouts := artLayouts()
	for name, want := range map[string]string{"title": "slideLayout2", "section": "slideLayout4"} {
		if id, ok := ResolveCanonicalLayoutID(name, layouts); !ok || id != want {
			t.Errorf("%s = %q, %v; want the layout with artwork %s", name, id, ok, want)
		}
	}
}

// With no artwork anywhere the primary master's layout stays the cover.
func TestCoverStaysOnPrimaryMasterWithoutArtwork(t *testing.T) {
	layouts := artLayouts()
	layouts[1].ArtShare, layouts[3].ArtShare = 0, 0
	for name, want := range map[string]string{"title": "slideLayout1", "section": "slideLayout3"} {
		if id, ok := ResolveCanonicalLayoutID(name, layouts); !ok || id != want {
			t.Errorf("%s = %q, %v; want %s", name, id, ok, want)
		}
	}
}

// A page whose tones could not be measured, with no artwork, is not credited.
func TestLayoutArtworkSkipsUnreadableGround(t *testing.T) {
	if got := layoutArtwork(types.LayoutMetadata{BackgroundUnknown: true}); got != 0 {
		t.Errorf("unreadable ground credited %.2f", got)
	}
	if got := layoutArtwork(types.LayoutMetadata{BackgroundUnknown: true, BackgroundBands: []types.BackgroundBand{{}}}); got <= 0 {
		t.Errorf("measured gradient page not credited: %.2f", got)
	}
}
