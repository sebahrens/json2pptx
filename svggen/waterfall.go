package svggen

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// =============================================================================
// Waterfall Chart (Bridge Chart)
// =============================================================================

// WaterfallChartType identifies the type of waterfall bar.
type WaterfallChartType string

const (
	// WaterfallTypeIncrease represents a positive change (upward bar).
	WaterfallTypeIncrease WaterfallChartType = "increase"

	// WaterfallTypeDecrease represents a negative change (downward bar).
	WaterfallTypeDecrease WaterfallChartType = "decrease"

	// WaterfallTypeTotal represents a summary bar starting from baseline.
	WaterfallTypeTotal WaterfallChartType = "total"

	// WaterfallTypeSubtotal represents an intermediate subtotal bar.
	WaterfallTypeSubtotal WaterfallChartType = "subtotal"
)

// WaterfallDataPoint represents a single bar in the waterfall chart.
type WaterfallDataPoint struct {
	// Label is the category label for this bar.
	Label string

	// Value is the value of this bar.
	// For increase/decrease types, this is the delta.
	// For total/subtotal types, this is the absolute value.
	Value float64

	// Type determines how this bar is rendered and positioned.
	Type WaterfallChartType

	// Color overrides the default color for this bar.
	Color *Color

	// Segments split the bar into named parts that sum to |Value|.
	Segments []WaterfallSegment
}

// WaterfallChartConfig holds configuration for waterfall charts.
type WaterfallChartConfig struct {
	ChartConfig

	// IncreaseColor is the color for positive changes.
	IncreaseColor Color

	// DecreaseColor is the color for negative changes.
	DecreaseColor Color

	// TotalColor is the color for total/subtotal bars.
	TotalColor Color

	// ConnectorColor is the color for connector lines.
	ConnectorColor Color

	// ConnectorWidth is the width of connector lines in points.
	ConnectorWidth float64

	// ConnectorDash enables dashed connectors.
	ConnectorDash bool

	// ShowConnectors enables connector lines between bars.
	ShowConnectors bool

	// BarPadding is the padding between bars (0-1).
	BarPadding float64

	// BarCornerRadius rounds bar corners.
	BarCornerRadius float64
}

// DefaultWaterfallChartConfig returns default waterfall chart configuration.
func DefaultWaterfallChartConfig(width, height float64) WaterfallChartConfig {
	cfg := DefaultChartConfig(width, height)
	// Waterfall charts ALWAYS show values by default - the numeric deltas are essential
	// to understanding the flow from one state to another (e.g., Revenue → Net Income)
	// Without labels, viewers cannot interpret what each bar represents
	cfg.ShowValues = true

	return WaterfallChartConfig{
		ChartConfig:     cfg,
		IncreaseColor:   MustParseColor(DefaultThemeAccent5Hex),   // Green
		DecreaseColor:   MustParseColor(DefaultThemeAccent3Hex),   // Red
		TotalColor:      MustParseColor(DefaultThemeAccent1Hex),   // Blue
		ConnectorColor:  MustParseColor(DefaultThemeTextMutedHex), // Gray
		ConnectorWidth:  1.5,
		ConnectorDash:   false,
		ShowConnectors:  true,
		BarPadding:      0.2,
		BarCornerRadius: 0,
	}
}

// WaterfallChart renders waterfall/bridge charts.
type WaterfallChart struct {
	builder *SVGBuilder
	config  WaterfallChartConfig

	// xDisplayLabels holds wrapped x-axis tick text from AdaptXLabels
	// (nil when labels are drawn verbatim).
	xDisplayLabels []string

	// axisBroken: the value axis starts above zero because the steps are
	// small against the totals; every total / subtotal carries a break mark.
	axisBroken bool
}

// NewWaterfallChart creates a new waterfall chart renderer.
func NewWaterfallChart(builder *SVGBuilder, config WaterfallChartConfig) *WaterfallChart {
	return &WaterfallChart{
		builder: builder,
		config:  config,
	}
}

// WaterfallData represents the data for a waterfall chart.
type WaterfallData struct {
	// Title is the chart title.
	Title string

	// Subtitle is the chart subtitle.
	Subtitle string

	// Points are the data points for the waterfall.
	Points []WaterfallDataPoint

	// Footnote is an optional footnote text.
	Footnote string

	// Axis carries the authored value-axis bounds (data.y_min / data.y_max).
	// Unset, the axis starts at zero whenever no running total is negative
	// (go-slide-creator-929jm).
	Axis AxisBounds

	// Annotations are reference lines, brackets and markers over the bars.
	Annotations []Annotation
}

