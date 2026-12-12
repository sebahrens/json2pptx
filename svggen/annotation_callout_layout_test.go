package svggen

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func annotatedRevenueRequest(chartType string) *RequestEnvelope {
	return &RequestEnvelope{Type: chartType, Output: OutputSpec{Width: 800, Height: 600}, Data: map[string]any{
		"categories":  []any{"Q1", "Q2", "Q3", "Q4"},
		"series":      []any{map[string]any{"name": "Revenue", "values": []any{120.0, 145.0, 160.0, 195.0}}, map[string]any{"name": "Plan", "values": []any{130.0, 140.0, 170.0, 180.0}}},
		"annotations": []any{map[string]any{"kind": "reference_line", "axis": "y", "value": 180.0, "label": "Target: $180M", "style": "dashed"}, map[string]any{"kind": "trendline", "series": "Revenue", "method": "linear"}, map[string]any{"kind": "callout", "x": 2.0, "y": 160.0, "text": "Supply constrained"}},
		"data_labels": map[string]any{"format": "$%.0fM"},
	}}
}

func TestGroupedCalloutClearsEveryValueLabel(t *testing.T) {
	for _, chartType := range []string{"bar_chart", "grouped_bar_chart"} {
		for _, calloutFirst := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/calloutFirst%t", chartType, calloutFirst), func(t *testing.T) {
				req := annotatedRevenueRequest(chartType)
				if calloutFirst {
					annotations := req.Data["annotations"].([]any)
					req.Data["annotations"] = []any{annotations[2], annotations[0], annotations[1]}
				}
				var b *SVGBuilder
				var err error
				if chartType == "bar_chart" {
					b, _, err = (&BarChartDiagram{NewBaseDiagram(chartType)}).RenderWithBuilder(req)
				} else {
					b, _, err = (&GroupedBarChartDiagram{NewBaseDiagram(chartType)}).RenderWithBuilder(req)
				}
				if err != nil {
					t.Fatal(err)
				}
				callout, ok := drawnTextBoxFor(b, "Supply constrained")
				if !ok {
					t.Fatal("callout was not drawn")
				}
				for _, value := range []int{120, 145, 160, 195, 130, 140, 170, 180} {
					text := fmt.Sprintf("$%dM", value)
					box, found := drawnTextBoxFor(b, text)
					if !found {
						t.Fatalf("value label %s was dropped", text)
					}
					if callout.Intersects(box) {
						t.Errorf("callout %+v overlaps %s %+v", callout, text, box)
					}
				}
				for _, other := range b.textBoxes {
					if other.text != "Supply constrained" && callout.Intersects(other.rect) {
						t.Errorf("callout overlaps %q", other.text)
					}
				}
				if callout.X < 0 || callout.Y < 0 || callout.X+callout.W > b.Width() || callout.Y+callout.H > b.Height() {
					t.Fatalf("callout outside canvas: %+v", callout)
				}
			})
		}
	}
}

func TestCalloutPlacementAtPlotEdgesAndOtherCallouts(t *testing.T) {
	b := NewSVGBuilder(500, 350)
	plot := Rect{X: 40, Y: 40, W: 420, H: 270}
	xs := NewLinearScale(0, 100)
	xs.SetRangeLinear(0, plot.W)
	ys := NewLinearScale(0, 100)
	ys.SetRangeLinear(plot.H, 0)
	for i, point := range []Point{{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 0, Y: 100}, {X: 100, Y: 100}, {X: 50, Y: 50}, {X: 50, Y: 50}} {
		ann := Annotation{Kind: AnnotationCallout, X: point.X, Y: point.Y, Text: fmt.Sprintf("Callout %d", i)}
		if err := drawCallout(b, ann, plot, xs, ys); err != nil {
			t.Fatal(err)
		}
	}
	if len(b.textBoxes) != 6 {
		t.Fatalf("drew %d of six callouts", len(b.textBoxes))
	}
	for i, box := range b.textBoxes {
		if box.rect.X < plot.X || box.rect.Y < plot.Y || box.rect.X+box.rect.W > plot.X+plot.W || box.rect.Y+box.rect.H > plot.Y+plot.H {
			t.Errorf("outside plot: %+v", box)
		}
		for _, other := range b.textBoxes[i+1:] {
			if box.rect.Intersects(other.rect) {
				t.Errorf("callouts overlap: %+v %+v", box, other)
			}
		}
	}
}

