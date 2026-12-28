// Package svggen provides SVG diagram generation.
// This file implements Diagram interfaces for standard chart types (bar, line, pie, donut)
// to enable rendering via the svggen registry.
package svggen

import (
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/svggen/core"
)

// applyAxisTitles reads the axis titles from the request data and widens the
// margins that carry them.
func applyAxisTitles(cfg *ChartConfig, data map[string]any) {
	cfg.XAxisTitle = extractAxisTitle(data, "x_label", "x_axis_title")
	cfg.YAxisTitle = extractAxisTitle(data, "y_label", "y_axis_title")
	if cfg.XAxisTitle != "" {
		cfg.MarginBottom += 20
	}
	if cfg.YAxisTitle != "" {
		cfg.MarginLeft += 20
	}
}

// applyCartesianRequest applies what every cartesian chart takes from its
// request: color overrides (data.colors), axis titles, data_labels and the
// per-slide chart_style token overrides.
func applyCartesianRequest(cfg *ChartConfig, req *RequestEnvelope, builder *SVGBuilder, chartData ChartData) {
	applyCartesianBase(cfg, req, builder)
	applyDataLabelsToConfig(cfg, chartData.DataLabels)
}

// applyCartesianBase is applyCartesianRequest without data_labels, for the
// charts (scatter, bubble, stacked area) that leave ShowValues to the style.
func applyCartesianBase(cfg *ChartConfig, req *RequestEnvelope, builder *SVGBuilder) {
	cfg.Colors = extractChartColorsForRequest(req, builder)
	applyAxisTitles(cfg, req.Data)
	applyChartStyleOverrides(cfg, req.Style)
}

// applyChartStyleOverrides applies a request's legend intent to a ChartConfig:
// the general style.show_legend flag first, then the narrower
// style.chart_style.* token overrides, which win because they are the more
// specific knob. Each chart_style field is a *bool — nil means "leave the
// renderer default in place". The renderer defaults are already aligned with
// internal/tokens.Chart* via DefaultChartConfig and the legend gates in chart
// Draw methods, so a nil override never changes behaviour.
//
// An explicit show_legend means what it says on every chart, including a
// single-series chart where the legend is suppressed by default, rather than
// only disabling direct labels (go-slide-creator-z72f).
func applyChartStyleOverrides(cfg *ChartConfig, style StyleSpec) {
	if cfg == nil {
		return
	}
	if style.ShowLegend {
		cfg.ForceLegendSingleSeries = true
	}
	// One number format for the whole chart — the axis ticks, the data labels and
	// any in-mark label (go-slide-creator-e2ck9).
	cfg.ValueFormatSpec = style.ValueFormat
	overrides := style.ChartStyle
	if overrides == nil {
		return
	}
	if overrides.ShowVerticalGridlines != nil {
		cfg.ShowVerticalGrid = *overrides.ShowVerticalGridlines
	}
	if overrides.ShowSingleSeriesLegend != nil {
		cfg.ForceLegendSingleSeries = *overrides.ShowSingleSeriesLegend
	}
}

// =============================================================================
// Bar Chart Diagram
// =============================================================================

// BarChartDiagram implements the Diagram interface for bar charts.
type BarChartDiagram struct{ BaseDiagram }

// Validate checks that the request data is valid for a bar chart.
func (d *BarChartDiagram) Validate(req *RequestEnvelope) error {
	if comboHasLineSeries(req.Data) {
		return (&ConsultingChartDiagram{NewBaseDiagram("combo_chart")}).Validate(req)
	}
	if err := validateBarScale(req, false); err != nil {
		return err
	}
	if err := validateCategoriesAndSeries(req.Data, "bar_chart", true, 1); err != nil {
		return err
	}
	if err := validateHighlight(req.Data); err != nil {
		return err
	}
	return validateAxisBounds(req.Data, false)
}

// validateHighlight rejects a data.highlight entry that names no category.
func validateHighlight(data map[string]any) error {
	cats, _ := toStringSlice(data["categories"])
	_, _, err := resolveHighlight(data, cats)
	return err
}

func validateBarScale(req *RequestEnvelope, stacked bool) error {
	switch req.Style.Scale {
	case "", "linear":
		return nil
	case "log":
		if stacked {
			return &ValidationError{Field: "style.scale", Code: ErrCodeInvalidValue, Message: "log scale is not supported for stacked bar charts"}
		}
		categories, _ := toStringSlice(req.Data["categories"])
		annotations := extractAnnotations(req.Data)
		if err := resolveCalloutCategories(annotations, categories); err != nil {
			return err
		}
		return validateLogAnnotations(annotations, len(categories))
	default:
		return &ValidationError{Field: "style.scale", Code: ErrCodeInvalidValue, Message: "bar chart scale must be 'linear' or 'log'", Value: req.Style.Scale}
	}
}

// Render generates an SVG document for the bar chart.
func (d *BarChartDiagram) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder implements DiagramWithBuilder for multi-format support.
func (d *BarChartDiagram) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	if comboHasLineSeries(req.Data) {
		// A series that says type "line" makes the chart a combo: columns
		// for the rest, the line on its own scale when its units differ.
		return (&ConsultingChartDiagram{NewBaseDiagram("combo_chart")}).RenderWithBuilder(req)
	}
	return RenderWithHelper(req, drawBarChartRequest)
}

// drawBarChartRequest draws a bar chart from a request. The area chart calls
// it too, for categories that are not a sequence (see areaFallsBackToBars).
func drawBarChartRequest(builder *SVGBuilder, req *RequestEnvelope) error {
	return drawBarVariant(builder, req, barVariant{name: "bar_chart", sortAscending: true, applyScale: true})
}

// barVariant is what tells the bar, stacked bar and grouped bar diagrams apart.
type barVariant struct {
	name          string // diagram type, used for defaults and error text
	stacked       bool   // segments stack on one bar and the legend is forced on
	checkBounds   bool   // reject data outside the axis bounds before sorting
	sortAscending bool   // sort_by orders ascending (bar) instead of as given
	applyScale    bool   // honour style.scale
}

// drawBarVariant draws a bar chart from a request.
func drawBarVariant(builder *SVGBuilder, req *RequestEnvelope, v barVariant) error {
	chartData, err := extractChartData(req)
	if err != nil {
		return err
	}
	if v.checkBounds {
		if err := checkChartAxisBounds(chartData, true); err != nil {
			return err
		}
	}
	percentStack := false
	if v.stacked {
		if percentStack, err = normalizeStackToPercent(req.Data, &chartData); err != nil {
			return err
		}
	}
	if err := sortBarCategories(req, &chartData, v.sortAscending); err != nil {
		return err
	}
	horizontal, err := resolveOrientation(req.Data)
	if err != nil {
		return err
	}

	config := DefaultBarChartConfig(builder.Width(), builder.Height())
	config.Horizontal = horizontal
	config.ShowTitle = req.Title != ""
	// ShowLegend defaults to true in DefaultChartConfig; Draw only renders a
	// legend for multi-series data. Do not override it with req.Style.ShowLegend
	// because Go's bool zero value cannot tell "false" from "not set": an
	// explicit true is a force-on signal that disables the direct-label path,
	// which would otherwise replace the legend with inline labels.
	config.PreferDirectLabels = !req.Style.ShowLegend
	config.ShowValues = resolveDefaultShowValues(req, v.name, chartData)
	if v.applyScale {
		config.Scale = req.Style.Scale
	}
	config.Stacked = v.stacked
	if v.stacked {
		// A stack always shows its legend: it is how the segments are told apart.
		config.ShowLegend = true
	}

	applyCartesianRequest(&config.ChartConfig, req, builder, chartData)
	if percentStack && config.ValueFormat == "%.0f" && config.ValueFormatSpec == nil {
		config.ValueFormat = "%.0f%%"
	}

	chart := NewBarChart(builder, config)
	if err := chart.Draw(chartData); err != nil {
		return fmt.Errorf("%s render failed: %w", v.name, err)
	}
	return nil
}

// areaFallsBackToBars reports whether an area chart's x axis is a set of
// unordered categories (regions, products) rather than a sequence. An area
// joins neighbouring values with a slope, which claims a trend between
// "Europe" and "Asia Pacific" that does not exist; such data is drawn as bars
// (go-slide-creator-n978t). Periods, numbers, ordinal scales and time data
// keep the area, and data.as_area forces it.
func areaFallsBackToBars(req *RequestEnvelope, chart ChartData) bool {
	if forced, ok := req.Data["as_area"].(bool); ok && forced {
		return false
	}
	if len(chart.Categories) < 2 {
		return false
	}
	for _, s := range chart.Series {
		if s.HasTimeData() || len(s.XValues) > 0 {
			return false
		}
	}
	return !looksLikeTimeCategories(chart.Categories) && !looksOrdinal(chart.Categories)
}

// =============================================================================
// Line Chart Diagram
// =============================================================================

// LineChartDiagram implements the Diagram interface for line charts.
type LineChartDiagram struct{ BaseDiagram }

