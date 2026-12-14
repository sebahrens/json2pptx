package slides

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/svggen"
)

// A chart_insight whose bar chart has revenue columns and an EBIT-margin
// series saying type "line" keeps the per-series type through compilation and
// the chart renders as columns plus a line on a second (rate) axis
// (go-slide-creator-pe5c2).
func TestCompileChartInsightCarriesSeriesTypeIntoTheComboChart(t *testing.T) {
	body := map[string]any{
		"title": "Revenue reaches EUR 26m as EBIT margin turns positive",
		"chart": map[string]any{"type": "bar", "data": map[string]any{
			"categories": []any{"2027", "2028", "2029", "2030"},
			"series": []any{
				map[string]any{"name": "Revenue", "type": "bar", "values": []any{4.2, 11.8, 19.5, 26.0}},
				map[string]any{"name": "EBIT margin (%)", "type": "line", "values": []any{-54.8, 0.8, 13.8, 18.8}},
			},
		}},
		"insights": []any{"Revenue grows 6x"},
	}
	slide, _, err := CompileChartInsight(Input{Body: body})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	var vals chartInsightsValues
	if err := json.Unmarshal(slide.Pattern.Values, &vals); err != nil {
		t.Fatal(err)
	}
	if vals.Chart == nil {
		t.Fatal("compiled slide has no chart")
	}
	series, _ := vals.Chart.Data["series"].([]any)
	if len(series) != 2 {
		t.Fatalf("series = %v, want 2", series)
	}
	for i, want := range []string{"bar", "line"} {
		got, _ := series[i].(map[string]any)["type"].(string)
		if got != want {
			t.Errorf("series %d type = %q, want %q", i, got, want)
		}
	}

	doc, err := svggen.Render(&svggen.RequestEnvelope{
		Type:   "bar_chart",
		Data:   vals.Chart.Data,
		Output: svggen.OutputSpec{Width: 800, Height: 450},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	svg := string(doc.Content)
	for _, want := range []string{">Revenue<", ">EBIT margin (%)<", "18.8"} {
		if !strings.Contains(svg, want) {
			t.Errorf("combo SVG lacks %q", want)
		}
	}
}
