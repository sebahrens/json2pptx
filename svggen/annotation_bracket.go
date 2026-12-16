package svggen

import (
	"math"
)

// AnnotationBracket joins two bars with a bracket over their tops and a label
// on it, the "2.4x" or "+35%" of a before / after comparison
// (go-slide-creator-a9jid). from / to name the categories (or 0-based
// indices) of the bars; label is the multiplier or delta.
const AnnotationBracket AnnotationKind = "bracket"

// bracketHeadroom is the share of the tallest bar the value axis adds above it
// when a bracket is drawn, so the bracket and its label sit inside the plot.
const bracketHeadroom = 1.2

// hasBracket reports whether the chart carries a bracket annotation.
func hasBracket(annotations []Annotation) bool {
	for _, a := range annotations {
		if a.Kind == AnnotationBracket {
			return true
		}
	}
	return false
}

// categoryTop is the value at the top of a category's bar (or stack, or line).
func categoryTop(data ChartData, i int) float64 {
	top, sum := math.Inf(-1), 0.0
	for _, s := range data.Series {
		if i >= len(s.Values) || math.IsNaN(s.Values[i]) {
			continue
		}
		top = math.Max(top, s.Values[i])
		if s.Values[i] > 0 {
			sum += s.Values[i]
		}
	}
	if data.stackedTops {
		return sum
	}
	return top
}

// drawBracket draws one bracket: a rule over the two bars with a short tick
// down at each end, the label centred above it.
func drawBracket(b *SVGBuilder, ann Annotation, plotArea Rect, xScale Scale, yScale NumericScale, data ChartData) {
	cs, ok := xScale.(*CategoricalScale)
	if !ok {
		return
	}
	cats := cs.Categories()
	from, okF := bandCategoryIndex(ann.FromCategory, ann.From, cats)
	to, okT := bandCategoryIndex(ann.ToCategory, ann.To, cats)
	if !okF || !okT || from == to {
		return
	}
	x0 := plotArea.X + cs.Scale(cats[from])
	x1 := plotArea.X + cs.Scale(cats[to])
	if from > to {
		from, to = to, from
	}
	top := math.Inf(1)
	for i := from; i <= to; i++ {
		top = math.Min(top, plotArea.Y+yScale.Scale(categoryTop(data, i)))
	}
	drawBracketAt(b, ann, x0, x1, top, plotArea)
}

// drawBracketAt draws the bracket over bars whose highest top edge is at
// screen y top, from x0 to x1.
func drawBracketAt(b *SVGBuilder, ann Annotation, x0, x1, top float64, plotArea Rect) {
	style := b.StyleGuide()
	small := style.Typography.SizeSmall
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	// Clear of the taller end's value label above its bar.
	level := math.Max(top-small*2-6, plotArea.Y+small+8)
	ink := style.Palette.TextPrimary
	if ann.Color != nil {
		ink = *ann.Color
	}
	tick := 7.0
	b.Push()
	b.SetStrokeColor(ink)
	b.SetStrokeWidth(style.Strokes.WidthNormal * 1.25)
	b.SetDashes()
	b.DrawLine(x0, level, x1, level)
	b.DrawLine(x0, level, x0, level+tick)
	b.DrawLine(x1, level, x1, level+tick)
	if ann.Label != "" {
		b.SetTextColor(annotationLabelInk(style, ink))
		b.SetFontSize(small * 1.15)
		b.SetFontWeight(style.Typography.WeightBold)
		b.DrawText(ann.Label, (x0+x1)/2, level-4, TextAlignCenter, TextBaselineAlphabetic)
	}
	b.Pop()
}
