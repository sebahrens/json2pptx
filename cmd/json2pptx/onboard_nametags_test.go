package main

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// onboard-template shows the tags a layout's name alone earned, in any
// language, so a wrong inference is visible (go-slide-creator-d6d1i).
func TestOnboardNameTagsListNameInferredTags(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Abschluss"},
		{ID: "slideLayout2", Name: "Titel und Inhalt"},
		{ID: "slideLayout3", Name: "Kapiteltrenner"},
	}
	got := nameTagsOf(layouts)
	if len(got) != 2 || got[0].LayoutID != "slideLayout1" || !slices.Equal(got[0].Tags, []string{"closing"}) || !slices.Equal(got[1].Tags, []string{"section-header"}) {
		t.Fatalf("name tags = %+v", got)
	}
}
