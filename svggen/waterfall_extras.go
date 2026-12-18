package svggen

import (
	"fmt"
	"math"
)

// A waterfall bar can be segmented (its total split into named parts) and the
// chart can carry annotations: reference lines, a bracket with a multiplier
// between two bars, point markers (go-slide-creator-a9jid).

// WaterfallSegment is one named part of a segmented bar; the parts sum to the
// bar's absolute value.
type WaterfallSegment struct {
	Name  string
	Value float64
}

// parseWaterfallSegments reads point.segments: [{name, value}] and checks they
// add up to the bar.
func parseWaterfallSegments(p map[string]any, i int, label string, value float64) ([]WaterfallSegment, error) {
	raw, ok := toAnySlice(p["segments"])
	if !ok || len(raw) == 0 {
		return nil, nil
	}
	out := make([]WaterfallSegment, 0, len(raw))
	sum := 0.0
	for k, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("waterfall point %d (%q) segment %d must be an object {name, value}", i, label, k)
		}
		v, ok := waterfallNumericValue(m["value"])
		if !ok || math.IsNaN(v) || v < 0 {
			return nil, fmt.Errorf("waterfall point %d (%q) segment %d needs a value >= 0", i, label, k)
		}
		seg := WaterfallSegment{Value: v}
		opt(m, "name", &seg.Name)
		out = append(out, seg)
		sum += v
	}
	if want := math.Abs(value); math.Abs(sum-want) > math.Max(0.005*want, 1e-9) {
		return nil, fmt.Errorf("waterfall point %d (%q) segments add up to %v but the bar is %v; the parts must sum to the bar", i, label, sum, want)
	}
	return out, nil
}

// fillSegments paints a segmented bar: the parts stack from the bottom, the
// first in the bar's colour and each next one a lighter tint, named inside
// when the part is tall enough.
func (wc *WaterfallChart) fillSegments(p WaterfallDataPoint, rect Rect, color Color) {
	b := wc.builder
	style := b.StyleGuide()
	bg := style.Palette.Background
	if bg.A < 1 {
		bg = bg.BlendOver(Color{R: 255, G: 255, B: 255, A: 1})
	}
	total := 0.0
	for _, s := range p.Segments {
		total += s.Value
	}
	if total <= 0 {
		return
	}
	n := len(p.Segments)
	bottom := rect.Y + rect.H
	for k, s := range p.Segments {
		h := rect.H * s.Value / total
		share := 1.0
		if n > 1 {
			share = 1 - 0.55*float64(k)/float64(n-1)
		}
		fill := color.WithAlpha(share).BlendOver(bg)
		seg := Rect{X: rect.X, Y: bottom - h, W: rect.W, H: h}
		b.Push()
		b.SetFillColor(fill).SetStrokeColor(bg).SetStrokeWidth(1)
		b.FillRect(seg)
		if k > 0 {
			b.DrawLine(seg.X, bottom, seg.X+seg.W, bottom)
		}
		b.Pop()
		font := style.Typography.SizeCaption
		if s.Name != "" && h >= font*1.4 {
			b.Push()
			b.SetFontSize(font)
			b.SetTextColor(fill.TextColorFor())
			b.DrawText(b.TruncateToWidth(s.Name, rect.W-4), seg.X+seg.W/2, seg.Y+h/2, TextAlignCenter, TextBaselineMiddle)
			b.Pop()
		}
		bottom -= h
	}
}

// waterfallHasBracket reports whether a bracket annotation is authored.
func waterfallHasBracket(anns []Annotation) bool { return hasBracket(anns) }

// drawAnnotations draws the chart's reference lines, brackets and markers over
// the bars.
func (wc *WaterfallChart) drawAnnotations(data WaterfallData, plotArea Rect, xScale *CategoricalScale, yScale *LinearScale) {
	if len(data.Annotations) == 0 {
		return
	}
	b := wc.builder
	style := b.StyleGuide()
	tops := wc.barTops(data.Points, plotArea, yScale)
	cats := make([]string, len(data.Points))
	for i, p := range data.Points {
		cats[i] = p.Label
	}
	for _, ann := range data.Annotations {
		switch ann.Kind {
		case AnnotationReferenceLine:
			if ann.Axis == "x" {
				continue
			}
			wc.drawWaterfallReferenceLine(ann, plotArea, yScale, style)
		case AnnotationBracket:
			from, okF := bandCategoryIndex(ann.FromCategory, ann.From, cats)
			to, okT := bandCategoryIndex(ann.ToCategory, ann.To, cats)
			if !okF || !okT || from == to {
				continue
			}
			top := math.MaxFloat64
			for i := min(from, to); i <= max(from, to); i++ {
				top = math.Min(top, tops[i])
			}
			xa := plotArea.X + xScale.Scale(cats[from])
			xb := plotArea.X + xScale.Scale(cats[to])
			drawBracketAt(b, ann, xa, xb, top, plotArea)
		case AnnotationMarker:
			idx, ok := bandCategoryIndex(ann.XCategory, ann.X, cats)
			if !ok {
				continue
			}
			x := plotArea.X + xScale.Scale(cats[idx])
			y := plotArea.Y + yScale.Scale(ann.Y)
			ink := style.Palette.TextPrimary
			if ann.Color != nil {
				ink = *ann.Color
			}
			if ann.Number > 0 {
				drawNumberBadge(b, ann.Number, x, y-numberBadgeRadius-style.Typography.SizeSmall-8, ink)
				continue
			}
			b.Push()
			b.SetStrokeColor(ink).SetStrokeWidth(style.Strokes.WidthNormal).SetDashes()
			b.SetFillColor(Color{A: 0})
			b.DrawCircle(x, y, 12)
			if ann.Label != "" {
				b.SetTextColor(annotationLabelInk(style, ink))
				b.SetFontSize(style.Typography.SizeSmall)
				b.DrawText(ann.Label, x, y-16, TextAlignCenter, TextBaselineAlphabetic)
			}
			b.Pop()
		}
	}
}

