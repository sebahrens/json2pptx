package svggen

import (
	"fmt"
	"math"
)

// Horizontal bars are the textbook form for a ranked item comparison with
// long category names (Zelazny): the names read left-to-right in a column
// instead of wrapping under narrow columns. data.orientation: "horizontal"
// on bar_chart / grouped_bar_chart / stacked_bar_chart selects this layout
// (go-slide-creator-oocqj).
const (
	// OrientationHorizontal is the data.orientation value for horizontal bars.
	OrientationHorizontal = "horizontal"
	// OrientationVertical is the default data.orientation.
	OrientationVertical = "vertical"

	// hbarLabelColumnMaxShare caps the category-name column at this share of
	// the canvas width; longer names wrap to two lines, then truncate.
	hbarLabelColumnMaxShare = 0.38
	// hbarLabelGapPt separates a category name from its bar.
	hbarLabelGapPt = 8.0
	// hbarNegValueSepPt widens the gap between a category name and a
	// negative bar's value label beside it, so the two never read as one
	// string when the renderer's font runs wider than the measured one.
	hbarNegValueSepPt = 4.0
	// hbarSlotShare is a bar's thickness as a share of its category slot.
	hbarSlotShare = 0.62
)

// resolveOrientation reads data.orientation.
func resolveOrientation(data map[string]any) (bool, error) {
	raw, ok := data["orientation"]
	if !ok || raw == nil {
		return false, nil
	}
	s, isString := raw.(string)
	switch {
	case isString && (s == OrientationHorizontal):
		return true, nil
	case isString && (s == OrientationVertical || s == ""):
		return false, nil
	}
	return false, &ValidationError{
		Field:   "data.orientation",
		Code:    ErrCodeInvalidValue,
		Message: fmt.Sprintf("data.orientation must be \"vertical\" or \"horizontal\", got %v", raw),
		Value:   raw,
	}
}

// hbarLayout is the geometry of one horizontal bar render.
type hbarLayout struct {
	plot        Rect
	header      float64
	footer      float64
	legend      float64
	axisH       float64
	labelFont   float64
	valueFont   float64
	labelColumn float64
	// negValueColumn is the band between the category names and the plot
	// that holds the value labels of bars ending at the plot's left edge.
	negValueColumn float64
	displayNames   [][]string
	// labelStep draws every labelStep-th category name (1 = all).
	labelStep int
}

