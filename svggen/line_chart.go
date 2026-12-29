package svggen

import (
	"fmt"
	"math"
	"sort"
)

// =============================================================================
// Line Chart
// =============================================================================

// LineChartConfig holds configuration specific to line charts.
type LineChartConfig struct {
	ChartConfig

	// Smooth enables curved line interpolation.
	Smooth bool

	// Tension controls the smoothness (0-1).
	Tension float64

	// ShowMarkers enables markers at data points.
	ShowMarkers bool

	// MarkerSize is the marker size in points.
	MarkerSize float64

	// StrokeWidth is the line stroke width.
	StrokeWidth float64

	// FillArea fills the area under the line.
	FillArea bool

	// FillOpacity is the fill opacity (0-1).
	FillOpacity float64
}

// DefaultLineChartConfig returns default line chart configuration.
func DefaultLineChartConfig(width, height float64) LineChartConfig {
	return LineChartConfig{
		ChartConfig: DefaultChartConfig(width, height),
		Smooth:      false,
		Tension:     0.5,
		ShowMarkers: true,
		MarkerSize:  8,
		StrokeWidth: 3,
		FillArea:    false,
		FillOpacity: 0.2,
	}
}

// LineChart renders line charts.
type LineChart struct {
	builder *SVGBuilder
	config  LineChartConfig

	// xAxisCfg is the x-axis configuration drawAxes actually drew with; the
	// legend is placed below it (go-slide-creator-jp5d).
	xAxisCfg AxisConfig

	// labelled is set for one Draw when a single series carries a value on
	// every point: the gridlines and value-axis ticks would only repeat the
	// labels, so they go (go-slide-creator-oocqj).
	labelled bool
}

// NewLineChart creates a new line chart renderer.
func NewLineChart(builder *SVGBuilder, config LineChartConfig) *LineChart {
	return &LineChart{
		builder: builder,
		config:  config,
	}
}

// reserveDirectLabels decides whether the series are named at the line ends
// and grows the right margin to hold the names. It returns whether direct
// labels are on and the margin they took.
func (lc *LineChart) reserveDirectLabels(data ChartData) (directLabels bool, margin float64) {
	b := lc.builder
	style := b.StyleGuide()
	directLabels = useDirectLabels(lc.config.ChartConfig, len(data.Series))
	// A series highlight names its series at the line ends whatever their
	// count: the highlighted one in colour, the context ones in grey
	// (go-slide-creator-kbzu2).
	directLabels = lc.highlightDirectLabels(data, directLabels)
	if !directLabels {
		return false, 0
	}
	margin = measureDirectLabelMargin(b, style, data.Series)
	// Long series names at the line ends can take more of a narrow chart
	// than the plot keeps: in a half-width zone two 22-character names
	// left the plot 45% of the width and its x labels ran together. Past
	// lineDirectLabelMaxShare the names go to a legend instead
	// (go-slide-creator-dd817).
	if margin > lc.config.Width*lineDirectLabelMaxShare {
		lc.config.PreferDirectLabels = false
		lc.config.ShowLegend = true
		return false, 0
	}
	lc.config.MarginRight += margin
	return true, margin
}

// lineXAxis is the x scale of a line chart with what drawing it needs: the
// category labels (or none for a time or numeric axis) and the time scale when
// there is one.
type lineXAxis struct {
	scale      Scale
	timeScale  *TimeScale
	categories []string
	layout     XLabelLayout
	timeSeries bool
}

// buildXAxis picks the x scale of the chart, shrinking the plot for rotated or
// wrapped category labels.
func (lc *LineChart) buildXAxis(data ChartData, plotArea *Rect) lineXAxis {
	x := lineXAxis{categories: data.Categories, timeSeries: lc.hasTimeSeriesData(data)}

	// Adaptive x-axis label layout for categorical data
	if len(data.Categories) > 0 && !x.timeSeries {
		x.layout = adaptCategoryLabels(lc.builder, lc.config.ChartConfig, data.Categories, plotArea.W, plotArea.H)
		x.categories = x.layout.Categories
		if x.layout.ExtraBottomMargin > 0 {
			plotArea.H -= x.layout.ExtraBottomMargin
		}
	}
	lc.fitPlotUnderLabels(lc.builder.StyleGuide(), plotArea)

	switch {
	case len(x.categories) > 0 && !x.timeSeries:
		cs := NewCategoricalScale(x.categories)
		cs.SetRangeCategorical(0, plotArea.W)
		x.scale = cs
	case x.timeSeries:
		tMin, tMax := lc.calculateTimeDomain(data)
		x.timeScale = NewTimeScale(tMin, tMax)
		x.timeScale.SetRangeTime(0, plotArea.W)
		x.scale = x.timeScale
	default:
		xMin, xMax := lc.calculateXDomain(data)
		ls := NewLinearScale(xMin, xMax)
		ls.SetRangeLinear(0, plotArea.W)
		x.scale = ls
	}
	return x
}