// Draw renders the waterfall chart.
func (wc *WaterfallChart) Draw(data WaterfallData) error {
	if len(data.Points) == 0 {
		return fmt.Errorf("waterfall chart requires at least one data point")
	}

	// Decimal precision is left to the shared value formatter
	// (ResolveValueFormatter below): it picks the decimals that keep the
	// labels distinct and derives y-tick precision from the tick step. A
	// forced "%.1f" printed a -0.04 delta as "-0.0" and every tick of a
	// narrow axis as "10.0" (go-slide-creator-csclk.12).
	wc.checkTotals(data.Points)

	b := wc.builder
	style := b.StyleGuide()

	// Extract categories
	categories := make([]string, len(data.Points))
	for i, p := range data.Points {
		categories[i] = p.Label
	}

	// Narrow-width detection: when the chart is narrow (e.g., half_16x9 at 760px,
	// or third_16x9 at 500px), labels need special treatment to avoid truncation
	// and overlap. We consider anything below 500pt "narrow".
	isNarrow := wc.config.Width < 500

	// For narrow charts, increase the left margin so y-axis tick labels
	// (which can be 3-4 digit numbers) don't overlap with the bar bodies.
	if isNarrow {
		extraLeft := wc.config.MarginLeft * 0.25
		wc.config.MarginLeft += extraLeft
	}

	// Track which labels are "important" (totals/subtotals) — always shown.
	importantLabels := make(map[int]bool)
	for i, p := range data.Points {
		if p.Type == WaterfallTypeTotal || p.Type == WaterfallTypeSubtotal {
			importantLabels[i] = true
		}
	}

	// Compute adaptive x-axis labels without thinning named categories.
	prelimPlotW := wc.config.Width - wc.config.MarginLeft - wc.config.MarginRight
	xLayout := AdaptXLabels(b, categories, prelimPlotW, style.Typography.SizeBody, isNarrow)
	axisFontSize := xLayout.FontSize
	CapXLabelBand(b, &xLayout, wc.config.Height-wc.config.MarginTop-wc.config.MarginBottom, categories)
	xLabelRotation := xLayout.Rotation
	labelStep := xLayout.LabelStep
	categories = xLayout.Categories
	wc.xDisplayLabels = xLayout.DisplayLabels
	if xLayout.ExtraBottomMargin > 0 {
		wc.config.MarginBottom += xLayout.ExtraBottomMargin
	}

	// Calculate domain early so we can probe y-axis label widths and grow
	// MarginLeft before layout if labels would clip into the title/legend area.
	wc.config.ResolveValueFormatter(waterfallValues(data.Points), true)

	yMin, yMax := wc.calculateDomain(data.Points, data.Axis)
	if waterfallHasBracket(data.Annotations) && data.Axis.Max == nil && yMax > 0 {
		yMax *= bracketHeadroom
	}
	wc.reportAxisNotZero(data)
	// Every bar carries its value, so the value axis and gridlines only repeat
	// the labels. A zoomed axis (an authored y_min above zero) keeps its
	// axis: without it the truncated totals would read as true lengths
	// (go-slide-creator-sdxii, go-slide-creator-929jm).
	labelled := wc.config.ShowValues && yMin <= 0
	if labelled {
		// bar / slot = (1 - p) / (1 + p) = labelledBarSlotShare.
		wc.config.BarPadding = (1 - labelledBarSlotShare) / (1 + labelledBarSlotShare)
		if wc.config.YAxisTitle == "" && wc.config.MarginRight < wc.config.MarginLeft {
			wc.config.MarginLeft = wc.config.MarginRight
		}
	} else {
		EnsureYAxisFits(b, &wc.config.ChartConfig, yMin, yMax)
	}

	// Calculate layout (shared across Cartesian chart types; fixes missing footerHeight)
	layout := ComputeCartesianLayout(wc.config.ChartConfig, style, data.Title, data.Subtitle, data.Footnote, 1)
	plotArea := layout.PlotArea

	// Create scales
	xScale := NewCategoricalScale(categories)
	xScale.SetRangeCategorical(0, plotArea.W)
	xScale.PaddingOuter(wc.config.BarPadding)
	xScale.PaddingInner(wc.config.BarPadding)

	yScale := NewLinearScale(yMin, yMax)
	yScale.SetRangeLinear(plotArea.H, 0)
	yScale.Nice(true)

	// Draw grid
	if wc.config.ShowGrid && !labelled {
		DrawCartesianGrid(b, plotArea, yScale, nil)
	}

	// Draw axes
	if wc.config.ShowAxes {
		wc.drawAxes(plotArea, xScale, yScale, axisFontSize, xLabelRotation, labelStep, importantLabels, labelled)
	}

	// Draw bars and connectors
	wc.drawBarsAndConnectors(data.Points, plotArea, xScale, yScale, isNarrow, labelled)
	wc.drawAnnotations(data, plotArea, xScale, yScale)

	// Draw title
	drawChartHeader(b, wc.config.Width, wc.config.ShowTitle, data.Title, data.Subtitle)

	// Draw footnote
	if data.Footnote != "" {
		footnoteConfig := DefaultFootnoteConfig()
		footnoteConfig.Text = data.Footnote
		footnote := NewFootnote(b, footnoteConfig)
		footnote.Draw(Rect{
			X: 0,
			Y: wc.config.Height - layout.FooterHeight,
			W: wc.config.Width,
			H: layout.FooterHeight,
		})
	}

	return nil
}

// calculateDomain calculates the y-axis domain for the waterfall chart.
//
// The axis starts at zero whenever no running total is negative: a bridge's
// totals are read as lengths from the baseline, and an EBITDA walk 24.0 →
// 31.0 drawn on an axis starting at 22 showed the opening total as a stub
// (go-slide-creator-929jm). The earlier default zoomed onto the data range
// when the totals were far from zero (a 485 → 528 bridge); that is now an
// authored choice — data.y_min / data.y_max — which the chart honours and
// keeps its value axis for.
func (wc *WaterfallChart) calculateDomain(points []WaterfallDataPoint, axis AxisBounds) (min, max float64) {
	min, max, ok := waterfallRunningRange(points)
	if !ok {
		return axis.apply(0, 1)
	}

	// Steps small against the totals would be slivers on an axis from zero:
	// the axis starts below the lowest level, keeps its ticks, and the total
	// bars carry a break mark. An authored y_min decides for itself.
	runLo := min
	wc.axisBroken = false

	// Zero is the baseline unless a running total crosses it.
	if min > 0 {
		min = 0
	}
	if axis.Min == nil {
		if floor, ok := waterfallAxisFloor(points, runLo, max); ok {
			wc.axisBroken = true
			min = floor
		}
	}
	if max < 0 {
		max = 0
	}

	dataSpan := max - min
	if dataSpan == 0 {
		return axis.apply(0, 1)
	}

	// A little headroom past the extreme bars so they do not touch the plot
	// edge; Nice() rounds the result. An authored bound replaces the padded
	// side outright.
	headroom := dataSpan * 0.05
	if min != 0 {
		min -= headroom
	}
	if max != 0 {
		max += headroom
	}

	return axis.apply(min, max)
}

