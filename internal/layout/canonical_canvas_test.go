package layout

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func canvasTitleOnly(id, name string, edit func(l *types.LayoutMetadata)) types.LayoutMetadata {
	l := types.LayoutMetadata{
		ID: id, Name: name, Tags: []string{"title-only", "blank-title"},
		SlideWidth: 12192000, SlideHeight: 6858000,
		Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 600000, Y: 400000, Width: 9000000, Height: 900000}},
		},
	}
	if edit != nil {
		edit(&l)
	}
	return l
}

// A Blank + Title that carries a designer's sample charts or a photograph shows
// them through every pattern, table or diagram drawn on it: the plain one is
// chosen even when it is numbered later or sits on another master.
func TestBlankTitlePrefersAPlainCanvas(t *testing.T) {
	charts := canvasTitleOnly("slideLayout3", "Charts", func(l *types.LayoutMetadata) { l.StaticGraphicFrames = 4 })
	photo := canvasTitleOnly("slideLayout4", "Photo", func(l *types.LayoutMetadata) {
		full := types.DecorRegion{Source: "master", Name: "Picture 6", Width: 12192000, Height: 6858000}
		l.PictureRegions = []types.DecorRegion{full}
	})
	plain := canvasTitleOnly("slideLayout9", "Plain", nil)

	for _, name := range []string{"blank-title", "blank+title", "blank"} {
		t.Run(name, func(t *testing.T) {
			id, ok := ResolveCanonicalLayoutID(name, []types.LayoutMetadata{charts, photo, plain})
			if !ok || id != "slideLayout9" {
				t.Errorf("%s resolved to %q (%v), want the plain canvas slideLayout9", name, id, ok)
			}
		})
	}

	t.Run("a plain canvas on another master still wins", func(t *testing.T) {
		other := plain
		other.MasterPath = "ppt/slideMasters/slideMaster2.xml"
		id, _ := ResolveCanonicalLayoutID("blank-title", []types.LayoutMetadata{charts, other})
		if id != "slideLayout9" {
			t.Errorf("resolved to %q, want slideLayout9", id)
		}
	})

	t.Run("equally busy candidates keep their order", func(t *testing.T) {
		other := charts
		other.ID = "slideLayout1"
		id, _ := ResolveCanonicalLayoutID("blank-title", []types.LayoutMetadata{charts, other})
		if id != "slideLayout1" {
			t.Errorf("resolved to %q, want the lowest-numbered slideLayout1", id)
		}
	})
}

// Among equally plain canvases the one whose title looks like the template's
// content layouts' titles wins, even when a differently styled one is numbered
// lower: titles must not change colour between the exhibit slides and the
// bullet slides.
func TestBlankTitleMatchesTheDeckTitleStyle(t *testing.T) {
	styled := func(l *types.LayoutMetadata, colour string) {
		l.Placeholders[0].FontColor, l.Placeholders[0].FontFamily = colour, "Calibri"
	}
	grey := canvasTitleOnly("slideLayout3", "Grey", func(l *types.LayoutMetadata) { styled(l, "#595959") })
	blue := canvasTitleOnly("slideLayout9", "Blue", func(l *types.LayoutMetadata) { styled(l, "#0075BF") })
	content := func(id string) types.LayoutMetadata {
		l := canvasTitleOnly(id, "Content "+id, func(l *types.LayoutMetadata) { styled(l, "#0075BF") })
		l.Tags = []string{"content"}
		return l
	}
	layouts := []types.LayoutMetadata{grey, blue, content("slideLayout11"), content("slideLayout12")}
	if id, _ := ResolveCanonicalLayoutID("blank-title", layouts); id != "slideLayout9" {
		t.Errorf("resolved to %q, want the blue-titled slideLayout9 the content layouts share", id)
	}
	// With no content layout naming a style the lower number still decides.
	if id, _ := ResolveCanonicalLayoutID("blank-title", []types.LayoutMetadata{grey, blue}); id != "slideLayout3" {
		t.Errorf("resolved to %q, want slideLayout3", id)
	}
}
