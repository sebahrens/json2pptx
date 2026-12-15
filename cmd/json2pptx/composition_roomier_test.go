package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// roomierHostLayouts: slideLayout2's title is tallTitle EMU high, the others'
// 900000; the frame generation lays a composition out in runs from the title's
// bottom to the footer, so the tall title is what shortens layout 2's body.
func roomierHostLayouts(tallTitle int64) []types.LayoutMetadata {
	title := types.PlaceholderInfo{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 838200, Y: 300000, Width: 10515600, Height: 900000}}
	tall := title
	tall.Bounds.Height = tallTitle
	const shortH, roomyH = 3000000, 4300000
	body := func(y, h int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 838200, Y: y, Width: 10515600, Height: h}}
	}
	return []types.LayoutMetadata{
		{ID: "slideLayout2", Name: "Content with a tall title band", Tags: []string{"content"}, CanonicalType: types.CanonicalLayoutOneContent,
			Placeholders: []types.PlaceholderInfo{tall, body(5800000-shortH, shortH)}},
		{ID: "slideLayout3", Name: "Content, plain", Tags: []string{"content"},
			Placeholders: []types.PlaceholderInfo{title, body(5800000-roomyH, roomyH)}},
		{ID: "slideLayout4", Name: "Image right", Tags: []string{"content", "image-right"},
			Placeholders: []types.PlaceholderInfo{title, body(1000000, 4800000)}},
	}
}

// A composition on a content layout whose body is short (a tall title or band)
// moves to a roomier plain content layout of the same template, measured from
// the layouts' own frames; an image-column layout is never the host, and no
// layout moves when none is substantially taller (go-slide-creator-vbs4p).
func TestCompositionMovesToRoomierContentLayout(t *testing.T) {
	pattern := &PatternInput{Name: "cycle-figure-eight"}
	resolve := func(slide SlideInput, layouts []types.LayoutMetadata) string {
		slides := []SlideInput{slide}
		resolveCanonicalLayoutIDs(slides, layouts)
		return slides[0].LayoutID
	}
	if got := resolve(SlideInput{LayoutID: "content", Pattern: pattern}, roomierHostLayouts(1900000)); got != "slideLayout3" {
		t.Errorf("short body with a roomier content layout: layout = %q, want slideLayout3 (not the image-right one)", got)
	}
	if got := resolve(SlideInput{LayoutID: "content", Pattern: pattern}, roomierHostLayouts(1000000)); got != "slideLayout2" {
		t.Errorf("a layout under %.0f%% taller is not worth moving for, got %q", (roomierHostHeightGain-1)*100, got)
	}
	if got := resolve(SlideInput{LayoutID: "content"}, roomierHostLayouts(1900000)); got != "slideLayout2" {
		t.Errorf("a slide without a composition keeps its content layout, got %q", got)
	}
}