// Draw renders the line chart.
func (lc *LineChart) Draw(data ChartData) error {
	if len(data.Series) == 0 {
		return fmt.Errorf("line chart requires at least one series")
	}

	b := lc.builder
	style := b.StyleGuide()
	colors := resolveColors(lc.config.Colors, style, len(data.Series))
	colors = seriesHighlightColors(emphasisPalette(style.Palette, lc.config.Colors), colors, data)

	b.CheckChartCapacity(len(data.Series), len(data.Categories))

	// Reserve horizontal space on the right for inline series labels when
	// direct labels are active so the labels (drawn at the line end) fit
	// inside the SVG viewport instead of being clipped.
	directLabels, directLabelMargin := lc.reserveDirectLabels(data)

	// Calculate y-axis domain early so we can probe label widths and grow
	// MarginLeft before layout if labels would clip into the title/legend area.
	lc.config.ResolveValueFormatter(chartDataValues(data), true)

	yMin, yMax := lc.calculateYDomain(data)
	lc.prepareValueAxis(yMin, yMax, len(data.Series))
	if lc.config.FillArea && data.Axis.zoomed() {
		if smallest, label, ok := smallestBaselineBar(data); ok {
			reportAxisNotZero(b, data.Axis, smallest, label, "area_chart")
		}
	}

	// Calculate layout (shared across Cartesian chart types)
	layout := ComputeCartesianLayout(lc.config.ChartConfig, style, data.Title, data.Subtitle, data.Footnote, len(data.Series))
	plotArea := layout.PlotArea
	legendHeight := layout.LegendHeight

	// Refine legend height so multi-row legends aren't clipped.
	if lc.config.ShowLegend && !directLabels {
		refineLegendHeightFitted(b, style, data.Series, &plotArea, &legendHeight, lc.config.ForceLegendSingleSeries)
	}

	x := lc.buildXAxis(data, &plotArea)
	xScale := x.scale

	yScale := NewLinearScale(yMin, yMax)
	yScale.SetRangeLinear(plotArea.H, 0)
	yScale.Nice(true)
	lc.reportFlatRange(data, yScale)

	// Draw grid (horizontal + optional vertical per chart_style override)
	if lc.config.ShowGrid && !lc.labelled {
		DrawCartesianGridWithVerticals(b, plotArea, yScale, xScale, lc.config.ShowVerticalGrid)
	}

	// Draw axes
	if lc.config.ShowAxes {
		lc.drawAxes(plotArea, xScale, yScale, x.layout)
	}

	// Emit tick-thinned finding if time scale ticks were decimated.
	if x.timeScale != nil {
		if thinned, orig, kept := x.timeScale.WasThinned(); thinned {
			b.AddFinding(Finding{
				Field:    "x_axis.ticks",
				Code:     FindingTickThinned,
				Message:  fmt.Sprintf("time-axis ticks thinned from %d to %d to prevent overlap", orig, kept),
				Severity: "info",
				Fix: &FixSuggestion{
					Kind:   FixKindReduceItems,
					Params: map[string]any{"original_count": orig, "kept_count": kept},
				},
			})
		}
	}

	// Draw lines using the original categorical-scale keys. Axis display
	// labels may be shortened independently.
	drawData := data
	if len(x.categories) > 0 && !x.timeSeries {
		drawData.Categories = x.categories
	}
	DrawAnnotationBands(b, data.Annotations, plotArea, xScale, yScale)
	lc.drawLines(drawData, plotArea, xScale, yScale, colors)

	// Draw annotations (reference lines, trendlines, callouts)
	if len(data.Annotations) > 0 {
		if cats, ok := xScale.(*CategoricalScale); ok {
			b.calloutSegments = lineCalloutSegments(plotArea, cats, yScale, drawData)
		}
		err := DrawAnnotations(b, data.Annotations, plotArea, xScale, yScale, data, colors)
		b.calloutSegments = nil
		if err != nil {
			return err
		}
	}

	// Draw title
	drawChartHeader(b, lc.config.Width, lc.config.ShowTitle, data.Title, data.Subtitle)

	// Draw legend or inline direct labels.
	lc.drawLegendOrDirectLabels(lineKey{directLabels: directLabels, style: style, data: drawData, plotArea: plotArea, xScale: xScale, yScale: yScale, legendHeight: legendHeight, colors: colors, marginRight: directLabelMargin})

	drawChartFootnote(b, lc.config.Width, lc.config.Height, data.Footnote, layout.FooterHeight)

	return nil
}

