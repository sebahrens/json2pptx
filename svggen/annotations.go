package svggen

import (
	"fmt"
	"math"
)

// =============================================================================
// Annotation Types
// =============================================================================

// AnnotationKind identifies the type of chart annotation.
type AnnotationKind string

const (
	// AnnotationReferenceLine draws a horizontal or vertical reference line
	// (e.g., a "Target: 95%" dashed line).
	AnnotationReferenceLine AnnotationKind = "reference_line"

	// AnnotationTrendline overlays a linear regression line on a series.
	AnnotationTrendline AnnotationKind = "trendline"

	// AnnotationCallout draws a callout arrow pointing to a data point with a label.
	AnnotationCallout AnnotationKind = "callout"
)

// Annotation represents a chart annotation such as a reference line,
// trendline, or callout arrow.
type Annotation struct {
	// Kind is the annotation type.
	Kind AnnotationKind

	// Axis is the axis to draw on ("x" or "y"). Used by reference_line.
	Axis string

	// Value is the axis value for the reference line.
	Value float64

	// Label is the text label for the annotation.
	Label string

	// Style is the line style ("solid", "dashed", "dotted"). Default: "dashed".
	Style string

	// Color overrides the annotation color. If nil, uses the style guide's TextSecondary.
	Color *Color

	// Series is the series name for trendlines.
	Series string

	// Method is the trendline method ("linear"). Default: "linear".
	Method string

	// X is the x-coordinate (category index) for callouts.
	X float64

	// XCategory is a callout's x given as a category name. It is resolved to
	// the category's index (X) when the chart data is read; a name no
	// category carries is a validation error, never index 0.
	XCategory string

	// Y is the y-coordinate value for callouts.
	Y float64

	// Text is the callout text. If empty, Label is used.
	Text string

	// Emphasis sets a callout as the chart's stated conclusion: bold, at
	// the subtitle size rather than the small label size.
	Emphasis bool

	// From and To bound a reference_band: value-axis units on axis "y",
	// category indices (or FromCategory / ToCategory names) on axis "x".
	From, To                 float64
	FromCategory, ToCategory string

	// Number, when > 0, makes a marker a numbered badge (a filled disc with
	// the number) that the slide's notes refer to, instead of a ring.
	Number int
}

// =============================================================================
// Data Label Configuration
// =============================================================================

// DataLabelConfig controls how data labels are formatted and displayed.
type DataLabelConfig struct {
	// Format is a Go fmt-style format string for values (e.g., "$%.1fM", "%.0f%%").
	Format string
}

