package semantic

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Chart, table, column and stat layouts the template names in layout_hints
// bind the DeckSpec kinds whose content they hold (go-slide-creator-fdjlj).

func TestHintKindsForOnboardedFamilies(t *testing.T) {
	for hint, want := range map[string][]string{
		"chart":      {"chart_insight"},
		"Table":      {"table"},
		"image-text": {"image_case"},
		"columns":    {"comparison", "executive_summary", "prose_2col"},
		"stat":       {"stat"},
		"gallery":    nil,
	} {
		if got := slides.HintKinds(hint); !slices.Equal(got, want) {
			t.Errorf("HintKinds(%q) = %v, want %v", hint, got, want)
		}
	}
}

func TestCatalogBindsOnboardedChartTableColumnsAndStat(t *testing.T) {
	md := &types.TemplateMetadata{LayoutHints: map[string]types.LayoutHint{
		"slideLayout5": {Kind: "chart", Slots: map[string]types.LayoutSlotHint{"title": {}, "chart": {}, "body": {}}},
		"slideLayout6": {Kind: "columns", Slots: map[string]types.LayoutSlotHint{"title": {}, "body": {}, "body_2": {}}},
		"slideLayout7": {Kind: "columns", Selection: types.LayoutSelectionExplicitOnly, Slots: map[string]types.LayoutSlotHint{"title": {}, "body": {}, "body_2": {}}},
		"slideLayout8": {Kind: "stat", Slots: map[string]types.LayoutSlotHint{"title": {}, "stat_1.value": {}, "stat_1.caption": {}}},
	}}
	cat := KindLayoutCatalog(md)
	if len(cat["chart_insight"]) != 1 || len(cat["comparison"]) != 2 || len(cat["executive_summary"]) != 2 || len(cat["stat"]) != 1 {
		t.Fatalf("catalog = %+v", cat)
	}
	// The base layout comes before the explicit-only variant.
	if cat["comparison"][0].LayoutID != "slideLayout6" {
		t.Errorf("comparison layouts = %+v", cat["comparison"])
	}

	input, result := compileOne(t, KindStat, map[string]any{"title": "Win rate", "value": "42", "unit": "%", "label": "Win rate up"})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("stat on stat_1.value / stat_1.caption: %+v", routeFinding(result))
	}
	got := map[string]string{}
	for _, c := range input.Slides[0].Content {
		if c.TextValue != nil {
			got[c.PlaceholderID] = *c.TextValue
		}
	}
	if got["stat_1.value"] != "42 %" || got["stat_1.caption"] != "Win rate up" {
		t.Errorf("stat slots = %v: the slide must name the placeholders the layout declares", got)
	}
}

func TestComparisonColumnsNeedTheirOwnPlaceholders(t *testing.T) {
	cat := slides.KindLayouts{"comparison": {
		{LayoutID: "two-cols", Slots: map[string]int{"title": 0, "body": 0, "body_2": 0}},
		{LayoutID: "three-cols", Slots: map[string]int{"title": 0, "body": 0, "body_2": 0, "body_3": 0}},
	}}
	cols := func(n int) []any {
		var out []any
		for i := 0; i < n; i++ {
			out = append(out, map[string]any{"header": "H" + string(rune('A'+i)), "items": []any{"one", "two"}})
		}
		return out
	}
	input, result := compileOne(t, KindComparison, map[string]any{"title": "Options", "columns": cols(3)})
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].LayoutID != "three-cols" {
		t.Fatalf("3 columns: layout %q %+v", input.Slides[0].LayoutID, routeFinding(result))
	}
	body := input.Slides[0].Content
	if len(body) != 4 || body[3].PlaceholderID != "body_3" || body[3].BodyAndBulletsValue == nil || body[3].BodyAndBulletsValue.Body != "HC" {
		t.Errorf("content = %+v", body)
	}

	// Two columns take the two-column layout, not the three-column one.
	input, result = compileOne(t, KindComparison, map[string]any{"title": "Options", "columns": cols(2)})
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].LayoutID != "two-cols" {
		t.Fatalf("2 columns: layout %q", input.Slides[0].LayoutID)
	}

	// A highlighted column is drawn by the pattern: no placeholder holds it,
	// and the finding says which field to drop.
	input, result = compileOne(t, KindComparison, map[string]any{"title": "Options", "columns": cols(2), "highlight_column": "left"})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Fatal("a highlighted column bound to a plain column layout")
	}
	if d := routeFinding(result); d == nil || d.Severity != diagnostics.SeverityWarning || !slices.Contains(d.Details["drop_fields"].([]string), "highlight_column") {
		t.Errorf("route finding = %+v", d)
	}
}