// Validate checks that the request data is valid for a line chart.
func (d *LineChartDiagram) Validate(req *RequestEnvelope) error {
	data := req.Data

	// Check for series (required for all line charts)
	series, hasSeries := data["series"]
	if !hasSeries {
		return &ValidationError{Field: "data.series", Code: ErrCodeRequired, Message: "line_chart requires 'series' field. Expected format: {\"categories\": [\"Jan\", \"Feb\"], \"series\": [{\"name\": \"Sales\", \"values\": [10, 20]}]}"}
	}

	seriesSlice, ok := toSeriesSlice(series)
	if !ok || len(seriesSlice) == 0 {
		return &ValidationError{Field: "data.series", Code: ErrCodeInvalidType, Message: "line_chart 'series' must be a non-empty array of objects, e.g. [{\"name\": \"Sales\", \"values\": [10, 20]}]", Value: series}
	}
	if err := validateAxisBounds(data, false); err != nil {
		return err
	}

	// Check if this is a time-series chart (has time_strings or time_values in series)
	isTimeSeries := false
	for _, s := range seriesSlice {
		if _, hasTimeStrings := s["time_strings"]; hasTimeStrings {
			isTimeSeries = true
			break
		}
		if _, hasTimeValues := s["time_values"]; hasTimeValues {
			isTimeSeries = true
			break
		}
	}

	// Categories are required for non-time-series charts
	normalizeCategoryAliases(data)
	if !isTimeSeries {
		categories, hasCats := data["categories"]
		if !hasCats {
			return &ValidationError{Field: "data.categories", Code: ErrCodeRequired, Message: "line_chart requires 'categories' field (or time_strings/time_values in series for time-series). Expected: {\"categories\": [\"Jan\", \"Feb\"], ...} or {\"series\": [{\"time_strings\": [\"2024-01\", \"2024-02\"], \"values\": [10, 20]}]}"}
		}

		catSlice, ok := toStringSlice(categories)
		if !ok || len(catSlice) == 0 {
			return &ValidationError{Field: "data.categories", Code: ErrCodeInvalidType, Message: "line_chart 'categories' must be a non-empty array of strings, e.g. [\"Jan\", \"Feb\", \"Mar\"]", Value: categories}
		}
		// One value per category (go-slide-creator-pcrp). A time series is
		// exempt: its x positions come from the series' own time fields.
		return validateSeriesValues(seriesSlice, len(catSlice), "line_chart")
	}

	return validateSeriesValues(seriesSlice, 0, "line_chart")
}

// Render generates an SVG document for the line chart.
func (d *LineChartDiagram) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder implements DiagramWithBuilder for multi-format support.
func (d *LineChartDiagram) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	return RenderWithHelper(req, func(builder *SVGBuilder, req *RequestEnvelope) error {
		chartData, err := extractChartData(req)
		if err != nil {
			return err
		}

		width, height := builder.Width(), builder.Height()
		config := DefaultLineChartConfig(width, height)
		// Markers on every point of a dense chart are clutter: only up to
		// LineMarkersMaxPoints points carry them (go-slide-creator-kbzu2).
		config.ShowMarkers = lineMarkersByDefault(chartData)
		config.ShowTitle = req.Title != ""
		// ShowLegend kept at default true; Draw only renders for multi-series.
		// Explicit ShowLegend=true forces the legend back on by disabling
		// the direct-label path; otherwise direct labels replace the legend
		// for series counts in the executive direct-label window.
		config.PreferDirectLabels = !req.Style.ShowLegend
		config.ShowValues = resolveDefaultShowValues(req, "line_chart", chartData)
		// ShowGrid defaults to true in DefaultChartConfig for professional dashboards.

		applyCartesianRequest(&config.ChartConfig, req, builder, chartData)

		chart := NewLineChart(builder, config)
		if err := chart.Draw(chartData); err != nil {
			return fmt.Errorf("line_chart render failed: %w", err)
		}
		return nil
	})
}

// =============================================================================
// Pie Chart Diagram
// =============================================================================

// PieChartDiagram implements the Diagram interface for pie charts.
type PieChartDiagram struct{ BaseDiagram }

// Validate checks that the request data is valid for a pie chart.
func (d *PieChartDiagram) Validate(req *RequestEnvelope) error {
	return validatePieValues(req.Data, "pie_chart")
}

// validatePieValues checks that data.values is a non-empty array of numbers;
// pie and donut charts share it, name being the chart type in the messages.
func validatePieValues(data map[string]any, name string) error {
	values, hasValues := data["values"]
	if !hasValues {
		return &ValidationError{Field: "data.values", Code: ErrCodeRequired, Message: name + " requires 'values' field. Expected format: {\"categories\": [\"A\", \"B\", \"C\"], \"values\": [40, 30, 30]}"}
	}

	valSlice, ok := toFloat64Slice(values)
	if !ok || len(valSlice) == 0 {
		return &ValidationError{Field: "data.values", Code: ErrCodeInvalidType, Message: name + " 'values' must be a non-empty array of numbers, e.g. [40, 30, 30]", Value: values}
	}

	return nil
}

// Render generates an SVG document for the pie chart.
func (d *PieChartDiagram) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder implements DiagramWithBuilder for multi-format support.
func (d *PieChartDiagram) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	return RenderWithHelper(req, func(builder *SVGBuilder, req *RequestEnvelope) error {
		return drawPieVariant(builder, req, DefaultPieChartConfig, "pie_chart")
	})
}

// drawPieVariant draws a pie or donut chart from a request; the two differ
// only in their default config and the name in the error.
func drawPieVariant(builder *SVGBuilder, req *RequestEnvelope, defaults func(width, height float64) PieChartConfig, name string) error {
	chartData := extractPieChartData(req)
	if err := preparePieData(req, &chartData); err != nil {
		return err
	}

	config := defaults(builder.Width(), builder.Height())
	config.ValueFormatSpec = req.Style.ValueFormat
	config.ShowTitle = req.Title != ""
	// The legend is on by default (the slices show values, not names), unless
	// few enough slices are labelled "Name NN%" directly
	// (go-slide-creator-ihlsr).
	config.NameInLabel = pieUsesDirectLabels(req, pieSliceCount(chartData))
	config.ShowLegend = !config.NameInLabel

	config.Colors = extractChartColorsForRequest(req, builder)

	chart := NewPieChart(builder, config)
	if err := chart.Draw(chartData); err != nil {
		return fmt.Errorf("%s render failed: %w", name, err)
	}
	return nil
}

// =============================================================================
// Donut Chart Diagram
// =============================================================================

// DonutChartDiagram implements the Diagram interface for donut charts.
type DonutChartDiagram struct{ BaseDiagram }

// Validate checks that the request data is valid for a donut chart.
func (d *DonutChartDiagram) Validate(req *RequestEnvelope) error {
	return validatePieValues(req.Data, "donut_chart")
}

// Render generates an SVG document for the donut chart.
func (d *DonutChartDiagram) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder implements DiagramWithBuilder for multi-format support.
func (d *DonutChartDiagram) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	return RenderWithHelper(req, func(builder *SVGBuilder, req *RequestEnvelope) error {
		return drawPieVariant(builder, req, DefaultDonutChartConfig, "donut_chart")
	})
}

// =============================================================================
// Area Chart Diagram
// =============================================================================

// AreaChartDiagram implements the Diagram interface for area charts.
type AreaChartDiagram struct{ BaseDiagram }

// Validate checks that the request data is valid for an area chart.
func (d *AreaChartDiagram) Validate(req *RequestEnvelope) error {
	if err := validateCategoriesAndSeries(req.Data, "area_chart", true, 1); err != nil {
		return err
	}
	return validateAxisBounds(req.Data, false)
}

// Render generates an SVG document for the area chart.
func (d *AreaChartDiagram) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder implements DiagramWithBuilder for multi-format support.
func (d *AreaChartDiagram) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	return RenderWithHelper(req, func(builder *SVGBuilder, req *RequestEnvelope) error {
		chartData, err := extractChartData(req)
		if err != nil {
			return err
		}
		if areaFallsBackToBars(req, chartData) {
			return drawBarChartRequest(builder, req)
		}

		width, height := builder.Width(), builder.Height()
		config := DefaultAreaChartConfig(width, height)
		config.ShowTitle = req.Title != ""
		// ShowLegend kept at default true; Draw only renders for multi-series.
		// Explicit ShowLegend=true forces the legend back on by disabling
		// the direct-label path.
		config.PreferDirectLabels = !req.Style.ShowLegend
		config.ShowValues = resolveDefaultShowValues(req, "area_chart", chartData)
		// ShowGrid defaults to true in DefaultChartConfig for professional dashboards.

		applyCartesianRequest(&config.ChartConfig, req, builder, chartData)

		chart := NewAreaChart(builder, config)
		if err := chart.Draw(chartData); err != nil {
			return fmt.Errorf("area_chart render failed: %w", err)
		}
		return nil
	})
}

// =============================================================================
// Radar Chart Diagram
// =============================================================================

// RadarChartDiagram implements the Diagram interface for radar charts.
type RadarChartDiagram struct{ BaseDiagram }

