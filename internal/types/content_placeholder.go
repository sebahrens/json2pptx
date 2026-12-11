package types

import (
	"cmp"
	"slices"
)

// IsContentPlaceholder reports whether ph can serve as a content slot target:
// a body, content, image, chart or table placeholder that is not a disclosure
// slot. Title, subtitle, date, footer, slide number, header and other
// placeholders are chrome.
func IsContentPlaceholder(ph PlaceholderInfo) bool {
	if IsDisclosurePlaceholder(ph) {
		return false
	}
	switch ph.Type {
	case PlaceholderBody, PlaceholderContent,
		PlaceholderImage, PlaceholderChart, PlaceholderTable:
		return true
	}
	return false
}

// ContentPlaceholders returns the content placeholders (see
// IsContentPlaceholder) sorted by placeholder index for consistent slot mapping.
func ContentPlaceholders(placeholders []PlaceholderInfo) []PlaceholderInfo {
	var content []PlaceholderInfo
	for _, ph := range placeholders {
		if IsContentPlaceholder(ph) {
			content = append(content, ph)
		}
	}
	slices.SortFunc(content, func(a, b PlaceholderInfo) int {
		return cmp.Compare(a.Index, b.Index)
	})
	return content
}

// CountContentPlaceholders counts the content placeholders in a layout.
func CountContentPlaceholders(layout LayoutMetadata) int {
	count := 0
	for _, ph := range layout.Placeholders {
		if IsContentPlaceholder(ph) {
			count++
		}
	}
	return count
}