// drawHorizontal renders the chart with categories down the left and bars
// growing to the right. With value labels on (the default for a short
// chart) there is no value axis or gridline — each bar carries its number
// and a thin baseline marks zero; without them a bottom value axis and
// light vertical gridlines are drawn.
func (bc *BarChart) drawHorizontal(data ChartData) error {
	if bc.config.Scale == "log" {
		return fmt.Errorf("log scale is not supported for horizontal bars")
	}
	b := bc.builder
	style := b.StyleGuide()
	colors := seriesHighlightColors(emphasisPalette(style.Palette, bc.config.Colors), resolveColors(bc.config.Colors, style, len(data.Series)), data)
	b.CheckChartCapacity(len(data.Series), len(data.Categories))
	bc.config.ResolveValueFormatter(chartDataValues(data), true)
	// A zoomed axis (authored y_min above zero) keeps its value axis so the
	// truncated bars do not read as true lengths (go-slide-creator-929jm).
	labelled := bc.config.ShowValues && !data.Axis.zoomed()
	// Value labels stay with a zoomed axis: the axis shows the truncation,
	// the labels still say what each bar is worth (go-slide-creator-vq1tz).
	valueLabels := bc.config.ShowValues

	lo, hi := bc.calculateDomain(data)
	refs := bc.horizontalReferenceLines(data)
	if len(data.DataRows) > 0 {
		bc.reportHorizontalAnnotationDropped("data.data_rows", "data rows are", "use a vertical bar chart, or put the figures in the category names")
	}
	for _, r := range refs {
		if data.Axis.Max == nil && r.Value > hi {
			hi = r.Value
		}
	}
	for _, band := range horizontalBandsOf(data, AnnotationReferenceBand) {
		if band.Axis != "x" && data.Axis.Max == nil && math.Max(band.From, band.To) > hi {
			hi = math.Max(band.From, band.To)
		}
	}
	bc.reportAxisNotZero(data)
	lay := bc.horizontalLayout(data, labelled, valueLabels, refLabelBand(b, append(append([]Annotation{}, refs...), horizontalBandsOf(data, AnnotationReferenceBand)...)))
	plot := lay.plot
	// Bars thinner than a line of value text cannot carry their labels without
	// overprinting one another: the value axis stands in for them, and the
	// plot-collapsed finding already tells the author to show fewer bars
	// (go-slide-creator-2b4uq).
	// Clustered groups keep their labels: the grouped-label check below
	// refuses a frame that cannot hold them.
	oneBarPerCategory := bc.config.Stacked || len(data.Series) <= 1
	if valueLabels && oneBarPerCategory && len(data.Categories) > 0 && lay.valueFont > 0 &&
		plot.H/float64(len(data.Categories)) < lay.valueFont*xLabelLineHeight {
		valueLabels, labelled = false, false
	}

	vScale := NewLinearScale(lo, hi)
	vScale.SetRangeLinear(0, plot.W)
	if !labelled {
		vScale.Nice(true)
	}
	cScale := NewCategoricalScale(data.Categories)
	cScale.SetRangeCategorical(plot.Y, plot.Y+plot.H)
	pad := math.Max(0, (1-hbarSlotShare)/(1+hbarSlotShare))
	cScale.PaddingInner(pad)
	cScale.PaddingOuter(pad / 2)

	// Bars grow from zero, or from the axis start when the axis is zoomed
	// above zero: drawing from the true zero ran them across the category
	// names (go-slide-creator-vq1tz).
	dLo, dHi := vScale.DomainBounds()
	baseV := clampF(0, dLo, dHi)
	zeroX := plot.X + vScale.Scale(baseV)
	if !labelled {
		bc.drawHorizontalValueAxis(plot, vScale)
	}

	bc.hbarRuleXs = bc.hbarRuleXs[:0]
	for _, r := range refs {
		bc.hbarRuleXs = append(bc.hbarRuleXs, plot.X+vScale.Scale(r.Value))
	}
	bc.drawHorizontalBands(horizontalBandsOf(data, AnnotationReferenceBand), plot, cScale, vScale)
	bc.drawHorizontalCategoryNames(data, cScale, lay, zeroX)
	if bc.config.Stacked {
		bc.drawHorizontalStacks(data, plot, cScale, vScale, baseV, colors, valueLabels, lay.valueFont)
	} else {
		bc.drawHorizontalBars(data, plot, cScale, vScale, baseV, colors, valueLabels, lay.valueFont)
	}
	bc.drawHorizontalAnnotations(refs, plot, vScale)
	bc.drawHorizontalBandLabels(horizontalBandsOf(data, AnnotationReferenceBand), plot, cScale, vScale)
	bc.drawHorizontalMarkers(horizontalBandsOf(data, AnnotationMarker), plot, cScale, vScale)

	// Zero baseline over the bars' roots.
	b.Push()
	b.SetStrokeColor(style.Palette.TextPrimary).SetStrokeWidth(labelledBaselinePt)
	b.DrawLine(zeroX, plot.Y, zeroX, plot.Y+plot.H)
	b.Pop()

	drawChartHeader(b, bc.config.Width, bc.config.ShowTitle, data.Title, data.Subtitle)
	if lay.legend > 0 {
		// The key spans the canvas, not the narrower plot: its entries flow
		// across the full width in as few rows as they fit.
		bc.drawHorizontalLegend(data, colors, Rect{
			X: bc.config.MarginLeft, Y: plot.Y + plot.H + lay.axisH + style.Spacing.SM,
			W: math.Max(0, bc.config.Width-bc.config.MarginLeft-bc.config.MarginRight), H: lay.legend,
		})
	}
	if data.Footnote != "" {
		footnoteConfig := DefaultFootnoteConfig()
		footnoteConfig.Text = data.Footnote
		NewFootnote(b, footnoteConfig).Draw(Rect{X: 0, Y: bc.config.Height - lay.footer, W: bc.config.Width, H: lay.footer})
	}
	return bc.validateGroupedValueLabels(data)
}