// waterfallRunningRange returns the lowest and highest running total the bars
// reach (the edges every bar is drawn between). ok is false without points.
func waterfallRunningRange(points []WaterfallDataPoint) (min, max float64, ok bool) {
	if len(points) == 0 {
		return 0, 0, false
	}
	min, max = math.Inf(1), math.Inf(-1)
	for _, running := range calculateRunningTotals(points) {
		min = math.Min(min, running)
		max = math.Max(max, running)
	}
	return min, max, true
}

// smallestBaselineTotal returns the smallest positive bar drawn from the
// baseline — the opening bar and every total / subtotal — with its label.
func smallestBaselineTotal(points []WaterfallDataPoint) (value float64, label string, ok bool) {
	value = math.Inf(1)
	for i, p := range points {
		fromBaseline := i == 0 || p.Type == WaterfallTypeTotal || p.Type == WaterfallTypeSubtotal
		if fromBaseline && p.Value > 0 && p.Value < value {
			value, label, ok = p.Value, p.Label, true
		}
	}
	return value, label, ok
}

// reportAxisNotZero files chart.axis_not_zero when the authored y_min hides
// more than half of the smallest total drawn from the baseline.
func (wc *WaterfallChart) reportAxisNotZero(data WaterfallData) {
	if !data.Axis.zoomed() {
		return
	}
	if smallest, label, ok := smallestBaselineTotal(data.Points); ok {
		reportAxisNotZero(wc.builder, data.Axis, smallest, label, "waterfall")
	}
}

// drawAxes draws the chart axes.
func (wc *WaterfallChart) drawAxes(plotArea Rect, xScale *CategoricalScale, yScale *LinearScale, axisFontSize float64, xLabelRotation float64, labelStep int, importantLabels map[int]bool, labelled bool) {
	b := wc.builder

	// X axis — horizontal by default, rotated when labels are dense. The
	// shared AxisConfig owns rotated-label pivot geometry; AdaptXLabels keeps
	// every named category, including totals and subtotals.
	xAxisConfig := DefaultAxisConfig(AxisPositionBottom)
	xAxisConfig.Title = wc.config.XAxisTitle
	xAxisConfig.FontSize = axisFontSize
	xAxisConfig.LabelRotation = xLabelRotation
	xAxisConfig.LabelStep = labelStep
	xAxisConfig.DisplayLabels = wc.xDisplayLabels
	if labelStep > 1 && len(importantLabels) > 0 {
		important := make([]int, 0, len(importantLabels))
		for idx := range importantLabels {
			important = append(important, idx)
		}
		xAxisConfig.ImportantLabels = important
	}

	if labelled {
		xAxisConfig.HideAxisLine = true
		xAxisConfig.HideTicks = true
	}

	xAxis := NewAxis(b, xAxisConfig)
	xAxis.DrawCategoricalAxis(xScale, plotArea.X, plotArea.Y+plotArea.H)

	if labelled {
		// A thin dk1 baseline at zero replaces the value axis.
		baseY := plotArea.Y + plotArea.H
		if lo, hi := yScale.DomainBounds(); lo <= 0 && hi >= 0 {
			baseY = plotArea.Y + yScale.Scale(0)
		}
		b.Push()
		b.SetStrokeColor(b.StyleGuide().Palette.TextPrimary).SetStrokeWidth(labelledBaselinePt)
		b.DrawLine(plotArea.X, baseY, plotArea.X+plotArea.W, baseY)
		b.Pop()
		return
	}

	// Y axis (shared)
	DrawCartesianYAxis(b, plotArea, yScale, wc.config.YAxisTitle, wc.config.ValueFmt)
}

// drawBarsAndConnectors draws the waterfall bars and connecting lines.
//
// waterfallMinBarHeight is the smallest a non-zero step may draw, in points.
// Below about two points the bar reads as the connector line rather than as a
// step of its own.
const waterfallMinBarHeight = 2.0