// lineDirectLabelMaxShare is the largest share of the chart width the direct
// series labels of a line / area chart may reserve at the right edge.
const lineDirectLabelMaxShare = 0.28

// highlightDirectLabels turns direct labels on (and the legend off) for a
// series highlight, which names its series at the line ends whatever their
// count (go-slide-creator-kbzu2).
func (lc *LineChart) highlightDirectLabels(data ChartData, directLabels bool) bool {
	if lc.config.PreferDirectLabels && data.SeriesHighlightSet && len(data.Series) > 1 {
		lc.config.ShowLegend = false
		return true
	}
	return directLabels
}

// prepareValueAxis decides the labelled layout: a single labelled series
// drops its value axis, so its left gutter shrinks; otherwise the gutter grows
// to fit the y tick labels.
func (lc *LineChart) prepareValueAxis(yMin, yMax float64, seriesCount int) {
	// A zoomed axis (yMin above zero, which only an authored y_min produces)
	// keeps its ticks so the truncation is visible (go-slide-creator-929jm).
	lc.labelled = lc.config.ShowValues && seriesCount == 1 && yMin <= 0
	if !lc.labelled {
		EnsureYAxisFits(lc.builder, &lc.config.ChartConfig, yMin, yMax)
		return
	}
	if lc.config.YAxisTitle == "" && lc.config.MarginRight < lc.config.MarginLeft {
		lc.config.MarginLeft = lc.config.MarginRight
	}
}

// lineKey is what naming the series of a line chart needs: the drawn plot, its
// scales, the colours and the right margin the end labels reserved.
type lineKey struct {
	directLabels bool
	style        *StyleGuide
	data         ChartData
	plotArea     Rect
	xScale       Scale
	yScale       *LinearScale
	legendHeight float64
	colors       []Color
	marginRight  float64
}

// drawLegendOrDirectLabels routes to either the legend renderer or the
// inline direct-label renderer for line/area charts. Centralises the branch
// so LineChart.Draw stays at one decision call site and the cyclomatic
// complexity budget holds.
func (lc *LineChart) drawLegendOrDirectLabels(k lineKey) {
	b := lc.builder
	directLabels, style, data, plotArea, xScale, yScale := k.directLabels, k.style, k.data, k.plotArea, k.xScale, k.yScale
	legendHeight, colors, marginRight := k.legendHeight, k.colors, k.marginRight

	if directLabels {
		labelColors := seriesLabelColors(style.Palette, colors, data)
		if drawLineDirectSeriesLabels(b, style, data, plotArea, xScale, yScale, labelColors, marginRight) {
			return
		}
		// With a highlight, the names that matter are the highlighted ones:
		// label those alone rather than fall back to a legend.
		if data.SeriesHighlightSet {
			only, onlyColors := highlightedOnly(data, labelColors)
			if drawLineDirectSeriesLabels(b, style, only, plotArea, xScale, yScale, onlyColors, marginRight) {
				return
			}
		}
		// The end labels could not be stacked inside the plot without
		// overlapping, so the series are named in a legend instead — an
		// illegible blob at the right edge is worse than a legend
		// (go-slide-creator-lntx).
		b.AddFinding(Finding{
			Code:     FindingOverflowSuppressed,
			Message:  fmt.Sprintf("direct series labels suppressed — %d series end too close together to label inline; a legend is drawn instead", len(data.Series)),
			Severity: "info",
			Fix: &FixSuggestion{
				Kind:   FixKindReduceItems,
				Params: map[string]any{"series": len(data.Series)},
			},
		})
	}
	if !lc.config.ShowLegend {
		return
	}
	if len(data.Series) <= 1 && !lc.config.ForceLegendSingleSeries {
		return
	}

	items := make([]LegendItem, len(data.Series))
	for i, series := range data.Series {
		items[i] = LegendItem{
			Label: series.Name,
			Color: colors[i%len(colors)],
		}
		if series.Color != nil {
			items[i].Color = *series.Color
		}
	}
	legendConfig := FitLegendConfig(b, style, items, plotArea.W)
	legendConfig.MarkerShape = LegendMarkerLine

	legend := NewLegend(b, legendConfig)
	legend.SetItems(items)

	legendBounds := Rect{
		X: plotArea.X,
		Y: plotArea.Y + plotArea.H + XAxisFooterHeight(style, resolvedXAxis(lc.xAxisCfg, lc.config.XAxisTitle)),
		W: plotArea.W,
		H: legendHeight,
	}
	legend.Draw(legendBounds)
}

