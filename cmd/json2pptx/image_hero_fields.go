package main

import (
	"encoding/json"
	"strings"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// routeImageHeroFields keeps every whole-slide attribution and conclusion on
// the same measured scrim as the headline, for raw and semantic authoring.
func routeImageHeroFields(input *PresentationInput) {
	for i := range input.Slides {
		slide := &input.Slides[i]
		if slide.Pattern == nil || slide.Pattern.Name != "image-hero" {
			continue
		}
		var values map[string]any
		if json.Unmarshal(slide.Pattern.Values, &values) != nil || values == nil {
			continue
		}
		if v, set := values["source"]; set {
			if _, ok := v.(string); !ok {
				continue
			}
		}
		if v, set := values["takeaway"]; set {
			if _, ok := v.(string); !ok {
				continue
			}
		}
		source, _ := values["source"].(string)
		source = patterns.MergeSourceNotes(source, slide.Source)
		// The deck-level source default is not stamped on a photo hero: there
		// it reads as a stray caption (go-slide-creator-tlb1y).
		title, _ := values["title"].(string)
		headline, _ := values["headline"].(string)
		if title = strings.TrimSpace(title); title != "" && !strings.EqualFold(title, strings.TrimSpace(headline)) {
			// The title is not drawn beside the headline; keep it in the notes.
			note := "Title: " + title
			if !strings.Contains(slide.SpeakerNotes, note) {
				slide.SpeakerNotes = strings.TrimSpace(slide.SpeakerNotes + "\n" + note)
			}
		}
		takeaway, _ := values["takeaway"].(string)
		if authored := strings.TrimSpace(slide.Takeaway); authored != "" && authored != strings.TrimSpace(takeaway) {
			if takeaway != "" {
				takeaway += "\n"
			}
			takeaway += authored
		}
		if source != "" {
			values["source"] = source
		}
		if takeaway != "" {
			values["takeaway"] = takeaway
		}
		raw, err := json.Marshal(values)
		if err != nil {
			continue
		}
		slide.Pattern.Values = raw
		slide.Source = ""
		slide.Takeaway = ""
	}
}

// heroPhotoScrim tells the generator that an image-hero slide's picture fills
// the page behind its native title, so the title is set on the scrim like the
// headline. The band mirrors the pattern's own placement.
func heroPhotoScrim(slide SlideInput, pictures []generator.ImageInsert) *generator.PhotoScrim {
	if slide.Pattern == nil || slide.Pattern.Name != "image-hero" || len(pictures) == 0 {
		return nil
	}
	var values struct {
		Band string `json:"band"`
	}
	_ = json.Unmarshal(slide.Pattern.Values, &values)
	p := pictures[0]
	picture := types.BoundingBox{X: p.OffsetX, Y: p.OffsetY, Width: p.ExtentCX, Height: p.ExtentCY}
	band := picture
	switch values.Band {
	case "left":
		band.Width = picture.Width / 2
	case "top":
		band.Height = picture.Height * patterns.ImageHeroBandPct / 100
	default:
		band.Height = picture.Height * patterns.ImageHeroBandPct / 100
		band.Y = picture.Y + picture.Height - band.Height
	}
	return &generator.PhotoScrim{Picture: picture, Band: band}
}
