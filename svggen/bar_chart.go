package svggen

import (
	"fmt"
	"math"
	"slices"
)

// =============================================================================
// Bar Chart
// =============================================================================

// BarChartConfig holds configuration specific to bar charts.
type BarChartConfig struct {
	ChartConfig

	// Horizontal renders bars horizontally.
	Horizontal bool

	// Stacked stacks series on top of each other.
	Stacked bool

	// BarPadding is the padding between bars (0-1).
	BarPadding float64

	// GroupPadding is the padding between bar groups (0-1).
	GroupPadding float64

	// CornerRadius rounds bar corners.
	CornerRadius float64
}

// DefaultBarChartConfig returns default bar chart configuration.
func DefaultBarChartConfig(width, height float64) BarChartConfig {
	return BarChartConfig{
		ChartConfig:  DefaultChartConfig(width, height),
		Horizontal:   false,
		Stacked:      false,
		BarPadding:   0.1,
		GroupPadding: 0.2,
		CornerRadius: 0,
	}
}

// BarChart renders bar charts.
type BarChart struct {
	builder  *SVGBuilder
	config   BarChartConfig
	logScale *LogScale // non-nil only for an explicitly requested log axis

	// hbarRuleXs are the x positions of a horizontal chart's reference
	// rules; a value label that would sit on one moves past it.
	hbarRuleXs []float64

	// xDisplayLabels holds wrapped x-axis tick text from AdaptXLabels
	// (nil when labels are drawn verbatim).
	xDisplayLabels []string

	// xExtraLabelH is the height the wrapped or rotated category labels take
	// below the one line the axis budgets, so the legend and the axis title
	// are drawn under them and not through them.
	xExtraLabelH float64

	// xAxisCfg is the x-axis configuration drawAxes actually drew with. The
	// legend is placed below everything that config draws, so the two cannot
	// overprint (go-slide-creator-jp5d).
	xAxisCfg AxisConfig

	// labelledMode is set for one Draw when every bar carries its value label:
	// no value axis or gridlines, a thin baseline, 60%-of-slot bars.
	labelledMode bool

	// yScaleForLabels is the linear value scale of the current Draw, kept for
	// the stacked direct labels (nil on a log axis).
	yScaleForLabels *LinearScale

	// Value-label text boxes belonging to this render, used by the geometry guard.
	groupedValueBoxes []int
	groupedTextStart  int
}

// applyLabelledMode switches the chart to its labelled layout when every bar
// shows its value on a linear axis: the value axis and gridlines would only
// repeat the labels, so they go, the left gutter they needed shrinks, and the
// bars narrow to labelledBarSlotShare of their category slot
// (go-slide-creator-sdxii). Draw restores the config afterwards. A chart whose
// authored y_min lifts the axis off zero keeps its value axis: without it the
// truncated bars would read as true lengths (go-slide-creator-929jm).
func (bc *BarChart) applyLabelledMode(data ChartData) {
	bc.labelledMode = bc.config.ShowValues && !bc.config.Stacked && bc.config.Scale != "log" && !data.Axis.zoomed()
	if !bc.labelledMode {
		return
	}
	// bar / slot = (1 - BarPadding) / (1 + GroupPadding).
	bc.config.GroupPadding = math.Max(0, (1-bc.config.BarPadding)/labelledBarSlotShare-1)
	if bc.config.YAxisTitle == "" && bc.config.MarginRight < bc.config.MarginLeft {
		bc.config.MarginLeft = bc.config.MarginRight
	}
}

// drawLinearGridAndAxes draws the grid (horizontal + optional vertical per
// chart_style override) and axes of a linear-scale bar chart. When every bar
// carries its value, gridlines and the value axis only repeat the labels, so
// the labelled layout draws a baseline instead (go-slide-creator-sdxii).
func (bc *BarChart) drawLinearGridAndAxes(plotArea Rect, xScale *CategoricalScale, yScale *LinearScale, axisFontSize, xLabelRotation float64, labelStep int) {
	if bc.config.ShowGrid && !bc.labelledMode {
		DrawCartesianGridWithVerticals(bc.builder, plotArea, yScale, xScale, bc.config.ShowVerticalGrid)
	}
	if !bc.config.ShowAxes {
		return
	}
	if bc.labelledMode {
		bc.drawLabelledAxes(plotArea, xScale, yScale, axisFontSize, xLabelRotation, labelStep)
		return
	}
	bc.drawAxes(plotArea, xScale, yScale, axisFontSize, xLabelRotation, labelStep)
}

// drawLabelledAxes draws the category axis without an axis line or ticks, and
// a thin dk1 baseline at zero across the plot, in place of the value axis.
func (bc *BarChart) drawLabelledAxes(plotArea Rect, xScale *CategoricalScale, yScale *LinearScale, axisFontSize, xLabelRotation float64, labelStep int) {
	b := bc.builder
	xAxisConfig := DefaultAxisConfig(AxisPositionBottom)
	xAxisConfig.Title = bc.config.XAxisTitle
	xAxisConfig.FontSize = axisFontSize
	xAxisConfig.LabelRotation = xLabelRotation
	xAxisConfig.LabelStep = labelStep
	xAxisConfig.DisplayLabels = bc.xDisplayLabels
	xAxisConfig.ExtraLabelHeight = bc.xExtraLabelH
	xAxisConfig.HideAxisLine = true
	xAxisConfig.HideTicks = true
	bc.xAxisCfg = xAxisConfig
	NewAxis(b, xAxisConfig).DrawCategoricalAxis(xScale, plotArea.X, plotArea.Y+plotArea.H)

	// The value axis goes, but an authored y-axis title still names the
	// unit the labels are in.
	drawYAxisTitleOnly(b, plotArea, yScale, bc.config.YAxisTitle, bc.config.ValueFmt)

	baseY := plotArea.Y + plotArea.H
	if yScale != nil {
		if lo, hi := yScale.DomainBounds(); lo <= 0 && hi >= 0 {
			baseY = plotArea.Y + yScale.Scale(0)
		}
	}
	b.Push()
	b.SetStrokeColor(b.StyleGuide().Palette.TextPrimary).SetStrokeWidth(labelledBaselinePt)
	b.DrawLine(plotArea.X, baseY, plotArea.X+plotArea.W, baseY)
	b.Pop()
}

// drawYAxisTitleOnly draws just the y-axis title of a labelled chart: the
// value axis line, ticks and tick labels are dropped, but an authored title
// still names the unit the labels are in. No title, nothing drawn.
func drawYAxisTitleOnly(b *SVGBuilder, plotArea Rect, yScale *LinearScale, title string, vf *ValueFormatter) {
	if title == "" || yScale == nil {
		return
	}
	yAxisConfig := DefaultAxisConfig(AxisPositionLeft)
	yAxisConfig.Title = title
	yAxisConfig.RangeExtent = plotArea.H
	yAxisConfig.ValueFmt = vf
	yAxisConfig.HideAxisLine = true
	yAxisConfig.HideTicks = true
	yAxisConfig.HideLabels = true
	NewAxis(b, yAxisConfig).DrawLinearAxis(yScale, plotArea.X, plotArea.Y)
}

// NewBarChart creates a new bar chart renderer.
func NewBarChart(builder *SVGBuilder, config BarChartConfig) *BarChart {
	return &BarChart{
		builder: builder,
		config:  config,
	}
}

