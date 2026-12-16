package svggen

import "fmt"

// normalizeStackToPercent turns a stacked bar chart into a 100% stack when
// data.normalize is "percent": every category's segments become their share of
// the category total and the value axis runs 0-100 (go-slide-creator-a9jid).
// It reports whether the chart was normalised.
func normalizeStackToPercent(data map[string]any, chart *ChartData) (bool, error) {
	raw, ok := data["normalize"]
	if !ok || raw == nil {
		return false, nil
	}
	mode, _ := raw.(string)
	if mode != "percent" {
		return false, &ValidationError{Field: "data.normalize", Code: ErrCodeInvalidValue,
			Message: fmt.Sprintf("normalize %v is not supported; the only value is \"percent\"", raw), Value: raw}
	}
	series := make([]ChartSeries, len(chart.Series))
	for si, s := range chart.Series {
		series[si] = s
		series[si].Values = make([]float64, len(s.Values))
	}
	for i := range chart.Categories {
		total := 0.0
		for si, s := range chart.Series {
			if i >= len(s.Values) {
				continue
			}
			if s.Values[i] < 0 {
				return false, &ValidationError{Field: fmt.Sprintf("data.series[%d].values[%d]", si, i), Code: ErrCodeInvalidValue,
					Message: "a 100% stack needs values >= 0", Value: s.Values[i]}
			}
			total += s.Values[i]
		}
		if total <= 0 {
			continue
		}
		for si, s := range chart.Series {
			if i < len(s.Values) {
				series[si].Values[i] = s.Values[i] / total * 100
			}
		}
	}
	chart.Series = series
	lo, hi := 0.0, 100.0
	chart.Axis.Min, chart.Axis.Max = &lo, &hi
	return true, nil
}