// horizontalLayout measures the category-name column, the value-label
// reserve and the header / legend / footer bands, and returns the plot rect.
func (bc *BarChart) horizontalLayout(data ChartData, labelled, valueLabels bool, refBand float64) hbarLayout {
	b := bc.builder
	style := b.StyleGuide()
	lay := hbarLayout{labelFont: style.Typography.SizeSmall, valueFont: style.Typography.SizeSmall}
	if valueLabels {
		lay.valueFont = labelledValueFont(style)
	}
	lay.header = chartHeaderHeight(style, bc.config.Width, bc.config.ShowTitle, data.Title, data.Subtitle)
	if data.Footnote != "" {
		lay.footer = FootnoteReservedHeight(style)
	}
	if !labelled {
		lay.axisH = style.Typography.SizeSmall*xLabelGlyphEm + 8
	}

	// Category names: as wide as the widest name, capped, wrapping to two
	// lines past the cap.
	b.Push()
	b.SetFontSize(lay.labelFont)
	maxCol := bc.config.Width * hbarLabelColumnMaxShare
	col := 0.0
	lay.displayNames = make([][]string, len(data.Categories))
	for i, c := range data.Categories {
		lines := []string{c}
		if w, _ := b.MeasureText(c); w > maxCol {
			lines = twoLineLabel(b, c, maxCol)
		}
		lay.displayNames[i] = lines
		for _, l := range lines {
			if w, _ := b.MeasureText(l); w > col {
				col = w
			}
		}
	}
	// Value labels sit past the bar end: reserve the widest label on each
	// side. Only a non-stacked negative bar labels leftward; a stack's total
	// always sits past its positive end.
	rightReserve, leftReserve := 0.0, 0.0
	if valueLabels {
		b.SetFontSize(lay.valueFont).SetFontWeight(style.Typography.WeightBold)
		for _, v := range hbarLabelValues(data, bc.config.Stacked) {
			w, _ := b.MeasureText(TrueMinus(bc.config.ValueFmt.FormatOr(v, bc.config.ValueFormat)))
			if v < 0 && !bc.config.Stacked {
				leftReserve = math.Max(leftReserve, w+labelledValueGapPt)
			} else {
				rightReserve = math.Max(rightReserve, w+labelledValueGapPt)
			}
		}
		if leftReserve > 0 {
			leftReserve += hbarNegValueSepPt
		}
	}
	b.Pop()
	lay.labelColumn = math.Min(col, maxCol)

	// The most negative bar ends at the plot's left edge and its label sits
	// left of that, so the label gets its own column between the category
	// names and the plot; anchoring the names to the plot edge put the two
	// in the same slot ("North" over "−0.5", go-slide-creator-yiznx).
	lay.negValueColumn = leftReserve
	left := bc.config.MarginLeft + lay.labelColumn + hbarLabelGapPt + leftReserve
	right := bc.config.MarginRight + rightReserve

	// The key flows across the canvas width, as many entries to a row as fit.
	if len(data.Series) > 1 || bc.config.ForceLegendSingleSeries {
		items := make([]LegendItem, len(data.Series))
		for i, s := range data.Series {
			items[i] = LegendItem{Label: s.Name}
		}
		legendW := math.Max(0, bc.config.Width-bc.config.MarginLeft-bc.config.MarginRight)
		legend := NewLegend(b, FitLegendConfig(b, style, items, legendW))
		legend.SetItems(items)
		lay.legend = legend.Height(legendW)
	}

	top := bc.config.MarginTop + lay.header + refBand
	bottom := bc.config.MarginBottom + lay.footer + lay.axisH
	if lay.legend > 0 {
		bottom += lay.legend + style.Spacing.SM
	}
	lay.plot = Rect{
		X: left,
		Y: top,
		W: math.Max(0, bc.config.Width-left-right),
		H: math.Max(0, bc.config.Height-top-bottom),
	}
	bc.fitHorizontalCategoryNames(&lay, data)
	return lay
}