// barPlan is what a vertical bar chart settles before it draws: colours, the
// x-axis label layout, the value domain and the plot area.
type barPlan struct {
	style        *StyleGuide
	colors       []Color
	xLayout      XLabelLayout
	yMin, yMax   float64
	layout       CartesianLayout
	plotArea     Rect
	legendHeight float64
}

// planLayout settles the x-axis labels, the value domain and the layout of a
// vertical bar chart. It adjusts the config margins the plan needs (the caller
// restores them).
func (bc *BarChart) planLayout(data ChartData) barPlan {
	b := bc.builder
	style := b.StyleGuide()
	p := barPlan{style: style}
	p.colors = seriesHighlightColors(emphasisPalette(style.Palette, bc.config.Colors), resolveColors(bc.config.Colors, style, len(data.Series)), data)

	b.CheckChartCapacity(len(data.Series), len(data.Categories))

	// Compute adaptive x-axis labels without thinning named categories.
	prelimPlotW := bc.config.Width - bc.config.MarginLeft - bc.config.MarginRight
	// Cap against the actual pre-label plot height, not raw canvas height:
	// title/footnote/legend reservations make the latter too generous and put
	// bar labels below their line-chart counterparts on the same canvas.
	prelimPlotH := ComputeCartesianLayout(bc.config.ChartConfig, style, data.Title, data.Subtitle, data.Footnote, len(data.Series)).PlotArea.H
	p.xLayout = adaptCategoryLabels(b, bc.config.ChartConfig, data.Categories, prelimPlotW, prelimPlotH)
	bc.xDisplayLabels = p.xLayout.DisplayLabels
	bc.xExtraLabelH = p.xLayout.ExtraBottomMargin
	if p.xLayout.ExtraBottomMargin > 0 {
		bc.config.MarginBottom += p.xLayout.ExtraBottomMargin
	}

	// Calculate domain early so we can probe y-axis label widths and grow
	// MarginLeft before layout if labels would clip into the title/legend area.
	// One number format for the whole chart: the axis ticks, the bar labels and
	// the measurement that sizes the left margin all read through it
	// (go-slide-creator-e2ck9).
	bc.config.ResolveValueFormatter(chartDataValues(data), true)

	p.yMin, p.yMax = bc.calculateDomain(data)
	if p.yMax > 0 && hasEmphasisCallout(data.Annotations) {
		p.yMax *= calloutHeadroomFactor
	}
	bc.reportAxisNotZero(data)
	if !bc.labelledMode {
		EnsureYAxisFits(b, &bc.config.ChartConfig, p.yMin, p.yMax)
	}

	// Calculate layout (shared across Cartesian chart types)
	p.layout = ComputeCartesianLayout(bc.config.ChartConfig, style, data.Title, data.Subtitle, data.Footnote, len(data.Series))
	p.layout = bc.fallBackFromCollidingDirectLabels(style, data, p.colors, p.layout)
	p.plotArea = p.layout.PlotArea
	p.legendHeight = p.layout.LegendHeight

	// Refine legend height so multi-row legends aren't clipped.
	if bc.config.ShowLegend && !useDirectLabels(bc.config.ChartConfig, len(data.Series)) {
		refineLegendHeightFitted(b, style, data.Series, &p.plotArea, &p.legendHeight, bc.config.ForceLegendSingleSeries)
	}
	bc.fitPlotUnderLabels(style, &p.plotArea)

	// Detect all-zero series: flat/blank chart.
	if p.yMin == 0 && p.yMax == 0 {
		b.AddFinding(Finding{
			Field:    "data.series",
			Code:     FindingAllZeroSeries,
			Message:  "all series values are zero — chart will render flat/blank",
			Severity: "warning",
			Fix: &FixSuggestion{
				Kind:   FixKindReplaceValue,
				Params: map[string]any{"series_count": len(data.Series)},
			},
		})
	}
	return p
}

// Draw renders the bar chart.
func (bc *BarChart) Draw(data ChartData) error {
	if len(data.Series) == 0 || len(data.Categories) == 0 {
		return fmt.Errorf("bar chart requires at least one series and categories")
	}
	data.stackedTops = bc.config.Stacked
	bc.groupedValueBoxes = nil
	bc.groupedTextStart = len(bc.builder.textBoxes)
	// Scale preparation can reserve an axis gutter or enable value labels for
	// this render. Do not leak either override into a later Draw on the same
	// chart instance (for example, a wide-range chart followed by a narrow one).
	showValues, marginLeft, groupPadding := bc.config.ShowValues, bc.config.MarginLeft, bc.config.GroupPadding
	marginRight, marginBottom := bc.config.MarginRight, bc.config.MarginBottom
	defer func() {
		bc.config.MarginBottom = marginBottom
		bc.config.ShowValues = showValues
		bc.config.MarginLeft = marginLeft
		bc.config.MarginRight = marginRight
		bc.config.GroupPadding = groupPadding
		bc.labelledMode = false
	}()
	if err := bc.prepareValueScale(data); err != nil {
		return err
	}
	stackedDirect := bc.resolveStackedDirectLabels(data)
	if bc.config.Horizontal {
		return bc.drawHorizontal(data)
	}
	bc.applyLabelledMode(data)
	bc.config.MarginRight += referenceLabelRightMargin(bc.builder, data, bc.config.Stacked)
	bc.config.MarginBottom += dataRowsHeight(bc.builder, data.DataRows)
	if len(data.DataRows) > 0 {
		bc.config.MarginLeft = math.Max(bc.config.MarginLeft, dataRowsLeftMargin(bc.builder, data.DataRows, bc.config.Width))
	}

	b := bc.builder
	p := bc.planLayout(data)
	plotArea := p.plotArea
	colors := p.colors

	// Create scales from the original category identities; only axis display
	// text may be ellipsized after its label-band bounds are known.
	xScale := NewCategoricalScale(p.xLayout.Categories)
	xScale.SetRangeCategorical(0, plotArea.W)
	xScale.PaddingOuter(bc.config.GroupPadding)
	xScale.PaddingInner(bc.config.GroupPadding)

	// Keep series data aligned with the scale's original categories.
	displayData := data
	displayData.Categories = p.xLayout.Categories

	// Bar length encodes value on a linear axis by default. A wide range can
	// obscure small bars, so label the actual values and surface the tradeoff.
	// A logarithmic axis must be requested explicitly.
	bc.logScale = nil
	bc.yScaleForLabels = nil
	var err error
	if bc.config.Scale == "log" {
		err = bc.drawLogBody(data, displayData, p, xScale)
	} else {
		err = bc.drawLinearBody(data, displayData, p, xScale)
	}
	if err != nil {
		return err
	}

	// Draw title
	drawChartHeader(b, bc.config.Width, bc.config.ShowTitle, data.Title, data.Subtitle)

	// Draw legend or inline direct labels. Stacked bars and log-scale bars
	// keep the legend path because each "series" is a stacked segment or
	// the log positions break the "above last bar" geometry.
	directLabels := useDirectLabels(bc.config.ChartConfig, len(data.Series)) && !bc.config.Stacked && bc.logScale == nil
	bc.drawSeriesKey(stackedDirect, directLabels, p.style, displayData, plotArea, p.legendHeight, colors)

	drawChartFootnote(b, bc.config.Width, bc.config.Height, data.Footnote, p.layout.FooterHeight)

	return bc.validateGroupedValueLabels(data)
}