// Validate checks that the request data is valid for a radar chart.
func (d *RadarChartDiagram) Validate(req *RequestEnvelope) error {
	data := req.Data

	// Accept "labels" or "axes" as aliases for "categories"
	if _, hasCats := data["categories"]; !hasCats {
		if labels, ok := data["labels"]; ok {
			data["categories"] = labels
		} else if axes, ok := data["axes"]; ok {
			data["categories"] = axes
		}
	}

	// Check for categories (axes)
	categories, hasCats := data["categories"]
	if !hasCats {
		return &ValidationError{Field: "data.categories", Code: ErrCodeRequired, Message: "radar_chart requires 'categories' (or 'labels'/'axes') field. Expected format: {\"categories\": [\"Speed\", \"Power\", \"Range\"], \"series\": [{\"name\": \"Model A\", \"values\": [8, 6, 7]}]}"}
	}

	catSlice, ok := toStringSlice(categories)
	if !ok || len(catSlice) < 3 {
		return &ValidationError{Field: "data.categories", Code: ErrCodeConstraint, Message: "radar_chart 'categories' must have at least 3 items (axes), e.g. [\"Speed\", \"Power\", \"Range\"]", Value: categories}
	}

	// Check for series
	series, hasSeries := data["series"]
	if !hasSeries {
		return &ValidationError{Field: "data.series", Code: ErrCodeRequired, Message: "radar_chart requires 'series' field. Expected: {\"series\": [{\"name\": \"Model A\", \"values\": [8, 6, 7]}]}"}
	}

	seriesSlice, ok := toSeriesSlice(series)
	if !ok || len(seriesSlice) == 0 {
		return &ValidationError{Field: "data.series", Code: ErrCodeInvalidType, Message: "radar_chart 'series' must be a non-empty array of objects, e.g. [{\"name\": \"Model A\", \"values\": [8, 6, 7]}]", Value: series}
	}

	// One value per axis: a radar with a short series draws a polygon that
	// closes through the origin (go-slide-creator-pcrp).
	if err := validateSeriesValues(seriesSlice, len(catSlice), "radar_chart"); err != nil {
		return err
	}
	// The radial scale starts at the centre (0): a negative value was clamped
	// there silently, indistinguishable from 0 (go-slide-creator-csclk.16).
	for i, s := range seriesSlice {
		nums, _ := toFloat64Slice(s["values"])
		for j, v := range nums {
			if v < 0 {
				return &ValidationError{
					Field:   fmt.Sprintf("data.series[%d].values[%d]", i, j),
					Code:    ErrCodeConstraint,
					Message: fmt.Sprintf("radar_chart values must be >= 0 (%s has %v on %q); the radial axis starts at the centre — shift the scores or use a bar chart for signed data", seriesName(s, i), v, catSlice[j]),
					Value:   v,
				}
			}
		}
	}
	return nil
}

// Render generates an SVG document for the radar chart.
func (d *RadarChartDiagram) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder implements DiagramWithBuilder for multi-format support.
func (d *RadarChartDiagram) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	return RenderWithHelper(req, func(builder *SVGBuilder, req *RequestEnvelope) error {
		chartData, err := extractChartData(req)
		if err != nil {
			return err
		}

		width, height := builder.Width(), builder.Height()
		config := DefaultRadarChartConfig(width, height)
		config.ShowTitle = req.Title != ""
		// ShowLegend kept at default true; Draw only renders for multi-series.
		config.ShowValues = req.Style.ShowValues
		// ShowGrid defaults to true in DefaultChartConfig for professional dashboards.
		// Only disable if the request explicitly sets show_grid (Go zero-value means unset).

		// Apply color overrides from data.colors (array of hex strings).
		config.Colors = extractChartColorsForRequest(req, builder)

		// Apply per-slide chart_style token overrides.
		applyChartStyleOverrides(&config.ChartConfig, req.Style)

		chart := NewRadarChart(builder, config)
		if err := chart.Draw(chartData); err != nil {
			return fmt.Errorf("radar_chart render failed: %w", err)
		}
		return nil
	})
}

// =============================================================================
// Scatter Chart Diagram
// =============================================================================

// ScatterChartDiagram implements the Diagram interface for scatter charts.
type ScatterChartDiagram struct{ BaseDiagram }

// Validate checks that the request data is valid for a scatter chart.
func (d *ScatterChartDiagram) Validate(req *RequestEnvelope) error {
	return validateCategoriesAndSeries(req.Data, "scatter_chart", false, 1)
}

// Render generates an SVG document for the scatter chart.
func (d *ScatterChartDiagram) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder implements DiagramWithBuilder for multi-format support.
func (d *ScatterChartDiagram) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	return RenderWithHelper(req, func(builder *SVGBuilder, req *RequestEnvelope) error {
		chartData, err := extractScatterChartData(req)
		if err != nil {
			return err
		}

		width, height := builder.Width(), builder.Height()
		config := DefaultScatterChartConfig(width, height)
		config.ShowTitle = req.Title != ""
		// ShowLegend kept at default true; Draw only renders for multi-series.
		config.ShowValues = req.Style.ShowValues
		// Map ShowValues → ShowLabels so that enabling show_values in the
		// request style causes scatter point labels to be rendered.
		config.ShowLabels = req.Style.ShowValues
		// ShowGrid defaults to true in DefaultChartConfig for professional dashboards.

		// Colors, axis titles (with their margins) and chart_style overrides.
		applyCartesianBase(&config.ChartConfig, req, builder)

		chart := NewScatterChart(builder, config)
		if err := chart.Draw(chartData); err != nil {
			return fmt.Errorf("scatter_chart render failed: %w", err)
		}
		return nil
	})
}

// extractScatterChartData extracts ChartData for scatter charts with X values.
//
// Supports two series formats:
//  1. Parallel arrays: {"values": [y1,y2,...], "x_values": [x1,x2,...]}
//  2. Point objects:   {"points": [{"x": x1, "y": y1}, {"x": x2, "y": y2}, ...]}
//
// Format 2 is produced by ChartSpec.ToDiagramSpec() when converting
// map[string]float64 data into scatter chart format.
//
//nolint:gocognit // complex chart rendering logic
func extractScatterChartData(req *RequestEnvelope) (ChartData, error) {
	data := req.Data
	chartData := ChartData{
		Title:    req.Title,
		Subtitle: req.Subtitle,
	}

	// Parse footnote from data payload.
	opt(req.Data, "footnote", &chartData.Footnote)

	// Extract series with x_values support
	if series, ok := data["series"]; ok {
		seriesSlice, ok := toSeriesSlice(series)
		if !ok {
			return chartData, fmt.Errorf("invalid series format")
		}

		chartData.Series = make([]ChartSeries, len(seriesSlice))
		for i, s := range seriesSlice {
			cs := ChartSeries{}

			opt(s, "name", &cs.Name)

			// Format 1: parallel arrays (values + x_values)
			if values, ok := s["values"]; ok {
				if valSlice, ok := toFloat64Slice(values); ok {
					cs.Values = valSlice
				}
			}

			if xValues, ok := s["x_values"]; ok {
				if xSlice, ok := toFloat64Slice(xValues); ok {
					cs.XValues = xSlice
				}
			}

			// Extract labels for Format 1 (parallel arrays).
			// Labels are string arrays that identify each data point.
			if labels, ok := s["labels"]; ok {
				if lblSlice, ok := toStringSlice(labels); ok {
					cs.Labels = lblSlice
				}
			}

			// Format 2: point objects (points: [{x, y}, ...])
			// Used by ChartSpec.ToDiagramSpec() for scatter charts.
			if len(cs.Values) == 0 {
				if points, ok := s["points"]; ok {
					if pointSlice, ok := toPointSlice(points); ok {
						cs.XValues = make([]float64, len(pointSlice))
						cs.Values = make([]float64, len(pointSlice))
						cs.Labels = make([]string, len(pointSlice))
						for j, pt := range pointSlice {
							cs.XValues[j] = pt.x
							cs.Values[j] = pt.y
							cs.Labels[j] = pt.label
						}
					}
				}
			}

			chartData.Series[i] = cs
		}
	}

	return chartData, nil
}

// scatterPoint holds x, y, and optional label from a point object.
type scatterPoint struct {
	x, y  float64
	label string
}

// toPointSlice converts an interface{} to a slice of scatterPoint.
// Expects []map[string]any with "x" and "y" keys (and optional "label").
func toPointSlice(v any) ([]scatterPoint, bool) {
	var maps []map[string]any

	switch val := v.(type) {
	case []map[string]any:
		maps = val
	case []any:
		maps = make([]map[string]any, len(val))
		for i, item := range val {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, false
			}
			maps[i] = m
		}
	default:
		return nil, false
	}

	if len(maps) == 0 {
		return nil, false
	}

	points := make([]scatterPoint, len(maps))
	for i, m := range maps {
		xVal, okX := toFloat64(m["x"])
		yVal, okY := toFloat64(m["y"])
		if !okX || !okY {
			return nil, false
		}
		points[i] = scatterPoint{x: xVal, y: yVal}
		opt(m, "label", &points[i].label)
	}
	return points, true
}

// toFloat64 converts a numeric interface{} to float64.
func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

// =============================================================================
// Stacked Bar Chart Diagram
// =============================================================================

// StackedBarChartDiagram implements the Diagram interface for stacked bar charts.
type StackedBarChartDiagram struct{ BaseDiagram }

// Validate checks that the request data is valid for a stacked bar chart.
func (d *StackedBarChartDiagram) Validate(req *RequestEnvelope) error {
	if err := validateBarScale(req, true); err != nil {
		return err
	}
	if err := validateCategoriesAndSeries(req.Data, "stacked_bar_chart", true, 1); err != nil {
		return err
	}
	return validateAxisBounds(req.Data, true)
}

