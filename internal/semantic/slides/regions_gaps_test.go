package slides

import (
	"encoding/json"
	"fmt"
	"testing"
)

// go-slide-creator-6u6ht: a text region's box under its heading keeps only a
// thin vertical inset. The default inset (a fifth of an inch above and below)
// opened a band of air between a heading and the bullets it names.
func TestRegionTextUnderAHeadingKeepsAThinInset(t *testing.T) {
	text := map[string]any{"kind": RegionText, "heading": "Why now", "bullets": []any{"Costs fell", "Demand rose"}}
	slide, _, err := CompileRegions(Input{Body: policyBody(ArrangeRows, text, text)})
	if err != nil {
		t.Fatal(err)
	}
	wrapper := slide.ShapeGrid.Rows[0].Cells[0].Grid
	if wrapper == nil || len(wrapper.Rows) != 2 {
		t.Fatalf("a headed text region is a heading row over a text row, got %+v", wrapper)
	}
	body := wrapper.Rows[1].Cells[0]
	var tx struct {
		InsetTop    *float64 `json:"inset_top"`
		InsetBottom *float64 `json:"inset_bottom"`
	}
	if err := json.Unmarshal(body.Shape.Text, &tx); err != nil {
		t.Fatal(err)
	}
	if tx.InsetTop == nil || *tx.InsetTop > 4 || tx.InsetBottom == nil || *tx.InsetBottom > 4 {
		t.Errorf("the text box under a heading carries insets %v / %v, want a thin one", tx.InsetTop, tx.InsetBottom)
	}
}

func barRegion(categories int, orientation string) map[string]any {
	cats := make([]any, categories)
	vals := make([]any, categories)
	for i := range cats {
		cats[i] = fmt.Sprintf("Unit %d", i+1)
		vals[i] = float64(10 + i)
	}
	data := map[string]any{"categories": cats, "series": []any{map[string]any{"name": "FTE", "values": vals}}}
	if orientation != "" {
		data["orientation"] = orientation
	}
	return map[string]any{"kind": RegionChart, "chart": map[string]any{"type": "bar", "data": data}}
}

// Thirteen horizontal bars in the share a three-bar chart reads in were drawn
// about 8px each. The chart asks for the height its categories need, so the
// split gives it that before a text region keeps its own share; a vertical
// chart (categories across the width) and a short list keep their minimums.
func TestRegionHorizontalBarChartAsksForItsCategories(t *testing.T) {
	many, few := regionChartMinPct(barRegion(13, "horizontal")), regionChartMinPct(barRegion(4, "horizontal"))
	if many < 80 || many <= few {
		t.Errorf("13 horizontal bars ask %.0f%% (4 ask %.0f%%), want the chart to claim most of the stack", many, few)
	}
	if vertical := regionChartMinPct(barRegion(13, "")); vertical >= many {
		t.Errorf("13 vertical bars ask %.0f%%, want less than the horizontal chart's %.0f%%", vertical, many)
	}

	text := map[string]any{"kind": RegionText, "bullets": []any{"One", "Two", "Three"}}
	_, stack, err := RegionGroupShares(policyBody(ArrangeMainLeft, text, barRegion(13, "horizontal"), text))
	if err != nil {
		t.Fatal(err)
	}
	if stack[0] <= stack[1] {
		t.Errorf("the stack gives the 13-bar chart %.0f%% against a text region's %.0f%%", stack[0], stack[1])
	}
}
