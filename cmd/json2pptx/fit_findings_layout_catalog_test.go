package main

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

func catalogTestLayouts() []types.LayoutMetadata {
	title := func(b types.BoundingBox) []types.PlaceholderInfo {
		return []types.PlaceholderInfo{{ID: "title", Type: types.PlaceholderTitle, Bounds: b}}
	}
	return []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Top Title", Placeholders: title(types.BoundingBox{X: 600000, Y: 300000, Width: 11000000, Height: 800000})},
		{ID: "slideLayout2", Name: "Bottom Title", Placeholders: title(types.BoundingBox{X: 600000, Y: 5200000, Width: 11000000, Height: 700000})},
		{ID: "slideLayout3", Name: "Huge Title", Placeholders: title(types.BoundingBox{X: 600000, Y: 200000, Width: 11000000, Height: 5500000})},
		{ID: "slideLayout4", Name: "Old Top Title", Placeholders: title(types.BoundingBox{X: 600000, Y: 300000, Width: 11000000, Height: 800000}),
			Hint: &types.LayoutHint{Deprecated: true, Aliases: []string{"legacy"}}},
		{ID: "slideLayout5", Name: "Title and Vertical Text", VerticalText: true, Placeholders: title(types.BoundingBox{X: 600000, Y: 300000, Width: 11000000, Height: 800000})},
		{ID: "slideLayout6", Name: "Vertical Title and Text", SlideLayoutType: "vertTitleAndTx", Placeholders: title(types.BoundingBox{X: 600000, Y: 300000, Width: 11000000, Height: 800000})},
	}
}

func catalogTestInput(t *testing.T, layoutID string) *PresentationInput {
	t.Helper()
	kpi := json.RawMessage(`{"name":"kpi-3up","values":[{"big":"1","small":"a"},{"big":"2","small":"b"},{"big":"3","small":"c"}]}`)
	return &PresentationInput{Slides: []SlideInput{{SlideType: "content", LayoutID: layoutID, Pattern: mustPatternInput(t, kpi)}}}
}

func catalogCodes(fs []patterns.FitFinding) map[string]bool {
	out := map[string]bool{}
	for _, f := range fs {
		out[f.Code] = true
	}
	return out
}

// TestCollectLayoutCatalogFindings pins go-slide-creator-73zsf (a degenerate
// content zone names the layout, not the content) and dm4g5 (explicitly
// addressing a deprecated layout is an info finding).
func TestCollectLayoutCatalogFindings(t *testing.T) {
	layouts := catalogTestLayouts()
	const w, h = shapegrid.DefaultSlideWidthEMU, shapegrid.DefaultSlideHeightEMU
	cases := []struct {
		layoutID string
		want     string // finding code, "" for none
	}{
		{"slideLayout1", ""},
		{"slideLayout2", ""}, // a bottom title is reserved from below, not degenerate
		{"slideLayout3", patterns.ErrCodeLayoutGeometryUnsuitable},
		{"slideLayout4", patterns.ErrCodeLayoutDeprecated},
		{"legacy", patterns.ErrCodeLayoutDeprecated}, // by declared alias
		{"slideLayout5", patterns.ErrCodeLayoutVerticalText},
		{"Vertical Title and Text", patterns.ErrCodeLayoutVerticalText}, // go-slide-creator-c0d3w
	}
	for _, tc := range cases {
		got := catalogCodes(collectLayoutCatalogFindings(catalogTestInput(t, tc.layoutID), layouts, w, h))
		if tc.want == "" && len(got) != 0 {
			t.Errorf("%s: unexpected findings %v", tc.layoutID, got)
		}
		if tc.want != "" && (!got[tc.want] || len(got) != 1) {
			t.Errorf("%s: findings %v, want only %s", tc.layoutID, got, tc.want)
		}
	}
	// No layout_id: auto selection never picks a deprecated layout, so nothing to report.
	if got := collectLayoutCatalogFindings(catalogTestInput(t, ""), layouts, w, h); len(got) != 0 {
		t.Errorf("no layout_id: unexpected findings %v", got)
	}
}
