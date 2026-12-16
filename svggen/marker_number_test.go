package svggen

import (
	"strings"
	"testing"
)

// go-slide-creator-a9jid: a marker with a number is a numbered badge.
func TestNumberedMarkerBadge(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		extra := map[string]any{"sort": "none", "annotations": []any{
			map[string]any{"kind": "marker", "x": "2024", "y": 14.0, "number": 2.0},
		}}
		if horizontal {
			extra["orientation"] = "horizontal"
		}
		req := highlightReq([]any{"2023", "2024", "2025"}, []any{10.0, 14.0, 24.0}, extra, true)
		out := string(mustRender(t, req).Content)
		if !strings.Contains(out, ">2<") {
			t.Errorf("horizontal=%v: badge number missing", horizontal)
		}
	}
}
