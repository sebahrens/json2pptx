package svggen

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// go-slide-creator-vq1tz: a horizontal bar chart with an authored y_min draws
// its bars from the axis start (not across the category names), keeps the
// value labels, draws a reference line as a vertical rule with its label, and
// reports the annotations it cannot draw.

var hbarFilledPath = regexp.MustCompile(`<path d="M([0-9.]+) [0-9.]+H[0-9.]+V[0-9.]+H[0-9.]+z" fill="#`)

func renderHorizontalZoomed(t *testing.T, annotations []Annotation) (*SVGBuilder, string) {
	t.Helper()
	b := NewSVGBuilder(400, 300)
	cfg := DefaultBarChartConfig(400, 300)
	cfg.Horizontal = true
	cfg.ShowValues = true
	lo := 80.0
	data := ChartData{
		Categories:  []string{"Rotterdam", "Leipzig", "Lyon"},
		Series:      []ChartSeries{{Name: "On-time", Values: []float64{94.8, 92.1, 88.7}}},
		Axis:        AxisBounds{Min: &lo},
		Annotations: annotations,
	}
	if err := NewBarChart(b, cfg).Draw(data); err != nil {
		t.Fatalf("draw: %v", err)
	}
	svg, err := b.RenderToString()
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return b, svg
}

func TestHorizontalBarZoomedAxisKeepsLabelsAndStartsBarsAtAxis(t *testing.T) {
	b, svg := renderHorizontalZoomed(t, nil)
	names := map[string]float64{}
	for _, tb := range b.textBoxes {
		names[strings.TrimSpace(tb.text)] = tb.rect.X + tb.rect.W
	}
	for _, want := range []string{"Rotterdam", "Leipzig", "Lyon", "94.8", "92.1", "88.7"} {
		if _, ok := names[want]; !ok {
			t.Errorf("label %q was not drawn", want)
		}
	}
	matches := hbarFilledPath.FindAllStringSubmatch(svg, -1)
	if len(matches) != 3 {
		t.Fatalf("want 3 bars, got %d", len(matches))
	}
	for _, m := range matches {
		x, _ := strconv.ParseFloat(m[1], 64)
		for _, name := range []string{"Rotterdam", "Leipzig", "Lyon"} {
			if x < names[name] {
				t.Errorf("bar starts at x=%.1f, inside the category name %q that ends at %.1f", x, name, names[name])
			}
		}
	}
}

func TestHorizontalBarReferenceLineDrawnAndUnsupportedReported(t *testing.T) {
	b, svg := renderHorizontalZoomed(t, []Annotation{
		{Kind: AnnotationReferenceLine, Value: 97, Label: "Contract 97%", Style: "dashed"},
		{Kind: AnnotationCallout, X: 2, Y: 88.7, Text: "worst site"},
	})
	if _, ok := drawnTextBoxFor(b, "Contract 97%"); !ok {
		t.Error("reference line label was not drawn")
	}
	if !strings.Contains(svg, "stroke-dasharray") {
		t.Error("reference line rule was not drawn")
	}
	var dropped bool
	for _, f := range b.Findings() {
		if f.Code == FindingDiagramItemsDropped && f.Field == "data.annotations[1]" {
			dropped = true
		}
		if f.Field == "data.annotations[0]" {
			t.Errorf("the reference line was reported though drawn: %s", f.Message)
		}
	}
	if !dropped {
		t.Error("the callout horizontal bars cannot draw was not reported")
	}
}