// fitHorizontalCategoryNames keeps the category names of a horizontal chart
// from printing over one another. A name needs a line of its own (two when
// wrapped); when the plot is too short for that at the label size, the type
// steps down toward the builder's floor, and when even that does not fit the
// names are thinned to every nth and the chart files the plot-collapsed
// finding the vertical chart files for the same squeeze, rather than
// overprinting 13 names in 100 points (go-slide-creator-ygrsz).
func (bc *BarChart) fitHorizontalCategoryNames(lay *hbarLayout, data ChartData) {
	n := len(data.Categories)
	lay.labelStep = 1
	if n == 0 {
		return
	}
	b := bc.builder
	maxLines := 1
	for _, lines := range lay.displayNames {
		maxLines = max(maxLines, len(lines))
	}
	pitch := lay.plot.H / float64(n)
	need := func(font float64) float64 { return font * xLabelLineHeight * float64(maxLines) }
	if pitch >= need(lay.labelFont) {
		return
	}
	floor := b.MinFontSize()
	if fitted := math.Max(floor, pitch/(xLabelLineHeight*float64(maxLines))); fitted < lay.labelFont {
		lay.labelFont = fitted
	}
	if pitch >= need(lay.labelFont) {
		return
	}
	lay.labelStep = int(math.Ceil(need(lay.labelFont) / math.Max(pitch, 1)))
	b.AddFinding(Finding{
		Field: "categories",
		Code:  FindingPlotAreaCollapsed,
		Message: fmt.Sprintf(
			"%d horizontal bars leave %.0fpx per bar, and a category name needs %.0fpx at the smallest legible size; only every %d%s name is drawn. Shorten the category names, show fewer bars or split the slide",
			n, pitch, need(lay.labelFont), lay.labelStep, ordinalSuffix(lay.labelStep)),
		Severity: "warning",
		Fix: &FixSuggestion{
			Kind: FixKindShortenLabels,
			Params: map[string]any{
				"needed_px":           math.Round(need(lay.labelFont) * float64(n)),
				"capped_px":           math.Round(lay.plot.H),
				"total_categories":    n,
				"longest_label_len":   longestLabelLen(data.Categories),
				"recommended_pattern": "horizontal-bar-with-callouts",
				"alternative":         "split_slide",
			},
		},
	})
}

// ordinalSuffix is the English suffix of n: 2 -> "nd".
func ordinalSuffix(n int) string {
	switch {
	case n%100 >= 11 && n%100 <= 13:
		return "th"
	case n%10 == 1:
		return "st"
	case n%10 == 2:
		return "nd"
	case n%10 == 3:
		return "rd"
	}
	return "th"
}

// hbarLabelValues are the numbers the value labels print: each bar, or the
// total of each stack with a positive part (drawHorizontalStacks labels no
// other stack).
func hbarLabelValues(data ChartData, stacked bool) []float64 {
	if !stacked {
		return chartDataValues(data)
	}
	total := make([]float64, len(data.Categories))
	positive := make([]bool, len(data.Categories))
	for _, s := range data.Series {
		for i, v := range s.Values {
			if i < len(total) {
				total[i] += v
				positive[i] = positive[i] || v > 0
			}
		}
	}
	out := make([]float64, 0, len(total))
	for i, t := range total {
		if positive[i] {
			out = append(out, t)
		}
	}
	return out
}

