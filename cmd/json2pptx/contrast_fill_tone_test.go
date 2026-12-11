package main

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

var tintTestTheme = []types.ThemeColor{
	{Name: "dk1", RGB: "#000000"},
	{Name: "lt1", RGB: "#FFFFFF"},
	{Name: "accent1", RGB: "#2E5090"},
}

// Dark text on a light accent tint is readable; the contrast preflight must
// judge the tint, not the untinted accent (which made it predict a bogus
// auto-replacement to white text).
func TestContrastPreflight_TintedFillNotFlagged(t *testing.T) {
	grid := &ShapeGridInput{Rows: []GridRowInput{{Cells: []*GridCellInput{{
		Shape: &ShapeSpecInput{
			Geometry: "rect",
			Fill:     json.RawMessage(`{"color":"accent1","lumMod":40000,"lumOff":60000}`),
			Text:     json.RawMessage(`{"paragraphs":[{"content":"Recommended option","color":"dk1"}]}`),
		},
	}}}}}
	in := &PresentationInput{Slides: []SlideInput{{ShapeGrid: grid}}}
	if f := collectContrastPreflightFindingsAt(in, nil, &types.ThemeInfo{Colors: tintTestTheme}, 0, 0); len(f) != 0 {
		t.Errorf("dk1 on a light accent tint should not be flagged, got %+v", f)
	}

	grid.Rows[0].Cells[0].Shape.Fill = json.RawMessage(`"accent1"`)
	if f := collectContrastPreflightFindingsAt(in, nil, &types.ThemeInfo{Colors: tintTestTheme}, 0, 0); len(f) == 0 {
		t.Error("dk1 on solid accent1 should still be flagged")
	}
}
