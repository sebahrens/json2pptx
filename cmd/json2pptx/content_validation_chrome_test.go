package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-seerq: the available list of a placeholder_id error names
// the slots a slide fills, not footer, slide-number or date chrome.
func TestAvailablePlaceholderIDsSkipsChrome(t *testing.T) {
	phs := []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle, Index: 0},
		{ID: "body", Type: types.PlaceholderBody, Index: 1},
		{ID: "Footer Placeholder 4", Type: types.PlaceholderOther, Index: 11},
		{ID: "Slide Number Placeholder 13", Type: types.PlaceholderOther, Index: 12},
	}
	if got := strings.Join(availablePlaceholderIDs(phs, "section_number"), ","); got != "title,body" {
		t.Errorf("available = %q, want title,body", got)
	}
	if got := strings.Join(availablePlaceholderIDs(phs, "idx:9"), ","); got != "idx:0,idx:1" {
		t.Errorf("idx available = %q, want idx:0,idx:1", got)
	}
}