func (wc *WaterfallChart) drawBarsAndConnectors(points []WaterfallDataPoint, plotArea Rect, xScale *CategoricalScale, yScale *LinearScale, isNarrow, labelled bool) {
	b := wc.builder
	style := b.StyleGuide()

	bandwidth := xScale.Bandwidth()
	barWidth := bandwidth * (1 - wc.config.BarPadding)
	numPoints := len(points)

	// Ensure bars don't get too thin at narrow widths.
	// Minimum bar width of 12pt keeps bars visually distinct.
	minBarWidth := 12.0
	if barWidth < minBarWidth && bandwidth > minBarWidth {
		barWidth = minBarWidth
	}

	// ── Density-adaptive value label settings ──
	// Value labels are shown for every bar so the bridge story is readable
	// without gaps. When labels would not physically fit at the current
	// bandwidth, we thin them (preserving totals/subtotals, first, and last)
	// rather than skipping arbitrarily by index. Density also reduces the
	// label font size to keep adjacent labels from colliding.
	isDense := numPoints >= 8

	// Identify "important" bars (totals/subtotals) — always show their labels.
	importantBars := make(map[int]bool)
	for i, p := range points {
		if p.Type == WaterfallTypeTotal || p.Type == WaterfallTypeSubtotal {
			importantBars[i] = true
		}
	}

	// Measurement-based thinning: only thin when the widest value label
	// actually exceeds the per-bar slot. This keeps every label visible
	// at typical densities (e.g., 11 bars at full-width 900pt) while still
	// guarding very narrow / very dense charts.
	valueLabelFont := style.Typography.SizeBody
	if isNarrow || isDense {
		valueLabelFont = style.Typography.SizeCaption
	}
	maxLabelWidth := wc.measureValueLabelWidth(points, valueLabelFont)
	valueLabelStep := 1
	if bandwidth > 0 && maxLabelWidth > bandwidth*0.95 {
		step := int(math.Ceil(maxLabelWidth / (bandwidth * 0.95)))
		if step > valueLabelStep {
			valueLabelStep = step
		}
	}

	// Connectors honor the user's ConnectorDash setting. Dashed connectors are not forced
	// at high density: with all labels visible, broken
	// connector lines look like "skipped" transitions and obscure the
	// running-total flow. See go-slide-creator-h6ok.
	useDashedConnectors := wc.config.ConnectorDash

	// Determine the visual baseline for total/subtotal bars.
	// When the y-axis includes 0, total bars extend from 0 to their value.
	// When using a broken axis (y-min > 0), total bars extend from the
	// bottom of the visible chart area (y-axis minimum) to their value,
	// creating a visually "broken" column.
	yDomainMin, _ := yScale.DomainBounds()
	if yDomainMin < 0 {
		yDomainMin = 0
	}
	baseY := plotArea.Y + yScale.Scale(yDomainMin)
	var running float64
	var prevBarEnd float64   // x of previous bar's right edge (connector start)
	var prevRunningY float64 // screen-y of running total AFTER previous bar

	for i, p := range points {
		x := plotArea.X + xScale.Scale(p.Label)

		barTop, barBottom, color, runningNow := wc.barSpan(i, p, running, baseY, plotArea, yScale)
		running = runningNow

		// A delta that is real but small next to the walk's range — a -0.8 on a
		// 3,000-unit axis — is a fraction of a pixel tall. Give every non-zero
		// step a visible minimum so the reader can see it happened; the value
		// label beside it carries the number (go-slide-creator-4xsi).
		barHeight := barBottom - barTop
		if p.Value != 0 && barHeight < waterfallMinBarHeight {
			barHeight = waterfallMinBarHeight
		}

		// Draw connector from previous bar.
		// `prevRunningY` is the screen-y of the running total *after* the
		// previous bar, which is where the previous bar's connector edge
		// sits. drawConnectorAdaptive uses it as a fallback when the current
		// bar is a total/subtotal (whose floating "near edge" is at its
		// value-y), so transitions between deltas and totals are drawn at
		// the same y level and the line span is continuous.
		if wc.config.ShowConnectors && i > 0 {
			wc.drawConnectorAdaptive(prevBarEnd, x-barWidth/2, barTop, barBottom, prevRunningY, p, useDashedConnectors)
		}

		// Draw the bar
		rect := Rect{
			X: x - barWidth/2,
			Y: barTop,
			W: barWidth,
			H: barHeight,
		}

		if len(p.Segments) > 0 {
			wc.fillSegments(p, rect, color)
		} else {
			b.Push()
			b.SetFillColor(color)
			if wc.config.BarCornerRadius > 0 {
				b.DrawRoundedRect(rect, wc.config.BarCornerRadius)
			} else {
				b.FillRect(rect)
			}
			b.Pop()
		}

		wc.drawAxisBreak(p, rect)

		// Draw value label (with density-adaptive thinning)
		if wc.config.ShowValues {
			// Determine whether to show this label:
			// - Important bars (totals/subtotals) are always shown
			// - First and last bars are always shown
			// - Otherwise, show every Nth bar based on valueLabelStep
			showLabel := importantBars[i] || i == 0 || i == numPoints-1 || valueLabelStep <= 1 || i%valueLabelStep == 0

			if showLabel {
				wc.drawValueLabel(p, i, x, barTop, barBottom, isNarrow, isDense, labelled)
			}
		}

		// Store bar end for connector. prevRunningY is the screen-y of the
		// running total after this bar — used as the y-position for the
		// outgoing connector when the next bar is a delta, or for drawing
		// a connector at this bar's value level when this bar is a total.
		prevBarEnd = x + barWidth/2
		prevRunningY = plotArea.Y + yScale.Scale(running)
	}
}

