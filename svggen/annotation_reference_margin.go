package svggen

import "math"

// referenceLabelRightMargin is the width a vertical bar chart gives its right
// edge so a reference line's label can sit beside the line's end: needed only
// when every bar is taller than the line, so no gap above, below or between
// the bars is clear of ink. Zero when the label has room inside the plot.
func referenceLabelRightMargin(b *SVGBuilder, data ChartData, stacked bool) float64 {
	if stacked || len(data.Categories) == 0 {
		return 0
	}
	var label string
	var value float64
	for _, ann := range data.Annotations {
		if ann.Kind == AnnotationReferenceLine && ann.Axis != "x" && ann.Label != "" && len(label) < len(ann.Label) {
			label, value = ann.Label, ann.Value
		}
	}
	if label == "" || value <= 0 {
		return 0
	}
	for i := range data.Categories {
		top := 0.0
		for _, s := range data.Series {
			if i < len(s.Values) && !math.IsNaN(s.Values[i]) {
				top = max(top, s.Values[i])
			}
		}
		if top <= value {
			return 0
		}
	}
	b.Push()
	b.SetFontSize(b.StyleGuide().Typography.SizeSmall)
	width, _ := b.MeasureText(label)
	b.Pop()
	return width + 8
}