// Render generates an SVG document for the stacked bar chart.
func (d *StackedBarChartDiagram) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder implements DiagramWithBuilder for multi-format support.
func (d *StackedBarChartDiagram) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	return RenderWithHelper(req, func(builder *SVGBuilder, req *RequestEnvelope) error {
		return drawBarVariant(builder, req, barVariant{name: "stacked_bar_chart", stacked: true, checkBounds: true})
	})
}

// =============================================================================
// Helper Functions
// =============================================================================

// getOutputDimensions extracts width and height from the request.
// Priority: explicit Width/Height > Preset > defaults (800x600).
func getOutputDimensions(req *RequestEnvelope) (width, height float64) {
	width = 800
	height = 600

	// Check preset first (can be overridden by explicit dimensions)
	if req.Output.Preset != "" {
		if w, h, ok := getPresetDimensions(req.Output.Preset); ok {
			width = float64(w)
			height = float64(h)
		}
	}

	// Explicit dimensions override preset
	if req.Output.Width > 0 {
		width = float64(req.Output.Width)
	}
	if req.Output.Height > 0 {
		height = float64(req.Output.Height)
	}

	return width, height
}

// applyStyleToBuilder applies style settings to the SVGBuilder.
func applyStyleToBuilder(builder *SVGBuilder, style StyleSpec) {
	// Apply the full StyleSpec → StyleGuide conversion which handles
	// ThemeColors (template palette), named palettes, custom color arrays,
	// font family, background, and surface colors.
	// Handling only explicit Palette arrays would miss ThemeColors and render
	// every chart in the default Tableau 10 palette regardless of the theme.
	guide := StyleGuideFromSpec(style)
	builder.SetStyleGuide(guide)

	// Draw background fill if explicitly specified.
	// StyleGuideFromSpec stores the background color in the palette, but
	// doesn't draw it — that's the builder's job.
	if style.Background != "" {
		if bgColor, err := ParseColor(style.Background); err == nil {
			builder.SetFillColor(bgColor)
			builder.FillRect(builder.Bounds())
		}
	}
}

// extractChartColors extracts optional hex or theme-slot overrides from
// req.Data["colors"]. The renderer passes its resolved template palette so
// "accent1" means the template's accent1, not the default palette's accent1.
// Returns nil when no colors are specified, causing charts to fall back to the
// style guide palette via resolveColors.
func extractChartColorsForRequest(req *RequestEnvelope, builder *SVGBuilder) []Color {
	palette := builder.StyleGuide().Palette
	// data_palette can reorder the style guide's accent slots. A named scheme
	// color must still point at the template slot, exactly as native OOXML does.
	if len(req.Style.ThemeColors) > 0 {
		palette = NewPaletteFromThemeColorsRaw(req.Style.ThemeColors)
	}
	if colors := extractChartColorsWithTheme(req.Data, palette, req.Style.ThemeColors); colors != nil {
		return colors
	}
	seriesList, _ := toSeriesSlice(req.Data["series"])
	return deckSeriesColors(req.Style, builder.StyleGuide(), len(seriesList))
}

func extractChartColorsWithTheme(data map[string]any, palette *Palette, theme []ThemeColorInput) []Color {
	raw, ok := data["colors"]
	if !ok {
		return nil
	}
	strSlice, ok := toStringSlice(raw)
	if !ok || len(strSlice) == 0 {
		return nil
	}
	colors := make([]Color, 0, len(strSlice))
	for _, s := range strSlice {
		s = strings.TrimSpace(s)
		if c, ok := chartSchemeColor(strings.ToLower(s), palette, theme); ok {
			colors = append(colors, c)
			continue
		}
		if c, err := ParseColor(s); err == nil {
			colors = append(colors, c)
		}
	}
	if len(colors) == 0 {
		return nil
	}
	return colors
}

func chartSchemeColor(name string, palette *Palette, theme []ThemeColorInput) (Color, bool) {
	for _, slot := range theme {
		if strings.EqualFold(slot.Name, name) {
			if c, err := ParseColor(slot.RGB); err == nil {
				return c, true
			}
			return Color{}, false
		}
	}
	switch name {
	case "accent1":
		return palette.Accent1, true
	case "accent2":
		return palette.Accent2, true
	case "accent3":
		return palette.Accent3, true
	case "accent4":
		return palette.Accent4, true
	case "accent5":
		return palette.Accent5, true
	case "accent6":
		return palette.Accent6, true
	case "dk1":
		return palette.TextPrimary, true
	case "dk2":
		return palette.TextSecondary, true
	case "lt1":
		return palette.Background, true
	case "lt2":
		return palette.Surface, true
	}
	return Color{}, false
}

// uniqueCategoryLabels returns categories with every repeat made distinct, so
// each gets its own band: CategoricalScale looks a position up by label, and
// Q1..Q4 for two years drew all repeats on top of the first occurrence
// (go-slide-creator-wb0x4). A repeat gains trailing no-break spaces, which
// print as nothing but keep the labels unequal. The input is not modified.
func uniqueCategoryLabels(cats []string) []string {
	seen := make(map[string]bool, len(cats))
	var out []string
	for i, c := range cats {
		label := c
		for seen[label] {
			label += "\u00a0"
		}
		seen[label] = true
		if label != c && out == nil {
			out = append([]string(nil), cats...)
		}
		if out != nil {
			out[i] = label
		}
	}
	if out == nil {
		return cats
	}
	return out
}

// extractChartData extracts ChartData from a request envelope.
func extractChartData(req *RequestEnvelope) (ChartData, error) {
	data := req.Data
	chartData := ChartData{
		Title:    req.Title,
		Subtitle: req.Subtitle,
	}

	// Parse footnote from data payload.
	opt(data, "footnote", &chartData.Footnote)

	// Extract categories
	if cats, ok := data["categories"]; ok {
		if catSlice, ok := toStringSlice(cats); ok {
			chartData.Categories = uniqueCategoryLabels(catSlice)
		}
	}

	// Extract series
	if series, ok := data["series"]; ok {
		seriesSlice, ok := toSeriesSlice(series)
		if !ok {
			return chartData, fmt.Errorf("invalid series format")
		}

		chartData.Series = make([]ChartSeries, len(seriesSlice))
		for i, s := range seriesSlice {
			cs := ChartSeries{}

			opt(s, "name", &cs.Name)

			if values, ok := s["values"]; ok {
				if valSlice, ok := toFloat64SliceNullable(values); ok {
					cs.Values = valSlice
				}
			}
			opt(s, "style", &cs.LineStyle)
			cs.PointColors = seriesPointColors(s)
			cs.LabelPoints = seriesLabelPoints(s, chartData.Categories)

			// Extract time_strings for time-series support
			if timeStrings, ok := s["time_strings"]; ok {
				if tsSlice, ok := toStringSlice(timeStrings); ok {
					cs.TimeStrings = tsSlice
				}
			}

			// Extract time_values (Unix timestamps) for time-series support
			if timeValues, ok := s["time_values"]; ok {
				if tvSlice, ok := toInt64Slice(timeValues); ok {
					cs.TimeValues = tvSlice
				}
			}

			chartData.Series[i] = cs
		}
	}

	rows, err := extractDataRows(data, len(chartData.Categories))
	if err != nil {
		return chartData, err
	}
	chartData.DataRows = rows

	// Extract annotations
	chartData.Annotations = extractAnnotations(data)
	if err := resolveCalloutCategories(chartData.Annotations, chartData.Categories); err != nil {
		return chartData, err
	}

	// Extract data label config
	chartData.DataLabels = extractDataLabels(data)

	if err := resolveChartHighlight(data, &chartData); err != nil {
		return chartData, err
	}

	// Authored value-axis bounds (go-slide-creator-929jm). Stacked charts
	// re-check against their stack totals in their own Render.
	axis, err := parseAxisBounds(data)
	if err != nil {
		return chartData, err
	}
	chartData.Axis = axis
	return chartData, checkChartAxisBounds(chartData, false)
}

// resolveChartHighlight reads data.highlight onto the chart. On a
// multi-series chart it names the series the slide is about
// (go-slide-creator-kbzu2); entries that name no series fall back to the
// category reading, which multi-series charts ignore.
func resolveChartHighlight(data map[string]any, chartData *ChartData) error {
	if len(chartData.Series) > 1 {
		if sh, set, err := resolveSeriesHighlight(data, chartData.Series); err == nil && set {
			chartData.SeriesHighlight, chartData.SeriesHighlightSet = sh, true
			return nil
		}
	}
	highlight, set, err := resolveHighlight(data, chartData.Categories)
	if err != nil {
		return err
	}
	chartData.Highlight, chartData.HighlightSet = highlight, set
	return nil
}

// applyDataLabelsToConfig applies DataLabelConfig to ChartConfig's ShowValues/ValueFormat.
func applyDataLabelsToConfig(config *ChartConfig, dlc *DataLabelConfig) {
	if dlc == nil {
		return
	}
	config.ShowValues = true
	if dlc.Format != "" {
		config.ValueFormat = dlc.Format
	}
}

