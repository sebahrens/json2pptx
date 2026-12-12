package svggen

import (
	"regexp"
	"strconv"
	"testing"
)

// go-slide-creator-m97j8: a callout's text must not be struck through by a
// reference line or sit on the reference line's label. The reported deck had
// a 0.78 benchmark and a callout on the FY25 bar.

var dashedHorizontalRule = regexp.MustCompile(`<path d="M([0-9.]+) ([0-9.]+)H([0-9.]+)" style="[^"]*stroke-dasharray`)

func TestCalloutKeepsClearOfReferenceLineAndItsLabel(t *testing.T) {
	var sizes []struct{ w, h int }
	for w := 420; w <= 700; w += 40 {
		for h := 170; h <= 300; h += 20 {
			sizes = append(sizes, struct{ w, h int }{w, h})
		}
	}
	for _, size := range sizes {
		data := singleBar([]any{"FY22", "FY23", "FY24", "FY25"}, []any{0.84, 0.89, 0.97, 1.06}, map[string]any{
			"annotations": []any{
				map[string]any{"kind": "reference_line", "value": 0.78, "label": "Benchmark 0.78", "style": "dashed"},
				map[string]any{"kind": "callout", "x": 3.0, "y": 1.06, "text": "+26% since FY22"},
			},
		})
		doc, err := Render(&RequestEnvelope{Type: "bar_chart", Data: data, Output: OutputSpec{Width: size.w, Height: size.h}})
		if err != nil {
			continue // refused with diagram.region_overflow: reported, not silent
		}
		svg := string(doc.Content)
		rule := dashedHorizontalRule.FindStringSubmatch(svg)
		if rule == nil {
			t.Fatalf("%dx%d: reference line not found in svg", size.w, size.h)
		}
		ruleY, _ := strconv.ParseFloat(rule[2], 64)
		var callout, label *SVGTextElement
		for _, el := range parseSVGTexts(svg) {
			el := el
			switch el.Content {
			case "+26% since FY22":
				callout = &el
			case "Benchmark 0.78":
				label = &el
			}
		}
		if callout == nil {
			t.Fatalf("%dx%d: callout text was not drawn", size.w, size.h)
		}
		// The text's body spans roughly ascent above to descent below its baseline.
		top, bottom := callout.Y-11, callout.Y+3
		if ruleY >= top && ruleY <= bottom {
			t.Errorf("%dx%d: the reference line (y=%.1f) strikes through the callout text (%.1f..%.1f)", size.w, size.h, ruleY, top, bottom)
		}
		if label != nil && callout.Y > label.Y-12 && callout.Y < label.Y+12 && callout.X < label.X+100 && callout.X+100 > label.X {
			t.Errorf("%dx%d: the callout sits on the reference label", size.w, size.h)
		}
	}
}

func TestCalloutReportsWhenAReferenceLineCannotBeAvoided(t *testing.T) {
	// A plot so short that every callout position is on the rule: the callout
	// is either placed clear, refused, or the collision is reported — never
	// silent.
	b := NewSVGBuilder(300, 120)
	cfg := DefaultBarChartConfig(300, 120)
	data := ChartData{
		Categories: []string{"A", "B"},
		Series:     []ChartSeries{{Name: "S", Values: []float64{5, 5.2}}},
		Annotations: []Annotation{
			{Kind: AnnotationReferenceLine, Value: 5, Label: "Target"},
			{Kind: AnnotationCallout, X: 1, Y: 5.2, Text: "a note"},
		},
	}
	err := NewBarChart(b, cfg).Draw(data)
	callout, drawn := drawnTextBoxFor(b, "a note")
	if err != nil || !drawn {
		return // refused with an error: reported
	}
	svg, rerr := b.RenderToString()
	if rerr != nil {
		t.Fatal(rerr)
	}
	var ruleY float64
	if rule := dashedHorizontalRule.FindStringSubmatch(svg); rule != nil {
		ruleY, _ = strconv.ParseFloat(rule[2], 64)
	}
	struck := ruleY >= callout.Y && ruleY <= callout.Y+callout.H
	reported := false
	for _, f := range b.Findings() {
		if f.Code == FindingDiagramTextOverlap || f.Code == FindingDiagramRegionOverflow {
			reported = true
		}
	}
	if struck && !reported {
		t.Error("callout struck through by the reference line with no finding")
	}
}
