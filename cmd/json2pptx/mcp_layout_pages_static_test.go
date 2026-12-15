package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout's own text boxes are listed as slots, in reading order after its
// placeholders, with the words they carry now (go-slide-creator-5va5s).
func TestLayoutPageSlotsListStaticTextBoxes(t *testing.T) {
	lm := &types.LayoutMetadata{
		ID: "slideLayout7", Name: "Hub art",
		StaticText: []types.StaticTextBox{
			{Slot: "big_word", Name: "Big Word", Index: 900, Role: types.StaticRoleTitle, FontSize: 8800, Text: "Thank you.", Bounds: types.BoundingBox{X: 500000, Y: 1000000, Width: 6000000, Height: 2000000}},
			{Slot: "tagline", Name: "Tagline", Index: 901, Role: types.StaticRoleLabel, FontSize: 1400, Text: "Stand for it.", Bounds: types.BoundingBox{X: 500000, Y: 5000000, Width: 2000000, Height: 600000}},
		},
	}
	slots := layoutPageSlots(lm)
	if len(slots.names) != 2 || slots.names[0] != "big_word" || slots.names[1] != "tagline" {
		t.Fatalf("slots = %v, want big_word then tagline", slots.names)
	}
	if got := slots.takes["big_word"]; !strings.Contains(got, "88pt") || !strings.Contains(got, "title") || !strings.Contains(got, "Thank you.") {
		t.Errorf("big_word takes %q, want size, role and the sample words", got)
	}
}
