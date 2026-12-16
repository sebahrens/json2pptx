package svggen

import (
	"fmt"
	"math"
)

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
		case ann.Kind == AnnotationReferenceBand || ann.Kind == AnnotationMarker:
			// drawn by drawHorizontalBands / drawHorizontalMarkers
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
		if r.Label != "" && r.Axis != "x" {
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

// horizontalBandsOf returns the bands and markers of a horizontal bar chart.
func horizontalBandsOf(data ChartData, kind AnnotationKind) []Annotation {
	var out []Annotation
	for _, ann := range data.Annotations {
		if ann.Kind == kind {
			out = append(out, ann)
		}
	}
	return out
}

// horizontalBandRect is a band's rectangle on a horizontal bar chart: a
// value-axis band (axis "y" or unset, from / to in value units) is a vertical
// stripe, a category band (axis "x") a horizontal one over its rows.
func horizontalBandRect(ann Annotation, plot Rect, cScale *CategoricalScale, vScale *LinearScale) (Rect, bool) {
	if ann.Axis == "x" {
		cats := cScale.Categories()
		from, okF := bandCategoryIndex(ann.FromCategory, ann.From, cats)
		to, okT := bandCategoryIndex(ann.ToCategory, ann.To, cats)
		if !okF || !okT {
			return Rect{}, false
		}
		if from > to {
			from, to = to, from
		}
		gap := (cScale.Step() - cScale.Bandwidth()) / 2
		top := math.Max(cScale.ScaleStart(cats[from])-gap, plot.Y)
		bottom := math.Min(cScale.ScaleEnd(cats[to])+gap, plot.Y+plot.H)
		return Rect{X: plot.X, Y: top, W: plot.W, H: bottom - top}, bottom > top
	}
	x0 := plot.X + vScale.Scale(ann.From)
	x1 := plot.X + vScale.Scale(ann.To)
	left, right := math.Min(x0, x1), math.Max(x0, x1)
	left = math.Max(left, plot.X)
	right = math.Min(right, plot.X+plot.W)
	return Rect{X: left, Y: plot.Y, W: right - left, H: plot.H}, right > left
}

// drawHorizontalBands paints the shaded ranges under the bars.
func (bc *BarChart) drawHorizontalBands(bands []Annotation, plot Rect, cScale *CategoricalScale, vScale *LinearScale) {
	b := bc.builder
	style := b.StyleGuide()
	for _, ann := range bands {
		area, ok := horizontalBandRect(ann, plot, cScale, vScale)
		if !ok {
			continue
		}
		fill := style.Palette.Accent1
		if ann.Color != nil {
			fill = *ann.Color
		}
		b.Push()
		b.SetFillColor(fill.Opaque().WithAlpha(bandFillAlpha))
		b.FillRect(area)
		b.Pop()
	}
}

// drawHorizontalBandLabels names each band after the bars are drawn: a
// value-axis band above the plot, centred on the stripe; a category band at
// the right end of its rows, where the bars are shortest.
func (bc *BarChart) drawHorizontalBandLabels(bands []Annotation, plot Rect, cScale *CategoricalScale, vScale *LinearScale) {
	b := bc.builder
	style := b.StyleGuide()
	for _, ann := range bands {
		area, ok := horizontalBandRect(ann, plot, cScale, vScale)
		if !ok || ann.Label == "" {
			continue
		}
		ink := style.Palette.Accent1
		if ann.Color != nil {
			ink = *ann.Color
		}
		b.Push()
		b.SetTextColor(annotationLabelInk(style, ink))
		b.SetFontSize(style.Typography.SizeSmall)
		if ann.Axis == "x" {
			b.DrawText(ann.Label, area.X+area.W-6, area.Y+style.Typography.SizeSmall+3, TextAlignRight, TextBaselineAlphabetic)
		} else {
			w, _ := b.MeasureText(ann.Label)
			cx := clampF(area.X+area.W/2, w/2+1, bc.config.Width-w/2-1)
			b.DrawText(ann.Label, cx, plot.Y-refLabelBandPad, TextAlignCenter, TextBaselineAlphabetic)
		}
		b.Pop()
	}
}

// drawHorizontalMarkers rings the end of one bar (x category, y value) with
// an optional label above the ring, clear of the value label past the tip.
func (bc *BarChart) drawHorizontalMarkers(markers []Annotation, plot Rect, cScale *CategoricalScale, vScale *LinearScale) {
	b := bc.builder
	style := b.StyleGuide()
	for _, ann := range markers {
		cats := cScale.Categories()
		idx, ok := bandCategoryIndex(ann.XCategory, ann.X, cats)
		if !ok {
			continue
		}
		cy := cScale.Scale(cats[idx])
		tip := plot.X + vScale.Scale(ann.Y)
		ink := style.Palette.TextPrimary
		if ann.Color != nil {
			ink = *ann.Color
		}
		if ann.Number > 0 {
			reach := 8.0
			if bc.config.ShowValues {
				w, _ := b.MeasureText(bc.config.ValueFmt.FormatOr(ann.Y, bc.config.ValueFormat))
				reach += w + 6
			}
			drawNumberBadge(b, ann.Number, tip+reach+numberBadgeRadius, cy, ink)
			continue
		}
		half := math.Max(cScale.Bandwidth()/2+3, 10)
		// The value label sits past the tip: the ring encloses both.
		reach := 0.0
		if bc.config.ShowValues {
			w, _ := b.MeasureText(bc.config.ValueFmt.FormatOr(ann.Y, bc.config.ValueFormat))
			reach = w + 8
		}
		ring := Rect{X: tip - 6, Y: cy - half, W: 12 + reach, H: 2 * half}
		b.Push()
		b.SetStrokeColor(ink)
		b.SetStrokeWidth(style.Strokes.WidthNormal)
		b.SetDashes()
		b.SetFillColor(Color{A: 0})
		b.DrawRoundedRect(ring, half)
		if ann.Label != "" {
			b.SetTextColor(annotationLabelInk(style, ink))
			b.SetFontSize(style.Typography.SizeSmall)
			// Beside the ring when the canvas has room, else above it.
			if w, _ := b.MeasureText(ann.Label); ring.X+ring.W+4+w <= bc.config.Width-2 {
				b.DrawText(ann.Label, ring.X+ring.W+4, cy, TextAlignLeft, TextBaselineMiddle)
			} else {
				b.DrawText(ann.Label, clampF(ring.X+ring.W/2, w/2+1, bc.config.Width-w/2-1), ring.Y-4, TextAlignCenter, TextBaselineAlphabetic)
			}
		}
		b.Pop()
	}
}
