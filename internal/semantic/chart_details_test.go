package semantic

import "testing"

// Line series can preserve null as a gap. Bar and area series reject it.
func TestChartNullValueIsAGapOnlyInLineCharts(t *testing.T) {
	mk := func(chartType string) *DeckSpec {
		spec, _ := ParseJSON([]byte(`{"meta":{"title":"T"},"slides":[{"kind":"chart_insight","title":"Targets sit in their own series","insights":[{"title":"A","description":"B"}],"chart":{"type":"` + chartType + `","data":{"categories":["2024","2030"],"series":[{"name":"Actual","values":[10,null]},{"name":"Target","values":[null,12]}]}}}]}`))
		return spec
	}
	path := "slides[0].chart.data.series[0].values[1]"
	if !hasCodeAt(t, mk("stacked_bar"), "CHART_VALUE_NOT_NUMERIC", path) {
		t.Error("a null in a stacked_bar series should be refused")
	}
	if !hasCodeAt(t, mk("bar"), "CHART_VALUE_NOT_NUMERIC", path) {
		t.Error("a null in a bar series should be refused")
	}
	if hasCodeAt(t, mk("line"), "CHART_VALUE_NOT_NUMERIC", path) {
		t.Error("a null in a line series was refused; it breaks the line")
	}
	if !hasCodeAt(t, mk("area"), "CHART_VALUE_NOT_NUMERIC", path) {
		t.Error("a null in an area series should still be refused")
	}
}
