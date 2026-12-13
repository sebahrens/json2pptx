package semantic

// One documented shape per box type (go-slide-creator-ssfjp).
//
// A layout box takes five kinds of content. The same value is written two ways
// depending on where it goes: as a `layout_page` slot (the value itself) and as
// a content item of a raw slide (the value under a typed `<type>_value` key).
// Both come from the table below, so the layout listing, examine_template's
// content_example and the error messages cannot drift apart.

// BoxShape is how one kind of box content is written.
type BoxShape struct {
	// Content names the kind of content: text, bullets, picture, chart, table.
	Content string `json:"content"`
	// Slot is the value of a layout_page slot (and of a regions slot item).
	Slot any `json:"slot"`
	// ContentItem is the same content as a raw slide's content item, without
	// its placeholder_id.
	ContentItem map[string]any `json:"content_item"`
}

// BoxShapes lists the five shapes, in the order a layout lists its boxes.
func BoxShapes() []BoxShape {
	chart := map[string]any{"type": "bar", "data": map[string]any{
		"categories": []string{"A", "B"},
		"series":     []map[string]any{{"name": "Series", "values": []int{1, 2}}},
	}}
	picture := map[string]any{"path": "image.png", "alt": "Describe the picture"}
	table := map[string]any{"headers": []string{"Column"}, "rows": [][]string{{"Value"}}}
	return []BoxShape{
		{"text", "Replace with text", map[string]any{"type": "text", "text_value": "Replace with text"}},
		{"bullets", []string{"Replace with a point"}, map[string]any{"type": "bullets", "bullets_value": []string{"Replace with a point"}}},
		{"picture", picture, map[string]any{"type": "image", "image_value": picture}},
		{"chart", chart, map[string]any{"type": "chart", "chart_value": chart}},
		{"table", table, map[string]any{"type": "table", "table_value": table}},
	}
}

// BoxShapeFor is the shape of one kind of content ("text", "bullets",
// "picture", "chart", "table"), or false.
func BoxShapeFor(content string) (BoxShape, bool) {
	for _, s := range BoxShapes() {
		if s.Content == content {
			return s, true
		}
	}
	return BoxShape{}, false
}
