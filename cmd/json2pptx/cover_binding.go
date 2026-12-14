package main

import (
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/types"
)

// bindCoverLayout applies the cover rule to a cover the author did not place
// on a named layout: it stays on the template's primary title layout unless
// that is bare and another title layout holds this slide's own title, subtitle
// and byline (layout.CoverLayoutID, go-slide-creator-qoirm).
func bindCoverLayout(slide SlideInput, resolved string, layouts []types.LayoutMetadata) string {
	def := jsonSlideToDefinition(slide)
	return layout.CoverLayoutID(resolved, layouts, layout.CoverText{
		Title: def.Title, Subtitle: def.Content.Body, Byline: slide.Byline,
	})
}
