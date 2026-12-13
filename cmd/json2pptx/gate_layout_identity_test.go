package main

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

func monotoneBulletDeck(n int, layoutFor func(i int) string) *PresentationInput {
	var slides []SlideInput
	for i := 0; i < n; i++ {
		title := fmt.Sprintf("Workstream %d is on track against its plan", i+1)
		bullets := []string{
			"Delivery milestone reached two weeks ahead of the baseline",
			"Budget variance stays inside the agreed corridor",
			"Staffing is stable and attrition is below the regional average",
			"Next checkpoint is the steering committee at month end",
		}
		slides = append(slides, SlideInput{
			SlideType: "content",
			LayoutID:  layoutFor(i),
			Content: []ContentInput{
				{PlaceholderID: "title", Type: "text", TextValue: &title},
				{PlaceholderID: "body", Type: "bullets", BulletsValue: &bullets},
			},
		})
	}
	return &PresentationInput{Slides: slides}
}

func hasMonotony(fs []patterns.FitFinding) bool {
	for _, f := range fs {
		if f.Code == patterns.ErrCodeDeckMonotony {
			return true
		}
	}
	return false
}

// TestMonotonyVerdictIgnoresWhetherLayoutIDIsWritten covers
// go-slide-creator-rp0cu: twelve bullet slides whose rendered output is
// identical get the same verdict (fit finding and composition score) whether
// layout_id is absent, written on every slide, or written on alternate slides.
func TestMonotonyVerdictIgnoresWhetherLayoutIDIsWritten(t *testing.T) {
	layouts := loadLayoutsForChromeTest(t, "../../templates/midnight-blue.pptx")
	variants := map[string]func(i int) string{
		"none": func(int) string { return "" },
		"all":  func(int) string { return "slideLayout2" },
		"alternate": func(i int) string {
			if i%2 == 1 {
				return "slideLayout2"
			}
			return ""
		},
	}
	scores := map[string]int{}
	for name, f := range variants {
		deck := monotoneBulletDeck(12, f)
		if !hasMonotony(collectSubstanceFindings(deck, layouts...)) {
			t.Errorf("%s: twelve identical bullet slides must raise DECK_MONOTONY", name)
		}
		scores[name] = compositionAxis(deck.Slides, layouts...).Score
	}
	if scores["none"] != scores["all"] || scores["none"] != scores["alternate"] {
		t.Errorf("same output, different composition score: %v", scores)
	}
}
