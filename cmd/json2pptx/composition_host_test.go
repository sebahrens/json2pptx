package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/testutil"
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

// A composition never keeps a side-rail title while the template has a
// title-above host that can hold an exhibit, even a clearly smaller one, so
// sibling slides share one horizontal title (go-slide-creator-27fuv). A host
// under half the rail page's area cannot, and the rail stays.
func TestCompositionLeavesTitleRailForSmallerTopHost(t *testing.T) {
	titled := func(id string, b types.BoundingBox, area int64) types.LayoutMetadata {
		return types.LayoutMetadata{
			ID: id, Tags: []string{"blank-title"}, CanonicalType: types.CanonicalLayoutBlankTitle, ContentAreaPt2: area,
			Placeholders: []types.PlaceholderInfo{{Type: types.PlaceholderTitle, Bounds: b}},
		}
	}
	rail := titled("slideLayout6", types.BoundingBox{X: 274320, Y: 640080, Width: 1463040, Height: 2377440}, 370000)
	rail.TitleBeside = -1
	top := titled("slideLayout23", types.BoundingBox{X: 2743200, Y: 457200, Width: 7673645, Height: 914400}, 250000)
	resolve := func(layouts []types.LayoutMetadata) string {
		slides := []SlideInput{{LayoutID: "blank-title", Pattern: &PatternInput{Name: "labeled-rows"}}}
		resolveCanonicalLayoutIDs(slides, layouts)
		return slides[0].LayoutID
	}
	if got := resolve([]types.LayoutMetadata{rail, top}); got != "slideLayout23" {
		t.Errorf("layout = %q, want the title-above slideLayout23", got)
	}
	top.ContentAreaPt2 = 100000
	if got := resolve([]types.LayoutMetadata{rail, top}); got != "slideLayout6" {
		t.Errorf("layout = %q, want the rail when the top host is cramped", got)
	}
}

// A grid the author drew by hand keeps the side-rail page when the top-title
// one is much smaller: its diagrams cannot refit the way a pattern does, and
// template-qa-deck was refused on studio-rail once it moved.
func TestDrawnGridStaysOnRailWhenTopHostIsMuchSmaller(t *testing.T) {
	layouts, _, _, _ := fitReportGeometry("studio-rail", testutil.TemplatesDir())
	drawn := []SlideInput{{LayoutID: "blank-title", ShapeGrid: &ShapeGridInput{}}}
	pattern := []SlideInput{{LayoutID: "blank-title", Pattern: &PatternInput{Name: "labeled-rows"}}}
	resolveCanonicalLayoutIDs(drawn, layouts)
	resolveCanonicalLayoutIDs(pattern, layouts)
	if l := slideinfer.FindLayoutByID(layouts, pattern[0].LayoutID); !gridgeom.LayoutTitleAbove(l, 0, 0) {
		t.Errorf("pattern on %q, want a title-above page", pattern[0].LayoutID)
	}
	if l := slideinfer.FindLayoutByID(layouts, drawn[0].LayoutID); gridgeom.LayoutTitleAbove(l, 0, 0) {
		t.Errorf("hand-drawn grid moved to %q, want the roomier rail page", drawn[0].LayoutID)
	}
}