// twoLineLabel breaks a long category name at the word boundary nearest its
// middle; a line still wider than maxWidth is truncated with an ellipsis.
func twoLineLabel(b *SVGBuilder, label string, maxWidth float64) []string {
	block := b.WrapText(label, maxWidth)
	if len(block.Lines) <= 1 {
		return []string{b.TruncateToWidth(label, maxWidth)}
	}
	first := block.Lines[0].Text
	rest := label[min(len(label), len(first)):]
	for len(rest) > 0 && rest[0] == ' ' {
		rest = rest[1:]
	}
	return []string{first, b.TruncateToWidth(rest, maxWidth)}
}

// drawHorizontalCategoryNames writes each category name right-aligned in the
// column left of the bars, vertically centred on its slot.
func (bc *BarChart) drawHorizontalCategoryNames(data ChartData, cScale *CategoricalScale, lay hbarLayout, zeroX float64) {
	b := bc.builder
	style := b.StyleGuide()
	b.Push()
	b.SetFontSize(lay.labelFont).SetFontWeight(style.Typography.WeightNormal)
	b.SetTextColor(style.Palette.TextPrimary)
	x := math.Min(lay.plot.X, zeroX) - lay.negValueColumn - hbarLabelGapPt
	lineH := lay.labelFont * 1.2
	for i, c := range data.Categories {
		if lay.labelStep > 1 && i%lay.labelStep != 0 {
			continue
		}
		lines := lay.displayNames[i]
		cy := cScale.Scale(c)
		y0 := cy - lineH*float64(len(lines)-1)/2
		for j, l := range lines {
			b.DrawText(l, x, y0+float64(j)*lineH, TextAlignRight, TextBaselineMiddle)
		}
	}
	b.Pop()
}

// drawHorizontalValueAxis draws the bottom value axis and light vertical
// gridlines of an unlabelled horizontal chart.
func (bc *BarChart) drawHorizontalValueAxis(plot Rect, vScale *LinearScale) {
	b := bc.builder
	if bc.config.ShowGrid {
		gridConfig := DefaultGridConfig()
		b.Push()
		b.SetStrokeColor(gridConfig.Color).SetStrokeWidth(gridConfig.StrokeWidth)
		b.SetDashes(gridConfig.DashPattern...)
		for _, v := range vScale.Ticks(5) {
			x := plot.X + vScale.Scale(v)
			b.DrawLine(x, plot.Y, x, plot.Y+plot.H)
		}
		b.Pop()
	}
	if !bc.config.ShowAxes {
		return
	}
	axisConfig := DefaultAxisConfig(AxisPositionBottom)
	axisConfig.TickCount = 5
	axisConfig.ValueFmt = bc.config.ValueFmt
	axisConfig.Title = bc.config.YAxisTitle
	axisConfig.HideAxisLine = true
	NewAxis(b, axisConfig).DrawLinearAxis(vScale, plot.X, plot.Y+plot.H)
}

// drawHorizontalBars draws side-by-side (grouped) bars, one band per series
// inside each category slot, with the value label past each bar's end.
func (bc *BarChart) drawHorizontalBars(data ChartData, plot Rect, cScale *CategoricalScale, vScale *LinearScale, baseV float64, colors []Color, labelled bool, valueFont float64) {
	b := bc.builder
	style := b.StyleGuide()
	pointColors, pointBold := bc.highlightFills(data, colors)
	n := len(data.Series)
	band := cScale.Bandwidth() / float64(n)
	for si, s := range data.Series {
		fill := colors[si%len(colors)]
		if s.Color != nil {
			fill = *s.Color
		}
		fills := seriesPointFills(style.Palette, s, fill, pointColors, len(s.Values))
		forced := seriesForcedLabels(s, len(s.Values))
		for i, c := range data.Categories {
			if i >= len(s.Values) {
				continue
			}
			v := s.Values[i]
			barFill := fill
			if len(fills) == len(s.Values) {
				barFill = fills[i]
			}
			y := cScale.ScaleStart(c) + band*float64(si)
			x0, x1 := plot.X+vScale.Scale(baseV), plot.X+vScale.Scale(v)
			b.Push()
			b.SetFillColor(barFill).SetStrokeWidth(0)
			b.FillRect(Rect{X: math.Min(x0, x1), Y: y, W: math.Abs(x1 - x0), H: band * 0.92})
			b.Pop()
			if !labelled && (forced == nil || !forced[i]) {
				continue
			}
			bold := (len(pointBold) == len(s.Values) && pointBold[i]) || (data.SeriesHighlightSet && seriesHighlighted(data, si))
			textStart := len(b.textBoxes)
			bc.drawHorizontalValueLabel(v, x1, y+band*0.46, bold, v < 0, valueFont, style)
			for i := textStart; i < len(b.textBoxes); i++ {
				bc.groupedValueBoxes = append(bc.groupedValueBoxes, i)
			}
		}
	}
}