// measureDirectLabelMargin returns the right-margin extra space required to
// fit inline series labels (drawn at the end of each line) without clipping.
// Sized off the widest series name plus a small gap. Caller adds this to
// config.MarginRight before computing the cartesian layout.
func measureDirectLabelMargin(b *SVGBuilder, style *StyleGuide, series []ChartSeries) float64 {
	if len(series) == 0 {
		return 0
	}
	b.Push()
	b.SetFontSize(style.Typography.SizeSmall)
	var maxW float64
	for _, s := range series {
		w, _ := b.MeasureText(s.Name)
		if w > maxW {
			maxW = w
		}
	}
	b.Pop()
	return maxW*1.1 + style.Spacing.SM
}

// drawLineDirectSeriesLabels draws inline series labels at the rightmost
// data point of each line, in the series color. Used in place of a legend
// when the series count is in the direct-label window.
func drawLineDirectSeriesLabels(b *SVGBuilder, style *StyleGuide, data ChartData, plotArea Rect, xScale Scale, yScale *LinearScale, colors []Color, marginRight float64) bool {
	if len(data.Series) == 0 {
		return true
	}

	labels := lineEndLabels(data, plotArea, xScale, yScale, colors)
	if len(labels) == 0 {
		return true
	}

	// Minimum vertical distance between two label baselines. Anything closer
	// and the glyphs touch.
	lineH := style.Typography.SizeSmall * lineLabelLineHeight
	if !stackLineEndLabels(labels, plotArea, lineH) {
		return false
	}

	b.Push()
	b.SetFontSize(style.Typography.SizeSmall)
	b.SetFontWeight(style.Typography.WeightMedium)

	maxLabelX := plotArea.X + plotArea.W + marginRight
	for _, l := range labels {
		labelX := math.Min(l.x+style.Spacing.XS, maxLabelX)

		// A label that had to move needs a leader back to its own line, or the
		// reader cannot tell which series it names.
		if math.Abs(l.labelY-l.y) > lineLabelLeaderMinShift {
			b.SetStrokeColor(l.color.WithAlpha(lineLabelLeaderAlpha))
			b.SetStrokeWidth(style.Strokes.WidthThin)
			b.DrawLine(l.x, l.y, labelX-style.Spacing.XS/2, l.labelY)
		}

		b.SetTextColor(directLabelInk(style.Palette, l.color))
		b.DrawText(l.name, labelX, l.labelY, TextAlignLeft, TextBaselineMiddle)
	}

	b.Pop()
	return true
}

// directLabelInk is the text colour of a direct series label: the series
// colour when it reads as small text on the chart background (WCAG AA 4.5:1),
// otherwise the least-darkened (or lightened) shade of it that does. A
// template's series colour is chosen for a stroke, not for text: p-style's
// #D89060 label read at 2.6:1 on white (go-slide-creator-vi6uq). The shade
// keeps the series hue, and the line and any leader keep the original colour.
func directLabelInk(p *Palette, c Color) Color {
	bg := p.Background
	if bg.A < 1 {
		bg = bg.BlendOver(Color{R: 255, G: 255, B: 255, A: 1})
	}
	return EnsureContrast(c, bg, WCAGAANormal)
}

const (
	// lineLabelLineHeight is the minimum baseline-to-baseline distance between
	// two direct series labels, as a multiple of the label font size.
	lineLabelLineHeight = 1.45
	// lineLabelLeaderMinShift is how far a label must move from its line's
	// endpoint before a leader line is drawn back to it (points).
	lineLabelLeaderMinShift = 1.5
	// lineLabelLeaderAlpha keeps the leader quieter than the line it points at.
	lineLabelLeaderAlpha = 0.45
)

// lineEndLabel is one series' direct label: where its line ends, and where the
// label ends up after de-collision.
type lineEndLabel struct {
	name   string
	color  Color
	x, y   float64
	labelY float64
}

