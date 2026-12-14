package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func compositionHostLayouts(bodyX, bodyW int64) []types.LayoutMetadata {
	title := types.PlaceholderInfo{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 838200, Y: 300000, Width: 10515600, Height: 900000}}
	return []types.LayoutMetadata{
		{
			ID: "slideLayout2", Name: "One Content", Tags: []string{"content"}, CanonicalType: types.CanonicalLayoutOneContent,
			Placeholders: []types.PlaceholderInfo{
				title,
				{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: bodyX, Y: 1500000, Width: bodyW, Height: 4300000}},
			},
		},
		{
			ID: "slideLayout3", Name: "Blank + Title", Tags: []string{"blank-title"}, CanonicalType: types.CanonicalLayoutBlankTitle,
			Placeholders: []types.PlaceholderInfo{title},
		},
	}
}

// A pattern on the canonical "content" of a template whose One Content is a
// half-width column lands on the template's full-width title-above canvas
// instead of being limited to the column (go-slide-creator-lvl7o); a template
// whose content area is as wide as that canvas keeps its content layout, and
// so does a slide that carries body content besides its title.
func TestContentCompositionMovesToWideHostOnlyWhenTheColumnIsNarrow(t *testing.T) {
	pattern := &PatternInput{Name: "cycle-figure-eight"}
	resolve := func(slide SlideInput, layouts []types.LayoutMetadata) string {
		slides := []SlideInput{slide}
		resolveCanonicalLayoutIDs(slides, layouts)
		return slides[0].LayoutID
	}
	narrow := compositionHostLayouts(838200, 5000000)
	if got := resolve(SlideInput{LayoutID: "content", Pattern: pattern}, narrow); got != "slideLayout3" {
		t.Errorf("pattern on a half-width content layout: layout = %q, want the full-width blank-title slideLayout3", got)
	}
	if got := resolve(SlideInput{LayoutID: "content", ShapeGrid: nil}, narrow); got != "slideLayout2" {
		t.Errorf("a slide without a composition keeps its content layout, got %q", got)
	}
	body := "Some prose"
	withBody := SlideInput{LayoutID: "content", Pattern: pattern, Content: []ContentInput{{PlaceholderID: "body", Type: "text", TextValue: &body}}}
	if got := resolve(withBody, narrow); got != "slideLayout2" {
		t.Errorf("a slide with body content stays on its content layout, got %q", got)
	}
	wide := compositionHostLayouts(838200, 10515600)
	if got := resolve(SlideInput{LayoutID: "content", Pattern: pattern}, wide); got != "slideLayout2" {
		t.Errorf("a full-width content layout is kept, got %q", got)
	}
	if got := resolve(SlideInput{LayoutID: "slideLayout2", Pattern: pattern}, narrow); got != "slideLayout2" {
		t.Errorf("an explicit concrete layout id is the author's, got %q", got)
	}
}
