package layout

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func sectionTestLayouts() []types.LayoutMetadata {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 1500000, Width: 8000000, Height: 1500000}}
	return []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Title Slide", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{title}},
		{ID: "slideLayout2", Name: "Purple - Charts", Tags: []string{"title-slide"}, StaticGraphicFrames: 4, Placeholders: []types.PlaceholderInfo{title}},
		{ID: "slideLayout3", Name: "Purple - Table", Tags: []string{"title-slide"}, StaticGraphicFrames: 1, Placeholders: []types.PlaceholderInfo{title}},
		{ID: "slideLayout4", Name: "Thank You Slide", Tags: []string{"blank"}},
		{ID: "slideLayout5", Name: "Content", Tags: []string{"content"}, Placeholders: []types.PlaceholderInfo{title,
			{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 500000, Y: 3200000, Width: 8000000, Height: 3000000}}}},
	}
}

// Dividers never land on a layout that draws a designer's sample chart or
// table, or on one with no title slot, and every divider of a deck takes the
// same layout (go-slide-creator-w0irx).
func TestSectionSlidesUseOneLayoutWithoutStaticContent(t *testing.T) {
	layouts := sectionTestLayouts()
	used := map[string]int{}
	var first string
	for i := 0; i < 4; i++ {
		res, err := SelectLayout(SelectionRequest{
			Layouts: layouts,
			Slide:   types.SlideDefinition{Type: types.SlideTypeSection, Title: "Section"},
			Context: SelectionContext{Position: i, TotalSlides: 8, UsedLayouts: used},
		})
		if err != nil {
			t.Fatalf("section %d: %v", i, err)
		}
		switch res.LayoutID {
		case "slideLayout2", "slideLayout3":
			t.Fatalf("section %d routed to a layout with static graphic frames: %s", i, res.LayoutID)
		case "slideLayout4":
			t.Fatalf("section %d routed to a layout with no title: %s", i, res.LayoutID)
		}
		if i == 0 {
			first = res.LayoutID
		} else if res.LayoutID != first {
			t.Errorf("section %d on %s, section 0 on %s: dividers must share one layout", i, res.LayoutID, first)
		}
		used[res.LayoutID]++
	}
}

func TestStaticGraphicFramesLayoutIsRejectedForEverySlideType(t *testing.T) {
	l := sectionTestLayouts()[1]
	for _, typ := range []types.SlideType{types.SlideTypeContent, types.SlideTypeSection, types.SlideTypeTitle} {
		if !layoutRejectedForSlide(l, types.SlideDefinition{Type: typ, Title: "T"}) {
			t.Errorf("%s: layout with static frames not rejected", typ)
		}
	}
}