// extractAnnotations extracts chart annotations from the data map.
func extractAnnotations(data map[string]any) []Annotation {
	raw, ok := data["annotations"]
	if !ok {
		return nil
	}
	annSlice, ok := toAnySlice(raw)
	if !ok {
		return nil
	}

	annotations := make([]Annotation, 0, len(annSlice))
	for _, item := range annSlice {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}

		ann := Annotation{}

		if kind, ok := m["kind"].(string); ok {
			ann.Kind = AnnotationKind(kind)
		}
		opt(m, "axis", &ann.Axis)
		if v, ok := toFloat64(m["value"]); ok {
			ann.Value = v
		}
		opt(m, "label", &ann.Label)
		opt(m, "style", &ann.Style)
		optColorPtr(m, &ann.Color)
		opt(m, "series", &ann.Series)
		opt(m, "method", &ann.Method)
		if x, ok := toFloat64(m["x"]); ok {
			ann.X = x
		} else if name, ok := m["x"].(string); ok {
			ann.XCategory = name
		}
		if y, ok := toFloat64(m["y"]); ok {
			ann.Y = y
		}
		if v, ok := toFloat64(m["from"]); ok {
			ann.From = v
		} else if name, ok := m["from"].(string); ok {
			ann.FromCategory = name
		}
		if v, ok := toFloat64(m["to"]); ok {
			ann.To = v
		} else if name, ok := m["to"].(string); ok {
			ann.ToCategory = name
		}
		opt(m, "text", &ann.Text)
		if n, ok := toFloat64(m["number"]); ok && n >= 1 && n == math.Trunc(n) {
			ann.Number = int(n)
		}
		if emphasis, ok := m["emphasis"].(bool); ok {
			ann.Emphasis = emphasis
		}

		annotations = append(annotations, ann)
	}

	return annotations
}

// resolveCalloutCategories turns a callout's x given as a category name into
// the index of that category (exact match first, then ignoring case and
// surrounding space). A name that matches no category is a validation error:
// coercing it to index 0 anchored the callout on the wrong bar with no
// finding (go-slide-creator-ygrsz).
func resolveCalloutCategories(annotations []Annotation, categories []string) error {
	for i := range annotations {
		ann := &annotations[i]
		if (ann.Kind == AnnotationReferenceBand && ann.Axis == "x") || ann.Kind == AnnotationBracket {
			if err := checkRangeCategories(i, ann, categories); err != nil {
				return err
			}
			continue
		}
		if (ann.Kind != AnnotationCallout && ann.Kind != AnnotationMarker) || ann.XCategory == "" {
			continue
		}
		idx := calloutCategoryIndex(ann.XCategory, categories)
		if idx < 0 {
			return &ValidationError{
				Field:   fmt.Sprintf("data.annotations[%d].x", i),
				Code:    ErrCodeInvalidValue,
				Message: fmt.Sprintf("%s x %q matches no category; use a category name as listed in data.categories or its 0-based index", ann.Kind, ann.XCategory),
				Value:   ann.XCategory,
			}
		}
		ann.X = float64(idx)
	}
	return nil
}

// checkRangeCategories validates the from/to category names of a band or
// bracket annotation.
func checkRangeCategories(i int, ann *Annotation, categories []string) error {
	for key, name := range map[string]string{"from": ann.FromCategory, "to": ann.ToCategory} {
		if name == "" {
			continue
		}
		if _, ok := bandCategoryIndex(name, 0, categories); !ok {
			return &ValidationError{
				Field:   fmt.Sprintf("data.annotations[%d].%s", i, key),
				Code:    ErrCodeInvalidValue,
				Message: fmt.Sprintf("%s %s %q matches no category; use a category name as listed in data.categories or its 0-based index", ann.Kind, key, name),
				Value:   name,
			}
		}
	}
	return nil
}

// calloutCategoryIndex is the index of the named category (exact match first,
// then ignoring case and surrounding space), or -1.
func calloutCategoryIndex(name string, categories []string) int {
	for k, c := range categories {
		if c == name {
			return k
		}
	}
	for k, c := range categories {
		if strings.EqualFold(strings.TrimSpace(c), strings.TrimSpace(name)) {
			return k
		}
	}
	return -1
}

// extractDataLabels extracts data label configuration from the data map.
func extractDataLabels(data map[string]any) *DataLabelConfig {
	raw, ok := data["data_labels"]
	if !ok {
		return nil
	}
	// data_labels: true turns labels on with defaults; false leaves them off
	// (go-slide-creator-csclk.10: a bool is honoured, not ignored).
	if on, isBool := raw.(bool); isBool {
		if on {
			return &DataLabelConfig{}
		}
		return nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil
	}

	dlc := &DataLabelConfig{}
	opt(m, "format", &dlc.Format)
	return dlc
}

// toInt64Slice attempts to convert an interface{} to []int64.
func toInt64Slice(v any) ([]int64, bool) {
	switch val := v.(type) {
	case []int64:
		return val, true
	case []any:
		result := make([]int64, len(val))
		for i, item := range val {
			switch n := item.(type) {
			case float64:
				result[i] = int64(n)
			case int:
				result[i] = int64(n)
			case int64:
				result[i] = n
			default:
				return nil, false
			}
		}
		return result, true
	case []int:
		result := make([]int64, len(val))
		for i, n := range val {
			result[i] = int64(n)
		}
		return result, true
	case []float64:
		result := make([]int64, len(val))
		for i, n := range val {
			result[i] = int64(n)
		}
		return result, true
	}
	return nil, false
}

// extractPieChartData extracts ChartData for pie/donut charts.
func extractPieChartData(req *RequestEnvelope) ChartData {
	data := req.Data
	chartData := ChartData{
		Title:    req.Title,
		Subtitle: req.Subtitle,
	}

	// Parse footnote from data payload.
	opt(data, "footnote", &chartData.Footnote)

	// Normalize aliases so "labels" maps to "categories".
	normalizeCategoryAliases(data)

	// Extract categories (labels)
	if cats, ok := data["categories"]; ok {
		if catSlice, ok := toStringSlice(cats); ok {
			chartData.Categories = catSlice
		}
	}

	// Extract values
	if values, ok := data["values"]; ok {
		if valSlice, ok := toFloat64Slice(values); ok {
			// Create a single series with the values
			chartData.Series = []ChartSeries{
				{
					Name:   "Values",
					Values: valSlice,
				},
			}
		}
	}

	return chartData
}

// toStringSlice attempts to convert an interface{} to []string.
func toStringSlice(v any) ([]string, bool) {
	switch val := v.(type) {
	case []string:
		return val, true
	case []any:
		result := make([]string, len(val))
		for i, item := range val {
			if s, ok := item.(string); ok {
				result[i] = s
			} else {
				return nil, false
			}
		}
		return result, true
	}
	return nil, false
}

// toFloat64Slice attempts to convert an interface{} to []float64.
func toFloat64Slice(v any) ([]float64, bool) {
	switch val := v.(type) {
	case []float64:
		return val, true
	case []any:
		result := make([]float64, len(val))
		for i, item := range val {
			switch n := item.(type) {
			case float64:
				result[i] = n
			case int:
				result[i] = float64(n)
			case int64:
				result[i] = float64(n)
			default:
				return nil, false
			}
		}
		return result, true
	case []int:
		result := make([]float64, len(val))
		for i, n := range val {
			result[i] = float64(n)
		}
		return result, true
	}
	return nil, false
}

// seriesPointColors reads series.point_colors: one entry per value, a colour
// ("#C00000" or a scheme name such as "accent2") or empty/null for the default.
func seriesPointColors(s map[string]any) []string {
	raw, ok := toAnySlice(s["point_colors"])
	if !ok {
		return nil
	}
	out := make([]string, len(raw))
	for i, v := range raw {
		out[i], _ = v.(string)
	}
	return out
}

// seriesLabelPoints reads series.label_points: categories (names) or 0-based
// indices whose value labels are drawn although labels are off.
func seriesLabelPoints(s map[string]any, categories []string) []int {
	raw, ok := toAnySlice(s["label_points"])
	if !ok {
		return nil
	}
	var out []int
	for _, e := range raw {
		if i, ok := highlightIndex(e, categories); ok {
			out = append(out, i)
		}
	}
	return out
}

// toFloat64SliceNullable is toFloat64Slice that also accepts null entries,
// which become NaN: a gap in a line (go-slide-creator-a9jid). Charts other
// than the line chart refuse a null in their validators before they draw.
func toFloat64SliceNullable(v any) ([]float64, bool) {
	arr, ok := v.([]any)
	if !ok {
		return toFloat64Slice(v)
	}
	out := make([]float64, len(arr))
	for i, item := range arr {
		if item == nil {
			out[i] = math.NaN()
			continue
		}
		one, ok := toFloat64Slice([]any{item})
		if !ok {
			return nil, false
		}
		out[i] = one[0]
	}
	return out, true
}

// toAnySlice converts various typed slices to []any.
// This is needed because Go's type system treats []map[string]any and []any
// as distinct types that cannot be directly type-asserted.
func toAnySlice(v any) ([]any, bool) {
	switch s := v.(type) {
	case []any:
		return s, true
	case []map[string]any:
		result := make([]any, len(s))
		for i, val := range s {
			result[i] = val
		}
		return result, true
	default:
		return nil, false
	}
}

