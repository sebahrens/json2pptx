package main

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/render"
)

func TestRenderDeckSpecChartExhibits(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	mc.validatedRuns = newValidatedRunStore()
	spec := `
meta: {title: Revenue exhibits, template: midnight-blue, chart_output: native}
slides:
  - kind: chart_insight
    title: Revenue rose by 41%
    chart:
      type: bar_chart
      data:
        categories: [Q3, Q4, Q1, Q2]
        series: [{name: Revenue, values: [8.5, 9.4, 10.2, 12]}]
  - kind: chart_insight
    title: Europe led the regions
    chart:
      type: bar_chart
      data:
        orientation: horizontal
        categories: [Europe, Asia, Americas]
        series: [{name: Revenue, values: [12, 8, 11]}]
  - kind: panel_bars
    title: Expansion leads by 27pp
    categories: [Outperformers, Non-outperformers, High income]
    panels:
      - {title: Innovation, unit: "% of sales", values: [56, 51, 48]}
      - {title: Expansion, unit: "% prioritising abroad", values: [74, 60, 47]}
      - {title: Speed, unit: Weeks, values: [13, 11, 19]}
`
	first := renderDeckSpec(t, mc, map[string]any{"spec": spec})
	want := []render.ChartExhibit{
		{SlideIndex: 0, Format: "native_chart", EditData: true},
		{SlideIndex: 1, Format: "picture", EditData: false},
		{SlideIndex: 2, Format: "composed_shapes", EditData: false},
	}
	if !slices.Equal(first.ChartExhibits, want) {
		t.Fatalf("chart_exhibits = %+v, want %+v (warnings: %v)", first.ChartExhibits, want, first.Warnings)
	}
	before := generationRuns.Load()
	cached := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID, "output_filename": "cached-exhibits.pptx"})
	if generationRuns.Load() != before || cached.ContentHash != first.ContentHash || !slices.Equal(cached.ChartExhibits, want) {
		t.Fatalf("cache generations = %d, hash match = %v, chart_exhibits = %+v", generationRuns.Load()-before, cached.ContentHash == first.ContentHash, cached.ChartExhibits)
	}

	// The delivery limitation follows the reviewed bytes, including a cached
	// publication, and leaves successful visual approval intact.
	review := submitVisualReviewOutput{Status: visualReviewCompleteStatus}
	applyDeterministicGate(&review, cached.ContentHash)
	advice := review.DeliveryAdvice
	if review.Status != visualReviewCompleteStatus || review.Publishable == nil || !*review.Publishable ||
		advice == nil || advice.Code != "chart_data_not_editable" || !slices.Equal(advice.SlideIndices, []int{1, 2}) {
		t.Fatalf("review did not preserve approval and disclose chart limitations: %+v, advice %+v", review, advice)
	}
	external := submitVisualReviewOutput{Status: visualReviewCompleteStatus}
	applyDeterministicGate(&external, "unknown artifact")
	if external.DeliveryAdvice != nil {
		t.Fatalf("unrelated file received chart advice: %+v", external.DeliveryAdvice)
	}
}