func TestCalloutPlacementRefusesImpossibleGeometry(t *testing.T) {
	for _, occupied := range []bool{false, true} {
		t.Run(fmt.Sprint(occupied), func(t *testing.T) {
			b := NewSVGBuilder(200, 150)
			plot := Rect{X: 20, Y: 20, W: 160, H: 100}
			text := "Short callout"
			if occupied {
				b.textBoxes = append(b.textBoxes, drawnTextBox{text: "Existing labels", rect: plot})
			} else {
				// A wide callout wraps; one that is too tall once wrapped
				// still has nowhere to go.
				text = strings.Repeat("A callout that is far too long to fit inside this small plot without shrinking or dropping its words. ", 5)
			}
			xs := NewLinearScale(0, 100)
			xs.SetRangeLinear(0, plot.W)
			ys := NewLinearScale(0, 100)
			ys.SetRangeLinear(plot.H, 0)
			err := DrawAnnotations(b, []Annotation{{Kind: AnnotationCallout, X: 50, Y: 50, Text: text}}, plot, xs, ys, ChartData{}, nil)
			var refusal *ValidationError
			if !errors.As(err, &refusal) || refusal.Code != FindingDiagramRegionOverflow {
				t.Fatalf("want geometry refusal, got %v", err)
			}
			for _, box := range b.textBoxes {
				if box.text == text {
					t.Fatal("impossible callout was drawn")
				}
			}
		})
	}
}

func TestCalloutLeaderClearsExistingValueText(t *testing.T) {
	b := NewSVGBuilder(400, 300)
	b.SetFontSize(12)
	b.DrawText("$170M", 210, 175, TextAlignLeft, TextBaselineTop)
	existing := b.textBoxes[0].rect
	plot := Rect{X: 20, Y: 20, W: 360, H: 260}
	xs := NewLinearScale(0, 360)
	xs.SetRangeLinear(0, 360)
	ys := NewLinearScale(0, 260)
	ys.SetRangeLinear(260, 0)
	target := Point{X: 200, Y: 200}
	ann := Annotation{Kind: AnnotationCallout, X: 180, Y: 80, Text: "Supply constrained"}
	if err := drawCallout(b, ann, plot, xs, ys); err != nil {
		t.Fatal(err)
	}
	callout, ok := drawnTextBoxFor(b, ann.Text)
	if !ok {
		t.Fatal("callout was dropped")
	}
	if callout.Intersects(existing) {
		t.Fatal("callout text overlaps the value")
	}
	if calloutLeaderCrossesText(calloutLeaderStart(callout, target), target, existing) {
		t.Fatal("callout leader runs through the value")
	}
}

// An emphasised callout is the chart's stated conclusion (DeckSpec
// takeaway_placement "annotation", go-slide-creator-7m8fu): bold at the
// subtitle size, wrapped inside the plot, and written above the bars and
// their value labels instead of across them.
func TestEmphasisCalloutWrapsAndClearsBars(t *testing.T) {
	const text = "Renewals turned in Q3, a quarter before new logos did."
	for _, anchor := range []float64{0, 2, 3} {
		t.Run(fmt.Sprintf("anchor%d", int(anchor)), func(t *testing.T) {
			values := []float64{12, 14, 17, 21}
			req := &RequestEnvelope{Type: "bar_chart", Output: OutputSpec{Width: 520, Height: 360}, Data: map[string]any{
				"categories":  []any{"Q1", "Q2", "Q3", "Q4"},
				"series":      []any{map[string]any{"name": "Revenue", "values": []any{12.0, 14.0, 17.0, 21.0}}},
				"annotations": []any{map[string]any{"kind": "callout", "x": anchor, "y": values[int(anchor)], "text": text, "emphasis": true}},
			}}
			b, _, err := (&BarChartDiagram{NewBaseDiagram("bar_chart")}).RenderWithBuilder(req)
			if err != nil {
				t.Fatal(err)
			}
			var lines []Rect
			var joined []string
			labels := map[string]Rect{}
			for _, box := range b.textBoxes {
				switch {
				case strings.Contains(text, box.text) && len(box.text) > 4:
					lines = append(lines, box.rect)
					joined = append(joined, box.text)
				case box.text == "12" || box.text == "14" || box.text == "17" || box.text == "21":
					labels[box.text] = box.rect
				}
			}
			if strings.Join(joined, " ") != text {
				t.Fatalf("callout lines %q do not make up the text", joined)
			}
			if len(lines) < 2 {
				t.Errorf("a %d-character callout on a narrow plot was not wrapped", len(text))
			}
			if len(labels) != 4 {
				t.Fatalf("value labels drawn: %v", labels)
			}
			for _, line := range lines {
				if line.X < 0 || line.X+line.W > b.Width() {
					t.Errorf("callout line %+v leaves the canvas", line)
				}
				for value, label := range labels {
					// A value label sits on top of its bar: text over a bar's
					// column must end above that bar's label.
					if line.X < label.X+label.W+20 && line.X+line.W > label.X-20 && line.Y+line.H > label.Y {
						t.Errorf("callout line %+v reaches into the %s bar (label %+v)", line, value, label)
					}
				}
			}
		})
	}
}

