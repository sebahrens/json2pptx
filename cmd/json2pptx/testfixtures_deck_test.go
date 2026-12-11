package main

// helloTitleDeck is the smallest deck the gates accept: one midnight-blue
// slide on layoutID whose title placeholder reads "Hello".
func helloTitleDeck(layoutID string) map[string]any {
	return map[string]any{
		"template": "midnight-blue",
		"slides": []any{
			map[string]any{
				"layout_id": layoutID,
				"content": []any{
					map[string]any{
						"placeholder_id": "title",
						"type":           "text",
						"text_value":     "Hello",
					},
				},
			},
		},
	}
}
