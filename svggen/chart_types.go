package svggen

import (
	"math"
)

// =============================================================================
// Common Chart Types
// =============================================================================

// ChartData represents the data for a chart.
type ChartData struct {
	// Title is the chart title.
	Title string

	// Subtitle is the chart subtitle.
	Subtitle string

	// Categories are the x-axis categories (for categorical charts).
	Categories []string

	// Series contains the data series.
	Series []ChartSeries

	// Footnote is an optional footnote text.
	Footnote string

	// Annotations are optional chart overlays (reference lines, trendlines, callouts).
	Annotations []Annotation

	// DataLabels controls data label formatting and display.
	DataLabels *DataLabelConfig

	// Highlight lists the 0-based category indices a single-series bar chart
	// paints in accent1; every other bar is neutral. HighlightSet is true when
	// the author supplied data.highlight (an empty list then highlights
	// nothing); otherwise the chart picks its own (defaultHighlight).
	Highlight    []int
	HighlightSet bool

	// Axis carries the authored value-axis bounds (data.y_min / data.y_max).
	// Unset bounds are computed from the data (go-slide-creator-929jm).
	Axis AxisBounds

	// SeriesHighlight lists the 0-based series a multi-series chart keeps in
	// colour; every other series turns neutral (go-slide-creator-kbzu2).
	// SeriesHighlightSet is true when data.highlight named series.
	SeriesHighlight    []int
	SeriesHighlightSet bool

	// DataRows are figures printed under the category axis (vertical bars).
	DataRows []DataRow

	// stackedTops marks a chart whose bars stack: a category's top is the
	// sum of its positive segments (set by the bar chart, read by brackets).
	stackedTops bool
}

// ChartSeries represents a single data series.
type ChartSeries struct {
	// Name is the series name (used in legend).
	Name string

	// Values are the data values.
	Values []float64

	// XValues are the x-coordinates (for scatter/bubble charts).
	XValues []float64

	// BubbleValues are the size dimension for bubble charts.
	// Each value corresponds to the bubble radius at the same index.
	BubbleValues []float64

	// TimeValues are Unix timestamps for time-series charts.
	// When set, the chart will use a time scale for the X axis.
	TimeValues []int64

	// TimeStrings are time values as strings (ISO8601, etc.).
	// Parsed to TimeValues during rendering.
	TimeStrings []string

	// Color overrides the default series color.
	Color *Color

	// Labels are optional labels for each data point.
	Labels []string

	// PointColors are per-bar fills ("#hex" or a scheme name; "" keeps the
	// default), aligned to Values (go-slide-creator-a9jid).
	PointColors []string

	// LabelPoints are the 0-based points whose value label is drawn even when
	// the chart shows no value labels.
	LabelPoints []int

	// LineStyle is the stroke of a line series: "", "solid", "dashed" or
	// "dotted" (go-slide-creator-a9jid).
	LineStyle string

	// labelValues, when set, are the numbers the value labels show in place
	// of Values. A stacked area plots each band at its cumulative boundary,
	// but its labels must still read the band's own authored contribution
	// (go-slide-creator-b7qqg.18).
	labelValues []float64
}

// HasTimeData returns true if this series contains time-series data.
func (cs ChartSeries) HasTimeData() bool {
	return len(cs.TimeValues) > 0 || len(cs.TimeStrings) > 0
}

// GetTimeValues returns the time values, parsing TimeStrings if necessary.
// Returns nil if no time data is present.
func (cs ChartSeries) GetTimeValues() ([]int64, error) {
	if len(cs.TimeValues) > 0 {
		return cs.TimeValues, nil
	}
	if len(cs.TimeStrings) > 0 {
		return ParseTimeStrings(cs.TimeStrings)
	}
	return nil, nil
}

// ScaledMargins returns margins proportional to chart dimensions.
// Reference: 800x600 chart has margins of top=40, right=20, bottom=60, left=60.
// Margins scale based on geometric mean of dimension ratios, clamped to [0.5, 2.0].
func ScaledMargins(width, height float64) (top, right, bottom, left float64) {
	const (
		refWidth  = 800.0
		refHeight = 600.0
		refTop    = 40.0
		refRight  = 20.0
		refBottom = 60.0
		refLeft   = 60.0
	)

	// Scale based on geometric mean of dimension ratios
	scale := math.Sqrt((width * height) / (refWidth * refHeight))

	// Clamp scale to reasonable bounds (0.5x to 2.0x)
	scale = clampF(scale, 0.5, 2.0)

	top = refTop * scale
	right = refRight * scale
	bottom = refBottom * scale
	left = refLeft * scale

	// Narrow aspect-ratio adjustment: when W/H < 0.6 (portrait/narrow layout),
	// reduce left/right margins by 30% to give more horizontal space to content.
	if height > 0 && width/height < 0.6 {
		right *= 0.7
		left *= 0.7
	}

	return top, right, bottom, left
}

