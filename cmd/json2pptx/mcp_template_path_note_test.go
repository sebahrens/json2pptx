package main

import (
	"context"
	"strings"
	"testing"
)

// A template_path beside a template argument is named as ignored
// (go-slide-creator-yg9p9), not dropped without a word.
func TestValidateDeckSpecNamesIgnoredTemplatePath(t *testing.T) {
	spec := map[string]any{
		"meta":   map[string]any{"title": "Deck"},
		"slides": []any{map[string]any{"kind": "title", "title": "Pilot review", "subtitle": "Steering committee"}},
	}
	res, err := testValidateDeckSpec(context.Background(), makeRequest(map[string]any{"spec": spec, "template": "midnight-blue", "template_path": "/etc/nope.pptx"}))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Warnings []string `json:"warnings"`
	}
	structuredInto(t, res.StructuredContent, &out)
	for _, w := range out.Warnings {
		if strings.Contains(w, "template_path") && strings.Contains(w, "ignored") {
			return
		}
	}
	t.Errorf("no warning names the ignored template_path: %v", out.Warnings)
}
