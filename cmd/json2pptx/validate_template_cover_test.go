package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// validate-template must say so when no layout can host a title slide, so
// acceptance means a deck can be built (go-slide-creator-8pc3c).
func TestCheckRenderableCoverDiags(t *testing.T) {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle}
	usable := []types.LayoutMetadata{{ID: "slideLayout2", Name: "Cover_and_Section_divider", Tags: []string{"section-header"}, Placeholders: []types.PlaceholderInfo{title}}}
	if ds := checkRenderableCoverDiags(usable); len(ds) != 0 {
		t.Errorf("a template with a title-bearing layout reported %v", ds)
	}
	bare := []types.LayoutMetadata{{ID: "slideLayout1", Name: "Title Slide", Tags: []string{"blank"}}}
	ds := checkRenderableCoverDiags(bare)
	if len(ds) != 1 || ds[0].Severity != "error" {
		t.Errorf("a template with no title placeholder reported %v, want one error", ds)
	}
}