// extractAxisTitle returns the first non-empty string value found in data
// for any of the given keys. This supports multiple naming conventions
// (e.g., "x_label" vs "x_axis_title") for axis titles.
func extractAxisTitle(data map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := data[key].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

// toSeriesSlice attempts to convert an interface{} to []map[string]any.
func toSeriesSlice(v any) ([]map[string]any, bool) {
	switch val := v.(type) {
	case []map[string]any:
		return val, true
	case []any:
		result := make([]map[string]any, len(val))
		for i, item := range val {
			if m, ok := item.(map[string]any); ok {
				result[i] = m
			} else {
				return nil, false
			}
		}
		return result, true
	}
	return nil, false
}

// =============================================================================
// Render Helper
// =============================================================================

// DrawFunc is a function that draws diagram content onto an SVGBuilder.
// It receives the pre-configured builder and request, and returns an error if drawing fails.
type DrawFunc func(builder *SVGBuilder, req *RequestEnvelope) error

// RenderWithHelper executes the common RenderWithBuilder boilerplate:
// 1. Auto-applies FitMode "contain" for all charts if not set
// 2. Extracts dimensions from request (with defaults)
// 3. Applies FitMode to calculate actual content dimensions
// 4. Creates and configures an SVGBuilder
// 5. Applies style settings from request
// 6. Scales typography for output dimensions
// 7. Calls the provided draw function
// 8. Renders and returns the builder and document
//
// When FitMode is "contain", the content is rendered at dimensions that preserve
// aspect ratio. The returned SVGDocument includes metadata about the content
// dimensions and offset for proper embedding.
//
// This reduces duplication across 20+ diagram types that all follow the same pattern.
func RenderWithHelper(req *RequestEnvelope, draw DrawFunc) (*SVGBuilder, *SVGDocument, error) {
	// Auto-apply FitMode "contain" for all charts to prevent stretching.
	// Every diagram has a natural aspect ratio defined by its render dimensions;
	// stretching to fill an arbitrarily-shaped placeholder distorts the content.
	// "contain" fits the diagram within the placeholder while preserving aspect ratio.
	if req.Output.FitMode == "" {
		req.Output.FitMode = "contain"
	}

	containerW, containerH := getOutputDimensions(req)

	// Apply fit mode to get actual content dimensions
	contentW, contentH, offsetX, offsetY := applyFitMode(req, containerW, containerH)

	// Create builder with content dimensions
	// The content will be properly sized, and the offset is used for positioning
	builder := NewSVGBuilder(contentW, contentH)
	applyStyleToBuilder(builder, req.Style)
	scaleTypographyForBuilder(builder, contentW, contentH, req.Output.Preset, req.Style.ViewingMode)
	applyPlacementTypography(builder, req.Style, contentW, contentH)

	if err := draw(builder, req); err != nil {
		return nil, nil, err
	}
	reportAuthoredChartClutter(builder, req)
	reportPlacementReadability(builder, req.Style, contentW, contentH)

	doc, err := builder.Render()
	if err != nil {
		return nil, nil, err
	}

	// Store fit mode metadata in the document for downstream use
	doc.FitMode = req.Output.FitMode
	doc.ContainerWidth = containerW
	doc.ContainerHeight = containerH
	doc.OffsetX = offsetX
	doc.OffsetY = offsetY

	return builder, doc, nil
}

// applyFitMode calculates content dimensions and offset based on fit mode.
// Returns the content dimensions to draw at and the offset to center it within the container.
func applyFitMode(req *RequestEnvelope, containerW, containerH float64) (contentW, contentH, offsetX, offsetY float64) {
	fitMode := req.Output.FitMode
	if fitMode == "" || fitMode == "stretch" {
		// Default: use container dimensions directly
		return containerW, containerH, 0, 0
	}

	// Determine source aspect ratio
	srcW, srcH := getSourceAspectRatio(req)
	if srcW <= 0 || srcH <= 0 {
		// Fallback to container dimensions
		return containerW, containerH, 0, 0
	}

	return FitDimensions(fitMode, srcW, srcH, containerW, containerH)
}

// getSourceAspectRatio determines the natural aspect ratio for the diagram type.
// Uses AspectRatio from output spec if set, otherwise container ratio.
//
// All chart types — including circular ones (pie, donut, radar, gauge) — use the
// container ratio. This means "contain" fit mode is effectively a no-op: the SVG
// canvas fills the entire placeholder, and each chart type handles its circular
// shape internally via min(W,H) inscribed rendering. This avoids the problem where
// forcing a 1:1 canvas shrinks the chart to a small square in wide placeholders,
// wasting significant horizontal space that labels and legends could use.
func getSourceAspectRatio(req *RequestEnvelope) (srcW, srcH float64) {
	// If explicit aspect ratio is set, use it
	if req.Output.AspectRatio > 0 {
		return req.Output.AspectRatio, 1.0
	}

	// All charts use container ratio (effectively no constraint).
	// Circular charts (pie, donut, radar, gauge) inscribe their shapes in
	// min(W,H) internally, and benefit from the extra width for labels/legends.
	return float64(req.Output.Width), float64(req.Output.Height)
}

// RenderWithHelperDimensions is like RenderWithHelper but with custom default dimensions.
// Use this for diagrams that need non-standard defaults (e.g., timeline uses 400 height).
//
// FitMode is applied consistently with RenderWithHelper: the custom default dimensions
// define the diagram's natural aspect ratio, and FitMode "contain" (the default) ensures
// the content is scaled to fit within the container without stretching.
func RenderWithHelperDimensions(req *RequestEnvelope, defaultWidth, defaultHeight float64, draw DrawFunc) (*SVGBuilder, *SVGDocument, error) {
	// Auto-apply FitMode "contain" to prevent stretching in non-matching placeholders,
	// consistent with RenderWithHelper.
	if req.Output.FitMode == "" {
		req.Output.FitMode = "contain"
	}

	// Get the container dimensions (what the placeholder wants).
	// If explicit dimensions are set, those become the container; otherwise use custom defaults.
	containerW, containerH := getOutputDimensionsWithDefaults(req, defaultWidth, defaultHeight)

	// Apply fit mode: use the custom default dimensions as the natural aspect ratio
	// so the diagram preserves its intended proportions within the container.
	contentW, contentH, offsetX, offsetY := applyFitModeWithSource(
		req.Output.FitMode, defaultWidth, defaultHeight, containerW, containerH, req,
	)

	builder := NewSVGBuilder(contentW, contentH)
	applyStyleToBuilder(builder, req.Style)
	scaleTypographyForBuilder(builder, contentW, contentH, req.Output.Preset, req.Style.ViewingMode)
	applyPlacementTypography(builder, req.Style, contentW, contentH)

	if err := draw(builder, req); err != nil {
		return nil, nil, err
	}
	reportPlacementReadability(builder, req.Style, contentW, contentH)

	doc, err := builder.Render()
	if err != nil {
		return nil, nil, err
	}

	// Store fit mode metadata in the document for downstream use
	doc.FitMode = req.Output.FitMode
	doc.ContainerWidth = containerW
	doc.ContainerHeight = containerH
	doc.OffsetX = offsetX
	doc.OffsetY = offsetY

	return builder, doc, nil
}

// applyFitModeWithSource calculates content dimensions using explicit source dimensions
// as the natural aspect ratio. This is used by RenderWithHelperDimensions where the
// diagram's natural dimensions are known (the custom defaults), rather than being
// inferred from the request type.
func applyFitModeWithSource(fitMode string, srcW, srcH, containerW, containerH float64, req *RequestEnvelope) (contentW, contentH, offsetX, offsetY float64) {
	if fitMode == "" || fitMode == "stretch" {
		return containerW, containerH, 0, 0
	}

	// If explicit aspect ratio is set on the request, use it instead of defaults.
	if req.Output.AspectRatio > 0 {
		srcW = req.Output.AspectRatio
		srcH = 1.0
	} else if req.Output.Width > 0 && req.Output.Height > 0 {
		// The caller sized the box. A diagram's "natural" aspect is a default
		// for callers that give no dimensions, not a constraint on one that
		// does: fitting 1100x700 inside an 11.5in x 4.75in placeholder left an
		// org chart 6.85in wide with 40% of the slide's width empty, and gantt
		// and timeline did the same (go-slide-creator-rkq0). These diagrams lay
		// out from the canvas they are handed, so handing them the real box is
		// a relayout, not a stretch. Charts already work this way
		// (getSourceAspectRatio returns the container ratio for all of them).
		return containerW, containerH, 0, 0
	}

	if srcW <= 0 || srcH <= 0 {
		return containerW, containerH, 0, 0
	}

	return FitDimensions(fitMode, srcW, srcH, containerW, containerH)
}

// scaleTypographyForBuilder scales the builder's typography for the given output.
// If a known layout preset is provided, uses hand-tuned PresetTypography values
// for deterministic, professionally calibrated font sizes.
// Falls back to ScaleForDimensions (geometric mean with caps) for unknown presets.
func scaleTypographyForBuilder(builder *SVGBuilder, width, height float64, preset, viewingMode string) {
	style := builder.StyleGuide()
	if style == nil || style.Typography == nil {
		return
	}

	// Try preset lookup first — deterministic, hand-tuned values.
	if preset != "" {
		if t := TypographyForPreset(preset); t != nil {
			// Preserve font family and fallbacks from the current style
			// (which may have been customized via StyleSpec).
			t.FontFamily = style.Typography.FontFamily
			t.FallbackFonts = style.Typography.FallbackFonts
			style.Typography = t
			applySmallTextFloor(style.Typography, viewingMode)
			return
		}
	}

	// Fallback: geometric mean scaling with min/max caps.
	style.Typography = style.Typography.ScaleForDimensions(width, height)
	applySmallTextFloor(style.Typography, viewingMode)
}

// LabelFloor is the size below which a renderer that fits a label itself does
// not shrink it: the viewing floor on a presented slide, else the builder's
// own fitter floor.
func LabelFloor(b *SVGBuilder, fallback float64) float64 {
	if style := b.StyleGuide(); style != nil && style.Typography != nil && style.Typography.ReadableFloor > fallback {
		return style.Typography.ReadableFloor
	}
	return fallback
}

// placementScale converts SVG user points to the points that appear on the
// actual slide. An authored 800px canvas inside a 2-inch cell is not 800pt
// wide on screen, even though svggen's internal layout uses that canvas.
func placementScale(style StyleSpec, width, height float64) float64 {
	if style.PlacementWidthPt <= 0 || style.PlacementHeightPt <= 0 || width <= 0 || height <= 0 ||
		math.IsNaN(style.PlacementWidthPt) || math.IsNaN(style.PlacementHeightPt) ||
		math.IsInf(style.PlacementWidthPt, 0) || math.IsInf(style.PlacementHeightPt, 0) ||
		math.IsNaN(width) || math.IsNaN(height) || math.IsInf(width, 0) || math.IsInf(height, 0) {
		return 0
	}
	return math.Min(style.PlacementWidthPt/width, style.PlacementHeightPt/height)
}

// applyPlacementTypography scales the diagram's type model to its physical
// placement so embedded text meets the same readability floor as native text
// (go-slide-creator-h3x1i). Every role is raised in proportion until the
// SMALLEST role (small labels or captions) reaches the floor in placed points,
// and the builder's fitter floor (ClampFontSize / ClampFontSizeForRect) is set
// to the same placed floor so a fitter cannot shrink a label back below it.
// A diagram that still draws sub-floor text (a hard-coded size) is reported by
// reportPlacementReadability.
func applyPlacementTypography(builder *SVGBuilder, style StyleSpec, width, height float64) {
	scale := placementScale(style, width, height)
	if scale <= 0 || style.MinReadablePt <= 0 || builder.style == nil || builder.style.Typography == nil {
		return
	}
	floorUser := math.Ceil(style.MinReadablePt/scale - 1e-6)
	if floorUser > builder.MinFontSize() {
		builder.SetMinFontSize(floorUser)
	}
	typ := builder.style.Typography
	smallest := typ.SizeSmall
	if typ.SizeCaption > 0 && (smallest <= 0 || typ.SizeCaption < smallest) {
		smallest = typ.SizeCaption
	}
	if smallest <= 0 {
		return
	}
	factor := floorUser / smallest
	if factor <= 1 {
		return
	}
	typ.SizeTitle *= factor
	typ.SizeSubtitle *= factor
	typ.SizeHeading *= factor
	typ.SizeBody *= factor
	typ.SizeSmall *= factor
	typ.SizeCaption *= factor
	typ.wholeSizes()
}

func reportPlacementReadability(builder *SVGBuilder, style StyleSpec, width, height float64) {
	scale := placementScale(style, width, height)
	minDrawn := builder.MinDrawnFontSize()
	if scale <= 0 || style.MinReadablePt <= 0 || minDrawn <= 0 {
		return
	}
	actualPt := minDrawn * scale
	if actualPt+0.05 >= style.MinReadablePt {
		return
	}
	// Same policy as native text (go-slide-creator-h3x1i): the size is measured
	// at the placement, not predicted, and applyPlacementTypography already
	// scaled the type model to the floor, so what remains below it is refused.
	builder.AddFinding(core.Finding{
		Code:     core.FindingTextBelowReadableMin,
		Severity: core.SeverityRefuse,
		Message:  fmt.Sprintf("embedded diagram text renders at %.1fpt in its PPTX cell, below the %.0fpt readability floor; simplify the diagram or enlarge its cell", actualPt, style.MinReadablePt),
		Fix: &core.FixSuggestion{Kind: "simplify_or_enlarge_diagram", Params: map[string]any{
			"actual_pt": actualPt, "min_pt": style.MinReadablePt,
		}},
	})
}

// applySmallTextFloor raises the text roles to the viewing mode's floor. A
// deck presented in a room reads every chart label at the slide body step
// (12pt): ticks as before, and now also data labels, legends, axis titles,
// subtitles and captions, which the role floors alone left at 10-11pt beside
// 12pt pattern text (go-slide-creator-9nk6a). A dense report keeps the role
// floors and only lifts small labels to 10pt.
func applySmallTextFloor(typography *Typography, viewingMode string) {
	floor := 10.0
	if viewingMode == "live-presentation" {
		floor = ChartStepBodyPt
		typography.ReadableFloor = floor
		for _, size := range []*float64{&typography.SizeSubtitle, &typography.SizeHeading, &typography.SizeBody, &typography.SizeCaption} {
			if *size < floor {
				*size = floor
			}
		}
	}
	if typography.SizeSmall < floor {
		typography.SizeSmall = floor
	}
}

// getOutputDimensionsWithDefaults extracts dimensions with custom defaults.
func getOutputDimensionsWithDefaults(req *RequestEnvelope, defaultWidth, defaultHeight float64) (width, height float64) {
	width = defaultWidth
	height = defaultHeight

	if req.Output.Width > 0 {
		width = float64(req.Output.Width)
	}
	if req.Output.Height > 0 {
		height = float64(req.Output.Height)
	}

	return width, height
}

// RenderFromBuilder generates an SVGDocument from a RenderWithBuilder implementation.
// This is a simple wrapper that calls RenderWithBuilder and discards the builder.
func RenderFromBuilder(rwb func(*RequestEnvelope) (*SVGBuilder, *SVGDocument, error), req *RequestEnvelope) (*SVGDocument, error) {
	_, doc, err := rwb(req)
	return doc, err
}

// =============================================================================
// Bubble Chart Diagram
// =============================================================================

// BubbleChartDiagram implements the Diagram interface for bubble charts.
type BubbleChartDiagram struct{ BaseDiagram }

// Validate checks that the request data is valid for a bubble chart.
func (d *BubbleChartDiagram) Validate(req *RequestEnvelope) error {
	if err := validateCategoriesAndSeries(req.Data, "bubble_chart", false, 1); err != nil {
		return err
	}
	data, err := extractBubbleChartData(req)
	if err != nil {
		return err
	}
	// A bubble's area encodes its size, and a negative number has no area
	// (go-slide-creator-b7qqg.21). Zero is allowed and drawn at the minimum
	// visible marker.
	for i, s := range data.Series {
		for j, v := range s.BubbleValues {
			if v < 0 {
				return &ValidationError{
					Field:   fmt.Sprintf("data.series[%d].bubble_values[%d]", i, j),
					Code:    ErrCodeInvalidValue,
					Message: "bubble_chart sizes must be zero or positive: bubble area is proportional to size, and a negative size has no area. Plot the signed quantity on an axis instead",
					Value:   v,
				}
			}
		}
	}
	return nil
}

// Render generates an SVG document for the bubble chart.
func (d *BubbleChartDiagram) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder implements DiagramWithBuilder for multi-format support.
func (d *BubbleChartDiagram) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	return RenderWithHelper(req, func(builder *SVGBuilder, req *RequestEnvelope) error {
		chartData, err := extractBubbleChartData(req)
		if err != nil {
			return err
		}

		width, height := builder.Width(), builder.Height()
		config := DefaultScatterChartConfig(width, height)
		config.ShowTitle = req.Title != ""
		// ShowLegend kept at default true; Draw only renders for multi-series.
		config.ShowValues = req.Style.ShowValues
		config.ShowLabels = req.Style.ShowValues
		// ShowGrid defaults to true in DefaultChartConfig for professional dashboards.
		config.VariableSize = true

		applyCartesianBase(&config.ChartConfig, req, builder)

		chart := NewScatterChart(builder, config)
		if err := chart.Draw(chartData); err != nil {
			return fmt.Errorf("bubble_chart render failed: %w", err)
		}
		return nil
	})
}

