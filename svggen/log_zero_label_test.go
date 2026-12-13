package svggen

import (
	"regexp"
	"strings"
	"testing"
)

// A zero bar on a log scale is labelled 0, not the exponent of the axis floor
// (go-slide-creator-lac4r).
func TestLogScaleBarZeroLabelIsZero(t *testing.T) {
	svg := string(mustRender(t, &RequestEnvelope{
		Type: "bar_chart",
		Data: map[string]any{
			"categories": []any{"A", "B", "C"},
			"series":     []any{map[string]any{"name": "V", "values": []any{0.0, 500.0, 50000.0}}},
		},
		Style:  StyleSpec{Scale: "log"},
		Output: OutputSpec{Width: 600, Height: 400},
	}).Content)
	var labels []string
	for _, m := range regexp.MustCompile(`<tspan[^>]*>([^<]*)</tspan>`).FindAllStringSubmatch(svg, -1) {
		labels = append(labels, m[1])
	}
	joined := " " + strings.Join(labels, " ") + " "
	if !strings.Contains(joined, " 0 ") {
		t.Errorf("zero bar has no \"0\" label: %q", joined)
	}
	if strings.Contains(joined, " 2 ") {
		t.Errorf("zero bar labelled with the axis-floor exponent: %q", joined)
	}
}
