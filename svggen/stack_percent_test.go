package svggen

import (
	"strings"
	"testing"
)

func percentStackReq(extra map[string]any) *RequestEnvelope {
	req := highlightReq([]any{"2024", "2025"}, nil, extra, true)
	req.Type = "stacked_bar_chart"
	if _, set := extra["series"]; !set {
		req.Data["series"] = []any{
			map[string]any{"name": "A", "values": []any{30.0, 10.0}},
			map[string]any{"name": "B", "values": []any{70.0, 30.0}},
		}
	}
	return req
}

// go-slide-creator-a9jid: normalize "percent" draws a 100% stack.
func TestStackedBarPercent(t *testing.T) {
	out := string(mustRender(t, percentStackReq(map[string]any{"normalize": "percent"})).Content)
	for _, want := range []string{"30%", "70%", "25%", "75%"} {
		if !strings.Contains(out, ">"+want+"<") {
			t.Errorf("100%% stack: label %q missing", want)
		}
	}
	if _, err := Render(percentStackReq(map[string]any{"normalize": "percent", "series": []any{
		map[string]any{"name": "A", "values": []any{-1.0, 1.0}},
	}})); err == nil {
		t.Error("a negative value in a 100% stack must be refused")
	}
	if _, err := Render(percentStackReq(map[string]any{"normalize": "share"})); err == nil {
		t.Error("an unknown normalize mode must be refused")
	}
}
