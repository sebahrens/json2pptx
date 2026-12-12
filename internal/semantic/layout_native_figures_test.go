package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A KPI layout whose value placeholders are narrower than a figure at their own
// size still takes the slide: the figures carry one smaller size that keeps each
// on one line, where the render's own fit would wrap "$48M" (fdjlj, iowa-32).
func TestKPIFiguresShareASizeThatKeepsThemOnOneLine(t *testing.T) {
	ph := func(id string, idx int, x, y, w, h int64, pt int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: types.PlaceholderBody, Index: idx, FontSize: pt * 100, FontFamily: "Arial", MaxChars: 200,
			Bounds: types.BoundingBox{X: x * emu, Y: y * emu, Width: w * emu, Height: h * emu}}
	}
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, FontSize: 4000, Bounds: types.BoundingBox{X: 74 * emu, Y: 41 * emu, Width: 810 * emu, Height: 68 * emu}}
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{{
		ID: "slideLayout19", Name: "Three Column Stat Layout", Tags: []string{"columns-3", "big-number"}, BackgroundHex: "#FFFFFF",
		Placeholders: []types.PlaceholderInfo{title,
			ph("v1", 1, 73, 204, 137, 61, 55), ph("l1", 14, 73, 300, 249, 83, 24),
			ph("v2", 21, 360, 204, 137, 61, 55), ph("l2", 22, 360, 300, 249, 83, 24),
			ph("v3", 24, 647, 204, 137, 61, 55), ph("l3", 25, 647, 300, 249, 83, 24)},
	}}}
	body := map[string]any{"title": "ARR reached 48M", "kpis": []any{
		map[string]any{"value": "$48M", "label": "ARR"},
		map[string]any{"value": "118%", "label": "Net revenue retention"},
		map[string]any{"value": "41d", "label": "Sales cycle"},
	}}
	input, result := compileOne(t, KindKPISnapshot, body)
	if BindKindLayouts(result, input, KindLayoutCatalogFor(a)) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	var sizes []float64
	for _, c := range input.Slides[0].Content {
		if c.PlaceholderID == "v1" || c.PlaceholderID == "v2" || c.PlaceholderID == "v3" {
			if c.FontSize == nil {
				t.Fatalf("figure %s carries no size", c.PlaceholderID)
			}
			sizes = append(sizes, *c.FontSize)
		}
	}
	if len(sizes) != 3 || sizes[0] >= 55 || sizes[0] < 33 || sizes[0] != sizes[1] || sizes[1] != sizes[2] {
		t.Fatalf("figure sizes = %v, want one size between 33 and 55pt", sizes)
	}
}
