package main

import "testing"

func TestAliasReviewSlideIndex(t *testing.T) {
	got := aliasReviewSlideIndex([]any{
		map[string]any{"slide_index": 2, "verdict": "approved"},
		map[string]any{"slide_index": 5, "index": 1},
	}).([]any)
	first := got[0].(map[string]any)
	if first["index"] != 2 || first["slide_index"] != nil {
		t.Errorf("slide_index not renamed: %v", first)
	}
	if second := got[1].(map[string]any); second["index"] != 1 {
		t.Errorf("explicit index must win: %v", second)
	}
}
