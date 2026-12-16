package slides

import (
	"encoding/json"
	"testing"
)

// go-slide-creator-tx871: the label above the insight bullets is the author's
// when they name it, not always "Key Insights".
func TestCompileChartInsightTakesInsightsTitle(t *testing.T) {
	chart := map[string]any{
		"type": "pie",
		"data": map[string]any{"categories": []any{"R&D", "S&M"}, "values": []any{69.0, 31.0}},
	}
	in := Input{Body: map[string]any{
		"title": "Spend", "chart": chart, "insights": []any{"One", "Two"}, "insights_title": "Reading the split",
	}}
	slide, _, err := CompileChartInsight(in)
	if err != nil {
		t.Fatal(err)
	}
	var vals struct {
		InsightsTitle string `json:"insights_title"`
	}
	if err := json.Unmarshal(slide.Pattern.Values, &vals); err != nil {
		t.Fatal(err)
	}
	if vals.InsightsTitle != "Reading the split" {
		t.Errorf("insights_title = %q", vals.InsightsTitle)
	}
}