// barSpan returns the vertical extent and color of the bar for point i, and
// the running total after it. Total bars run from the baseline to their
// value; deltas float from the previous running total.
func (wc *WaterfallChart) barSpan(i int, p WaterfallDataPoint, running, baseY float64, plotArea Rect, yScale *LinearScale) (barTop, barBottom float64, color Color, runningOut float64) {
	switch p.Type {
	case WaterfallTypeTotal, WaterfallTypeSubtotal:
		// Total bars extend from baseline to value
		barTop = plotArea.Y + yScale.Scale(p.Value)
		barBottom = baseY
		color = wc.config.TotalColor
		if p.Color != nil {
			color = *p.Color
		}
		running = p.Value

	default:
		// Increase/decrease bars are floating
		if i == 0 {
			// First bar: treat as starting value from baseline
			barTop = plotArea.Y + yScale.Scale(p.Value)
			barBottom = baseY
			if p.Value >= 0 {
				color = wc.config.IncreaseColor
			} else {
				color = wc.config.DecreaseColor
			}
			running = p.Value
		} else {
			prevRunning := running
			running += p.Value

			if p.Value >= 0 {
				// Positive: bar floats upward from previous running total
				barTop = plotArea.Y + yScale.Scale(running)
				barBottom = plotArea.Y + yScale.Scale(prevRunning)
				color = wc.config.IncreaseColor
			} else {
				// Negative: bar floats downward from previous running total
				barTop = plotArea.Y + yScale.Scale(prevRunning)
				barBottom = plotArea.Y + yScale.Scale(running)
				color = wc.config.DecreaseColor
			}
		}

		if p.Color != nil {
			color = *p.Color
		}
	}

	// Handle bar direction (ensure top < bottom)
	if barTop > barBottom {
		barTop, barBottom = barBottom, barTop
	}
	return barTop, barBottom, color, running
}

// drawValueLabel draws the value label of bar i above (or, for negative
// values, below) the bar.
func (wc *WaterfallChart) drawValueLabel(p WaterfallDataPoint, i int, x, barTop, barBottom float64, isNarrow, isDense, labelled bool) {
	b := wc.builder
	style := b.StyleGuide()
	b.Push()
	// Use smaller font for value labels on narrow/dense charts to prevent
	// labels from overlapping adjacent bars and connector lines.
	// SizeBody (11pt floor) ensures readability; SizeCaption (10pt floor)
	// for narrow/dense charts keeps labels legible without overlap.
	valueFontSize := style.Typography.SizeBody
	if isNarrow || isDense {
		valueFontSize = style.Typography.SizeCaption
	}
	if labelled {
		valueFontSize = labelledValueFont(style)
	}
	b.SetFontSize(valueFontSize)
	b.SetFontWeight(style.Typography.WeightNormal)
	// One weight rule: every value label, total or step, is set alike.

	label := TrueMinus(waterfallLabel(wc.config.ValueFmt.FormatOr(p.Value, wc.config.ValueFormat)))
	if p.Value > 0 && p.Type != WaterfallTypeTotal && p.Type != WaterfallTypeSubtotal && i > 0 {
		label = "+" + label
	}

	// Use larger spacing to avoid connector line overlap.
	// Connectors are drawn at bar edges, so we need extra padding.
	// At high density, increase clearance further since bars are
	// closer together and connectors span the full inter-bar gap.
	connectorClearance := wc.config.ConnectorWidth + style.Spacing.SM
	if isDense {
		connectorClearance += style.Spacing.XS
	}
	labelY := barTop - connectorClearance
	if p.Value < 0 {
		labelY = barBottom + valueFontSize + connectorClearance
	}

	// Clamp to canvas bounds to avoid clipping
	if labelY < valueFontSize+style.Spacing.XS {
		labelY = valueFontSize + style.Spacing.XS
	}
	if labelY > wc.config.Height-style.Spacing.XS {
		labelY = wc.config.Height - style.Spacing.XS
	}

	b.DrawText(label, x, labelY, TextAlignCenter, TextBaselineBottom)
	b.Pop()
}

// drawConnectorAdaptive draws a connector line between adjacent bars. When
// forceDash is true, connectors use a short dash pattern regardless of the
// config.ConnectorDash setting.
//
// `prevRunningY` is the screen-y of the running total *after* the previous
// bar. For delta-to-delta transitions this equals the current bar's start
// edge; we use it directly for total/subtotal transitions so the connector
// is drawn at the running-total level rather than skipped.
func (wc *WaterfallChart) drawConnectorAdaptive(prevX, currX, currTop, currBottom, prevRunningY float64, currPoint WaterfallDataPoint, forceDash bool) {
	b := wc.builder

	// Determine connector Y position based on bar types.
	var connectorY float64
	switch {
	case currPoint.Type == WaterfallTypeTotal || currPoint.Type == WaterfallTypeSubtotal:
		// Connect from the previous bar's running-total level into the
		// total/subtotal at the same y. For a subtotal, the running total
		// after the prior bar equals the subtotal's value by construction,
		// so this lands on the total's "near" value edge. If the user
		// supplied an absolute total that does NOT match the running sum,
		// skip the connector rather than draw a misleading line.
		var totalNearY float64
		if currPoint.Value >= 0 {
			totalNearY = currTop // bar grows up from baseline; value edge is the top
		} else {
			totalNearY = currBottom // bar grows down; value edge is the bottom
		}
		if math.Abs(prevRunningY-totalNearY) > 1 {
			return
		}
		connectorY = prevRunningY
	case currPoint.Value >= 0:
		// Positive delta: connect at the bottom of current bar (where it starts).
		connectorY = currBottom
	default:
		// Negative delta: connect at the top of current bar (where it starts).
		connectorY = currTop
	}

	b.Push()
	b.SetStrokeColor(wc.config.ConnectorColor)
	b.SetStrokeWidth(wc.config.ConnectorWidth)

	if wc.config.ConnectorDash || forceDash {
		b.SetDashes(3, 2)
	}

	b.DrawLine(prevX, connectorY, currX, connectorY)
	b.Pop()
}

