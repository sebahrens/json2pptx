package generator

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/textdist"
)

// ClosestMatch finds the closest string to target from candidates by edit
// distance. Only suggests if distance <= maxDistance.
// Returns ("", -1) if no candidates exist or none are within maxDistance.
func ClosestMatch(target string, candidates []string, maxDistance int) (string, int) {
	return textdist.Within(target, candidates, maxDistance)
}

// FormatAvailableIDs formats a sorted list of IDs for error messages.
// Example output: [layout1, layout2, layout3]
func FormatAvailableIDs(ids []string) string {
	sorted := make([]string, len(ids))
	copy(sorted, ids)
	slices.Sort(sorted)
	return "[" + strings.Join(sorted, ", ") + "]"
}

// LayoutNotFoundError builds a descriptive error message when a layout_id is not found.
// It lists available layouts and suggests the closest match if within distance 3.
func LayoutNotFoundError(layoutID string, availableLayouts []string) string {
	msg := fmt.Sprintf("layout_id %q not found in template", layoutID)

	if len(availableLayouts) > 0 {
		msg += fmt.Sprintf("; available layouts: %s", FormatAvailableIDs(availableLayouts))

		if match, _ := ClosestMatch(layoutID, availableLayouts, 3); match != "" {
			msg += fmt.Sprintf("; did you mean %q?", match)
		}
	}

	return msg
}

// SuggestedCanonicalLayout returns an available canonical alternative when
// one has a sensible meaning for the requested layout, then tries a close
// spelling match. It never suggests opaque slideLayoutN IDs.
func SuggestedCanonicalLayout(name string, available []string) string {
	available = append([]string(nil), available...)
	slices.Sort(available)
	preferred := map[string]string{
		"image-left":  "image-right",
		"image-right": "image-left",
		"agenda":      "content",
	}
	want := preferred[strings.ToLower(strings.TrimSpace(name))]
	for _, candidate := range available {
		if candidate == want {
			return candidate
		}
	}
	match, _ := ClosestMatch(name, available, 3)
	return match
}

// CanonicalLayoutNotFoundError names the template's actually resolvable
// canonical aliases. Raw slideLayoutN IDs are intentionally omitted: authors
// using a canonical name should be given the same vocabulary list_templates
// exposes, not implementation IDs that change between templates.
func CanonicalLayoutNotFoundError(name string, available []string) string {
	msg := fmt.Sprintf("layout_id %q is not available in this template; see list_templates.canonical_layout_availability (or canonical_layout_ids in detailed output)", name)
	if len(available) > 0 {
		msg += fmt.Sprintf("; available canonical_layout_ids: %s", FormatAvailableIDs(available))
		if suggestion := SuggestedCanonicalLayout(name, available); suggestion != "" {
			msg += fmt.Sprintf("; did_you_mean: %q", suggestion)
		}
	}
	return msg
}

// PlaceholderNotFoundError builds a descriptive error message when a placeholder_id is not found.
// It lists available placeholders in the layout and suggests the closest match if within distance 3.
func PlaceholderNotFoundError(placeholderID string, layoutID string, availablePlaceholders []string) string {
	msg := fmt.Sprintf("placeholder_id %q not found in layout %q", placeholderID, layoutID)
	if placeholderID == "subtitle" {
		return msg + "; no exact subtitle slot is available; use a layout with a subtitle or place supporting text in shape_grid (section body slots may hold decorative numbers)"
	}

	if len(availablePlaceholders) > 0 {
		msg += fmt.Sprintf("; available placeholders: %s", FormatAvailableIDs(availablePlaceholders))

		if match, _ := ClosestMatch(placeholderID, availablePlaceholders, 3); match != "" {
			msg += fmt.Sprintf("; did you mean %q?", match)
		}
	}

	return msg
}
