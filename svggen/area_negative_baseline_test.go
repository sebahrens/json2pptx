package svggen

import (
	"fmt"
	"regexp"
	"strconv"
	"testing"
)

// An area with a negative value is filled between the line and zero, and the
// zero level is drawn (go-slide-creator-7it5s).
func TestAreaChartNegativeValueFillsFromZero(t *testing.T) {
	svg := string(mustRender(t, &RequestEnvelope{
		Type: "area_chart",
		Data: map[string]any{
			"categories": []any{"Q1", "Q2", "Q3", "Q4"},
			"series":     []any{map[string]any{"name": "Cash", "values": []any{5.0, -2.0, 3.0, 4.0}}},
		},
		Output: OutputSpec{Width: 600, Height: 400},
	}).Content)
	// The area fill starts at its baseline: M x y.
	m := regexp.MustCompile(`<path d="M([0-9.]+)[ ,]?([0-9.]+)[^"]*" fill="rgba`).FindStringSubmatch(svg)
	if m == nil {
		t.Fatalf("area fill path not found in %d bytes of svg", len(svg))
	}
	baseY, _ := strconv.ParseFloat(m[2], 64)
	// A horizontal 0.75pt stroke is the zero line, at the same y as the baseline.
	zero := regexp.MustCompile(fmt.Sprintf(`d="M[0-9.]+ %sH[0-9.]+"`, regexp.QuoteMeta(m[2])))
	if !zero.MatchString(svg) {
		t.Errorf("no zero line at the fill baseline y=%v", baseY)
	}
}
