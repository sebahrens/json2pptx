package generator

import (
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/types"
)

// BuildContentItems creates content items for the generator based on layout content mappings.
// This function converts a SlideDefinition and its content mappings into a slice of
// ContentItem structs suitable for the generator.
//
// The function handles:
//   - Title, body, and bullet text content
//   - Combined body+bullets content when both map to the same placeholder
//   - Left/right column bullets for comparison layouts
//   - Image and chart content
func BuildContentItems(slide types.SlideDefinition, mappings []layout.ContentMapping) []ContentItem {
	items := make([]ContentItem, 0)

	// Track which placeholders have body mappings so we can combine body+bullets
	bodyMappings := make(map[string]string) // placeholderID -> body text
	for _, mapping := range mappings {
		if mapping.ContentField == "body" && slide.Content.Body != "" {
			bodyMappings[mapping.PlaceholderID] = slide.Content.Body
		}
	}

	titleBodyShared := titleBodySharedPlaceholders(mappings)

	for _, mapping := range mappings {
		item, ok := contentItemForMapping(slide, mapping, mappings, bodyMappings, titleBodyShared)
		if !ok {
			continue
		}
		// Only add item if value is not empty
		if item.Value != nil {
			items = append(items, item)
		}
	}

	return items
}

// titleBodySharedPlaceholders detects title+body sharing a placeholder (e.g.,
// closing slides where subtitle placeholder is too small and body is routed to
// title placeholder instead).
func titleBodySharedPlaceholders(mappings []layout.ContentMapping) map[string]bool {
	titleBodyShared := make(map[string]bool) // placeholderID -> true if title+body share it
	titlePH := ""
	bodyPH := ""
	for _, m := range mappings {
		if m.ContentField == "title" {
			titlePH = m.PlaceholderID
		}
		if m.ContentField == "body" {
			bodyPH = m.PlaceholderID
		}
	}
	if titlePH != "" && titlePH == bodyPH {
		titleBodyShared[titlePH] = true
	}
	return titleBodyShared
}

// contentItemForMapping builds the item one mapping contributes. ok is false
// when the mapping is skipped outright (an unknown field, or a body folded
// into another item); an item with a nil Value is dropped by the caller.
func contentItemForMapping(slide types.SlideDefinition, mapping layout.ContentMapping, mappings []layout.ContentMapping, bodyMappings map[string]string, titleBodyShared map[string]bool) (item ContentItem, ok bool) {
	item.PlaceholderID = mapping.PlaceholderID

	switch mapping.ContentField {
	case "title":
		titleContentItem(&item, slide, titleBodyShared[mapping.PlaceholderID])

	case "body":
		// Skip body when it shares a placeholder with title — already combined above.
		if titleBodyShared[mapping.PlaceholderID] {
			return item, false
		}
		if !bodyContentItem(&item, slide, mapping, mappings) {
			return item, false
		}

	case "bullets":
		bodyText, hasBody := bodyMappings[mapping.PlaceholderID]
		bulletsContentItem(&item, slide, bodyText, hasBody)

	case "body_and_bullets":
		// Combined body text and bullets in a single mapping (from heuristic)
		item.Type = ContentBodyAndBullets
		item.Value = BodyAndBulletsContent{
			Body:         slide.Content.Body,
			Bullets:      slide.Content.Bullets,
			TrailingBody: slide.Content.BodyAfterBullets,
		}

	case "left":
		if len(slide.Content.Left) > 0 {
			item.Type = ContentBullets
			item.Value = slide.Content.Left
		}

	case "right":
		if len(slide.Content.Right) > 0 {
			item.Type = ContentBullets
			item.Value = slide.Content.Right
		}

	case "image":
		if slide.Content.ImagePath != "" {
			item.Type = ContentImage
			item.Value = ImageContent{
				Path: slide.Content.ImagePath,
				Alt:  "Slide image",
			}
		}

	case "chart", "infographic", "diagram":
		if slide.Content.DiagramSpec != nil {
			item.Type = ContentDiagram
			item.Value = slide.Content.DiagramSpec
		}

	default:
		// Skip unknown content fields
		return item, false
	}
	return item, true
}