func TestExecutiveSummaryPointsFillColumnsAndBottomLineIsTheBand(t *testing.T) {
	cat := slides.KindLayouts{"executive_summary": {
		{LayoutID: "three-cols", Slots: map[string]int{"title": 0, "body": 0, "body_2": 0, "body_3": 0}},
	}}
	input, result := compileOne(t, KindExecutiveSummary, map[string]any{
		"title": "Approve the programme", "bottom_line": "Approve EUR 38m today.",
		"points": []any{
			map[string]any{"lead": "Cost is rising", "support": "26% in three years."},
			map[string]any{"lead": "Service is slipping", "support": "On-time at 91%."},
			map[string]any{"lead": "Two sites matter", "support": "Lyon and Milton Keynes."},
		},
	})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("executive summary did not bind: %+v", routeFinding(result))
	}
	s := input.Slides[0]
	if s.Pattern != nil || s.Takeaway != "Approve EUR 38m today." || len(s.Content) != 4 {
		t.Fatalf("slide = pattern %v takeaway %q content %d", s.Pattern, s.Takeaway, len(s.Content))
	}
	if b := s.Content[1].BodyAndBulletsValue; s.Content[1].PlaceholderID != "body" || b == nil || b.Body != "Cost is rising" || b.Bullets[0] != "26% in three years." {
		t.Errorf("first point = %+v", s.Content[1])
	}
}

func TestChartAndTableBindOnlyWithSlotsForTheirParts(t *testing.T) {
	cat := slides.KindLayouts{
		"chart_insight": {{LayoutID: "chart-only", Slots: map[string]int{"title": 0, "chart": 0}}},
		"table":         {{LayoutID: "table-layout", Slots: map[string]int{"title": 0, "table": 0}}},
	}
	chart := map[string]any{"type": "bar", "data": map[string]any{"categories": []any{"A", "B"}, "series": []any{map[string]any{"name": "S", "values": []any{1, 2}}}}}
	// Insights have no slot on the chart-only layout: it is one field short.
	input, result := compileOne(t, KindChartInsight, map[string]any{"title": "Cost", "chart": chart, "insights": []any{"Up 26%."}, "takeaway": "Costs rise."})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Fatal("insights were dropped to fit a chart-only layout")
	}
	if d := routeFinding(result); d == nil || d.Severity != diagnostics.SeverityWarning || d.Details["layout_id"] != "chart-only" {
		t.Errorf("route finding = %+v", d)
	}
	input, result = compileOne(t, KindChartInsight, map[string]any{"title": "Cost", "chart": chart, "takeaway": "Costs rise."})
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].LayoutID != "chart-only" || input.Slides[0].Content[1].DiagramValue == nil || input.Slides[0].Takeaway != "Costs rise." {
		t.Fatalf("chart alone: %+v", input.Slides[0])
	}

	input, result = compileOne(t, KindTable, map[string]any{"title": "Sites", "headers": []any{"DC", "Cost"}, "rows": []any{[]any{"Lyon", "1.08"}}})
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].Content[1].TableValue == nil || input.Slides[0].ShapeGrid != nil {
		t.Fatalf("table: %+v", input.Slides[0])
	}
}

// A `layout` the slide names that the template binds to the kind is used even
// when it is not the first fit; one that does not fit says why.
func TestNamedLayoutIsHonouredOrExplained(t *testing.T) {
	cat := slides.KindLayouts{"table": {
		{LayoutID: "table-layout", Names: []string{"slideLayout9", "Table"}, Slots: map[string]int{"title": 0, "table": 0}},
		{LayoutID: "table-text", Names: []string{"slideLayout10", "Table + Text"}, Slots: map[string]int{"title": 0, "table": 0, "body": 0}},
	}}
	body := func(layout string) map[string]any {
		return map[string]any{"layout": layout, "title": "Sites", "headers": []any{"DC", "Cost"}, "rows": []any{[]any{"Lyon", "1.08"}}}
	}
	input, result := compileOne(t, KindTable, body("table + text"))
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].LayoutID != "table-text" {
		t.Fatalf("named layout: %q", input.Slides[0].LayoutID)
	}

	cat["table"][1].Slots = map[string]int{"title": 0, "body": 0}
	input, result = compileOne(t, KindTable, body("Table + Text"))
	if BindKindLayouts(result, input, cat) != 0 {
		t.Fatal("a named layout without a table slot took the table")
	}
	if d := routeFinding(result); d == nil || d.Severity != diagnostics.SeverityWarning || d.Details["route"] != "pattern" {
		t.Errorf("route finding = %+v", d)
	}
}
