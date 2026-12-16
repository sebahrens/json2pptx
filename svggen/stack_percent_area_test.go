package svggen

import (
	"strings"
	"testing"
)

// go-slide-creator-a9jid: a stacked area normalises like a stacked bar.
func TestStackedAreaPercent(t *testing.T) {
	req := percentStackReq(map[string]any{"normalize": "percent"})
	req.Type = "stacked_area_chart"
	req.Data["categories"] = []any{"2024", "2025", "2026"}
	req.Data["series"] = []any{
		map[string]any{"name": "A", "values": []any{30.0, 10.0, 20.0}},
		map[string]any{"name": "B", "values": []any{70.0, 30.0, 20.0}},
	}
	req.Style.ShowValues = true
	out := string(mustRender(t, req).Content)
	if !strings.Contains(out, "50%") {
		t.Error("100% stacked area: share labels missing")
	}
	if strings.Contains(out, ">70<") {
		t.Error("absolute value 70 survived normalisation")
	}
	req.Data["normalize"] = "share"
	if _, err := Render(req); err == nil {
		t.Error("an unknown normalize mode must be refused")
	}
}