// drawLogBody draws the grid, axes, bars and annotations of a log-scale bar
// chart.
func (bc *BarChart) drawLogBody(data, displayData ChartData, p barPlan, xScale *CategoricalScale) error {
	b := bc.builder
	plotArea := p.plotArea
	minPositive, maxPositive := bc.positiveDomainBounds(data)
	if minPositive <= 0 || maxPositive <= 0 {
		return fmt.Errorf("log scale requires at least one positive bar value")
	}
	logMin, logMax := bc.logDomainBounds(data)
	if logMin == logMax {
		logMin /= 10
		logMax *= 10
	}
	bc.logScale = NewLogScale(logMin, logMax)
	bc.logScale.SetRangeLog(plotArea.H, 0)

	// Draw grid and axes using log scale
	if bc.config.ShowGrid {
		bc.drawLogGrid(plotArea)
	}
	if bc.config.ShowAxes {
		bc.drawLogAxes(plotArea, xScale, p.xLayout.FontSize, p.xLayout.Rotation, p.xLayout.LabelStep)
	}
	// Emit tick-thinned finding if log scale ticks were decimated.
	if thinned, orig, kept := bc.logScale.WasThinned(); thinned {
		b.AddFinding(Finding{
			Field:    "y_axis.ticks",
			Code:     FindingTickThinned,
			Message:  fmt.Sprintf("log-scale y-axis ticks thinned from %d to %d to prevent overlap", orig, kept),
			Severity: "info",
			Fix: &FixSuggestion{
				Kind:   FixKindReduceItems,
				Params: map[string]any{"original_count": orig, "kept_count": kept},
			},
		})
	}
	// Draw bars using log scale
	bc.drawBars(displayData, plotArea, xScale, nil, p.colors)

	b.calloutObstacles = barCalloutObstacles(plotArea, xScale, bc.logScale, data, bc.config.Stacked)
	defer func() { b.calloutObstacles = nil }()
	return DrawAnnotations(b, data.Annotations, plotArea, xScale, bc.logScale, data, p.colors)
}

// drawLinearBody draws the grid, axes, bars and annotations of a linear-scale
// bar chart.
func (bc *BarChart) drawLinearBody(data, displayData ChartData, p barPlan, xScale *CategoricalScale) error {
	plotArea := p.plotArea
	yScale := barLinearYScaleFor(p.yMin, p.yMax, plotArea.H, barNegativeLabelClearance(bc.builder, p.style, bc.config, p.yMin), data.Axis.Max != nil)
	bc.yScaleForLabels = yScale

	textStart := len(bc.builder.textBoxes)
	bc.drawLinearGridAndAxes(plotArea, xScale, yScale, p.xLayout.FontSize, p.xLayout.Rotation, p.xLayout.LabelStep)
	drawDataRows(bc.builder, data.DataRows, plotArea, xScale, axisLabelsBottom(bc.builder, textStart, plotArea.Y+plotArea.H))

	DrawAnnotationBands(bc.builder, data.Annotations, plotArea, xScale, yScale)

	// Draw bars
	if bc.config.Stacked {
		bc.drawStackedBars(displayData, plotArea, yScale, p.colors)
	} else {
		bc.drawBars(displayData, plotArea, xScale, yScale, p.colors)
	}

	// Draw annotations (reference lines, trendlines, callouts)
	if len(data.Annotations) > 0 {
		bc.builder.calloutObstacles = barCalloutObstacles(plotArea, xScale, yScale, data, bc.config.Stacked)
		defer func() { bc.builder.calloutObstacles = nil }()
		return DrawAnnotations(bc.builder, data.Annotations, plotArea, xScale, yScale, data, p.colors)
	}
	return nil
}

func (bc *BarChart) prepareValueScale(data ChartData) error {
	if bc.config.Scale != "" && bc.config.Scale != "linear" && bc.config.Scale != "log" {
		return fmt.Errorf("bar chart scale must be linear or log, got %q", bc.config.Scale)
	}
	if bc.config.Scale == "log" && bc.config.Stacked {
		return fmt.Errorf("log scale is not supported for stacked bar charts")
	}
	if bc.config.Scale == "log" && bc.config.YAxisTitle == "" {
		// Reserve the same label gutter as a caller-provided axis title.
		bc.config.MarginLeft += 20
	}
	if bc.config.Scale != "log" && !bc.config.Stacked && bc.needsLogScale(data) {
		bc.config.ShowValues = true
		minVal, maxVal := bc.positiveDomainBounds(data)
		bc.builder.AddFinding(Finding{
			Field: "data.series", Code: FindingWideRangeLinear,
			Message:  fmt.Sprintf("bar values span %.0fx (%.4g to %.4g); kept linear lengths and enabled value labels", maxVal/minVal, minVal, maxVal),
			Severity: "warning",
			Fix: &FixSuggestion{Kind: FixKindExplicitScale, Params: map[string]any{
				"options": []string{"style.show_values=true", "split_chart", "style.scale=log"},
			}},
		})
	}
	return nil
}

// fallBackFromCollidingDirectLabels keeps inline series labels only when
// they fit: if any label would sit on a bar, another label, or spill off the
// canvas, it switches the chart to a legend (go-slide-creator-t2ka) and
// returns a recomputed layout so the legend band is reserved.
func (bc *BarChart) fallBackFromCollidingDirectLabels(style *StyleGuide, data ChartData, colors []Color, layout CartesianLayout) CartesianLayout {
	if !useDirectLabels(bc.config.ChartConfig, len(data.Series)) || bc.config.Stacked || bc.config.Horizontal {
		return layout
	}
	labels, bars := barDirectLabelGeometry(bc.builder, style, data, layout.PlotArea, colors, bc.config)
	if !barDirectLabelsCollide(labels, bars, bc.config.Width) {
		return layout
	}
	bc.config.PreferDirectLabels = false
	bc.config.ShowLegend = true
	return ComputeCartesianLayout(bc.config.ChartConfig, style, data.Title, data.Subtitle, data.Footnote, len(data.Series))
}