// measureValueLabelWidth returns the widest value-label width at the given
// font size, used to decide whether bar value labels need thinning.
func (wc *WaterfallChart) measureValueLabelWidth(points []WaterfallDataPoint, fontSize float64) float64 {
	b := wc.builder
	b.Push()
	defer b.Pop()
	b.SetFontSize(fontSize)
	var maxW float64
	for i, p := range points {
		label := waterfallLabel(wc.config.ValueFmt.FormatOr(p.Value, wc.config.ValueFormat))
		if p.Value > 0 && p.Type != WaterfallTypeTotal && p.Type != WaterfallTypeSubtotal && i > 0 {
			label = "+" + label
		}
		w, _ := b.MeasureText(label)
		if w > maxW {
			maxW = w
		}
	}
	return maxW
}

// waterfallLabel drops the sign from a label that rounds to zero, so a tiny
// negative delta never reads "-0.0" (go-slide-creator-csclk.12).
func waterfallLabel(label string) string {
	if !strings.HasPrefix(label, "-") {
		return label
	}
	for _, r := range label {
		if r >= '1' && r <= '9' {
			return label
		}
	}
	return strings.TrimPrefix(label, "-")
}

// checkTotals records a finding for every total/subtotal whose authored value
// disagrees with the running sum of the bars before it beyond rounding: the
// chart draws the authored value, so the walk would silently not add up
// (go-slide-creator-csclk.11). A total that opens the walk has nothing to
// check against.
func (wc *WaterfallChart) checkTotals(points []WaterfallDataPoint) {
	var running float64
	for i, p := range points {
		switch p.Type {
		case WaterfallTypeTotal, WaterfallTypeSubtotal:
			if i > 0 {
				tol := 0.005 * math.Max(math.Abs(running), math.Abs(p.Value))
				if diff := p.Value - running; math.Abs(diff) > math.Max(tol, 1e-9) {
					wc.builder.AddFinding(Finding{
						Field:    fmt.Sprintf("points[%d].value", i),
						Code:     FindingWaterfallTotalMismatch,
						Message:  fmt.Sprintf("waterfall %s %q is %v but the bars before it sum to %v (off by %v); the bar is drawn at the authored value", p.Type, p.Label, p.Value, running, diff),
						Severity: "warning",
						Fix: &FixSuggestion{
							Kind:   FixKindReplaceValue,
							Params: map[string]any{"index": i, "authored": p.Value, "running_sum": running},
						},
					})
				}
			}
			running = p.Value
		default:
			if i == 0 {
				running = p.Value
			} else {
				running += p.Value
			}
		}
	}
}

// =============================================================================
// Waterfall Chart Diagram Type (for Registry)
// =============================================================================

// WaterfallDiagram implements the Diagram interface for waterfall charts.
type WaterfallDiagram struct{ BaseDiagram }

// Validate checks that the request data is valid for waterfall charts.
func (d *WaterfallDiagram) Validate(req *RequestEnvelope) error {
	if req.Data == nil {
		return fmt.Errorf("waterfall chart requires data. Expected format: {\"points\": [{\"label\": \"Revenue\", \"value\": 100}, {\"label\": \"Costs\", \"value\": -40}]}")
	}

	// Accept "labels" + "values" arrays as alternative to "points", but
	// never silently discard an unmatched category or value.
	if err := normalizeWaterfallData(req); err != nil {
		return err
	}

	// Check for points array
	pointsRaw, ok := req.Data["points"]
	if !ok {
		return fmt.Errorf("waterfall chart requires 'points' array in data. Expected format: {\"points\": [{\"label\": \"Revenue\", \"value\": 100}, {\"label\": \"Costs\", \"value\": -40, \"type\": \"negative\"}]} or {\"labels\": [\"Revenue\", \"Costs\"], \"values\": [100, -40]}")
	}

	// Accept multiple array types: []any (same as []interface{}), []map[string]any
	var pointsLen int
	switch p := pointsRaw.(type) {
	case []any:
		pointsLen = len(p)
	case []map[string]any:
		pointsLen = len(p)
	default:
		return fmt.Errorf("waterfall chart 'points' must be an array of objects, e.g. [{\"label\": \"Revenue\", \"value\": 100}, {\"label\": \"Costs\", \"value\": -40}]")
	}

	if pointsLen == 0 {
		return fmt.Errorf("waterfall chart requires at least one point, e.g. {\"points\": [{\"label\": \"Revenue\", \"value\": 100}]}")
	}
	_, err := parseWaterfallData(req)
	return err
}

// normalizeWaterfallData converts "labels" + "values" format to "points" format.
func normalizeWaterfallData(req *RequestEnvelope) error {
	if _, hasPoints := req.Data["points"]; hasPoints {
		return nil
	}
	labelsRaw, hasLabels := req.Data["labels"]
	valuesRaw, hasValues := req.Data["values"]
	if !hasLabels || !hasValues {
		return nil
	}
	labels, labelsOK := toStringSlice(labelsRaw)
	values, valuesOK := toFloat64Slice(valuesRaw)
	if !labelsOK || !valuesOK {
		return fmt.Errorf("waterfall chart labels must be strings and values must be numbers")
	}
	if len(labels) == 0 || len(values) == 0 {
		return fmt.Errorf("waterfall chart labels and values must be nonempty")
	}
	if len(labels) != len(values) {
		return fmt.Errorf("waterfall chart labels and values must have equal lengths (got %d labels, %d values)", len(labels), len(values))
	}
	points := make([]any, len(labels))
	for i := range labels {
		points[i] = map[string]any{
			"label": labels[i],
			"value": values[i],
		}
	}
	req.Data["points"] = points
	return nil
}