// lineEndLabels collects the rightmost drawable point of each series.
func lineEndLabels(data ChartData, plotArea Rect, xScale Scale, yScale *LinearScale, colors []Color) []*lineEndLabel {
	out := make([]*lineEndLabel, 0, len(data.Series))
	for i, series := range data.Series {
		if len(series.Values) == 0 {
			continue
		}
		var lastX, lastY float64
		found := false
		for idx, v := range series.Values {
			x, ok := lineLabelPointX(series, data, idx, plotArea, xScale)
			if !ok || math.IsNaN(v) {
				continue
			}
			// A stacked band is named at its own middle, not on its upper
			// boundary where the next band begins.
			if idx < len(series.labelValues) {
				v -= series.labelValues[idx] / 2
			}
			lastX, lastY = x, plotArea.Y+yScale.Scale(v)
			found = true
		}
		if !found {
			continue
		}
		color := colors[i%len(colors)]
		if series.Color != nil {
			color = *series.Color
		}
		out = append(out, &lineEndLabel{name: series.Name, color: color, x: lastX, y: lastY, labelY: lastY})
	}
	return out
}

// lineLabelPointX resolves the x coordinate of one data point under whichever
// scale the chart uses.
func lineLabelPointX(series ChartSeries, data ChartData, idx int, plotArea Rect, xScale Scale) (float64, bool) {
	switch xs := xScale.(type) {
	case *CategoricalScale:
		if idx >= len(data.Categories) {
			return 0, false
		}
		return plotArea.X + xs.Scale(data.Categories[idx]), true
	case *LinearScale:
		if idx < len(series.XValues) {
			return xs.Scale(series.XValues[idx]), true
		}
		return xs.Scale(float64(idx)), true
	case *TimeScale:
		timeValues, err := series.GetTimeValues()
		if err != nil || idx >= len(timeValues) {
			return 0, false
		}
		return xs.Scale(timeValues[idx]), true
	}
	return 0, false
}

// stackLineEndLabels pushes labels apart so consecutive baselines are at least
// lineH apart, keeping the stack inside the plot area. It reports false when
// the labels cannot fit at all, in which case the caller draws a legend.
//
// Three series ending at 43, 44 and 44 drew all three names on top of each
// other — one illegible blob at the right edge, with nothing to say so
// (go-slide-creator-lntx).
func stackLineEndLabels(labels []*lineEndLabel, plotArea Rect, lineH float64) bool {
	if len(labels) == 0 {
		return true
	}
	if float64(len(labels))*lineH > plotArea.H {
		return false
	}

	sort.Slice(labels, func(i, j int) bool { return labels[i].y < labels[j].y })

	// Downward pass: no label may sit closer than lineH to the one above it.
	labels[0].labelY = math.Max(labels[0].y, plotArea.Y+lineH/2)
	for i := 1; i < len(labels); i++ {
		labels[i].labelY = math.Max(labels[i].y, labels[i-1].labelY+lineH)
	}

	// Upward pass: if the stack overran the bottom, push it back up. The
	// capacity check above guarantees it now fits.
	if bottom := plotArea.Y + plotArea.H - lineH/2; labels[len(labels)-1].labelY > bottom {
		labels[len(labels)-1].labelY = bottom
		for i := len(labels) - 2; i >= 0; i-- {
			labels[i].labelY = math.Min(labels[i].labelY, labels[i+1].labelY-lineH)
		}
	}
	return true
}

// calculateXDomain calculates the x-axis domain for linear scales.
func (lc *LineChart) calculateXDomain(data ChartData) (min, max float64) {
	if len(data.Series) == 0 || len(data.Series[0].XValues) == 0 {
		return 0, 1
	}

	min = data.Series[0].XValues[0]
	max = data.Series[0].XValues[0]

	for _, series := range data.Series {
		for _, v := range series.XValues {
			if v < min {
				min = v
			}
			if v > max {
				max = v
			}
		}
	}

	return min, max
}

