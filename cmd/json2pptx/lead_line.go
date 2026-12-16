package main

import (
	"slices"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// bindLeadToSubtitleBox files a content slide's subtitle (its lead line) on the
// layout's own subtitle box when it has one (go-slide-creator-f99vp): the line
// then takes the template's subtitle style and the body its own geometry. A
// layout without one leaves slide.Subtitle for the drawn line, and a slide
// that already fills the box keeps what it wrote.
func bindLeadToSubtitleBox(slide SlideInput, layouts []types.LayoutMetadata) SlideInput {
	if slide.Subtitle == "" {
		return slide
	}
	layout := findLayoutMetadataByID(layouts, slide.LayoutID)
	if layout == nil {
		return slide
	}
	for _, ph := range layout.Placeholders {
		if ph.Type != types.PlaceholderSubtitle {
			continue
		}
		for _, c := range slide.Content {
			if c.PlaceholderID == ph.ID || c.PlaceholderID == "subtitle" {
				slide.Subtitle = ""
				return slide
			}
		}
		text := pptx.ConvertMarkdownEmphasis(slide.Subtitle)
		slide.Content = append(slices.Clone(slide.Content), ContentInput{PlaceholderID: ph.ID, Type: "text", TextValue: &text})
		slide.Subtitle = ""
		return slide
	}
	return slide
}