// Render generates an SVG document from the request envelope.
func (d *WaterfallDiagram) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder renders the diagram and returns both the builder and SVG document.
// This allows callers to generate PNG/PDF output from the same builder.
func (d *WaterfallDiagram) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	return RenderWithHelper(req, func(builder *SVGBuilder, req *RequestEnvelope) error {
		data, err := parseWaterfallData(req)
		if err != nil {
			return err
		}

		width, height := builder.Width(), builder.Height()
		config := DefaultWaterfallChartConfig(width, height)
		config.ValueFormatSpec = req.Style.ValueFormat
		// Waterfall charts ALWAYS show values by default - the numeric deltas are essential
		// to understanding the flow (e.g., Revenue → Net Income)
		// Note: DefaultWaterfallChartConfig sets ShowValues=true, so we keep that default
		config.ShowGrid = req.Style.ShowGrid
		// ShowLegend kept at default true; Draw only renders for multi-series.

		// Override hardcoded config colors with theme palette so diagrams
		// respect the active template's color scheme.
		// These are applied BEFORE user custom colors so that explicit
		// user-specified colors take priority over the theme defaults.
		// The deltas carry the story of a bridge: increases take accent1 and
		// decreases its tint, while the totals stand back in the neutral bar
		// grey (go-slide-creator-n978t).
		style := builder.StyleGuide()
		// The deltas' accent is the deck's highlight colour when one is set.
		palette := style.Palette.Clone()
		palette.Accent1 = palette.EmphasisOr(palette.Accent1)
		config.TotalColor = waterfallTotalInk(palette)
		config.IncreaseColor = palette.Accent1
		config.DecreaseColor = waterfallDecreaseInk(palette, config.TotalColor)
		// A bridge that only steps down has nothing to tell its decreases
		// apart from: they are the whole story and take the accent itself.
		if !waterfallHasIncrease(data.Points) {
			config.DecreaseColor = palette.Accent1
		}
		config.ConnectorColor = style.Palette.TextMuted

		// Apply custom colors if specified (overrides theme defaults)
		if colors, ok := req.Data["colors"].(map[string]any); ok {
			optColor(colors, "increase", &config.IncreaseColor)
			optColor(colors, "decrease", &config.DecreaseColor)
			optColor(colors, "total", &config.TotalColor)
		}

		chart := NewWaterfallChart(builder, config)
		if err := chart.Draw(data); err != nil {
			return err
		}
		return nil
	})
}

// waterfallHasIncrease reports whether any bar of the bridge is painted as an
// increase: a positive point that is not a total or subtotal.
func waterfallHasIncrease(points []WaterfallDataPoint) bool {
	for _, p := range points {
		if p.Type != WaterfallTypeTotal && p.Type != WaterfallTypeSubtotal && p.Value > 0 {
			return true
		}
	}
	return false
}

// parseWaterfallData parses the request data into WaterfallData.
// parseWaterfallPointType validates an explicit point type; "negative" is the
// backward-compatible spelling used in the public example.
func parseWaterfallPointType(rawType any, i int, label string) (WaterfallChartType, error) {
	typ, ok := rawType.(string)
	if !ok {
		return "", fmt.Errorf("waterfall point %d (%q) type must be a string", i, label)
	}
	t := WaterfallChartType(strings.ToLower(strings.TrimSpace(typ)))
	switch t {
	case WaterfallTypeIncrease, WaterfallTypeDecrease, WaterfallTypeTotal, WaterfallTypeSubtotal, "":
		return t, nil
	case "negative":
		return WaterfallTypeDecrease, nil
	default:
		return "", fmt.Errorf("waterfall point %d (%q) has invalid type %q; use increase, decrease, total, or subtotal", i, label, typ)
	}
}

// inferWaterfallPointType infers an unspecified type from the label or value.
func inferWaterfallPointType(label string, value float64) WaterfallChartType {
	lower := strings.ToLower(label)
	switch {
	case strings.Contains(lower, "subtotal") || strings.Contains(lower, "sub-total"):
		return WaterfallTypeSubtotal
	case strings.Contains(lower, "total"):
		return WaterfallTypeTotal
	case value >= 0:
		return WaterfallTypeIncrease
	default:
		return WaterfallTypeDecrease
	}
}

// DataSchema returns the data contract for waterfall charts.
func (d *WaterfallDiagram) DataSchema() *DataSchema {
	return diagramDataSchema("Waterfall / bridge chart", map[string]*DataSchema{
		"points": ArrayDataSchema("Bars in order", ObjectDataSchema("A bar", map[string]*DataSchema{
			"label": StringDataSchema("Bar label"),
			"value": NumberDataSchema("Delta (or total) value"),
			"type":  EnumDataSchema("Bar kind (default: inferred)", "increase", "decrease", "total", "subtotal"),
			"color": StringDataSchema("Hex color override"),
			"segments": ArrayDataSchema("Split the bar into named parts that sum to its value; the first part is drawn at the bottom in the bar colour, later parts in lighter tints", ObjectDataSchema("A part", map[string]*DataSchema{
				"name":  StringDataSchema("Part name, written inside the part when it is tall enough"),
				"value": NumberDataSchema("Part size (>= 0)"),
			}, []string{"value"}), 1),
		}, []string{"label", "value"}), 1),
		"annotations": annotationsFieldSchema(),
		"labels":      stringListSchema("Bar labels (with values, instead of points)"),
		"values":      ArrayDataSchema("Bar values (with labels)", NumberDataSchema("Value"), 0),
		"colors": ObjectDataSchema("Colors by bar kind", map[string]*DataSchema{
			"increase": StringDataSchema("Increase color"),
			"decrease": StringDataSchema("Decrease color"),
			"total":    StringDataSchema("Total color"),
		}, nil),
		"footnote": StringDataSchema("Footnote text"),
		"y_min":    NumberDataSchema("Value-axis minimum. Omitted, the axis starts at zero whenever no running total is negative — a bridge's totals are read as lengths from the baseline. Set it to zoom a bridge whose steps are small against its totals (a 485 → 528 walk); the chart then keeps its value axis so the truncated totals are visibly truncated, and a y_min that hides more than half of the smallest total reports chart.axis_not_zero. Rejected above the lowest running total (a bar would be cut) and must be below y_max; rounded down to the nearest tick."),
		"y_max":    NumberDataSchema("Value-axis maximum. Omitted, computed from the running totals with headroom. Rejected below the highest running total; rounded up to the nearest tick."),
	}, nil)
}