// drawHorizontalStacks draws one bar per category of stacked segments
// (positives rightward, negatives leftward) with the stack total past its end.
func (bc *BarChart) drawHorizontalStacks(data ChartData, plot Rect, cScale *CategoricalScale, vScale *LinearScale, baseV float64, colors []Color, labelled bool, valueFont float64) {
	b := bc.builder
	style := b.StyleGuide()
	band := cScale.Bandwidth()
	for i, c := range data.Categories {
		pos, neg := 0.0, 0.0
		y := cScale.ScaleStart(c)
		for si, s := range data.Series {
			if i >= len(s.Values) {
				continue
			}
			v := s.Values[i]
			start := pos
			if v < 0 {
				start = neg
				neg += v
			} else {
				pos += v
			}
			fill := colors[si%len(colors)]
			if s.Color != nil {
				fill = *s.Color
			}
			x0, x1 := plot.X+vScale.Scale(math.Max(start, baseV)), plot.X+vScale.Scale(math.Max(start+v, baseV))
			seg := Rect{X: math.Min(x0, x1), Y: y, W: math.Abs(x1 - x0), H: band}
			b.Push()
			b.SetFillColor(fill).SetStrokeWidth(0)
			b.FillRect(seg)
			b.Pop()
			if labelled {
				drawStackSegmentLabel(b, style, bc.config.ChartConfig, v, seg, fill)
			}
		}
		if labelled && pos > 0 {
			bc.drawHorizontalValueLabel(pos+neg, plot.X+vScale.Scale(pos), y+band/2, true, false, valueFont, style)
		}
	}
}

// drawHorizontalValueLabel writes one value past a bar's end: right of it,
// or left of it when leftward (a negative bar's end).
func (bc *BarChart) drawHorizontalValueLabel(v, endX, cy float64, bold, leftward bool, size float64, style *StyleGuide) {
	b := bc.builder
	label := TrueMinus(bc.config.ValueFmt.FormatOr(v, bc.config.ValueFormat))
	b.Push()
	b.SetFontSize(size).SetTextColor(style.Palette.TextPrimary)
	if bold {
		b.SetFontWeight(style.Typography.WeightBold)
	} else {
		b.SetFontWeight(style.Typography.WeightNormal)
	}
	if leftward {
		b.DrawText(label, endX-labelledValueGapPt, cy, TextAlignRight, TextBaselineMiddle)
	} else {
		x := endX + labelledValueGapPt
		w, _ := b.MeasureText(label)
		for _, rx := range bc.hbarRuleXs {
			if x-3 < rx && x+w+3 > rx {
				x = rx + 5
			}
		}
		b.DrawText(label, x, cy, TextAlignLeft, TextBaselineMiddle)
	}
	b.Pop()
}

// drawHorizontalLegend draws the series legend under the plot.
func (bc *BarChart) drawHorizontalLegend(data ChartData, colors []Color, bounds Rect) {
	style := bc.builder.StyleGuide()
	items := make([]LegendItem, len(data.Series))
	for i, s := range data.Series {
		items[i] = LegendItem{Label: s.Name, Color: colors[i%len(colors)]}
		if s.Color != nil {
			items[i].Color = *s.Color
		}
	}
	legend := NewLegend(bc.builder, FitLegendConfig(bc.builder, style, items, bounds.W))
	legend.SetItems(items)
	legend.Draw(bounds)
}
