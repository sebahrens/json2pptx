package svggen

import (
	"strings"
	"testing"
)

func forecastLineReq() *RequestEnvelope {
	req := highlightReq([]any{"2022", "2023", "2024", "2025", "2026"}, nil, map[string]any{}, true)
	req.Type = "line_chart"
	req.Data["series"] = []any{
		map[string]any{"name": "Actual", "values": []any{10.0, 12.0, 14.0, nil, nil}},
		map[string]any{"name": "Forecast", "style": "dashed", "values": []any{nil, nil, 14.0, 17.0, 21.0}},
	}
	return req
}

// go-slide-creator-a9jid: a null leaves a gap and a dashed series is dashed.
func TestLineSeriesNullsAndDashes(t *testing.T) {
	out := string(mustRender(t, forecastLineReq()).Content)
	if strings.Contains(out, "NaN") {
		t.Fatal("a null reached the SVG as NaN")
	}
	if n := strings.Count(out, "stroke-linejoin:round;stroke-dasharray"); n != 1 {
		t.Errorf("want exactly the forecast line dashed (markers stay solid), got %d dashed strokes", n)
	}
	solid := forecastLineReq()
	solid.Data["series"].([]any)[1].(map[string]any)["style"] = "solid"
	if n := strings.Count(string(mustRender(t, solid).Content), "stroke-dasharray"); n != 0 {
		t.Errorf("solid series drew %d dashed strokes", n)
	}
	// Values the chart never plots do not stretch the axis: the null is not 0
	// and not a number on the axis.
	req := forecastLineReq()
	req.Data["series"] = []any{map[string]any{"name": "A", "values": []any{nil, 50.0, 60.0, nil, 70.0}}}
	if _, err := Render(req); err != nil {
		t.Fatalf("leading and middle nulls: %v", err)
	}
	// A null outside a line chart is still refused.
	bar := forecastLineReq()
	bar.Type = "bar_chart"
	if _, err := Render(bar); err == nil {
		t.Error("a null value in a bar chart must be refused")
	}
}