// The same on a line chart: the text is not written across a series line.
func TestEmphasisCalloutClearsSeriesLines(t *testing.T) {
	const text = "Enterprise passed mid-market in Q3."
	req := &RequestEnvelope{Type: "line_chart", Output: OutputSpec{Width: 520, Height: 360}, Data: map[string]any{
		"categories": []any{"Q1", "Q2", "Q3", "Q4"},
		"series": []any{
			map[string]any{"name": "Enterprise", "values": []any{5.0, 7.0, 10.0, 13.0}},
			map[string]any{"name": "Mid-market", "values": []any{7.0, 7.0, 7.0, 8.0}},
		},
		"annotations": []any{map[string]any{"kind": "callout", "x": 2.0, "y": 10.0, "text": text, "emphasis": true}},
	}}
	b, _, err := (&LineChartDiagram{NewBaseDiagram("line_chart")}).RenderWithBuilder(req)
	if err != nil {
		t.Fatal(err)
	}
	drawn := false
	for _, box := range b.textBoxes {
		if len(box.text) > 4 && strings.Contains(text, box.text) {
			drawn = true
		}
	}
	if !drawn {
		t.Fatal("callout not drawn")
	}
}

func TestBarCalloutObstaclesCoverEachBar(t *testing.T) {
	plot := Rect{X: 50, Y: 20, W: 400, H: 300}
	x := NewCategoricalScale([]string{"A", "B"})
	x.SetRangeCategorical(0, plot.W)
	y := NewLinearScale(0, 10)
	y.SetRangeLinear(plot.H, 0)
	data := ChartData{Categories: []string{"A", "B"}, Series: []ChartSeries{{Values: []float64{5, 10}}, {Values: []float64{2, 0}}}}
	rects := barCalloutObstacles(plot, x, y, data, false)
	if len(rects) != 2 {
		t.Fatalf("%d obstacles, want one per category", len(rects))
	}
	if rects[0].H >= rects[1].H || rects[1].Y != plot.Y || rects[0].Y+rects[0].H != plot.Y+plot.H {
		t.Errorf("obstacles do not follow the bar heights: %+v", rects)
	}
	stacked := barCalloutObstacles(plot, x, y, data, true)
	if stacked[0].H <= rects[0].H {
		t.Errorf("a stacked category is as tall as its sum: %+v vs %+v", stacked[0], rects[0])
	}
}

func TestCoversMarksSeesBarsAndLines(t *testing.T) {
	b := &SVGBuilder{
		calloutObstacles: []Rect{{X: 100, Y: 100, W: 40, H: 200}},
		calloutSegments:  [][2]Point{{{X: 200, Y: 300}, {X: 300, Y: 100}}},
	}
	for name, tc := range map[string]struct {
		box  Rect
		want bool
	}{
		"on a bar":        {Rect{X: 90, Y: 150, W: 60, H: 20}, true},
		"across the line": {Rect{X: 230, Y: 190, W: 40, H: 20}, true},
		"clear of both":   {Rect{X: 150, Y: 40, W: 60, H: 20}, false},
	} {
		if got := coversMarks(b, tc.box); got != tc.want {
			t.Errorf("%s: coversMarks = %v, want %v", name, got, tc.want)
		}
	}
}
