package main

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-6td35: a layout with a gradient or photo background gives the
// contrast pass no canvas colour; validate must say so instead of staying silent.
func TestUnknownLayoutBackgroundFinding(t *testing.T) {
	layouts := []types.LayoutMetadata{{ID: "slideLayout2", Name: "Gradient", BackgroundUnknown: true}}
	deck := func(extra string) *PresentationInput {
		var in PresentationInput
		raw := `{"template":"t","slides":[{"slide_type":"title","layout_id":"slideLayout2"` + extra + `,
			"content":[{"placeholder_id":"title","type":"text","text_value":"Hero"}]}]}`
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return &in
	}
	got := collectUnknownLayoutBackgroundFindings(deck(""), layouts)
	if len(got) != 1 || got[0].Code != patterns.ErrCodeTextOverImageUnverified {
		t.Fatalf("want one TEXT_OVER_IMAGE_UNVERIFIED finding, got %+v", got)
	}
	if got := collectUnknownLayoutBackgroundFindings(deck(`,"background":{"color":"dk2"}`), layouts); len(got) != 0 {
		t.Errorf("a slide background colour answers the question, got %+v", got)
	}
	if got := collectUnknownLayoutBackgroundFindings(deck(`,"contrast_check":false`), layouts); len(got) != 0 {
		t.Errorf("contrast_check:false opts out, got %+v", got)
	}
	solid := []types.LayoutMetadata{{ID: "slideLayout2", Name: "Solid"}}
	if got := collectUnknownLayoutBackgroundFindings(deck(""), solid); len(got) != 0 {
		t.Errorf("a solid layout needs no finding, got %+v", got)
	}
}