// drawLegendOrDirectLabels routes to either the legend renderer or the
// inline direct-label renderer based on the directLabels flag and the
// existing legend-show gates. Centralises the branch so BarChart.Draw stays
// at one decision call site and the cyclomatic complexity budget holds.
func (bc *BarChart) drawLegendOrDirectLabels(directLabels bool, style *StyleGuide, data ChartData, plotArea Rect, legendHeight float64, colors []Color) {
	b := bc.builder

	if directLabels {
		drawBarDirectSeriesLabels(b, style, data, plotArea, colors, bc.config)
		return
	}
	if !bc.config.ShowLegend {
		return
	}
	if len(data.Series) <= 1 && !bc.config.ForceLegendSingleSeries {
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
	legendConfig.Position = bc.config.LegendPosition

	legend := NewLegend(b, legendConfig)
	legend.SetItems(items)

	// Place the legend below everything the x axis draws — ticks, tick labels
	// (including the rotation/wrap allowance) and the axis title. Measured by
	// the same helper Axis.drawTitle uses, so they cannot overprint.
	legendBounds := Rect{
		X: plotArea.X,
		Y: plotArea.Y + plotArea.H + XAxisFooterHeight(style, resolvedXAxis(bc.xAxisCfg, bc.config.XAxisTitle)),
		W: plotArea.W,
		H: legendHeight,
	}
	legend.Draw(legendBounds)
}

// resolveStackedDirectLabels decides, once per Draw, how a stacked chart names
// its series. A stack of a few series names its segments beside the last
// column instead of in a legend row, and reserves the room for the names on
// the right (go-slide-creator-9nk6a); any other stack keeps the legend, whose
// band the layout must then reserve.
func (bc *BarChart) resolveStackedDirectLabels(data ChartData) bool {
	if !bc.config.Stacked {
		return false
	}
	if !bc.stackedDirectLabels(data) {
		bc.config.PreferDirectLabels = false
		return false
	}
	bc.config.MarginRight += measureDirectLabelMargin(bc.builder, bc.builder.StyleGuide(), data.Series)
	return true
}

// drawSeriesKey names the series: beside the last column of a stack, inline
// above the bars, or in the legend.
func (bc *BarChart) drawSeriesKey(stackedDirect, directLabels bool, style *StyleGuide, data ChartData, plotArea Rect, legendHeight float64, colors []Color) {
	if stackedDirect && bc.drawStackedDirectLabels(style, data, plotArea, colors) {
		return
	}
	bc.drawLegendOrDirectLabels(directLabels, style, data, plotArea, legendHeight, colors)
}

// stackedDirectLabels reports whether a vertical stacked bar chart names its
// series beside the last column rather than in a legend: a linear stack of a
// few series whose last column has only positive segments.
func (bc *BarChart) stackedDirectLabels(data ChartData) bool {
	if !bc.config.Stacked || bc.config.Horizontal || bc.config.Scale == "log" ||
		!useDirectLabels(bc.config.ChartConfig, len(data.Series)) || len(data.Categories) == 0 {
		return false
	}
	last := len(data.Categories) - 1
	for _, s := range data.Series {
		if last >= len(s.Values) || s.Values[last] <= 0 {
			return false
		}
	}
	return true
}

// drawStackedDirectLabels names each series to the right of the last column,
// level with its segment there, in the series' own (text-legible) colour. It
// reports false, drawing nothing, when the names cannot be stacked inside the
// plot height; the caller then draws the legend.
func (bc *BarChart) drawStackedDirectLabels(style *StyleGuide, data ChartData, plotArea Rect, colors []Color) bool {
	b := bc.builder
	if bc.yScaleForLabels == nil {
		return false
	}
	xs := NewCategoricalScale(data.Categories)
	xs.SetRangeCategorical(plotArea.X, plotArea.X+plotArea.W)
	xs.PaddingOuter(bc.config.GroupPadding)
	xs.PaddingInner(bc.config.GroupPadding)
	ys := NewLinearScale(bc.yScaleForLabels.domainMin, bc.yScaleForLabels.domainMax)
	ys.SetRangeLinear(plotArea.Y+plotArea.H, plotArea.Y)

	last := len(data.Categories) - 1
	edge := xs.Scale(data.Categories[last]) + xs.Bandwidth()*(1-bc.config.BarPadding)/2
	labels := make([]*lineEndLabel, 0, len(data.Series))
	running := 0.0
	for i, s := range data.Series {
		v := s.Values[last]
		mid := ys.Scale(running + v/2)
		running += v
		color := colors[i%len(colors)]
		if s.Color != nil {
			color = *s.Color
		}
		labels = append(labels, &lineEndLabel{name: s.Name, color: color, x: edge, y: mid, labelY: mid})
	}
	lineH := style.Typography.SizeSmall * lineLabelLineHeight
	if !stackLineEndLabels(labels, plotArea, lineH) {
		return false
	}
	b.Push()
	defer b.Pop()
	b.SetFontSize(style.Typography.SizeSmall)
	b.SetFontWeight(style.Typography.WeightMedium)
	labelX := edge + style.Spacing.SM
	for _, l := range labels {
		if math.Abs(l.labelY-l.y) > lineLabelLeaderMinShift {
			b.SetStrokeColor(l.color.WithAlpha(lineLabelLeaderAlpha))
			b.SetStrokeWidth(style.Strokes.WidthThin)
			b.DrawLine(l.x, l.y, labelX-style.Spacing.XS/2, l.labelY)
		}
		b.SetTextColor(directLabelInk(style.Palette, l.color))
		b.DrawText(l.name, labelX, l.labelY, TextAlignLeft, TextBaselineMiddle)
	}
	return true
}

// barDirectLabel is one inline series label with its measured bounding box.
type barDirectLabel struct {
	Text  string
	X, Y  float64 // anchor: center-x, bottom baseline
	Color Color
	Box   Rect
}

// barDirectLabelGeometry computes the inline series labels (one above the
// last bar of each series) and the rectangles of every rendered bar, using a
// scale that matches drawBars so positions line up with the drawn bars.
// Value-label slots above each bar are included in bars when ShowValues is
// on, because the direct label must not sit on top of a value label either.
func barDirectLabelGeometry(b *SVGBuilder, style *StyleGuide, data ChartData, plotArea Rect, colors []Color, cfg BarChartConfig) ([]barDirectLabel, []Rect) {
	if len(data.Series) == 0 || len(data.Categories) == 0 {
		return nil, nil
	}

	xScale := NewCategoricalScale(data.Categories)
	xScale.SetRangeCategorical(plotArea.X, plotArea.X+plotArea.W)
	xScale.PaddingOuter(cfg.GroupPadding)
	xScale.PaddingInner(cfg.GroupPadding)

	bandwidth := xScale.Bandwidth()
	numSeries := len(data.Series)
	groupWidth := bandwidth * (1 - cfg.BarPadding)
	barWidth := groupWidth / float64(numSeries)

	yMin, yMax := math.Inf(1), math.Inf(-1)
	for _, s := range data.Series {
		for _, v := range s.Values {
			if v < yMin {
				yMin = v
			}
			if v > yMax {
				yMax = v
			}
		}
	}
	if math.IsInf(yMin, 1) || math.IsInf(yMax, -1) {
		return nil, nil
	}
	if yMin > 0 {
		yMin = 0
	}
	yMin, yMax = data.Axis.apply(yMin, yMax)
	yScale := barLinearYScaleFor(yMin, yMax, plotArea.H, barNegativeLabelClearance(b, style, cfg, yMin), data.Axis.Max != nil)
	baseY := plotArea.Y + yScale.Scale(0)
	fontSize := style.Typography.SizeSmall

	var bars []Rect
	for ci, cat := range data.Categories {
		for si, series := range data.Series {
			if ci >= len(series.Values) {
				continue
			}
			x := xScale.ScaleStart(cat) + (bandwidth-groupWidth)/2 + barWidth*float64(si)
			top := plotArea.Y + yScale.Scale(series.Values[ci])
			y0, y1 := math.Min(top, baseY), math.Max(top, baseY)
			bars = append(bars, Rect{X: x, Y: y0, W: barWidth, H: y1 - y0})
			if cfg.ShowValues {
				bars = append(bars, Rect{X: x, Y: y0 - fontSize - style.Spacing.XS, W: barWidth, H: fontSize})
			}
		}
	}

	lastCatIdx := len(data.Categories) - 1
	lastCat := data.Categories[lastCatIdx]

	b.Push()
	b.SetFontSize(fontSize)
	b.SetFontWeight(style.Typography.WeightMedium)
	defer b.Pop()

	var labels []barDirectLabel
	for i, series := range data.Series {
		if len(series.Values) <= lastCatIdx {
			continue
		}
		v := series.Values[lastCatIdx]
		barCenterX := xScale.ScaleStart(lastCat) + (bandwidth-groupWidth)/2 + barWidth*float64(i) + barWidth/2
		barTopY := plotArea.Y + yScale.Scale(v)
		// Place label above the bar top with a small gap, clamped inside the
		// plot area. Uses SM (not XS) so the label clears the bar top cleanly.
		labelY := barTopY - style.Spacing.SM
		if labelY < plotArea.Y+fontSize {
			labelY = plotArea.Y + fontSize
		}
		color := colors[i%len(colors)]
		if series.Color != nil {
			color = *series.Color
		}
		w, h := b.MeasureText(series.Name)
		if h <= 0 {
			h = fontSize
		}
		labels = append(labels, barDirectLabel{
			Text: series.Name, X: barCenterX, Y: labelY, Color: color,
			Box: Rect{X: barCenterX - w/2, Y: labelY - h, W: w, H: h},
		})
	}
	return labels, bars
}

// barDirectLabelsCollide reports whether any inline series label would
// overlap a bar (or value-label slot), another inline label, or spill outside
// the chart canvas horizontally. A 1pt tolerance absorbs sub-pixel rounding
// so labels that merely touch a bar edge are not rejected.
func barDirectLabelsCollide(labels []barDirectLabel, bars []Rect, canvasWidth float64) bool {
	const tol = 1.0
	for i, l := range labels {
		box := l.Box.Inset(tol, tol, tol, tol)
		if l.Box.X < 0 || l.Box.X+l.Box.W > canvasWidth {
			return true
		}
		for _, r := range bars {
			if r.W > 0 && r.H > 0 && box.Intersects(r) {
				return true
			}
		}
		for j := i + 1; j < len(labels); j++ {
			if box.Intersects(labels[j].Box) {
				return true
			}
		}
	}
	return false
}

// drawBarDirectSeriesLabels draws inline series labels above the last bar of
// each series in a grouped bar chart, in the series color. Used in place of a
// legend when the series count is in the direct-label window and the labels
// fit without colliding (see barDirectLabelsCollide / BarChart.Draw).
func drawBarDirectSeriesLabels(b *SVGBuilder, style *StyleGuide, data ChartData, plotArea Rect, colors []Color, cfg BarChartConfig) {
	labels, _ := barDirectLabelGeometry(b, style, data, plotArea, colors, cfg)
	if len(labels) == 0 {
		return
	}
	b.Push()
	b.SetFontSize(style.Typography.SizeSmall)
	b.SetFontWeight(style.Typography.WeightMedium)
	for _, l := range labels {
		b.SetTextColor(l.Color)
		b.DrawText(l.Text, l.X, l.Y, TextAlignCenter, TextBaselineBottom)
	}
	b.Pop()
}

// calculateDomain calculates the y-axis domain.
func (bc *BarChart) calculateDomain(data ChartData) (min, max float64) {
	min = 0
	max = 0

	if bc.config.Stacked {
		// Stacked bars diverge from zero: positive segments stack upward and
		// negative segments stack downward (see drawStackedBars), so the
		// domain spans the deepest negative stack to the tallest positive
		// stack. Using the net sum hid negative segments below the axis
		// (go-slide-creator-s1uvj.29).
		for i := range data.Categories {
			posSum, negSum := 0.0, 0.0
			for _, series := range data.Series {
				if i < len(series.Values) {
					if v := series.Values[i]; v > 0 {
						posSum += v
					} else {
						negSum += v
					}
				}
			}
			if posSum > max {
				max = posSum
			}
			if negSum < min {
				min = negSum
			}
		}
	} else {
		// For grouped bars, find max value
		for _, series := range data.Series {
			for _, v := range series.Values {
				if v > max {
					max = v
				}
				if v < min {
					min = v
				}
			}
		}
	}

	// Include zero in domain
	if min > 0 {
		min = 0
	}

	if hasBracket(data.Annotations) && data.Axis.Max == nil {
		max *= bracketHeadroom // room for the bracket and its label
	}
	// Authored data.y_min / data.y_max win; extractChartData has already
	// rejected bounds that would cut a bar (go-slide-creator-929jm).
	return data.Axis.apply(min, max)
}

// reportAxisNotZero files chart.axis_not_zero when the authored y_min hides
// more than half of the shortest bar (or stack) drawn from the baseline.
func (bc *BarChart) reportAxisNotZero(data ChartData) {
	if !data.Axis.zoomed() {
		return
	}
	var smallest float64
	var label string
	var ok bool
	if bc.config.Stacked {
		smallest, label, ok = smallestBaselineStack(data)
	} else {
		smallest, label, ok = smallestBaselineBar(data)
	}
	if ok {
		reportAxisNotZero(bc.builder, data.Axis, smallest, label, "bar_chart")
	}
}

// barTopHeadroomFactor expands a bar chart's positive y-domain max so the
// tallest bar leaves clearance for a value/direct label above its top instead
// of touching the plot ceiling. Linear bars rely on Nice() rounding for
// headroom, but when the data max already lands on a tick boundary (e.g. a
// max of 100 with a step of 20) Nice() adds nothing and the bar — plus its
// top-anchored label — crowds the plot edge. This mirrors the ~5% top padding
// line/area charts apply in calculateYDomain, using a slightly larger factor
// because bar value labels sit *above* the bar top rather than at the data
// point, so they need more clearance.
const barTopHeadroomFactor = 1.08

// withBarTopHeadroom expands a positive domain max by barTopHeadroomFactor and
// leaves non-positive maxima (negative-only or all-zero data) untouched so
// Nice() still anchors the axis at a sensible boundary. The same expansion is
// applied wherever a bar y-scale is built so the bars and their direct labels
// stay aligned.
func withBarTopHeadroom(yMax float64) float64 {
	if yMax > 0 {
		return yMax * barTopHeadroomFactor
	}
	return yMax
}

// barLinearYScale builds the value scale of a vertical linear bar chart over a
// plot plotH tall: top headroom for the tallest bar's label, Nice() rounding,
// and — when lowerClearance > 0 — at least lowerClearance points between the
// lowest negative bar end and the plot bottom.
//
// A negative bar's value label hangs BELOW its end (drawValueLabel), and the
// category labels sit just below the plot. With [9, 4, 0, -2] Nice() put the
// domain floor exactly at -2, so the "−2" label landed on top of "East"
// (go-slide-creator-5na8e). Top headroom never helped: it only grows the max.
// Every bar y-scale is built here so the drawn bars, their labels, the axes
// and the direct-label geometry share one domain.
func barLinearYScale(yMin, yMax, plotH, lowerClearance float64) *LinearScale {
	return barLinearYScaleFor(yMin, yMax, plotH, lowerClearance, false)
}

// barLinearYScaleFor is barLinearYScale for a chart whose maximum may be the
// author's: an authored data.y_max is the top of the axis, so it takes no
// label headroom (y_max 100 on a 100% stack drew to 120;
// go-slide-creator-ygrsz).
func barLinearYScaleFor(yMin, yMax, plotH, lowerClearance float64, authoredMax bool) *LinearScale {
	lo, hi := yMin, withBarTopHeadroom(yMax)
	if authoredMax {
		hi = yMax
	}
	var s *LinearScale
	// Nice() may widen the domain again after the floor moves, which shrinks
	// the room in points; re-check a few times rather than solve in closed form.
	for range 6 {
		s = NewLinearScale(lo, hi)
		s.SetRangeLinear(plotH, 0)
		s.Nice(true)
		if yMin >= 0 || lowerClearance <= 0 || lowerClearance >= plotH {
			return s
		}
		room := plotH - s.Scale(yMin)
		if room >= lowerClearance-1e-6 {
			return s
		}
		// Floor L such that (yMin-L)/(max-L)·plotH = lowerClearance.
		_, niceMax := s.DomainBounds()
		lo = (yMin*plotH - lowerClearance*niceMax) / (plotH - lowerClearance)
	}
	return s
}

// barNegativeLabelClearance is the room, in points, a vertical bar chart must
// leave below its lowest negative bar for that bar's value label: the label
// gap, the measured label height and a small separation from the category
// labels under the plot. It is zero when no label hangs below a bar — no
// negative values, values not shown, or a stacked / log / horizontal chart
// whose labels are placed elsewhere.
func barNegativeLabelClearance(b *SVGBuilder, style *StyleGuide, cfg BarChartConfig, yMin float64) float64 {
	if yMin >= 0 || !cfg.ShowValues || cfg.Stacked || cfg.Horizontal || cfg.Scale == "log" {
		return 0
	}
	// Linear, non-stacked, value-labelled vertical bars always draw in the
	// labelled layout, so the label uses its font and gap (applyLabelledMode).
	b.Push()
	b.SetFontSize(labelledValueFont(style))
	_, h := b.MeasureText(TrueMinus(cfg.ValueFmt.FormatOr(yMin, cfg.ValueFormat)))
	b.Pop()
	h = math.Max(h, labelledValueFont(style))
	return labelledValueGapPt + h + style.Spacing.XS
}

// needsLogScale identifies wide positive ranges for a linear-axis warning.
func (bc *BarChart) needsLogScale(data ChartData) bool {
	minPos, maxVal := bc.positiveDomainBounds(data)
	hasNeg := false

	for _, s := range data.Series {
		for _, v := range s.Values {
			if v < 0 {
				hasNeg = true
			}
		}
	}
	if hasNeg || minPos <= 0 || maxVal <= 0 {
		return false
	}
	return maxVal/minPos >= 1000
}

func (bc *BarChart) positiveDomainBounds(data ChartData) (min, max float64) {
	min = math.Inf(1)
	for _, s := range data.Series {
		for _, v := range s.Values {
			if v > 0 && v < min {
				min = v
			}
			if v > max {
				max = v
			}
		}
	}
	if math.IsInf(min, 1) {
		min = 0
	}
	return min, max
}

// logDomainBounds returns the min/max positive values across all series,
// extended to the nearest power of 10 for clean axis boundaries.
func (bc *BarChart) logDomainBounds(data ChartData) (min, max float64) {
	min = math.Inf(1)
	max = 0

	for _, s := range data.Series {
		for _, v := range s.Values {
			if v > 0 {
				if v < min {
					min = v
				}
				if v > max {
					max = v
				}
			}
		}
	}

	// Extend to clean power-of-10 boundaries
	min = math.Pow(10, math.Floor(math.Log10(min)))
	max = math.Pow(10, math.Ceil(math.Log10(max)))

	return min, max
}

// drawLogGrid draws grid lines at powers of 10 using the log scale.
func (bc *BarChart) drawLogGrid(plotArea Rect) {
	b := bc.builder

	gridConfig := DefaultGridConfig()
	gridConfig.ShowHorizontal = true
	gridConfig.ShowVertical = false

	b.Push()
	b.SetStrokeColor(gridConfig.Color)
	b.SetStrokeWidth(gridConfig.StrokeWidth)
	b.SetDashes(gridConfig.DashPattern...)

	ticks := bc.logScale.Ticks(5)
	for _, v := range ticks {
		y := plotArea.Y + bc.logScale.Scale(v)
		b.DrawLine(plotArea.X, y, plotArea.X+plotArea.W, y)
	}

	b.Pop()
}

// drawLogAxes draws x and y axes where the y-axis uses log scale labels.
func (bc *BarChart) drawLogAxes(plotArea Rect, xScale *CategoricalScale, axisFontSize, xLabelRotation float64, labelStep int) {
	b := bc.builder

	// X axis (same as linear). The shared AxisConfig owns rotated-label geometry.
	xAxisConfig := DefaultAxisConfig(AxisPositionBottom)
	xAxisConfig.Title = bc.config.XAxisTitle
	xAxisConfig.FontSize = axisFontSize
	xAxisConfig.LabelRotation = xLabelRotation
	xAxisConfig.LabelStep = labelStep
	xAxisConfig.DisplayLabels = bc.xDisplayLabels
	xAxisConfig.ExtraLabelHeight = bc.xExtraLabelH

	xAxis := NewAxis(b, xAxisConfig)
	xAxis.DrawCategoricalAxis(xScale, plotArea.X, plotArea.Y+plotArea.H)

	// Y axis — use log scale labels
	yAxisConfig := DefaultAxisConfig(AxisPositionLeft)
	yAxisConfig.Title = "Log scale"
	if bc.config.YAxisTitle != "" {
		yAxisConfig.Title = bc.config.YAxisTitle + " (log scale)"
	}
	yAxis := NewAxis(b, yAxisConfig)
	yAxis.DrawLogAxis(bc.logScale, plotArea.X, plotArea.Y)
}

// drawAxes draws the chart axes.
func (bc *BarChart) drawAxes(plotArea Rect, xScale *CategoricalScale, yScale *LinearScale, axisFontSize, xLabelRotation float64, labelStep int) {
	b := bc.builder

	// X axis — with density-adaptive font size and rotation. The shared
	// AxisConfig owns rotated-label pivot geometry.
	xAxisConfig := DefaultAxisConfig(AxisPositionBottom)
	xAxisConfig.Title = bc.config.XAxisTitle
	xAxisConfig.FontSize = axisFontSize
	xAxisConfig.LabelRotation = xLabelRotation
	xAxisConfig.LabelStep = labelStep
	xAxisConfig.DisplayLabels = bc.xDisplayLabels
	xAxisConfig.ExtraLabelHeight = bc.xExtraLabelH
	bc.xAxisCfg = xAxisConfig

	xAxis := NewAxis(b, xAxisConfig)
	xAxis.DrawCategoricalAxis(xScale, plotArea.X, plotArea.Y+plotArea.H)

	// Y axis (shared)
	DrawCartesianYAxis(b, plotArea, yScale, bc.config.YAxisTitle, bc.config.ValueFmt)
}

// drawBars draws the bar series.
// When bc.logScale is non-nil, yScale may be nil and bars are positioned
// using log10-transformed data on a linear scale in log space.
func (bc *BarChart) drawBars(data ChartData, plotArea Rect, xScale *CategoricalScale, yScale *LinearScale, colors []Color) {
	b := bc.builder

	numSeries := len(data.Series)
	bandwidth := xScale.Bandwidth()
	barWidth := bandwidth * (1 - bc.config.BarPadding) / float64(numSeries)

	// Build the adjusted y scale.  In log mode we create a LinearScale
	// whose domain is the log10 boundaries so that BarSeries (which only
	// knows about LinearScale) positions bars in log space.
	var adjustedYScale *LinearScale
	var baseY float64

	if bc.logScale != nil {
		dMin, dMax := bc.logScale.DomainBounds()
		logMin := math.Log10(dMin)
		logMax := math.Log10(dMax)
		adjustedYScale = NewLinearScale(logMin, logMax)
		adjustedYScale.SetRangeLinear(plotArea.Y+plotArea.H, plotArea.Y)
		// Baseline is the bottom of the plot (smallest power of 10)
		baseY = plotArea.Y + plotArea.H
	} else {
		adjustedYScale = NewLinearScale(yScale.domainMin, yScale.domainMax)
		adjustedYScale.SetRangeLinear(plotArea.Y+plotArea.H, plotArea.Y)
		baseY = plotArea.Y + yScale.Scale(0)
	}

	// Show enough decimals for the labels to be distinct. Seven bars reading
	// "5, 5, 5, 6, 6, 6, 7" contradict their own axis (go-slide-creator-66qb).
	valueFormat := autoValueFormat(bc.config.ValueFormat, chartDataValues(data))
	pointColors, pointBold := bc.highlightFills(data, colors)

	labelOffsets := bc.groupedLabelOffsets(data, adjustedYScale, bandwidth, valueFormat)
	for seriesIdx, series := range data.Series {
		barConfig := DefaultBarSeriesConfig()
		barConfig.Color = colors[seriesIdx%len(colors)]
		barConfig.CornerRadius = bc.config.CornerRadius
		barConfig.ShowValues = bc.config.ShowValues
		barConfig.ValueFormat = valueFormat
		barConfig.ValueFmt = bc.config.ValueFmt
		barConfig.SeriesIndex = seriesIdx
		barConfig.SeriesCount = numSeries
		barConfig.PointColors = seriesPointFills(b.StyleGuide().Palette, series, barConfig.Color, pointColors, len(series.Values))
		barConfig.PointBold = pointBold
		barConfig.ForceLabels = seriesForcedLabels(series, len(series.Values))
		if data.SeriesHighlightSet && seriesHighlighted(data, seriesIdx) {
			barConfig.PointBold = make([]bool, len(series.Values))
			for i := range barConfig.PointBold {
				barConfig.PointBold[i] = true
			}
		}
		barConfig.LabelOffsets = labelOffsets[seriesIdx]
		if bc.labelledMode {
			barConfig.LabelFontSize = labelledValueFont(b.StyleGuide())
			barConfig.LabelGap = labelledValueGapPt
		}

		if series.Color != nil {
			barConfig.Color = *series.Color
		}

		bs := NewBarSeries(b, barConfig)

		points := make([]DataPoint, len(series.Values))
		negOnLogCount := 0
		for i, v := range series.Values {
			yVal := v
			if bc.logScale != nil && v > 0 {
				yVal = math.Log10(v)
			} else if bc.logScale != nil {
				// Zero/negative values: place at baseline
				dMin, _ := bc.logScale.DomainBounds()
				yVal = math.Log10(dMin)
				negOnLogCount++
			}
			points[i] = DataPoint{
				XCategory: data.Categories[i],
				Y:         yVal,
				Value:     v, // original value for labels
				hasValue:  true,
			}
		}
		if negOnLogCount > 0 {
			b.AddFinding(Finding{
				Field:    fmt.Sprintf("data.series[%d].values", seriesIdx),
				Code:     FindingNegativeOnLog,
				Message:  fmt.Sprintf("%d value(s) are zero or negative on log scale — placed at baseline", negOnLogCount),
				Severity: "warning",
				Fix: &FixSuggestion{
					Kind:   FixKindExplicitScale,
					Params: map[string]any{"clamped_count": negOnLogCount, "series_index": seriesIdx},
				},
			})
		}

		// Adjust x scale for bar positions within plot area
		adjustedXScale := NewCategoricalScale(data.Categories)
		adjustedXScale.SetRangeCategorical(plotArea.X, plotArea.X+plotArea.W)
		adjustedXScale.PaddingOuter(bc.config.GroupPadding)
		adjustedXScale.PaddingInner(bc.config.GroupPadding)

		textStart := len(b.textBoxes)
		bs.DrawCategorical(points, adjustedXScale, adjustedYScale, baseY)
		for i := textStart; i < len(b.textBoxes); i++ {
			bc.groupedValueBoxes = append(bc.groupedValueBoxes, i)
		}
		_ = barWidth
	}
}

// seriesPointFills lays a series' authored point_colors over the fills the bars
// would have (the series colour, or the highlight split), per point. It
// returns base unchanged when the series sets none.
func seriesPointFills(p *Palette, series ChartSeries, seriesColor Color, base []Color, n int) []Color {
	if len(series.PointColors) == 0 {
		return base
	}
	out := make([]Color, n)
	for i := range out {
		out[i] = seriesColor
		if len(base) == n {
			out[i] = base[i]
		}
		if i >= len(series.PointColors) || series.PointColors[i] == "" {
			continue
		}
		if c, err := ParseColor(series.PointColors[i]); err == nil {
			out[i] = c
		} else if c, ok := chartSchemeColor(series.PointColors[i], p, nil); ok {
			out[i] = c
		}
	}
	return out
}

// seriesForcedLabels marks the points a series labels although labels are off.
func seriesForcedLabels(series ChartSeries, n int) []bool {
	if len(series.LabelPoints) == 0 {
		return nil
	}
	out := make([]bool, n)
	for _, i := range series.LabelPoints {
		if i >= 0 && i < n {
			out[i] = true
		}
	}
	return out
}

// highlightFills returns the per-bar fills of a single-series, non-stacked
// chart: neutral dk1 at BarNeutralInk, with the highlighted bars in the
// series accent (colors[0], accent1 by default) and their labels bold. The
// author's data.highlight wins; without one no bar is singled out and the
// chart keeps its series colour (go-slide-creator-pe5c2, which replaced the
// accent on the latest or largest bar of go-slide-creator-sdxii). Multi-series
// charts, a series with its own colour and explicit data.colors (unless a
// highlight is also given) keep their palette. A grouped category-name
// highlight preserves the series palette and emphasizes only its value labels.
func (bc *BarChart) highlightFills(data ChartData, colors []Color) ([]Color, []bool) {
	if len(data.Series) > 1 && data.HighlightSet && !bc.config.Stacked && len(colors) > 0 {
		bold := make([]bool, len(data.Categories))
		for i := range bold {
			bold[i] = slices.Contains(data.Highlight, i)
		}
		return nil, bold
	}
	if bc.config.Stacked || len(data.Series) != 1 || data.Series[0].Color != nil || len(colors) == 0 {
		return nil, nil
	}
	if len(bc.config.Colors) > 0 && !data.HighlightSet {
		return nil, nil
	}
	if !data.HighlightSet {
		// No highlight is the default: every bar keeps the series colour. The
		// largest bar is not the point of a chart because it is the largest;
		// a slide whose title or takeaway names a category or period gets
		// that one as data.highlight (generator, go-slide-creator-pe5c2).
		return nil, nil
	}
	palette := emphasisPalette(bc.builder.StyleGuide().Palette, bc.config.Colors)
	return barHighlightColors(palette, palette.EmphasisOr(colors[0]), len(data.Series[0].Values), data.Highlight)
}

// drawStackedBars draws stacked bar segments where each series is stacked on top
// of the previous one. Each category gets a single full-width bar composed of
// colored segments, one per series.
func (bc *BarChart) drawStackedBars(data ChartData, plotArea Rect, yScale *LinearScale, colors []Color) {
	b := bc.builder
	style := b.StyleGuide()

	// Create adjusted scales for the plot area
	adjustedXScale := NewCategoricalScale(data.Categories)
	adjustedXScale.SetRangeCategorical(plotArea.X, plotArea.X+plotArea.W)
	adjustedXScale.PaddingOuter(bc.config.GroupPadding)
	adjustedXScale.PaddingInner(bc.config.GroupPadding)

	adjustedYScale := NewLinearScale(yScale.domainMin, yScale.domainMax)
	adjustedYScale.SetRangeLinear(plotArea.Y+plotArea.H, plotArea.Y)

	bandwidth := adjustedXScale.Bandwidth()
	barWidth := bandwidth * (1 - bc.config.BarPadding)

	baseY := plotArea.Y + adjustedYScale.Scale(0)

	// Track cumulative values per category for stacking. Positive and
	// negative segments keep separate running totals so the stack diverges
	// from zero: positives grow upward, negatives grow downward
	// (go-slide-creator-s1uvj.29).
	numCategories := len(data.Categories)
	posCumulative := make([]float64, numCategories)
	negCumulative := make([]float64, numCategories)
	cumulativeFor := func(pos, neg []float64, v float64) []float64 {
		if v > 0 {
			return pos
		}
		return neg
	}

	b.Push()

	for seriesIdx, series := range data.Series {
		color := colors[seriesIdx%len(colors)]
		if series.Color != nil {
			color = *series.Color
		}

		for catIdx := 0; catIdx < numCategories && catIdx < len(series.Values); catIdx++ {
			v := series.Values[catIdx]
			if v == 0 {
				continue
			}

			cat := data.Categories[catIdx]
			x := adjustedXScale.Scale(cat)

			// Bottom of this segment = same-sign cumulative so far
			cumulative := cumulativeFor(posCumulative, negCumulative, v)
			segBottom := cumulative[catIdx]
			// Top of this segment = cumulative + current value
			segTop := segBottom + v

			// Convert to pixel positions
			yBottom := adjustedYScale.Scale(segBottom)
			yTop := adjustedYScale.Scale(segTop)

			rectX := x - barWidth/2
			rectY := yTop
			rectH := yBottom - yTop

			if rectH < 0 {
				rectY = yBottom
				rectH = -rectH
			}

			b.SetFillColor(color)
			if bc.config.CornerRadius > 0 {
				b.DrawRoundedRect(Rect{X: rectX, Y: rectY, W: barWidth, H: rectH}, bc.config.CornerRadius)
			} else {
				b.FillRect(Rect{X: rectX, Y: rectY, W: barWidth, H: rectH})
			}

			cumulative[catIdx] = segTop
		}
	}

	b.Pop()

	if !bc.config.ShowValues {
		return
	}
	// Segment labels and stack totals go through the chart's one value
	// formatter, so a stack never prints "12" next to "5.0", at no less
	// than the 10pt caption floor (go-slide-creator-uz89d).
	posForLabels := make([]float64, numCategories)
	negForLabels := make([]float64, numCategories)
	for seriesIdx, series := range data.Series {
		segColor := colors[seriesIdx%len(colors)]
		if series.Color != nil {
			segColor = *series.Color
		}
		for catIdx := 0; catIdx < numCategories && catIdx < len(series.Values); catIdx++ {
			v := series.Values[catIdx]
			if v == 0 {
				continue
			}
			x := adjustedXScale.Scale(data.Categories[catIdx])
			cumulativeForLabels := cumulativeFor(posForLabels, negForLabels, v)
			segBottom := cumulativeForLabels[catIdx]
			segTop := segBottom + v
			yBottom := adjustedYScale.Scale(segBottom)
			yTop := adjustedYScale.Scale(segTop)
			seg := Rect{X: x - barWidth/2, Y: math.Min(yTop, yBottom), W: barWidth, H: math.Abs(yBottom - yTop)}
			drawStackSegmentLabel(b, style, bc.config.ChartConfig, v, seg, segColor)
			cumulativeForLabels[catIdx] = segTop
		}
	}
	// The total above each positive stack: a stacked bar's message is
	// usually the total, so the reader should not have to add it up.
	if len(data.Series) < 2 {
		return
	}
	b.Push()
	b.SetFontSize(stackLabelFont(style)).SetFontWeight(style.Typography.WeightBold)
	b.SetTextColor(style.Palette.TextPrimary)
	for catIdx := 0; catIdx < numCategories; catIdx++ {
		if posCumulative[catIdx] <= 0 {
			continue
		}
		total := posCumulative[catIdx] + negCumulative[catIdx]
		x := adjustedXScale.Scale(data.Categories[catIdx])
		label := TrueMinus(bc.config.ValueFmt.FormatOr(total, bc.config.ValueFormat))
		b.DrawText(label, x, adjustedYScale.Scale(posCumulative[catIdx])-labelledValueGapPt, TextAlignCenter, TextBaselineBottom)
	}
	b.Pop()
	_ = baseY
}

// stackLabelFont is the stacked-bar segment / total label size: the type
// scale's small size, never under the 10pt caption floor.
func stackLabelFont(style *StyleGuide) float64 {
	return math.Max(10, style.Typography.SizeSmall)
}

// drawStackSegmentLabel centres a stacked segment's value inside it in an ink
// measured against the segment fill, formatted by the chart's value
// formatter. A segment too small to hold the label at the floor size is left
// unlabelled rather than printed in tiny type.
func drawStackSegmentLabel(b *SVGBuilder, style *StyleGuide, cfg ChartConfig, v float64, seg Rect, fill Color) {
	size := stackLabelFont(style)
	label := TrueMinus(cfg.ValueFmt.FormatOr(v, cfg.ValueFormat))
	b.Push()
	defer b.Pop()
	b.SetFontSize(size).SetFontWeight(style.Typography.WeightNormal)
	w, _ := b.MeasureText(label)
	if seg.H < size*1.3 || seg.W < w+4 {
		return
	}
	b.SetTextColor(fill.TextColorFor())
	b.DrawText(label, seg.X+seg.W/2, seg.Y+seg.H/2, TextAlignCenter, TextBaselineMiddle)
}

// resolvedXAxis returns the x-axis configuration drawAxes drew with, falling
// back to the bottom-axis default when the axes were suppressed.
func resolvedXAxis(drawn AxisConfig, title string) AxisConfig {
	// TickCount 0 means drawAxes never ran (AxisPosition's zero value is a
	// legitimate position, so it cannot signal "unset").
	if drawn.TickCount == 0 {
		cfg := DefaultAxisConfig(AxisPositionBottom)
		cfg.Title = title
		return cfg
	}
	return drawn
}