// calculateYDomain calculates the y-axis domain.
// Returns tight bounds with minimal padding; the caller applies Nice() on the
// scale which rounds to clean tick-aligned boundaries, providing natural headroom.
func (lc *LineChart) calculateYDomain(data ChartData) (min, max float64) {
	if len(data.Series) == 0 || len(data.Series[0].Values) == 0 {
		return 0, 1
	}

	min, max = math.Inf(1), math.Inf(-1)

	for _, series := range data.Series {
		for _, v := range series.Values {
			if math.IsNaN(v) {
				continue // a null: the line has a gap here
			}
			if v < min {
				min = v
			}
			if v > max {
				max = v
			}
		}
	}

	// The axis starts at zero whenever no value is negative. A filled mark is
	// read against the axis: the band's area IS the claim, and on a stacked
	// area the bands are a part-to-whole (go-slide-creator-6wfe). A line
	// zoomed onto its own range exaggerates the trend the same way — counts
	// of 11 / 9 / 7 on an axis starting at 2 read as a collapse — so lines
	// baseline at zero too; an author who wants a zoomed axis (an index
	// around 100) sets data.y_min (go-slide-creator-929jm). This runs before
	// the constant-data case below so a flat series (e.g. [40,40,40]) still
	// baselines at zero (go-slide-creator-s1uvj.34).
	if min >= 0 {
		min = 0
	}
	if lc.config.FillArea {
		max = math.Max(0, max)
	}

	// Handle degenerate case where all values are identical.
	if min == max {
		if min == 0 {
			return data.Axis.apply(0, 1)
		}
		// Provide a small range around the single value.
		offset := math.Abs(min) * 0.1
		if offset == 0 {
			offset = 1
		}
		return data.Axis.apply(min-offset, max+offset)
	}

	// Add small top padding (~5%) so the highest data point doesn't touch
	// the axis boundary. Nice() will round this to a clean tick value.
	span := max - min
	max += span * 0.05

	// Authored data.y_min / data.y_max win; extractChartData has already
	// rejected bounds that would clip the series.
	return data.Axis.apply(min, max)
}

// hasTimeSeriesData checks if any series contains time-series data.
func (lc *LineChart) hasTimeSeriesData(data ChartData) bool {
	for _, series := range data.Series {
		if series.HasTimeData() {
			return true
		}
	}
	return false
}

// calculateTimeDomain calculates the time domain from all series.
func (lc *LineChart) calculateTimeDomain(data ChartData) (min, max int64) {
	initialized := false

	for seriesIdx, series := range data.Series {
		timeValues, err := series.GetTimeValues()
		if err != nil {
			lc.builder.AddFinding(Finding{
				Field:    fmt.Sprintf("data.series[%d].time_strings", seriesIdx),
				Code:     FindingInvalidTimeFormat,
				Message:  fmt.Sprintf("time series %d has unparseable time values: %v", seriesIdx, err),
				Severity: "warning",
				Fix: &FixSuggestion{
					Kind:   FixKindReplaceValue,
					Params: map[string]any{"series_index": seriesIdx, "error": err.Error()},
				},
			})
			continue
		}
		if len(timeValues) == 0 {
			continue
		}

		for _, ts := range timeValues {
			if !initialized {
				min = ts
				max = ts
				initialized = true
			} else {
				if ts < min {
					min = ts
				}
				if ts > max {
					max = ts
				}
			}
		}
	}

	if !initialized {
		return 0, 86400 // Default to 1 day span
	}

	return min, max
}

// drawAxes draws the chart axes.
func (lc *LineChart) drawAxes(plotArea Rect, xScale Scale, yScale *LinearScale, xLayout XLabelLayout) {
	b := lc.builder

	// X axis
	xAxisConfig := DefaultAxisConfig(AxisPositionBottom)
	xAxisConfig.Title = lc.config.XAxisTitle

	switch xs := xScale.(type) {
	case *CategoricalScale:
		// Apply adaptive font size and rotation from AdaptXLabels. Nominal
		// categories always use LabelStep=1; AxisConfig owns pivot geometry.
		xAxisConfig.FontSize = xLayout.FontSize
		xAxisConfig.LabelRotation = xLayout.Rotation
		xAxisConfig.LabelStep = xLayout.LabelStep
		xAxisConfig.DisplayLabels = xLayout.DisplayLabels
		xAxisConfig.ExtraLabelHeight = xLayout.ExtraBottomMargin
		xAxisConfig.LineSpan = plotArea.W

		xAxis := NewAxis(b, xAxisConfig)
		xAxis.DrawCategoricalAxis(xs, plotArea.X, plotArea.Y+plotArea.H)
	case *LinearScale:
		xAxis := NewAxis(b, xAxisConfig)
		xAxis.DrawLinearAxis(xs, plotArea.X, plotArea.Y+plotArea.H)
	case *TimeScale:
		xAxis := NewAxis(b, xAxisConfig)
		xAxis.DrawTimeAxis(xs, plotArea.X, plotArea.Y+plotArea.H)
	}
	lc.xAxisCfg = xAxisConfig

	// Y axis (shared); a labelled line keeps only an authored title.
	if lc.labelled {
		drawYAxisTitleOnly(b, plotArea, yScale, lc.config.YAxisTitle, lc.config.ValueFmt)
		return
	}
	DrawCartesianYAxis(b, plotArea, yScale, lc.config.YAxisTitle, lc.config.ValueFmt)
}

