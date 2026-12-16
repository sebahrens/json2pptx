package slides

import (
	"encoding/json"
	"testing"
)

func threeColumnComparison(highlight string) map[string]any {
	col := func(h string) any {
		return map[string]any{"header": h, "items": []any{"One", "Two"}}
	}
	body := map[string]any{"title": "Three options", "columns": []any{col("Build"), col("Buy"), col("Partner")}}
	if highlight != "" {
		body["highlight_column"] = highlight
	}
	return body
}

func TestComparisonPanelHighlightResolves(t *testing.T) {
	for _, tc := range []struct {
		ref  string
		idx  int
		ok   bool
		note string
	}{{"", -1, true, "unset"}, {"Buy", 1, true, "header"}, {"partner", 2, true, "case-insensitive header"}, {"left", 0, true, "left"}, {"right", 2, true, "right"}, {"Rent", -1, false, "unknown"}} {
		idx, ok := ComparisonPanelHighlight(threeColumnComparison(tc.ref))
		if idx != tc.idx || ok != tc.ok {
			t.Errorf("%s (%q): got %d %v, want %d %v", tc.note, tc.ref, idx, ok, tc.idx, tc.ok)
		}
	}
}

func TestThreeColumnComparisonHighlightsThePanel(t *testing.T) {
	panels, ok := comparisonPanels(threeColumnComparison("Buy"))
	if !ok || len(panels) != 3 {
		t.Fatalf("panels = %v %v", panels, ok)
	}
	for i, p := range panels {
		if p.Highlight != (i == 1) {
			t.Errorf("panel %d highlight = %v", i, p.Highlight)
		}
	}
	encoded, _ := json.Marshal(panels)
	if string(encoded) == "" || !json.Valid(encoded) {
		t.Fatal("panels do not encode")
	}
	if panels, _ := comparisonPanels(threeColumnComparison("")); panels[1].Highlight {
		t.Error("an unset highlight_column highlighted a panel")
	}
}
