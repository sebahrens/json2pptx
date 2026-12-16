package svggen

import (
	"strings"
	"testing"
)

func segmentedWaterfallReq(extra map[string]any) *RequestEnvelope {
	req := &RequestEnvelope{
		Type: "waterfall_chart",
		Data: map[string]any{"points": []any{
			map[string]any{"label": "FY24", "value": 100.0, "type": "total",
				"segments": []any{map[string]any{"name": "Core", "value": 70.0}, map[string]any{"name": "New", "value": 30.0}}},
			map[string]any{"label": "Growth", "value": 30.0},
			map[string]any{"label": "Churn", "value": -10.0},
			map[string]any{"label": "FY25", "value": 120.0, "type": "total",
				"segments": []any{map[string]any{"name": "Core", "value": 80.0}, map[string]any{"name": "New", "value": 40.0}}},
		}},
		Output: OutputSpec{Width: 900, Height: 520},
	}
	for k, v := range extra {
		req.Data[k] = v
	}
	return req
}

// go-slide-creator-a9jid: a segmented bar names its parts and a waterfall
// takes reference lines, brackets and markers.
func TestWaterfallSegmentsAndAnnotations(t *testing.T) {
	out := string(mustRender(t, segmentedWaterfallReq(nil)).Content)
	if strings.Count(out, ">Core<") != 2 || strings.Count(out, ">New<") != 2 {
		t.Errorf("segment names not written in both totals: Core=%d New=%d", strings.Count(out, ">Core<"), strings.Count(out, ">New<"))
	}
	anns := []any{
		map[string]any{"kind": "reference_line", "value": 110.0, "label": "Plan"},
		map[string]any{"kind": "bracket", "from": "FY24", "to": "FY25", "label": "+20%"},
		map[string]any{"kind": "marker", "x": "Churn", "y": 130.0, "number": 1.0},
	}
	out = string(mustRender(t, segmentedWaterfallReq(map[string]any{"annotations": anns})).Content)
	for _, want := range []string{">Plan<", ">+20%<", ">1<"} {
		if !strings.Contains(out, want) {
			t.Errorf("annotation text %q missing", want)
		}
	}
	// Parts that do not add up to the bar are refused.
	bad := segmentedWaterfallReq(nil)
	bad.Data["points"].([]any)[0].(map[string]any)["segments"] = []any{map[string]any{"name": "Core", "value": 10.0}}
	if _, err := Render(bad); err == nil {
		t.Error("segments that do not sum to the bar must be refused")
	}
}
