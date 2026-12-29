package slides

import "testing"

// A chart with one sentence and no insight bullets is a native chart with the
// takeaway beside it, the full-height panel (go-slide-creator-dqtmb).
func TestLoneChartCalloutIsBesideTakeaway(t *testing.T) {
	chart := map[string]any{"type": "bar", "data": map[string]any{
		"categories": []any{"A", "B"},
		"series":     []any{map[string]any{"name": "Gross margin", "values": []any{1.0, 2.0}}},
	}}
	for name, tc := range map[string]struct {
		body    map[string]any
		beside  bool
		pattern bool
	}{
		"insight":          {body: map[string]any{"chart": chart, "insight": "Margin pays for it."}, beside: true},
		"takeaway":         {body: map[string]any{"chart": chart, "takeaway": "Margin pays for it."}, beside: true},
		"insight in band":  {body: map[string]any{"chart": chart, "insight": "Margin pays for it.", "takeaway_placement": "band"}},
		"insight and band": {body: map[string]any{"chart": chart, "insight": "Margin pays for it.", "takeaway": "Fund it."}, pattern: true},
		"bullets":          {body: map[string]any{"chart": chart, "insights": []any{"One", "Two"}}, pattern: true},
	} {
		takeaway := strField(tc.body, "takeaway")
		if takeaway == "" {
			takeaway = strField(tc.body, "insight")
		}
		slide, _, err := CompileChartInsight(Input{Title: "Margin", Takeaway: takeaway, Body: tc.body})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := slide.Pattern != nil; got != tc.pattern {
			t.Errorf("%s: pattern = %v, want %v", name, got, tc.pattern)
		}
		if got := slide.TakeawayPlacement == PlacementBeside; got != tc.beside {
			t.Errorf("%s: beside = %v, want %v", name, got, tc.beside)
		}
		if tc.pattern {
			continue
		}
		if slide.Takeaway != "Margin pays for it." || slide.LayoutID != "content" {
			t.Errorf("%s: takeaway = %q, layout = %q", name, slide.Takeaway, slide.LayoutID)
		}
		d := slide.Content[len(slide.Content)-1].DiagramValue
		if d == nil || d.Title != "Gross margin" {
			t.Errorf("%s: chart = %+v, want the series caption", name, d)
		}
	}
}
