package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func headedFixture() *types.TemplateAnalysis {
	ph := func(id string, idx int, x, y, w, h int64, pt int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: types.PlaceholderBody, Index: idx, FontSize: pt * 100, FontFamily: "Arial", MaxChars: 900,
			Bounds: types.BoundingBox{X: x * emu, Y: y * emu, Width: w * emu, Height: h * emu}}
	}
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, FontSize: 3600, Bounds: types.BoundingBox{X: 32 * emu, Y: 28 * emu, Width: 896 * emu, Height: 85 * emu}}
	return &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{{
		ID: "slideLayout9", Name: "Subtitle and Comparison", Tags: []string{"content", "two-column", "comparison"}, BackgroundHex: "#FFFFFF",
		Placeholders: []types.PlaceholderInfo{title,
			ph("h1", 1, 32, 125, 442, 52, 24), ph("t1", 2, 32, 191, 442, 296, 21),
			ph("h2", 3, 486, 126, 442, 51, 24), ph("t2", 4, 486, 191, 441, 296, 21)},
	}}}
}

// A layout with a heading placeholder over a text placeholder per column is a
// comparison layout: each column's header goes in its heading, the items in the
// text placeholder (fdjlj; cern-potx-21 "Subtitle and Comparison").
func TestComparisonBindsToAHeadedColumnLayout(t *testing.T) {
	items := func(prefix string) []any {
		var out []any
		for _, s := range []string{"first point with enough words to wrap", "second point with enough words to wrap", "third point with enough words to wrap", "fourth point with enough words to wrap"} {
			out = append(out, prefix+" "+s)
		}
		return out
	}
	body := map[string]any{"title": "Build or buy", "columns": []any{
		map[string]any{"header": "Build", "items": items("Build")},
		map[string]any{"header": "Buy", "items": items("Buy")},
	}}
	input, result := compileOne(t, KindComparison, body)
	if BindKindLayouts(result, input, ImplicitKindCatalog(headedFixture())) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	s := input.Slides[0]
	got := map[string]string{}
	for _, c := range s.Content {
		switch {
		case c.TextValue != nil:
			got[c.PlaceholderID] = *c.TextValue
		case c.BulletsValue != nil:
			got[c.PlaceholderID] = "bullets"
		}
	}
	if got["h1"] != "Build" || got["h2"] != "Buy" || got["t1"] != "bullets" || got["t2"] != "bullets" {
		t.Fatalf("content = %v", got)
	}
	// A plain two-body layout still leaves a comparison drawn.
	if len(ImplicitKindCatalog(contentFixture())["comparison"]) != 0 {
		t.Fatalf("comparison bound on layouts with no heading placeholders")
	}
}
