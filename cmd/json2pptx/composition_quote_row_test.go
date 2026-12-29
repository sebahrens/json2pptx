package main

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// One row of quotes keeps its title where the deck's content titles sit: it
// does not move to a taller body, and it leaves a short-title blank canvas for
// the content page (go-slide-creator-kfmgb).
func TestQuoteRowKeepsTheContentTitlePosition(t *testing.T) {
	page := func(id, tag string, titleY, bodyY int64) types.LayoutMetadata {
		return types.LayoutMetadata{ID: id, Name: id, Tags: []string{tag}, Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 600000, Y: titleY, Width: 9000000, Height: 600000}},
			{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 600000, Y: bodyY, Width: 10900000, Height: 6100000 - bodyY}},
		}}
	}
	layouts := []types.LayoutMetadata{page("content", "content", 1200000, 2000000), page("short", "blank-title", 300000, 1100000)}
	quotes := func(n int) SlideInput {
		items := make([]map[string]string, n)
		for i := range items {
			items[i] = map[string]string{"text": "Time returned.", "name": "A. Lee"}
		}
		raw, err := json.Marshal(map[string]any{"quotes": items})
		if err != nil {
			t.Fatal(err)
		}
		return SlideInput{Pattern: &PatternInput{Name: "quote-cluster", Values: raw}}
	}

	if got := quoteRowHost(quotes(2), "short", layouts); got != "content" {
		t.Errorf("paired quotes on blank-title host = %q, want the content page", got)
	}
	if got := roomierCompositionHost(quotes(2), "content", layouts); got != "content" {
		t.Errorf("paired quotes moved to %q for a taller body", got)
	}
	if got := quoteRowHost(quotes(6), "short", layouts); got != "short" {
		t.Errorf("six quotes host = %q, want the roomy canvas", got)
	}
	if got := roomierCompositionHost(quotes(6), "content", layouts); got != "short" {
		t.Errorf("six quotes host = %q, want the roomy canvas", got)
	}
}
