package svggen

import (
	"math"
	"strconv"
	"strings"
)

// Two annotation kinds a consultant's chart carries beyond lines and arrows
// (go-slide-creator-a9jid):
//
//   - reference_band: a shaded range behind the data, the target corridor on
//     the value axis (axis "y", from/to in axis units) or a phase on the
//     category axis (axis "x", from/to category names or 0-based indices,
//     inclusive), with an optional label inside its top edge;
//   - marker: a ring around one data point (x category, y value) with an
//     optional label, the "look here" a callout arrow overdoes.
const (
	AnnotationReferenceBand AnnotationKind = "reference_band"
	AnnotationMarker        AnnotationKind = "marker"
)

// bandFillAlpha is the share of the colour a band lays over the plot: faint
// enough that the bars and lines drawn over it keep their contrast.
const bandFillAlpha = 0.14

// annotationBand is a band's pixel extent on the axis it spans.
func bandExtent(ann Annotation, plotArea Rect, xScale Scale, yScale NumericScale) (Rect, bool) {
	if ann.Axis == "x" {
		cs, ok := xScale.(*CategoricalScale)
		if !ok {
			return Rect{}, false
		}
		cats := cs.Categories()
		from, okF := bandCategoryIndex(ann.FromCategory, ann.From, cats)
		to, okT := bandCategoryIndex(ann.ToCategory, ann.To, cats)
		if !okF || !okT {
			return Rect{}, false
		}
		if from > to {
			from, to = to, from
		}
		left := plotArea.X + cs.ScaleStart(cats[from]) - (cs.Step()-cs.Bandwidth())/2
		right := plotArea.X + cs.ScaleEnd(cats[to]) + (cs.Step()-cs.Bandwidth())/2
		left = math.Max(left, plotArea.X)
		right = math.Min(right, plotArea.X+plotArea.W)
		return Rect{X: left, Y: plotArea.Y, W: right - left, H: plotArea.H}, right > left
	}
	y0 := plotArea.Y + yScale.Scale(ann.From)
	y1 := plotArea.Y + yScale.Scale(ann.To)
	top, bottom := math.Min(y0, y1), math.Max(y0, y1)
	top = math.Max(top, plotArea.Y)
	bottom = math.Min(bottom, plotArea.Y+plotArea.H)
	return Rect{X: plotArea.X, Y: top, W: plotArea.W, H: bottom - top}, bottom > top
}

// bandCategoryIndex resolves a band edge given as a category name or index.
func bandCategoryIndex(name string, idx float64, cats []string) (int, bool) {
	if name != "" {
		for i, c := range cats {
			if c == name || strings.EqualFold(strings.TrimSpace(c), strings.TrimSpace(name)) {
				return i, true
			}
		}
		return 0, false
	}
	i := int(idx)
	return i, i >= 0 && i < len(cats) && float64(i) == idx
}

// DrawAnnotationBands paints the reference bands under the chart's data. The
// caller draws it after the grid and before the bars / lines.
func DrawAnnotationBands(b *SVGBuilder, annotations []Annotation, plotArea Rect,
	xScale Scale, yScale NumericScale) {
	style := b.StyleGuide()
	for _, ann := range annotations {
		if ann.Kind != AnnotationReferenceBand {
			continue
		}
		area, ok := bandExtent(ann, plotArea, xScale, yScale)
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
		if ann.Label != "" {
			b.SetTextColor(annotationLabelInk(style, fill))
			b.SetFontSize(style.Typography.SizeSmall)
			b.DrawText(ann.Label, area.X+6, area.Y+style.Typography.SizeSmall+3, TextAlignLeft, TextBaselineAlphabetic)
		}
		b.Pop()
	}
}

// numberBadgeRadius is the radius of a numbered marker badge.
const numberBadgeRadius = 10.0

// numberBadgeLift raises a badge clear of the value label above a bar.
func numberBadgeLift(b *SVGBuilder) float64 {
	if len(b.calloutObstacles) > 0 {
		return numberBadgeRadius + b.StyleGuide().Typography.SizeSmall + 8
	}
	return numberBadgeRadius + 6
}

// drawNumberBadge draws a filled disc carrying a number.
func drawNumberBadge(b *SVGBuilder, n int, cx, cy float64, ink Color) {
	style := b.StyleGuide()
	b.Push()
	b.SetFillColor(ink).SetStrokeWidth(0)
	b.DrawCircle(cx, cy, numberBadgeRadius)
	b.SetTextColor(ink.TextColorFor())
	b.SetFontSize(style.Typography.SizeSmall).SetFontWeight(style.Typography.WeightBold)
	b.DrawText(strconv.Itoa(n), cx, cy, TextAlignCenter, TextBaselineMiddle)
	b.Pop()
}

// drawMarker rings one data point and labels it.
func drawMarker(b *SVGBuilder, ann Annotation, plotArea Rect, xScale Scale, yScale NumericScale) {
	style := b.StyleGuide()
	cs, ok := xScale.(*CategoricalScale)
	if !ok {
		return
	}
	cats := cs.Categories()
	idx, ok := bandCategoryIndex(ann.XCategory, ann.X, cats)
	if !ok {
		return
	}
	cx := plotArea.X + cs.Scale(cats[idx])
	cy := plotArea.Y + yScale.Scale(ann.Y)
	ink := style.Palette.TextPrimary
	if ann.Color != nil {
		ink = *ann.Color
	}
	if ann.Number > 0 {
		drawNumberBadge(b, ann.Number, cx, cy-numberBadgeLift(b), ink)
		return
	}
	radius := 11.0
	// Bars carry their value label just above the top: ring both, so the
	// number stays readable inside the ring instead of under its stroke.
	if len(b.calloutObstacles) > 0 {
		radius = 17.0
		cy -= 7
	}
	b.Push()
	b.SetStrokeColor(ink)
	b.SetStrokeWidth(style.Strokes.WidthNormal * 1.5)
	b.SetDashes()
	b.SetFillColor(Color{A: 0})
	b.DrawCircle(cx, cy, radius)
	if ann.Label != "" {
		b.SetTextColor(annotationLabelInk(style, ink))
		b.SetFontSize(style.Typography.SizeSmall)
		b.DrawText(ann.Label, cx, cy-radius-4, TextAlignCenter, TextBaselineAlphabetic)
	}
	b.Pop()
}