// drawLines draws the line series.
func (lc *LineChart) drawLines(data ChartData, plotArea Rect, xScale Scale, yScale *LinearScale, colors []Color) {
	b := lc.builder

	// A filled band is measured from zero, not from the plot's bottom edge:
	// when a value is negative the domain reaches down to the minimum, so the
	// bottom edge is not zero (go-slide-creator-7it5s). The zero level is
	// drawn when the domain spans it.
	baseY := plotArea.Y + plotArea.H
	zeroScale := NewLinearScale(yScale.domainMin, yScale.domainMax)
	zeroScale.SetRangeLinear(plotArea.Y+plotArea.H, plotArea.Y)
	if yScale.domainMin < 0 {
		zeroV := math.Min(0, yScale.domainMax)
		baseY = zeroScale.Scale(zeroV)
		if yScale.domainMax > 0 {
			b.Push()
			b.SetStrokeColor(b.style.Palette.TextSecondary).SetStrokeWidth(0.75)
			b.DrawLine(plotArea.X, baseY, plotArea.X+plotArea.W, baseY)
			b.Pop()
		}
	}

	// Show enough decimals for the labels to be distinct (go-slide-creator-66qb).
	lineValueFormat := autoValueFormat(lc.config.ValueFormat, chartDataValues(data))

	// Context series first, so a highlighted series is painted on top.
	order := seriesDrawOrder(data)
	// Several filled areas are opaque and painted tallest first, so each
	// stays its own colour and the lower series sit in front.
	opaqueAreas := lc.config.FillArea && len(data.Series) > 1
	if opaqueAreas {
		order = areaDrawOrder(data)
	}
	for _, seriesIdx := range order {
		series := data.Series[seriesIdx]
		lineConfig := lc.seriesLineConfig(data, series, seriesIdx, colors, lineValueFormat, opaqueAreas)

		ls := NewLineSeries(b, lineConfig)

		adjustedYScale := NewLinearScale(yScale.domainMin, yScale.domainMax)
		adjustedYScale.SetRangeLinear(plotArea.Y+plotArea.H, plotArea.Y)

		lc.drawSeriesOnScale(ls, xScale, data, series, seriesIdx, plotArea, adjustedYScale, baseY)
	}
}

// seriesLineConfig is the line configuration of one series: the chart's own
// settings, a grey context line when another series is highlighted, and the
// series' own colour when it has one.
func (lc *LineChart) seriesLineConfig(data ChartData, series ChartSeries, seriesIdx int, colors []Color, lineValueFormat string, opaqueAreas bool) LineSeriesConfig {
	emphasised := seriesHighlighted(data, seriesIdx)
	lineConfig := DefaultLineSeriesConfig()
	lineConfig.FillOpaque = opaqueAreas
	lineConfig.Color = colors[seriesIdx%len(colors)]
	lineConfig.MarkerFillColor = lineConfig.Color
	lineConfig.StrokeWidth = lc.config.StrokeWidth
	lineConfig.ShowMarkers = lc.config.ShowMarkers
	if !emphasised {
		// Grey context: a thin line without markers or values.
		lineConfig.StrokeWidth = contextStrokeWidth(lc.config.StrokeWidth)
		lineConfig.ShowMarkers = false
	}
	lineConfig.MarkerSize = lc.config.MarkerSize
	lineConfig.Smooth = lc.config.Smooth
	lineConfig.Tension = lc.config.Tension
	lineConfig.FillArea = lc.config.FillArea
	lineConfig.FillColor = colors[seriesIdx%len(colors)]
	lineConfig.FillOpacity = lc.config.FillOpacity
	lineConfig.ShowValues = lc.config.ShowValues && emphasised
	lineConfig.ValueFormat = lineValueFormat
	lineConfig.ValueFmt = lc.config.ValueFmt

	lineConfig.DashPattern = lineStylePattern(series.LineStyle)
	if series.Color != nil {
		lineConfig.Color = *series.Color
		lineConfig.FillColor = *series.Color
		lineConfig.MarkerFillColor = *series.Color
	}
	return lineConfig
}

