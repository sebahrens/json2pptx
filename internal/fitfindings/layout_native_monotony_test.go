package fitfindings

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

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
	if got := CollectMonotonyFindings(&deckinput.PresentationInput{Slides: varied}); len(got) != 0 {
		t.Errorf("DECK_MONOTONY raised on eight different layouts: %+v", got)
	}
	got := CollectMonotonyFindings(&deckinput.PresentationInput{Slides: same})
	if len(got) != 1 || got[0].Action != "refuse" {
		t.Errorf("eight slides on one layout should still refuse, got %+v", got)
	}
}
