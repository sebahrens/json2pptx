package main

import (
	"testing"
	"time"

	"github.com/sebahrens/json2pptx/internal/generator"
)

const exhibitCacheDeck = `
meta: {title: Exhibit cache, template: midnight-blue}
slides:
  - kind: chart_insight
    title: Revenue rose 41% in four quarters on enterprise demand
    insight: Enterprise carried the quarter
    chart:
      type: bar_chart
      title: Quarterly revenue ($M)
      data:
        categories: [Q3, Q4, Q1, Q2]
        series:
          - name: Revenue
            values: [8.5, 9.4, 10.2, 12.0]
  - kind: chart_insight
    title: Churn fell for three quarters in a row at every tier
    insight: Support response time drove it
    chart:
      type: line_chart
      title: Churn (%)
      data:
        categories: [Q3, Q4, Q1, Q2]
        series:
          - name: Churn
            values: [3.1, 2.8, 2.5, 2.2]
`

// A revision that only adds speaker notes asks svggen for the same exhibits it
// rendered a moment ago: they come from the cache, not a second render
// (go-slide-creator-ubbkl).
func TestNotesOnlyPatchDoesNotRerenderExhibits(t *testing.T) {
	generator.EnableExhibitCache(true)
	t.Cleanup(func() { generator.EnableExhibitCache(false) })
	mc := newTestMC(t, withDeckHandles())

	start := time.Now()
	first := renderDeckSpecCall(t, mc, map[string]any{"spec": exhibitCacheDeck, "output_filename": "first.pptx"})
	firstWall := time.Since(start)
	if !first.Success || first.DeckID == "" {
		t.Fatalf("first render: success=%v deck_id=%q error=%q", first.Success, first.DeckID, first.Error)
	}
	calls0, hits0 := generator.ExhibitCacheStats()
	if calls0 < 2 {
		t.Fatalf("expected the deck's two exhibits to be rendered, saw %d calls", calls0)
	}

	start = time.Now()
	second := renderDeckSpecCall(t, mc, map[string]any{
		"deck_id": first.DeckID, "output_filename": "second.pptx",
		"patch": []any{map[string]any{"op": "add", "path": "/slides/0/notes", "value": "Pause here and let the number land."}},
	})
	secondWall := time.Since(start)
	if !second.Success {
		t.Fatalf("notes patch failed: %s %+v", second.Error, second.Diagnostics)
	}
	calls1, hits1 := generator.ExhibitCacheStats()
	t.Logf("first render %s (%d exhibit renders); notes-only patch %s (%d cache hits of %d)", firstWall, calls0-hits0, secondWall, hits1-hits0, calls1-calls0)
	if calls1 == calls0 {
		t.Fatal("the patch made no exhibit requests: the test does not exercise the cache")
	}
	if hits1-hits0 != calls1-calls0 {
		t.Errorf("a notes-only patch rendered %d exhibits again, want 0", (calls1-calls0)-(hits1-hits0))
	}
}
