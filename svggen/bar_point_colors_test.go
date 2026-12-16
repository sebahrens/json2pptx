package svggen

import (
	"strings"
	"testing"
)

func pointStyleReq(horizontal bool) *RequestEnvelope {
	req := highlightReq([]any{"A", "B", "C"}, nil,
		map[string]any{"sort": "none"}, false)
	req.Data["series"] = []any{map[string]any{
		"name": "Share", "values": []any{13.0, 27.0, 41.0},
		"point_colors": []any{"#c00000", nil, "accent2"},
		"label_points": []any{"C"},
	}}
	if horizontal {
		req.Data["orientation"] = "horizontal"
	}
	return req
}

// go-slide-creator-a9jid: a bar takes its own colour and a chosen bar keeps
// its value label while labels are off.
func TestBarPointColorsAndForcedLabels(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		out := string(mustRender(t, pointStyleReq(horizontal)).Content)
		if !strings.Contains(out, "#c00000") {
			t.Errorf("horizontal=%v: authored bar colour missing", horizontal)
		}
		if !strings.Contains(out, "#2d6a9f") {
			t.Errorf("horizontal=%v: scheme-named bar colour (accent2) missing", horizontal)
		}
		if !strings.Contains(out, ">41<") {
			t.Errorf("horizontal=%v: forced label of bar C missing", horizontal)
		}
		if strings.Contains(out, ">13<") || strings.Contains(out, ">27<") {
			t.Errorf("horizontal=%v: unlisted bars were labelled", horizontal)
		}
	}
}
