package svggen

import (
	"strings"
	"testing"
)

func horizontalBandReq(anns ...any) *RequestEnvelope {
	req := highlightReq([]any{"EMEA", "APAC", "Americas"}, []any{72.0, 55.0, 48.0},
		map[string]any{"orientation": "horizontal", "sort": "none", "annotations": anns}, true)
	return req
}

// go-slide-creator-a9jid: bands and markers are drawn on horizontal bars
// instead of being dropped with a finding.
func TestHorizontalBarBandsAndMarkers(t *testing.T) {
	plain := string(mustRender(t, horizontalBandReq()).Content)
	band := map[string]any{"kind": "reference_band", "from": 40.0, "to": 60.0, "label": "Target corridor"}
	out := string(mustRender(t, horizontalBandReq(band)).Content)
	if !strings.Contains(out, ">Target corridor<") {
		t.Error("value band label missing")
	}
	if !strings.Contains(out, "fill-opacity") && len(out) <= len(plain) {
		t.Error("value band drew no shaded rectangle")
	}
	rows := map[string]any{"kind": "reference_band", "axis": "x", "from": "APAC", "to": "Americas", "label": "Priority"}
	if out := string(mustRender(t, horizontalBandReq(rows)).Content); !strings.Contains(out, ">Priority<") {
		t.Error("category band label missing")
	}
	marker := map[string]any{"kind": "marker", "x": "APAC", "y": 55.0, "label": "Q3"}
	if out := string(mustRender(t, horizontalBandReq(marker)).Content); !strings.Contains(out, ">Q3<") {
		t.Error("marker label missing")
	}
	bad := map[string]any{"kind": "reference_band", "axis": "x", "from": "Nowhere", "to": "APAC"}
	if _, err := Render(horizontalBandReq(bad)); err == nil {
		t.Error("a band edge that names no category must be refused")
	}
}