// titleContentItem fills the title item.
// Section divider titles use ContentSectionTitle so the generator
// preserves the template's large font size instead of capping it
// to 24pt. Measured fitting preserves a 28pt readability floor.
// Title slide titles use ContentTitleSlideTitle to preserve the
// template's large ctrTitle font size, centered alignment, and
// bold styling instead of capping to 24pt body-text size.
func titleContentItem(item *ContentItem, slide types.SlideDefinition, sharedWithBody bool) {
	if slide.Type == types.SlideTypeSection {
		item.Type = ContentSectionTitle
	} else if slide.Type == types.SlideTypeTitle {
		item.Type = ContentTitleSlideTitle
	} else {
		item.Type = ContentText
	}
	// When title and body share a placeholder (closing slides with
	// small subtitle), combine them so both render in the title area.
	if sharedWithBody && slide.Content.Body != "" {
		item.Value = slide.Title + "\n" + slide.Content.Body
	} else {
		item.Value = slide.Title
	}
}

// bodyContentItem fills the body item and reports false when the body is
// skipped because it is prepended to bullets mapped to the same placeholder.
func bodyContentItem(item *ContentItem, slide types.SlideDefinition, mapping layout.ContentMapping, mappings []layout.ContentMapping) bool {
	// If the slide has a pre-parsed standalone table, route it as ContentTable
	// instead of text. This handles content slides where the only
	// body content is a markdown table.
	if slide.Content.Table != nil {
		item.Type = ContentTable
		item.Value = slide.Content.Table
		return true
	}
	// Skip body if bullets exist for the same placeholder - will be combined below
	if len(slide.Content.Bullets) > 0 {
		// Check if bullets map to the same placeholder
		for _, m := range mappings {
			if m.ContentField == "bullets" && m.PlaceholderID == mapping.PlaceholderID {
				return false // body will be prepended to bullets
			}
		}
	}
	// Section divider body uses ContentSectionTitle to preserve
	// the template's large decorative font (e.g., 96pt "#" placeholder).
	// The pipeline populates this with a section number like "01".
	if slide.AutoSectionNumber {
		item.Type = ContentSectionTitle
	} else {
		item.Type = ContentText
	}
	item.Value = slide.Content.Body
	return true
}

// bulletsContentItem fills the bullets item. bodyText / hasBody are the body
// mapped to the same placeholder, when there is one.
func bulletsContentItem(item *ContentItem, slide types.SlideDefinition, bodyText string, hasBody bool) {
	// Prefer bullet groups if available (hierarchical structure)
	if len(slide.Content.BulletGroups) > 0 {
		item.Type = ContentBulletGroups
		// Include body text if it exists and maps to the same placeholder
		if !hasBody {
			bodyText = ""
		}
		item.Value = BulletGroupsContent{
			Body:         bodyText,
			Groups:       slide.Content.BulletGroups,
			TrailingBody: slide.Content.BodyAfterBullets,
		}
	} else if len(slide.Content.Bullets) > 0 {
		// Check if there's body text for the same placeholder - use combined type
		if hasBody && bodyText != "" {
			item.Type = ContentBodyAndBullets
			item.Value = BodyAndBulletsContent{
				Body:         bodyText,
				Bullets:      slide.Content.Bullets,
				TrailingBody: slide.Content.BodyAfterBullets,
			}
		} else {
			item.Type = ContentBullets
			item.Value = slide.Content.Bullets
		}
	} else if len(slide.Content.Left) > 0 || len(slide.Content.Right) > 0 {
		// Fallback: two-column slide mapped to a single-placeholder layout.
		// Merge left/right columns into a single bullet list.
		combined := make([]string, 0, len(slide.Content.Left)+len(slide.Content.Right))
		combined = append(combined, slide.Content.Left...)
		combined = append(combined, slide.Content.Right...)
		item.Type = ContentBullets
		item.Value = combined
	}
}
