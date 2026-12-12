package semantic

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Native text and charts on the template's own layouts
// (go-slide-creator-x6csu, -xrsxv, -lbbhn).

func chartBody(chartType string, extra map[string]any) map[string]any {
	body := map[string]any{
		"title": "Revenue rose 41 percent in four quarters",
		"chart": map[string]any{"type": chartType, "data": map[string]any{
			"categories": []any{"Q1", "Q2", "Q3"},
			"series":     []any{map[string]any{"name": "Revenue", "values": []any{8.5, 9.4, 12.0}}},
		}},
	}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func bindOne(t *testing.T, meta DeckMeta, kind SlideKind, body map[string]any, a *types.TemplateAnalysis) (int, string) {
	t.Helper()
	meta.Title = "Deck"
	spec := &DeckSpec{Meta: meta, Slides: []SlideSpec{{Kind: kind, Body: body}}}
	input, result, err := Compile(spec, CompileOptions{Strict: StrictnessOff, DefaultTemplate: "midnight-blue"})
	if err != nil {
		t.Fatalf("compile %s: %v", kind, err)
	}
	moved := BindKindLayouts(result, input, KindLayoutCatalogFor(a))
	return moved, input.Slides[0].LayoutID
}

// A chart is an editable chart in a body placeholder only when the deck asks
// for native output; otherwise the drawn pattern stays.
func TestNativeChartBindsOnlyWhenTheDeckAsksForIt(t *testing.T) {
	a := contentFixture()
	body := chartBody("bar_chart", map[string]any{"insight": "The Q2 step-up reflects the EMEA launch."})
	if moved, id := bindOne(t, DeckMeta{}, KindChartInsight, body, a); moved != 0 {
		t.Fatalf("a picture deck bound the chart to %q", id)
	}
	if moved, id := bindOne(t, DeckMeta{ChartOutput: "native"}, KindChartInsight, body, a); moved != 1 || id != "slideLayout3" {
		t.Fatalf("native deck: moved %d, layout %q, want the plain Title + Content page slideLayout3", moved, id)
	}
	// A chart the native writer cannot express stays drawn.
	scatter := chartBody("scatter_chart", map[string]any{"insight": "A claim."})
	if moved, id := bindOne(t, DeckMeta{ChartOutput: "native"}, KindChartInsight, scatter, a); moved != 0 {
		t.Fatalf("scatter chart bound to %q", id)
	}
}

// The lone insight is the takeaway band's sentence already, so a chart layout
// with no text placeholder loses nothing; a list of insights needs its own
// placeholder and takes the two-body layout, or keeps the pattern.
func TestNativeChartInsightsTakeTheTextPlaceholder(t *testing.T) {
	a := contentFixture()
	body := chartBody("line_chart", map[string]any{"insights": []any{"Revenue rose from 8.5M to 12.0M.", "The step-up reflects the EMEA launch."}})
	if moved, id := bindOne(t, DeckMeta{ChartOutput: "native"}, KindChartInsight, body, a); moved != 0 {
		t.Fatalf("insights dropped: bound to %q", id)
	}
	ph := func(id string, t types.PlaceholderType, idx int, x, w int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: t, Index: idx, FontSize: 2000, FontFamily: "Arial", MaxChars: 600,
			Bounds: types.BoundingBox{X: x * emu, Y: 110 * emu, Width: w * emu, Height: 360 * emu}}
	}
	a.Layouts = append(a.Layouts, types.LayoutMetadata{ID: "slideLayout9", Name: "Two Content", Tags: []string{"content", "two-column"}, BackgroundHex: "#FFFFFF",
		Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, FontSize: 3200, Bounds: types.BoundingBox{X: 40 * emu, Y: 30 * emu, Width: 880 * emu, Height: 60 * emu}},
			ph("body", types.PlaceholderBody, 1, 40, 430), ph("body_2", types.PlaceholderBody, 2, 490, 430)}})
	if moved, id := bindOne(t, DeckMeta{ChartOutput: "native"}, KindChartInsight, body, a); moved != 1 || id != "slideLayout9" {
		t.Fatalf("two-body layout: moved %d, layout %q (catalog %+v)", moved, id, ImplicitKindCatalog(a)["chart_insight"])
	}
}

// An executive summary of plain points is a list in the body placeholder: the
// template's own page, not drawn rows (x6csu).
func TestImplicitExecutiveSummaryIsAListInTheBody(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	var points []any
	for i := 1; i <= 8; i++ {
		points = append(points, fmt.Sprintf("Point %d: the pilot cut cycle time in the first wave and the second wave confirmed the effect", i))
	}
	input, result := compileOne(t, KindExecutiveSummary, map[string]any{"title": "The pilot works", "points": points})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	s := input.Slides[0]
	if s.LayoutID != "slideLayout3" || s.Pattern != nil || len(s.Content) != 2 {
		t.Fatalf("slide = layout %q pattern %v content %d", s.LayoutID, s.Pattern, len(s.Content))
	}
	if c := s.Content[1]; c.PlaceholderID != "body" || c.Type != "bullets" || c.BulletsValue == nil || len(*c.BulletsValue) != 8 {
		t.Fatalf("body content = %+v", c)
	}
}

// A template whose body type is above the generator's 16-20pt range keeps it
// where the list fits (xrsxv): the bound item names the size.
func TestImplicitListKeepsTheTemplateBodySizeWhereItFits(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture()) // body 24pt, 880x360pt frame
	input, result := compileOne(t, KindNextSteps, map[string]any{"title": "Five actions", "actions": denseActions(5)})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	c := input.Slides[0].Content[1]
	if c.FontSize == nil || *c.FontSize <= 20 || *c.FontSize > 24 {
		t.Fatalf("font_size = %v, want a size above the 20pt policy top and within the template's 24pt", c.FontSize)
	}
}