// FormatValue formats a numeric value using the configured format string.
// Falls back to "%.0f" if no format is set.
func (dlc DataLabelConfig) FormatValue(v float64) string {
	if dlc.Format == "" {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf(dlc.Format, v)
}

// =============================================================================
// Annotation Rendering
// =============================================================================

// DrawAnnotations renders all annotations onto the chart plot area.
// It accepts the plot area, scales, and chart data for coordinate mapping.
func DrawAnnotations(b *SVGBuilder, annotations []Annotation, plotArea Rect,
	xScale Scale, yScale NumericScale, data ChartData, colors []Color) error {
	if _, log := yScale.(*LogScale); log {
		if err := validateLogAnnotations(annotations, len(data.Categories)); err != nil {
			return err
		}
	}
	// Fixed reference/trend labels reserve their boxes before movable callouts,
	// regardless of the author's annotation order.
	for _, ann := range annotations {
		switch ann.Kind {
		case AnnotationReferenceLine:
			if seg, ok := drawReferenceLine(b, ann, plotArea, xScale, yScale); ok {
				b.calloutRules = append(b.calloutRules, seg)
			}
		case AnnotationTrendline:
			drawTrendline(b, ann, plotArea, xScale, yScale, data, colors)
		}
	}
	defer func() { b.calloutRules = nil }()
	for _, ann := range annotations {
		switch ann.Kind {
		case AnnotationCallout:
			if err := drawCallout(b, ann, plotArea, xScale, yScale); err != nil {
				return err
			}
		case AnnotationMarker:
			drawMarker(b, ann, plotArea, xScale, yScale)
		case AnnotationBracket:
			drawBracket(b, ann, plotArea, xScale, yScale, data)
		}
	}
	return nil
}

// drawReferenceLine draws a horizontal or vertical reference line across the plot area.
func drawReferenceLine(b *SVGBuilder, ann Annotation, plotArea Rect,
	xScale Scale, yScale NumericScale) ([2]Point, bool) {
	style := b.StyleGuide()

	lineColor := style.Palette.TextSecondary
	if ann.Color != nil {
		lineColor = *ann.Color
	}

	b.Push()
	b.SetStrokeColor(lineColor)
	b.SetStrokeWidth(style.Strokes.WidthNormal)
	applyLineStyle(b, ann.Style)
	b.SetFillColor(Color{A: 0}) // no fill

	var seg [2]Point
	switch ann.Axis {
	case "x":
		// Vertical reference line at the given x value
		var x float64
		switch xs := xScale.(type) {
		case *CategoricalScale:
			catIdx := int(ann.Value)
			cats := xs.Categories()
			if catIdx >= 0 && catIdx < len(cats) {
				x = plotArea.X + xs.Scale(cats[catIdx])
			} else {
				b.Pop()
				return [2]Point{}, false
			}
		case *LinearScale:
			x = plotArea.X + xs.Scale(ann.Value)
		default:
			b.Pop()
			return [2]Point{}, false
		}
		b.DrawLine(x, plotArea.Y, x, plotArea.Y+plotArea.H)
		seg = [2]Point{{X: x, Y: plotArea.Y}, {X: x, Y: plotArea.Y + plotArea.H}}

		// Draw label at top of the line
		if ann.Label != "" {
			b.SetTextColor(annotationLabelInk(style, lineColor))
			b.SetFontSize(style.Typography.SizeSmall)
			b.DrawText(ann.Label, x+4, plotArea.Y+style.Typography.SizeSmall, TextAlignLeft, TextBaselineAlphabetic)
		}
	default: // "y" or unspecified defaults to horizontal
		y := plotArea.Y + yScale.Scale(ann.Value)
		b.DrawLine(plotArea.X, y, plotArea.X+plotArea.W, y)
		seg = [2]Point{{X: plotArea.X, Y: y}, {X: plotArea.X + plotArea.W, Y: y}}

		// Draw the label where it stays off the bars and other text
		if ann.Label != "" {
			b.SetFontSize(style.Typography.SizeSmall)
			drawReferenceLabel(b, ann.Label, plotArea, y, lineColor)
		}
	}

	b.Pop()
	return seg, true
}

// drawTrendline draws a linear regression overlay on a specific series.
func drawTrendline(b *SVGBuilder, ann Annotation, plotArea Rect,
	xScale Scale, yScale NumericScale, data ChartData, colors []Color) {
	style := b.StyleGuide()

	// Find the series by name
	seriesIdx := -1
	for i, s := range data.Series {
		if s.Name == ann.Series {
			seriesIdx = i
			break
		}
	}
	if seriesIdx < 0 || len(data.Series[seriesIdx].Values) < 2 {
		return
	}

	values := data.Series[seriesIdx].Values
	for _, v := range values {
		if math.IsNaN(v) {
			return // a regression needs every point; a gap has none
		}
	}
	n := len(values)

	// Linear regression: y = slope*x + intercept
	slope, intercept := linearRegression(values)

	// Determine line color
	lineColor := style.Palette.TextSecondary
	if ann.Color != nil {
		lineColor = *ann.Color
	} else if seriesIdx < len(colors) {
		// Use a darker/lighter version of the series color
		lineColor = colors[seriesIdx]
	}

	// Calculate start and end points
	y0 := intercept
	y1 := slope*float64(n-1) + intercept

	var x0px, x1px float64
	switch xs := xScale.(type) {
	case *CategoricalScale:
		cats := xs.Categories()
		if len(cats) >= 2 {
			x0px = plotArea.X + xs.Scale(cats[0])
			x1px = plotArea.X + xs.Scale(cats[len(cats)-1])
		} else {
			return
		}
	case *LinearScale:
		x0px = plotArea.X + xs.Scale(0)
		x1px = plotArea.X + xs.Scale(float64(n-1))
	default:
		return
	}

	y0px := plotArea.Y + yScale.Scale(y0)
	y1px := plotArea.Y + yScale.Scale(y1)

	b.Push()
	b.SetStrokeColor(lineColor)
	b.SetStrokeWidth(style.Strokes.WidthNormal * 1.5)
	lineStyle := ann.Style
	if lineStyle == "" {
		lineStyle = "dashed"
	}
	applyLineStyle(b, lineStyle)
	b.DrawLine(x0px, y0px, x1px, y1px)

	// Draw label
	if ann.Label != "" {
		b.SetTextColor(annotationLabelInk(style, lineColor))
		b.SetFontSize(style.Typography.SizeSmall)
		b.DrawText(ann.Label, x1px+4, y1px, TextAlignLeft, TextBaselineMiddle)
	}

	b.Pop()
}

// drawCallout draws a callout arrow pointing to a data point with a label.
func drawCallout(b *SVGBuilder, ann Annotation, plotArea Rect,
	xScale Scale, yScale NumericScale) error {
	style := b.StyleGuide()

	lineColor := style.Palette.TextPrimary
	if ann.Color != nil {
		lineColor = *ann.Color
	}

	// Calculate the target point
	var targetX float64
	catIdx := int(ann.X)
	switch xs := xScale.(type) {
	case *CategoricalScale:
		cats := xs.Categories()
		if catIdx >= 0 && catIdx < len(cats) {
			targetX = plotArea.X + xs.Scale(cats[catIdx])
		} else {
			return nil
		}
	case *LinearScale:
		targetX = plotArea.X + xs.Scale(ann.X)
	default:
		return nil
	}

	targetY := plotArea.Y + yScale.Scale(ann.Y)

	// Place the callout label offset from the target point
	// Prefer upper-right placement
	text := ann.Text
	if text == "" {
		text = ann.Label
	}
	if text == "" {
		return nil
	}

	b.Push()
	defer b.Pop()
	size := style.Typography.SizeSmall
	if ann.Emphasis {
		size = style.Typography.SizeSubtitle
		b.SetFontWeight(700)
	}
	b.SetFontSize(math.Max(size, b.MinFontSize()))
	face, err := b.safeFace(colorToRGBA(lineColor))
	if err != nil {
		return err
	}
	width, _ := b.MeasureText(text)
	metrics := face.Metrics()
	lineHeight := (metrics.Ascent + metrics.Descent) * mmToPt
	// A callout wider than calloutMaxWidthShare of the plot wraps: a
	// sentence set on one line ran the width of the chart, across the data
	// it points at, or could not be placed at all.
	lines := []string{text}
	if limit := plotArea.W * calloutMaxWidthShare; width > limit {
		block := b.WrapText(text, limit)
		if len(block.Lines) > 1 {
			lines, width = lines[:0], 0
			for _, line := range block.Lines {
				lines = append(lines, line.Text)
				width = math.Max(width, line.Width)
			}
		}
	}
	height := lineHeight * float64(len(lines))
	box, ok := Rect{}, false
	if len(b.calloutObstacles) > 0 || len(b.calloutSegments) > 0 || len(b.calloutRules) > 0 {
		// The text keeps off the bars and lines, and the leader ends above
		// the point's own value label instead of running through it.
		aim := Point{X: targetX, Y: targetY}
		if label, found := valueLabelAbove(b, aim); found {
			aim.Y = label.Y - calloutLabelClearance
		}
		if box, ok = searchCalloutLabel(b, plotArea, aim, width, height, true); ok {
			targetY = aim.Y
		}
	}
	if !ok {
		box, ok = searchCalloutLabel(b, plotArea, Point{X: targetX, Y: targetY}, width, height, false)
	}
	if !ok {
		return calloutGeometryError(b, text, plotArea)
	}
	if coversRules(b, box) {
		b.AddFinding(Finding{Field: "data.annotations", Code: FindingDiagramTextOverlap, Severity: "warn",
			Message: fmt.Sprintf("callout %q is struck through by a reference line and no clear position exists; move the callout point, shorten the text or drop the reference line", text),
			Fix:     &FixSuggestion{Kind: FixKindShortenLabels}})
	}
	// Start the leader at the nearest edge of the measured text box.
	anchor := calloutLeaderStart(box, Point{X: targetX, Y: targetY})
	b.SetStrokeColor(lineColor).SetStrokeWidth(1)
	b.DrawLine(anchor.X, anchor.Y, targetX, targetY)
	b.SetFillColor(lineColor)
	b.DrawCircle(targetX, targetY, 3)
	// Set on the alphabetic baseline: a top baseline is rendered half a line
	// low by some SVG consumers, which put the leader through the text.
	ascent := metrics.Ascent * mmToPt
	for i, line := range lines {
		b.DrawText(line, box.X, box.Y+ascent+float64(i)*lineHeight, TextAlignLeft, TextBaselineAlphabetic)
	}
	return nil
}

// barCalloutObstacles returns the column each category's bars stand in, from
// the value axis baseline to the tallest bar (the stack, when stacked): the
// area a callout's text should stay out of.
func barCalloutObstacles(plotArea Rect, xScale *CategoricalScale, yScale NumericScale, data ChartData, stacked bool) []Rect {
	var out []Rect
	base := plotArea.Y + plotArea.H
	if _, log := yScale.(*LogScale); !log {
		if zero := plotArea.Y + yScale.Scale(0); zero < base && !math.IsNaN(zero) {
			base = zero
		}
	}
	for i, category := range data.Categories {
		if xScale.indexOf(category) < 0 {
			continue
		}
		top, found := 0.0, false
		for _, series := range data.Series {
			if i >= len(series.Values) || series.Values[i] <= 0 {
				continue
			}
			if stacked {
				top += series.Values[i]
			} else {
				top = math.Max(top, series.Values[i])
			}
			found = true
		}
		if !found {
			continue
		}
		y := plotArea.Y + yScale.Scale(top)
		x0, x1 := plotArea.X+xScale.ScaleStart(category), plotArea.X+xScale.ScaleEnd(category)
		if base > y && x1 > x0 {
			out = append(out, Rect{X: x0, Y: y, W: x1 - x0, H: base - y})
		}
	}
	return out
}

// lineCalloutSegments returns the segments of each series' line on a category
// axis: what a callout's text should not be written across.
func lineCalloutSegments(plotArea Rect, xScale *CategoricalScale, yScale NumericScale, data ChartData) [][2]Point {
	var out [][2]Point
	for _, series := range data.Series {
		var prev Point
		gap := false
		for i, v := range series.Values {
			if i >= len(data.Categories) || xScale.indexOf(data.Categories[i]) < 0 {
				break
			}
			if math.IsNaN(v) {
				prev, gap = Point{}, true
				continue
			}
			p := Point{X: plotArea.X + xScale.Scale(data.Categories[i]), Y: plotArea.Y + yScale.Scale(v)}
			if i > 0 && !gap {
				out = append(out, [2]Point{prev, p})
			}
			prev, gap = p, false
		}
	}
	return out
}

// hasEmphasisCallout reports a callout set as the chart's conclusion.
func hasEmphasisCallout(annotations []Annotation) bool {
	for _, ann := range annotations {
		if ann.Kind == AnnotationCallout && ann.Emphasis {
			return true
		}
	}
	return false
}

// calloutHeadroomFactor grows a bar chart's value axis when it carries an
// emphasised callout, so the sentence has clear space above the bars.
const calloutHeadroomFactor = 1.25

// calloutMaxWidthShare is the share of the plot width a callout's text may
// take on one line before it wraps.
const calloutMaxWidthShare = 0.45

// A linear regression in data space is not a straight line on a log axis.
// Refuse that unsupported treatment explicitly; never omit authored context.
func validateLogAnnotations(annotations []Annotation, categoryCount int) error {
	for i, ann := range annotations {
		field := fmt.Sprintf("data.annotations[%d]", i)
		invalid := func(key, message string) error {
			return &ValidationError{Field: field + "." + key, Code: ErrCodeInvalidValue, Message: message}
		}
		switch ann.Kind {
		case AnnotationTrendline:
			return invalid("kind", "trendline on a logarithmic bar chart is unsupported; use a linear axis or an authored positive reference line")
		case AnnotationReferenceLine:
			if ann.Axis == "x" {
				if ann.Value < 0 || ann.Value >= float64(categoryCount) || math.Trunc(ann.Value) != ann.Value {
					return invalid("value", "reference category index is outside the chart")
				}
			} else if ann.Value <= 0 || math.IsNaN(ann.Value) || math.IsInf(ann.Value, 0) {
				return invalid("value", "logarithmic reference line requires a positive finite value")
			}
		case AnnotationCallout:
			if ann.Y <= 0 || math.IsNaN(ann.Y) || math.IsInf(ann.Y, 0) {
				return invalid("y", "logarithmic callout requires a positive finite y value")
			}
			if ann.X < 0 || ann.X >= float64(categoryCount) || math.Trunc(ann.X) != ann.X {
				return invalid("x", "callout category index is outside the chart")
			}
		default:
			return invalid("kind", "unsupported annotation kind on logarithmic bar chart")
		}
	}
	return nil
}

// =============================================================================
// Helpers
// =============================================================================

// applyLineStyle sets the dash pattern based on style name.
func applyLineStyle(b *SVGBuilder, styleName string) {
	switch styleName {
	case "dotted":
		b.SetDashes(2, 4)
	case "solid":
		b.SetDashes() // solid
	case "dashed", "":
		b.SetDashes(6, 4)
	default:
		b.SetDashes(6, 4) // default to dashed
	}
}

// linearRegression computes the slope and intercept for y = slope*x + intercept
// where x values are 0, 1, 2, ..., n-1.
func linearRegression(values []float64) (slope, intercept float64) {
	n := float64(len(values))
	if n < 2 {
		return 0, values[0]
	}

	var sumX, sumY, sumXY, sumX2 float64
	for i, y := range values {
		x := float64(i)
		sumX += x
		sumY += y
		sumXY += x * y
		sumX2 += x * x
	}

	denom := n*sumX2 - sumX*sumX
	if math.Abs(denom) < 1e-12 {
		return 0, sumY / n
	}

	slope = (n*sumXY - sumX*sumY) / denom
	intercept = (sumY - slope*sumX) / n
	return slope, intercept
}
