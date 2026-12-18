package svggen

import (
	"regexp"
	"testing"
)

// go-slide-creator-jy4s9: a line chart's categorical axis line ran from the
// first tick to the last, a dark stub inside the plot that read as a flat
// series at zero. With LineSpan the line runs the plot width; without it the
// first-to-last span is unchanged.
// axisLineRe matches the full-width line (the builder scales points by 4/3).
var axisLineRe = regexp.MustCompile(`M66\.\d+ 333\.\d+H466\.`)

func TestAxis_LineSpanRunsThePlotWidth(t *testing.T) {
	scale := NewCategoricalScale([]string{"2024", "2025", "2026"}).SetRangeCategorical(0, 300)

	render := func(span float64) string {
		builder := NewSVGBuilder(400, 300)
		config := DefaultAxisConfig(AxisPositionBottom)
		config.LineSpan = span
		NewAxis(builder, config).DrawCategoricalAxis(scale, 50, 250)
		svg, err := builder.RenderToString()
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		return svg
	}

	// The plot spans x = 50 .. 350; the line must start and end there.
	if svg := render(300); !axisLineRe.MatchString(svg) {
		t.Errorf("with LineSpan the axis line should run 50..350")
	}
	if svg := render(0); axisLineRe.MatchString(svg) {
		t.Error("without LineSpan the axis line keeps its first-to-last-tick span")
	}
}