// extractBubbleChartData extracts ChartData for bubble charts with bubble_values.
//
//nolint:gocognit // complex chart rendering logic
func extractBubbleChartData(req *RequestEnvelope) (ChartData, error) {
	data := req.Data
	chartData := ChartData{
		Title:    req.Title,
		Subtitle: req.Subtitle,
	}

	// Parse footnote from data payload.
	opt(data, "footnote", &chartData.Footnote)

	if series, ok := data["series"]; ok {
		seriesSlice, ok := toSeriesSlice(series)
		if !ok {
			return chartData, fmt.Errorf("invalid series format")
		}

		chartData.Series = make([]ChartSeries, len(seriesSlice))
		for i, s := range seriesSlice {
			cs := ChartSeries{}

			opt(s, "name", &cs.Name)

			if values, ok := s["values"]; ok {
				if valSlice, ok := toFloat64Slice(values); ok {
					cs.Values = valSlice
				}
			}

			if xValues, ok := s["x_values"]; ok {
				if xSlice, ok := toFloat64Slice(xValues); ok {
					cs.XValues = xSlice
				}
			}

			if bubbleValues, ok := s["bubble_values"]; ok {
				if bSlice, ok := toFloat64Slice(bubbleValues); ok {
					cs.BubbleValues = bSlice
				}
			}
			if labels, ok := s["labels"]; ok {
				labelSlice, valid := toStringSlice(labels)
				if !valid {
					return chartData, fmt.Errorf("bubble_chart series[%d].labels must contain only strings", i)
				}
				cs.Labels = labelSlice
			}

			// Fallback: series with "points" array of {x, y, size, label} objects
			// (produced by buildStructuredChartData in chart.go for bubble charts).
			// Handle both []any (JSON unmarshal) and []map[string]any (direct construction).
			if len(cs.Values) == 0 {
				parseBubblePoint := func(pointIdx int, m map[string]any) error {
					x, ok := toFloat64(m["x"])
					if !ok {
						return fmt.Errorf("bubble_chart series[%d].points[%d].x must be a number", i, pointIdx)
					}
					y, ok := toFloat64(m["y"])
					if !ok {
						return fmt.Errorf("bubble_chart series[%d].points[%d].y must be a number", i, pointIdx)
					}
					size := 0.0
					if rawSize, present := m["size"]; present {
						var valid bool
						size, valid = toFloat64(rawSize)
						if !valid {
							return fmt.Errorf("bubble_chart series[%d].points[%d].size must be a number", i, pointIdx)
						}
					}
					cs.XValues = append(cs.XValues, x)
					cs.Values = append(cs.Values, y)
					cs.BubbleValues = append(cs.BubbleValues, size)
					label, _ := m["label"].(string)
					cs.Labels = append(cs.Labels, label)
					return nil
				}
				switch pts := s["points"].(type) {
				case []any:
					for pointIdx, item := range pts {
						if m, ok := item.(map[string]any); ok {
							if err := parseBubblePoint(pointIdx, m); err != nil {
								return chartData, err
							}
						}
					}
				case []map[string]any:
					for pointIdx, m := range pts {
						if err := parseBubblePoint(pointIdx, m); err != nil {
							return chartData, err
						}
					}
				}
			}

			chartData.Series[i] = cs
		}
		return chartData, nil
	}

	// Fallback: per-category format where each key maps to an array of
	// {x, y, size, label} objects, e.g.:
	//   {"Indonesia": [{"x":48, "y":280, "size":3.2, "label":"..."}], ...}
	// Convert to series format grouped by category name.
	var err error
	chartData.Series, err = parseBubblePerCategoryData(data)
	return chartData, err
}

