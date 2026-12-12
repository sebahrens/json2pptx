package slides

import (
	"slices"
	"strings"
)

// alignSiblingCharts keeps charts over the same categories on one slide
// comparable (go-slide-creator-ogkyc). A single-series bar chart sorts itself
// descending and accents its largest bar, so three charts of the same five
// sites came out in three orders with a different site highlighted in each,
// the best site included. Among bar-family regions that share their category
// list, a chart that does not say otherwise takes the first authored data.sort
// (else the authored order) and, when it has one series, the first authored
// data.highlight (else none). Region and chart maps are copied; the author's
// payload is never mutated.
func alignSiblingCharts(regions []map[string]any) []map[string]any {
	groups := map[string][]int{}
	for i, r := range regions {
		if key, ok := siblingChartKey(r); ok {
			groups[key] = append(groups[key], i)
		}
	}
	var out []map[string]any
	for _, idx := range groups {
		if len(idx) < 2 {
			continue
		}
		slices.Sort(idx)
		sortValue, highlight := siblingDefaults(regions, idx)
		for _, i := range idx {
			data := regionChartData(regions[i])
			_, hasSort := data["sort"]
			_, hasHighlight := data["highlight"]
			needHighlight := !hasHighlight && singleSeries(data)
			if hasSort && !needHighlight {
				continue
			}
			if out == nil {
				out = slices.Clone(regions)
			}
			out[i] = alignedRegion(regions[i], data, sortValue, highlight, !hasSort, needHighlight)
		}
	}
	if out == nil {
		return regions
	}
	return out
}

// siblingDefaults is the sort and highlight a group of sibling charts shares:
// the first authored value, else "none" / no highlight.
func siblingDefaults(regions []map[string]any, idx []int) (sortValue, highlight any) {
	for _, i := range idx {
		data := regionChartData(regions[i])
		if sortValue == nil {
			sortValue = data["sort"]
		}
		if highlight == nil && singleSeries(data) {
			highlight = data["highlight"]
		}
	}
	if sortValue == nil {
		sortValue = "none"
	}
	if highlight == nil {
		highlight = []any{}
	}
	return sortValue, highlight
}

// alignedRegion copies region, its chart and the chart data, filling in the
// shared sort and highlight where the author left them out.
func alignedRegion(region, data map[string]any, sortValue, highlight any, setSort, setHighlight bool) map[string]any {
	dataCopy := map[string]any{}
	for k, v := range data {
		dataCopy[k] = v
	}
	if setSort {
		dataCopy["sort"] = sortValue
	}
	if setHighlight {
		dataCopy["highlight"] = highlight
	}
	chartCopy := map[string]any{}
	chart, _ := region["chart"].(map[string]any)
	for k, v := range chart {
		chartCopy[k] = v
	}
	chartCopy["data"] = dataCopy
	regionCopy := map[string]any{}
	for k, v := range region {
		regionCopy[k] = v
	}
	regionCopy["chart"] = chartCopy
	return regionCopy
}

func regionChartData(r map[string]any) map[string]any {
	chart, _ := r["chart"].(map[string]any)
	data, _ := chart["data"].(map[string]any)
	return data
}

func singleSeries(data map[string]any) bool {
	series, _ := data["series"].([]any)
	return len(series) <= 1
}

// siblingChartKey identifies a bar-family chart region by its category list.
func siblingChartKey(r map[string]any) (string, bool) {
	if strField(r, "kind") != RegionChart || chartSpec(r) == nil {
		return "", false
	}
	chart := chartSpec(r)
	switch strings.TrimSuffix(chart.Type, "_chart") {
	case "bar", "column", "grouped_bar", "stacked_bar":
	default:
		return "", false
	}
	var cats []string
	for _, field := range []string{"categories", "labels", "x_labels"} {
		if list, ok := chart.Data[field].([]any); ok && len(list) > 0 {
			for _, c := range list {
				s, isString := c.(string)
				if !isString {
					return "", false
				}
				cats = append(cats, s)
			}
			break
		}
	}
	if len(cats) == 0 {
		return "", false
	}
	return strings.Join(cats, "\x00"), true
}