func parseWaterfallData(req *RequestEnvelope) (WaterfallData, error) {
	data := WaterfallData{
		Title:    req.Title,
		Subtitle: req.Subtitle,
	}

	// Parse points - handle multiple array types
	// Note: []any and []interface{} are the same type (any is alias for interface{})
	// but []map[string]any is a different type that needs separate handling
	pointsRaw := req.Data["points"]
	var points []any
	switch p := pointsRaw.(type) {
	case []any:
		points = p
	case []map[string]any:
		points = make([]any, len(p))
		for i, v := range p {
			points[i] = v
		}
	default:
		return data, fmt.Errorf("invalid points data")
	}

	data.Points = make([]WaterfallDataPoint, 0, len(points))

	for i, pRaw := range points {
		point := WaterfallDataPoint{}

		// Note: map[string]any and map[string]interface{} are the same type
		p, ok := pRaw.(map[string]any)
		if !ok {
			return data, fmt.Errorf("waterfall point %d must be an object", i)
		}

		label, ok := p["label"].(string)
		if !ok || strings.TrimSpace(label) == "" {
			return data, fmt.Errorf("waterfall point %d requires a nonempty string label", i)
		}
		point.Label = label
		value, ok := waterfallNumericValue(p["value"])
		if !ok || math.IsNaN(value) || math.IsInf(value, 0) {
			return data, fmt.Errorf("waterfall point %d (%q) requires a finite numeric value", i, label)
		}
		point.Value = value
		if rawType, exists := p["type"]; exists {
			typ, err := parseWaterfallPointType(rawType, i, label)
			if err != nil {
				return data, err
			}
			point.Type = typ
		}
		optColorPtr(p, &point.Color)
		segs, err := parseWaterfallSegments(p, i, label, value)
		if err != nil {
			return data, err
		}
		point.Segments = segs

		if point.Type == "" {
			point.Type = inferWaterfallPointType(point.Label, point.Value)
		}

		// The type sets the direction: a decrease always lowers the running
		// total and an increase raises it, whatever sign the value was
		// written with. {type: decrease, value: 5} draws a drop, not a +5 rise
		// (go-slide-creator-csclk.11).
		switch point.Type {
		case WaterfallTypeDecrease:
			point.Value = -math.Abs(point.Value)
		case WaterfallTypeIncrease:
			point.Value = math.Abs(point.Value)
		}

		data.Points = append(data.Points, point)
	}

	// Parse footnote
	opt(req.Data, "footnote", &data.Footnote)

	data.Annotations = extractAnnotations(req.Data)
	labels := make([]string, len(data.Points))
	for i, p := range data.Points {
		labels[i] = p.Label
	}
	if err := resolveCalloutCategories(data.Annotations, labels); err != nil {
		return data, err
	}

	// Authored value-axis bounds: they may zoom the axis but never cut a bar,
	// so y_min must sit at or below the lowest running total and y_max at or
	// above the highest (go-slide-creator-929jm).
	axis, err := parseAxisBounds(req.Data)
	if err != nil {
		return data, err
	}
	data.Axis = axis
	if axis.Min != nil || axis.Max != nil {
		if lo, hi, ok := waterfallRunningRange(data.Points); ok {
			if err := checkAxisBoundsCoverData(axis, lo, hi, "running total"); err != nil {
				return data, err
			}
		}
	}

	return data, nil
}

func waterfallNumericValue(raw any) (float64, bool) {
	switch n := raw.(type) {
	case float32:
		return float64(n), true
	case json.Number:
		v, err := n.Float64()
		return v, err == nil
	default:
		return toFloat64(raw)
	}
}

// =============================================================================
// Convenience Functions
// =============================================================================

// Utility to calculate absolute values from deltas
func calculateRunningTotals(points []WaterfallDataPoint) []float64 {
	totals := make([]float64, len(points))
	var running float64

	for i, p := range points {
		switch p.Type {
		case WaterfallTypeTotal, WaterfallTypeSubtotal:
			running = p.Value
		default:
			if i == 0 {
				running = p.Value
			} else {
				running += p.Value
			}
		}
		totals[i] = running
	}

	return totals
}

// waterfallValues flattens a waterfall's bar values, which is what its number
// format is derived from.
func waterfallValues(points []WaterfallDataPoint) []float64 {
	out := make([]float64, 0, len(points))
	for _, p := range points {
		out = append(out, p.Value)
	}
	return out
}
