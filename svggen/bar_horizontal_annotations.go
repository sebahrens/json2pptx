package svggen

import "fmt"

// refLabelBandPad separates a reference-line label from the plot's top edge.
const refLabelBandPad = 4.0

// horizontalReferenceLines returns the reference lines a horizontal bar chart
// draws: value-axis rules (axis "y" or unset). Everything else it cannot draw
// is reported instead of dropped silently (go-slide-creator-vq1tz).
func (bc *BarChart) horizontalReferenceLines(data ChartData) []Annotation {
	var refs []Annotation
	for i, ann := range data.Annotations {
		field := fmt.Sprintf("data.annotations[%d]", i)
		switch {
		case ann.Kind == AnnotationReferenceLine && ann.Axis != "x":
			refs = append(refs, ann)
		case ann.Kind == AnnotationReferenceLine:
			bc.reportHorizontalAnnotationDropped(field, "an x-axis reference line is", "a horizontal bar chart has its categories on the vertical axis; give the value on the value axis")
		default:
			bc.reportHorizontalAnnotationDropped(field, string(ann.Kind)+" annotations are", "use a vertical bar chart, or state the point in the heading or takeaway")
		}
	}
	return refs
}

func (bc *BarChart) reportHorizontalAnnotationDropped(field, what, hint string) {
	bc.builder.AddFinding(Finding{
		Field:    field,
		Code:     FindingDiagramItemsDropped,
		Severity: "warn",
		Message:  fmt.Sprintf("%s not drawn on horizontal bars; %s", what, hint),
		Fix:      &FixSuggestion{Kind: FixKindReduceItems, Params: map[string]any{"dropped": what}},
	})
}

// refLabelBand is the height above the plot that holds the labels of the
// reference rules.
func refLabelBand(b *SVGBuilder, refs []Annotation) float64 {
	for _, r := range refs {
		if r.Label != "" {
			return b.StyleGuide().Typography.SizeSmall + refLabelBandPad + 2
		}
	}
	return 0
}

// drawHorizontalAnnotations draws each reference line as a vertical rule
// across the plot with its label centred above the plot, clear of the bars.
// A rule outside the value domain is reported, not drawn at the plot edge.
func (bc *BarChart) drawHorizontalAnnotations(refs []Annotation, plot Rect, vScale *LinearScale) {
	b := bc.builder
	style := b.StyleGuide()
	lo, hi := vScale.DomainBounds()
	for _, ann := range refs {
		if ann.Value < lo || ann.Value > hi {
			bc.reportHorizontalAnnotationDropped("data.annotations",
				fmt.Sprintf("reference line %v (outside the value axis %v to %v) is", ann.Value, lo, hi),
				"widen y_min / y_max or drop the line")
			continue
		}
		color := style.Palette.TextSecondary
		if ann.Color != nil {
			color = *ann.Color
		}
		x := plot.X + vScale.Scale(ann.Value)
		b.Push()
		b.SetStrokeColor(color).SetStrokeWidth(style.Strokes.WidthNormal)
		applyLineStyle(b, ann.Style)
		b.DrawLine(x, plot.Y, x, plot.Y+plot.H)
		b.Pop()
		if ann.Label != "" {
			b.Push()
			b.SetTextColor(annotationLabelInk(style, color))
			b.SetFontSize(style.Typography.SizeSmall)
			w, _ := b.MeasureText(ann.Label)
			cx := clampF(x, w/2+1, bc.config.Width-w/2-1)
			b.DrawText(ann.Label, cx, plot.Y-refLabelBandPad, TextAlignCenter, TextBaselineAlphabetic)
			b.Pop()
		}
	}
}
