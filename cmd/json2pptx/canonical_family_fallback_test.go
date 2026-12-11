package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A template without a section or closing layout must not hard-fail a slide
// that names those canonical families (go-slide-creator-1axuq): the slides fall
// back to slide_type auto-selection.
func TestResolveCanonicalLayoutIDsFallsBackForMissingFamilies(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Title Slide", Tags: []string{"title-slide"}},
		{ID: "slideLayout2", Name: "Content", Tags: []string{"content"}},
	}
	slides := []SlideInput{
		{SlideType: "section", LayoutID: "section"},
		{SlideType: "title", LayoutID: "closing"},
		{SlideType: "content", LayoutID: "content"},
	}
	resolveCanonicalLayoutIDs(slides, layouts)
	if slides[0].LayoutID != "" || slides[0].SlideType != "section" {
		t.Errorf("section slide: layout_id=%q slide_type=%q, want empty layout and section type", slides[0].LayoutID, slides[0].SlideType)
	}
	if slides[1].LayoutID != "" || slides[1].SlideType != "title" {
		t.Errorf("closing slide: layout_id=%q slide_type=%q, want empty layout and title type", slides[1].LayoutID, slides[1].SlideType)
	}
	if slides[2].LayoutID != "slideLayout2" {
		t.Errorf("content slide must still resolve, got %q", slides[2].LayoutID)
	}
}

func TestResolveCanonicalLayoutIDsKeepsPresentFamilies(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout3", Name: "Section", Tags: []string{"section-header"}},
		{ID: "slideLayout4", Name: "Closing", Tags: []string{"closing"}},
	}
	slides := []SlideInput{{SlideType: "section", LayoutID: "section"}, {SlideType: "title", LayoutID: "closing"}}
	resolveCanonicalLayoutIDs(slides, layouts)
	if slides[0].LayoutID != "slideLayout3" || slides[1].LayoutID != "slideLayout4" {
		t.Errorf("present families must resolve, got %q %q", slides[0].LayoutID, slides[1].LayoutID)
	}
}