// drawSeriesOnScale draws one series with the plot-area scales its x scale
// calls for: categories, timestamps or numbers.
func (lc *LineChart) drawSeriesOnScale(ls *LineSeries, xScale Scale, data ChartData, series ChartSeries, seriesIdx int, plotArea Rect, adjustedYScale *LinearScale, baseY float64) {
	b := lc.builder
	// Create adjusted scales for plot area based on scale type
	switch xScale.(type) {
	case *CategoricalScale:
		points := make([]DataPoint, len(series.Values))
		for i, v := range series.Values {
			cat := data.Categories[i%len(data.Categories)]
			points[i] = DataPoint{
				XCategory: cat,
				Y:         v,
			}
		}

		adjustedXScale := NewCategoricalScale(data.Categories)
		adjustedXScale.SetRangeCategorical(plotArea.X, plotArea.X+plotArea.W)

		setLabelValues(points, series.labelValues)
		ls.DrawCategorical(points, adjustedXScale, adjustedYScale, baseY)

	case *TimeScale:
		// Handle time-series data
		timeValues, err := series.GetTimeValues()
		if err != nil {
			b.AddFinding(Finding{
				Field:    fmt.Sprintf("data.series[%d].time_strings", seriesIdx),
				Code:     FindingInvalidTimeFormat,
				Message:  fmt.Sprintf("time series %d skipped — unparseable time values: %v", seriesIdx, err),
				Severity: "warning",
				Fix: &FixSuggestion{
					Kind:   FixKindReplaceValue,
					Params: map[string]any{"series_index": seriesIdx, "error": err.Error()},
				},
			})
			return
		}
		if len(timeValues) == 0 {
			return
		}

		points := make([]DataPoint, len(series.Values))
		for i, v := range series.Values {
			ts := int64(0)
			if i < len(timeValues) {
				ts = timeValues[i]
			}
			points[i] = DataPoint{
				X: float64(ts), // Store timestamp as X for linear drawing
				Y: v,
			}
		}

		tMin, tMax := lc.calculateTimeDomain(data)
		// Convert time scale to linear for drawing (X is now timestamp)
		adjustedXScale := NewLinearScale(float64(tMin), float64(tMax))
		adjustedXScale.SetRangeLinear(plotArea.X, plotArea.X+plotArea.W)

		setLabelValues(points, series.labelValues)
		ls.DrawLinear(points, adjustedXScale, adjustedYScale, baseY)

	case *LinearScale:
		points := make([]DataPoint, len(series.Values))
		for i, v := range series.Values {
			x := 0.0
			if i < len(series.XValues) {
				x = series.XValues[i]
			} else {
				x = float64(i)
			}
			points[i] = DataPoint{
				X: x,
				Y: v,
			}
		}

		xMin, xMax := lc.calculateXDomain(data)
		adjustedXScale := NewLinearScale(xMin, xMax)
		adjustedXScale.SetRangeLinear(plotArea.X, plotArea.X+plotArea.W)

		setLabelValues(points, series.labelValues)
		ls.DrawLinear(points, adjustedXScale, adjustedYScale, baseY)
	}
}

// setLabelValues records a series' label values on its plotted points, so the
// value labels show them instead of the plotted Y (go-slide-creator-b7qqg.18).
func setLabelValues(points []DataPoint, labelValues []float64) {
	for i := range points {
		if i < len(labelValues) {
			points[i].Value = labelValues[i]
			points[i].hasValue = true
		}
	}
}

// areaDrawOrder lists series indices by descending peak value (ties keep the
// authored order), the paint order of opaque overlapping areas.
func areaDrawOrder(data ChartData) []int {
	order := make([]int, len(data.Series))
	peak := make([]float64, len(data.Series))
	for i, s := range data.Series {
		order[i] = i
		peak[i] = math.Inf(-1)
		for _, v := range s.Values {
			if !math.IsNaN(v) && v > peak[i] {
				peak[i] = v
			}
		}
	}
	sort.SliceStable(order, func(a, b int) bool { return peak[order[a]] > peak[order[b]] })
	return order
}

func (lc *LineChart) reportFlatRange(data ChartData, scale *LinearScale) {
	if !lc.config.FillArea {
		reportFlatLineRange(lc.builder, data, scale)
	}
}
