package main

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-xuqbu: overlay and fill-tone colour references resolve
// through the master clrMap.
func TestOverlayColourRefsHonourMasterColorMap(t *testing.T) {
	colors := []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}}
	dark := map[string]string{"bg1": "dk1", "tx1": "lt1"}
	if got := resolveColorRefToHexMapped("tx1", colors, dark); got != "#FFFFFF" {
		t.Errorf("dark tx1 = %q want #FFFFFF", got)
	}
	if got := resolveColorRefToHexMapped("tx1", colors, nil); got != "#000000" {
		t.Errorf("identity tx1 = %q want #000000", got)
	}
	if c, ok := themeHexMapped("bg1", colors, dark); !ok || c.Hex() != "#000000" {
		t.Errorf("dark bg1 = %v,%v want #000000", c.Hex(), ok)
	}
}

// go-slide-creator-xuqbu: the remaining cmd resolvers (contrast-swap repair
// attribution, icon fills) honour the master clrMap too; a nil map keeps the
// identity resolution every shipped template uses.
func TestRemainingResolversHonourMasterColorMap(t *testing.T) {
	colors := []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}}
	dark := map[string]string{"bg1": "dk1", "tx1": "lt1"}

	if got := resolveIconFillHex("tx1", colors, dark); got != "#FFFFFF" {
		t.Errorf("dark icon fill tx1 = %q want #FFFFFF", got)
	}
	if got := resolveIconFillHex("tx1", colors, nil); got != "#000000" {
		t.Errorf("identity icon fill tx1 = %q want #000000", got)
	}

	input := &PresentationInput{Slides: []SlideInput{{ShapeGrid: &ShapeGridInput{Rows: []GridRowInput{{Cells: []*GridCellInput{
		{Shape: &ShapeSpecInput{Geometry: "rect", Text: json.RawMessage(`{"content":"x","color":"tx1"}`)}},
	}}}}}}}
	swap := generator.ContrastSwap{OriginalColor: "#FFFFFF", SlideIndex: 0, Source: "shape_grid",
		Authored: &generator.RawShapeSource{Path: "/p", Text: input.Slides[0].ShapeGrid.Rows[0].Cells[0].Shape.Text}}
	if _, from, ok := authoredContrastSwapCell(swap, input, colors, dark); !ok || from != "tx1" {
		t.Errorf("dark map: tx1 should be attributed as the white text, got %q,%v", from, ok)
	}
	if _, _, ok := authoredContrastSwapCell(swap, input, colors, nil); ok {
		t.Errorf("identity map: tx1 is black, must not match a white swap")
	}
}