// parseBubblePerCategoryData converts per-category bubble data to ChartSeries.
// Input format: {"CategoryName": [{"x": float, "y": float, "size": float, "label": string}], ...}
func parseBubblePerCategoryData(data map[string]any) ([]ChartSeries, error) {
	// Skip known metadata keys
	skip := map[string]bool{
		"title": true, "subtitle": true, "series": true,
		"colors": true, "x_label": true, "y_label": true,
		"x_axis_title": true, "y_axis_title": true,
		"data_order": true, "footnote": true,
	}

	var series []ChartSeries
	for key, val := range data {
		if skip[key] {
			continue
		}
		arr, ok := val.([]any)
		if !ok || len(arr) == 0 {
			continue
		}

		cs := ChartSeries{Name: key}
		for pointIdx, item := range arr {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			x, ok := toFloat64(m["x"])
			if !ok {
				return nil, fmt.Errorf("bubble_chart category %q point[%d].x must be a number", key, pointIdx)
			}
			y, ok := toFloat64(m["y"])
			if !ok {
				return nil, fmt.Errorf("bubble_chart category %q point[%d].y must be a number", key, pointIdx)
			}
			size := 0.0
			if rawSize, present := m["size"]; present {
				var valid bool
				size, valid = toFloat64(rawSize)
				if !valid {
					return nil, fmt.Errorf("bubble_chart category %q point[%d].size must be a number", key, pointIdx)
				}
			}
			cs.XValues = append(cs.XValues, x)
			cs.Values = append(cs.Values, y)
			cs.BubbleValues = append(cs.BubbleValues, size)
			label, _ := m["label"].(string)
			cs.Labels = append(cs.Labels, label)
		}
		if len(cs.Values) > 0 {
			series = append(series, cs)
		}
	}
	return series, nil
}

// =============================================================================
// Stacked Area Chart Diagram
// =============================================================================

// StackedAreaChartDiagram implements the Diagram interface for stacked area charts.
type StackedAreaChartDiagram struct{ BaseDiagram }

// Validate checks that the request data is valid for a stacked area chart.
func (d *StackedAreaChartDiagram) Validate(req *RequestEnvelope) error {
	if err := validateCategoriesAndSeries(req.Data, "stacked_area_chart", true, 1); err != nil {
		return err
	}
	// Stacked areas fill each running total down to the baseline, so a
	// negative value shrinks the total and its band is painted under the
	// previous one — invisible (go-slide-creator-csclk.6).
	seriesSlice, _ := toSeriesSlice(req.Data["series"])
	for i, s := range seriesSlice {
		nums, _ := toFloat64Slice(s["values"])
		for j, v := range nums {
			if v < 0 {
				return &ValidationError{
					Field:   fmt.Sprintf("data.series[%d].values[%d]", i, j),
					Code:    ErrCodeConstraint,
					Message: fmt.Sprintf("stacked_area_chart values must be >= 0 (%s has %v); a negative band cannot be drawn in a stacked area — use stacked_bar_chart for signed stacks", seriesName(s, i), v),
					Value:   v,
				}
			}
		}
	}
	return validateAxisBounds(req.Data, true)
}

// Render generates an SVG document for the stacked area chart.
func (d *StackedAreaChartDiagram) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder implements DiagramWithBuilder for multi-format support.
func (d *StackedAreaChartDiagram) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	return RenderWithHelper(req, func(builder *SVGBuilder, req *RequestEnvelope) error {
		chartData, err := extractChartData(req)
		if err != nil {
			return err
		}
		percentStack, err := normalizeStackToPercent(req.Data, &chartData)
		if err != nil {
			return err
		}
		if err := checkChartAxisBounds(chartData, true); err != nil {
			return err
		}

		width, height := builder.Width(), builder.Height()
		config := DefaultAreaChartConfig(width, height)
		config.ShowTitle = req.Title != ""
		// ShowLegend kept at default true; Draw only renders for multi-series.
		// A few bands are named at their right end instead; an explicit
		// ShowLegend=true keeps the legend.
		config.PreferDirectLabels = !req.Style.ShowLegend
		config.ShowValues = req.Style.ShowValues
		// ShowGrid defaults to true in DefaultChartConfig for professional dashboards.
		config.Stacked = true

		applyCartesianBase(&config.ChartConfig, req, builder)
		if percentStack && config.ValueFormat == "%.0f" && config.ValueFormatSpec == nil {
			config.ValueFormat = "%.0f%%"
		}

		chart := NewStackedAreaChart(builder, config)
		if err := chart.Draw(chartData); err != nil {
			return fmt.Errorf("stacked_area_chart render failed: %w", err)
		}
		return nil
	})
}

// =============================================================================
// Grouped Bar Chart Diagram
// =============================================================================

// GroupedBarChartDiagram implements the Diagram interface for grouped bar charts.
type GroupedBarChartDiagram struct{ BaseDiagram }

// Validate checks that the request data is valid for a grouped bar chart.
func (d *GroupedBarChartDiagram) Validate(req *RequestEnvelope) error {
	if err := validateBarScale(req, false); err != nil {
		return err
	}
	if err := validateCategoriesAndSeries(req.Data, "grouped_bar_chart", true, 2); err != nil {
		return err
	}
	return validateAxisBounds(req.Data, false)
}

// Render generates an SVG document for the grouped bar chart.
func (d *GroupedBarChartDiagram) Render(req *RequestEnvelope) (*SVGDocument, error) {
	return RenderFromBuilder(d.RenderWithBuilder, req)
}

// RenderWithBuilder implements DiagramWithBuilder for multi-format support.
func (d *GroupedBarChartDiagram) RenderWithBuilder(req *RequestEnvelope) (*SVGBuilder, *SVGDocument, error) {
	return RenderWithHelper(req, func(builder *SVGBuilder, req *RequestEnvelope) error {
		return drawBarVariant(builder, req, barVariant{name: "grouped_bar_chart", applyScale: true})
	})
}

// layoutPresetDimensions maps preset names to pixel dimensions.
var layoutPresetDimensions = map[string][2]int{
	"slide_16x9":   {1920, 1080},
	"content_16x9": {1600, 900},
	"half_16x9":    {760, 720},
	"third_16x9":   {500, 720},
	"slide_4x3":    {1024, 768},
	"half_4x3":     {420, 540},
	"square":       {600, 600},
	"thumbnail":    {400, 300},
}

// getPresetDimensions returns the width and height for a named layout preset.
func getPresetDimensions(preset string) (width, height int, ok bool) {
	dims, found := layoutPresetDimensions[preset]
	if !found {
		return 0, 0, false
	}
	return dims[0], dims[1], true
}
