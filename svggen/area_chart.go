package svggen

import (
	"fmt"
)

// =============================================================================
// Area Chart (extends Line Chart)
// =============================================================================

// AreaChartConfig holds configuration for area charts.
type AreaChartConfig struct {
	LineChartConfig

	// Stacked stacks areas on top of each other.
	Stacked bool
}

// DefaultAreaChartConfig returns default area chart configuration.
func DefaultAreaChartConfig(width, height float64) AreaChartConfig {
	lineConfig := DefaultLineChartConfig(width, height)
	lineConfig.FillArea = true
	lineConfig.FillOpacity = 0.5
	lineConfig.ShowMarkers = false

	return AreaChartConfig{
		LineChartConfig: lineConfig,
		Stacked:         false,
	}
}

// AreaChart renders area charts.
type AreaChart struct {
	builder *SVGBuilder
	config  AreaChartConfig
}

// NewAreaChart creates a new area chart renderer.
func NewAreaChart(builder *SVGBuilder, config AreaChartConfig) *AreaChart {
	return &AreaChart{
		builder: builder,
		config:  config,
	}
}

// Draw renders the area chart.
func (ac *AreaChart) Draw(data ChartData) error {
	// Area chart is essentially a line chart with fill enabled
	lineChart := NewLineChart(ac.builder, ac.config.LineChartConfig)
	return lineChart.Draw(data)
}

// StackedAreaChart renders stacked area charts where series are cumulated.
type StackedAreaChart struct {
	builder *SVGBuilder
	config  AreaChartConfig
}

// NewStackedAreaChart creates a new stacked area chart renderer.
func NewStackedAreaChart(builder *SVGBuilder, config AreaChartConfig) *StackedAreaChart {
	return &StackedAreaChart{
		builder: builder,
		config:  config,
	}
}

// Draw renders the stacked area chart by accumulating series values.
func (sac *StackedAreaChart) Draw(data ChartData) error {
	if len(data.Series) == 0 || len(data.Categories) == 0 {
		return fmt.Errorf("stacked area chart requires series and categories")
	}

	numCategories := len(data.Categories)

	// Build cumulative series: each series stacks on top of the previous one.
	// Render in reverse order so the first series appears on top visually.
	stackedData := ChartData{
		Title:      data.Title,
		Subtitle:   data.Subtitle,
		Categories: data.Categories,
		Footnote:   data.Footnote,
		Series:     make([]ChartSeries, len(data.Series)),
		Axis:       data.Axis,
	}

	// Cumulative sums per category
	cumulative := make([]float64, numCategories)

	for i := range data.Series {
		vals := make([]float64, numCategories)
		for j := 0; j < numCategories; j++ {
			v := 0.0
			if j < len(data.Series[i].Values) {
				v = data.Series[i].Values[j]
			}
			cumulative[j] += v
			vals[j] = cumulative[j]
		}
		authored := make([]float64, numCategories)
		copy(authored, data.Series[i].Values)
		stackedData.Series[i] = ChartSeries{
			Name:        data.Series[i].Name,
			Values:      vals,
			Color:       data.Series[i].Color,
			Labels:      data.Series[i].Labels,
			labelValues: authored,
		}
	}

	// Pin each series' identity colour in AUTHORED order before the paint
	// order is reversed. LineChart allocates palette colours by position, so
	// reversing first handed the first series the last series' colour — the
	// same data drew blue/orange as a bar chart and orange/blue as a stacked
	// area (go-slide-creator-b7qqg.19). Explicit series colours are kept.
	colors := resolveColors(sac.config.Colors, sac.builder.StyleGuide(), len(stackedData.Series))
	for i := range stackedData.Series {
		if stackedData.Series[i].Color == nil && i < len(colors) {
			c := colors[i]
			stackedData.Series[i].Color = &c
		}
	}

	// Reverse the series order so first series renders last (on top)
	for i, j := 0, len(stackedData.Series)-1; i < j; i, j = i+1, j-1 {
		stackedData.Series[i], stackedData.Series[j] = stackedData.Series[j], stackedData.Series[i]
	}

	lineChart := NewLineChart(sac.builder, sac.config.LineChartConfig)
	return lineChart.Draw(stackedData)
}