// barTops is the screen y of the top of every bar.
func (wc *WaterfallChart) barTops(points []WaterfallDataPoint, plotArea Rect, yScale *LinearScale) []float64 {
	lo, _ := yScale.DomainBounds()
	baseY := plotArea.Y + yScale.Scale(math.Max(lo, 0))
	tops := make([]float64, len(points))
	running := 0.0
	for i, p := range points {
		top, _, _, next := wc.barSpan(i, p, running, baseY, plotArea, yScale)
		tops[i], running = top, next
	}
	return tops
}

// drawWaterfallReferenceLine draws a horizontal rule across the plot with its
// label above the right end.
func (wc *WaterfallChart) drawWaterfallReferenceLine(ann Annotation, plotArea Rect, yScale *LinearScale, style *StyleGuide) {
	lo, hi := yScale.DomainBounds()
	if ann.Value < lo || ann.Value > hi {
		return
	}
	b := wc.builder
	color := style.Palette.TextSecondary
	if ann.Color != nil {
		color = *ann.Color
	}
	y := plotArea.Y + yScale.Scale(ann.Value)
	b.Push()
	b.SetStrokeColor(color).SetStrokeWidth(style.Strokes.WidthNormal)
	applyLineStyle(b, ann.Style)
	b.DrawLine(plotArea.X, y, plotArea.X+plotArea.W, y)
	b.SetDashes()
	if ann.Label != "" {
		b.SetTextColor(annotationLabelInk(style, color))
		b.SetFontSize(style.Typography.SizeSmall)
		b.DrawText(ann.Label, plotArea.X+plotArea.W, y-4, TextAlignRight, TextBaselineAlphabetic)
	}
	b.Pop()
}

// waterfallTruncateMaxSpread is the largest share of the highest running level
// that the levels may span for the value axis to start above zero.
const waterfallTruncateMaxSpread = 0.4

// waterfallAxisFloor returns where the value axis starts when the steps are
// small against the totals (a 24.0 -> 31.0 bridge with steps to 6.5 would
// otherwise be slivers): a round number below the lowest running level. lo and
// hi are the lowest and highest running totals. ok is false for a walk that
// touches zero, has no step, or whose steps are already large enough.
func waterfallAxisFloor(points []WaterfallDataPoint, lo, hi float64) (floor float64, ok bool) {
	steps := false
	for i, p := range points {
		if i > 0 && p.Type != WaterfallTypeTotal && p.Type != WaterfallTypeSubtotal && p.Value != 0 {
			steps = true
		}
	}
	if !steps || lo <= 0 || (hi-lo)/hi >= waterfallTruncateMaxSpread {
		return 0, false
	}
	// Half the spread below the lowest level, and never less than a quarter
	// of the peak, so the shortest total is not a stub.
	raw := lo - math.Max((hi-lo)/2, hi/4)
	step := waterfallNiceStep((hi - raw) / 4)
	floor = math.Floor(raw/step) * step
	return floor, floor > 0
}

// waterfallNiceStep is the largest 1, 2 or 5 times a power of ten at most v.
func waterfallNiceStep(v float64) float64 {
	if v <= 0 {
		return 1
	}
	pow := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{5, 2, 1} {
		if m*pow <= v {
			return m * pow
		}
	}
	return pow
}

// Break mark: a band of the page cut through a total bar near its foot, the
// usual sign that the value axis does not start at zero.
const (
	waterfallBreakGapPt    = 3.5
	waterfallBreakOffsetPt = 9.0
	waterfallBreakMinBarPt = 30.0
)

// drawAxisBreak cuts the break band through a total / subtotal bar.
func (wc *WaterfallChart) drawAxisBreak(p WaterfallDataPoint, rect Rect) {
	isTotal := p.Type == WaterfallTypeTotal || p.Type == WaterfallTypeSubtotal
	if !wc.axisBroken || !isTotal || rect.H < waterfallBreakMinBarPt {
		return
	}
	b := wc.builder
	page := b.StyleGuide().Palette.Background.Opaque()
	if b.StyleGuide().Palette.Background.A == 0 {
		page = Color{R: 255, G: 255, B: 255, A: 1}
	}
	b.Push()
	b.SetFillColor(page)
	b.FillRect(Rect{X: rect.X - 1, Y: rect.Y + rect.H - waterfallBreakOffsetPt - waterfallBreakGapPt, W: rect.W + 2, H: waterfallBreakGapPt})
	b.Pop()
}
