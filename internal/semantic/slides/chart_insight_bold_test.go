package slides

import (
	"slices"
	"testing"
)

// go-slide-creator-zsmnw: a {title, description} insight keeps its lead bold.
func TestChartInsightsBoldTheLead(t *testing.T) {
	body := map[string]any{"insights": []any{
		map[string]any{"title": "Scope 2 did the work", "description": "It fell 62.0 to 22.4 kt."},
		"A plain sentence.",
		map[string]any{"title": "Only a lead"},
	}}
	got, field := chartInsights(body)
	want := []string{"**Scope 2 did the work** — It fell 62.0 to 22.4 kt.", "A plain sentence.", "Only a lead"}
	if field != "insights" || !slices.Equal(got, want) {
		t.Errorf("chartInsights = %q (%s), want %q", got, field, want)
	}
}