// ChartConfig holds common configuration for all chart types.
type ChartConfig struct {
	// Width is the total chart width in points.
	Width float64

	// Height is the total chart height in points.
	Height float64

	// Margins around the chart area.
	MarginTop    float64
	MarginRight  float64
	MarginBottom float64
	MarginLeft   float64

	// ShowLegend enables the legend.
	ShowLegend bool

	// LegendPosition determines legend placement.
	LegendPosition LegendPosition

	// ShowTitle enables the title.
	ShowTitle bool

	// ShowAxes enables axes (where applicable).
	ShowAxes bool

	// ShowGrid enables grid lines.
	ShowGrid bool

	// ShowVerticalGrid, when true, draws vertical gridlines for Cartesian
	// charts (in addition to the horizontal lines that ShowGrid governs).
	// Default false matches the executive token
	// tokens.ChartHideVerticalGridlines. Honored by BarChart, LineChart, and
	// AreaChart; bar charts use category boundaries, line/area use x ticks.
	ShowVerticalGrid bool

	// ForceLegendSingleSeries, when true, renders the legend even on
	// single-series charts. Default false matches the executive token
	// tokens.ChartLegendMinSeries (>=2). Honored anywhere the existing
	// `len(series) > 1` legend gate runs (Bar/Line/Area/Radar/Scatter).
	ForceLegendSingleSeries bool

	// PreferDirectLabels, when true, suppresses the legend and draws
	// inline series labels (at the line end for line/area, above the
	// last bar of each series for bar) when the series count falls in
	// the direct-label window [MinLegendSeriesCount, MaxDirectLabelSeriesCount].
	// Mirrors the executive token tokens.ChartDirectLabelMaxSeries.
	// Above the window the legend wins because in-plot labels collide.
	// Honored by BarChart (non-stacked), LineChart, and AreaChart.
	PreferDirectLabels bool

	// ShowValues enables value labels on data points.
	ShowValues bool

	// Scale is "linear" (the default) or an explicit "log" for bar charts.
	Scale string

	// ValueFormat is the printf-style format for values.
	ValueFormat string

	// ValueFormatSpec is the caller's value_format: one number format for the
	// value axis, the data labels and any in-mark label. Nil means the renderer
	// derives one from the data (go-slide-creator-e2ck9).
	ValueFormatSpec *ValueFormatSpec

	// ValueFmt is the resolved formatter. ResolveValueFormatter sets it from
	// ValueFormatSpec, ValueFormat and the chart's own values, once per render,
	// and every side of the chart formats through it.
	ValueFmt *ValueFormatter

	// XAxisTitle is the x-axis title.
	XAxisTitle string

	// YAxisTitle is the y-axis title.
	YAxisTitle string

	// Colors is the color palette for series.
	Colors []Color
}

// DefaultChartConfig returns a default chart configuration.
func DefaultChartConfig(width, height float64) ChartConfig {
	top, right, bottom, left := ScaledMargins(width, height)
	return ChartConfig{
		Width:          width,
		Height:         height,
		MarginTop:      top,
		MarginRight:    right,
		MarginBottom:   bottom,
		MarginLeft:     left,
		ShowLegend:     true,
		LegendPosition: LegendPositionBottom,
		ShowTitle:      true,
		ShowAxes:       true,
		ShowGrid:       true,
		ShowValues:     false,
		ValueFormat:    "%.0f",
		Colors:         nil, // Use palette
	}
}

// PlotArea returns the inner plot area rect.
// W and H are clamped to zero so that oversized margins never produce
// negative dimensions (which would cause panics or inverted rendering).
func (c ChartConfig) PlotArea() Rect {
	return Rect{
		X: c.MarginLeft,
		Y: c.MarginTop,
		W: math.Max(0, c.Width-c.MarginLeft-c.MarginRight),
		H: math.Max(0, c.Height-c.MarginTop-c.MarginBottom),
	}
}

// MinLegendSeriesCount is the smallest series count for which a legend is
// rendered by default. A single-series chart carries its label in the
// chart title or in a direct label, so the legend would be redundant.
// Mirrors internal/tokens.ChartLegendMinSeries; parity is asserted by
// TestChartDirectLabel_Parity in internal/tokens/chart_style_test.go.
const MinLegendSeriesCount = 2

// MaxDirectLabelSeriesCount is the largest series count for which direct
// (in-plot) series labels are preferred over a legend. Above this threshold
// the legend wins because direct labels collide. Mirrors
// internal/tokens.ChartDirectLabelMaxSeries.
const MaxDirectLabelSeriesCount = 4

// useDirectLabels reports whether the chart should suppress its legend and
// draw inline series labels per the executive defaults. Returns true only
// when PreferDirectLabels is set and seriesCount is in the direct-label
// window [MinLegendSeriesCount, MaxDirectLabelSeriesCount]. Outside the
// window the legend remains the right choice — too few or too many series
// to label inline without collision or redundancy.
func useDirectLabels(config ChartConfig, seriesCount int) bool {
	return config.PreferDirectLabels &&
		seriesCount >= MinLegendSeriesCount &&
		seriesCount <= MaxDirectLabelSeriesCount
}
