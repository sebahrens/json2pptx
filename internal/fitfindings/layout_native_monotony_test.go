package fitfindings

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/types"
)

// geomLayout is a layout whose title and picture boxes sit x EMU from the left.
func geomLayout(id string, x int64) types.LayoutMetadata {
	return types.LayoutMetadata{ID: id, Name: id, Placeholders: []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 300000, Width: 8000000, Height: 900000}},
		{ID: "image", Type: types.PlaceholderImage, Bounds: types.BoundingBox{X: x, Y: 1500000, Width: 4000000, Height: 4000000}},
	}}
}

func pictureSlide(layout string) deckinput.SlideInput {
	title := "Network review"
	return deckinput.SlideInput{
		LayoutID: layout,
		Content: []deckinput.ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "image", Type: "image", ImageValue: &deckinput.ImageInput{Path: "a.png", Alt: "a"}},
		},
	}
}

// TestLayoutNativeSlidesOnDifferentLayoutsAreNotMonotony covers
// go-slide-creator-2rlkw: eight picture slides, each on a different template
// layout, are eight designs; eight on one layout are one design repeated.
func TestLayoutNativeSlidesOnDifferentLayoutsAreNotMonotony(t *testing.T) {
	var varied, same []deckinput.SlideInput
	for i := 0; i < 8; i++ {
		varied = append(varied, pictureSlide(fmt.Sprintf("slideLayout%d", i+3)))
		same = append(same, pictureSlide("slideLayout3"))
	}
	var layouts []types.LayoutMetadata
	for i := 0; i < 8; i++ {
		layouts = append(layouts, geomLayout(fmt.Sprintf("slideLayout%d", i+3), int64(500000+i*1500000)))
	}
	if got := CollectMonotonyFindings(&deckinput.PresentationInput{Slides: varied}, layouts...); len(got) != 0 {
		t.Errorf("DECK_MONOTONY raised on eight different layouts: %+v", got)
	}
	got := CollectMonotonyFindings(&deckinput.PresentationInput{Slides: same}, layouts...)
	if len(got) != 1 || got[0].Action != "refuse" {
		t.Errorf("eight slides on one layout should still refuse, got %+v", got)
	}
}

// TestMonotonyKeysOnLayoutGeometryNotLayoutID covers go-slide-creator-rp0cu and
// go-slide-creator-u2xzy: layouts of one placeholder geometry are one design,
// so writing layout_id (or alternating colour variants of one layout) does not
// end a run, and the same output always gets the same verdict.
func TestMonotonyKeysOnLayoutGeometryNotLayoutID(t *testing.T) {
	layouts := []types.LayoutMetadata{
		geomLayout("slideLayout30", 5000000), geomLayout("slideLayout31", 5000000),
		geomLayout("slideLayout32", 5040000), geomLayout("slideLayout33", 5000000),
	}
	cases := map[string]func(i int) string{
		"one id":              func(int) string { return "slideLayout30" },
		"alternating colours": func(i int) string { return layouts[i%4].ID },
		"two ids":             func(i int) string { return layouts[i%2].ID },
	}
	for name, id := range cases {
		var slides []deckinput.SlideInput
		for i := 0; i < 10; i++ {
			slides = append(slides, pictureSlide(id(i)))
		}
		got := CollectMonotonyFindings(&deckinput.PresentationInput{Slides: slides}, layouts...)
		if len(got) != 1 || got[0].Action != "refuse" {
			t.Errorf("%s: ten slides of one geometry should refuse, got %+v", name, got)
		}
	}
}
