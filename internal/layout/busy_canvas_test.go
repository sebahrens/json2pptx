package layout

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Content selection prefers a plain-background layout of the same capability
// over a picture-background one, even when the picture one sits on the deck's
// primary master; a template whose only content layouts are photo-backed still
// selects one (go-slide-creator-1mvzr).
func TestSelectLayoutPrefersPlainBackgroundForContent(t *testing.T) {
	photo := contentLayout(6)
	photo.ID, photo.BackgroundUnknown = "layout-photo", true
	plain := contentLayout(6)
	plain.ID, plain.MasterPath = "layout-plain", "ppt/slideMasters/slideMaster3.xml"

	slide := types.SlideDefinition{Type: types.SlideTypeContent, Title: "Risks", Content: types.SlideContent{TableRaw: "{}"}}
	pick := func(layouts ...types.LayoutMetadata) string {
		t.Helper()
		res, err := SelectLayout(SelectionRequest{Slide: slide, Layouts: layouts, Context: SelectionContext{Position: 2, TotalSlides: 5}})
		if err != nil {
			t.Fatal(err)
		}
		return res.LayoutID
	}
	if got := pick(photo, plain); got != "layout-plain" {
		t.Errorf("selected %s over a plain layout, want layout-plain", got)
	}
	if got := pick(plain, photo); got != "layout-plain" {
		t.Errorf("selected %s over a plain layout (reversed input), want layout-plain", got)
	}
	if got := pick(photo); got != "layout-photo" {
		t.Errorf("selected %s when only the photo layout exists, want layout-photo", got)
	}
	// Image slides want a picture: the exemption holds.
	if penalizeBusyContentCanvas(photo, types.SlideDefinition{Type: types.SlideTypeImage}) != 0 {
		t.Error("image slide penalised for a picture-background layout")
	}
}
