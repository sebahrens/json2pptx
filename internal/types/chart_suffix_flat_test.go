package types

import "testing"

// A _chart-suffixed type reads flat label->value data as the short name does
// (go-slide-creator-n3c8z).
func TestFlatChartDataIsCoercedForTheSuffixedName(t *testing.T) {
	for _, typ := range []ChartType{ChartPie, ChartDonut, ChartFunnel, ChartGauge, ChartTreemap} {
		short := &ChartSpec{Type: typ, Data: map[string]any{"Q1": 12.0, "Q2": 18.0}, DataOrder: []string{"Q1", "Q2"}}
		long := &ChartSpec{Type: ChartType(string(typ) + "_chart"), Data: map[string]any{"Q1": 12.0, "Q2": 18.0}, DataOrder: []string{"Q1", "Q2"}}
		want, _, _ := buildChartDataPayload(short)
		got, _, _ := buildChartDataPayload(long)
		if len(got) != len(want) {
			t.Errorf("%s_chart: payload keys %v, want those of %s: %v", typ, got, typ, want)
		}
		for key := range want {
			if _, ok := got[key]; !ok {
				t.Errorf("%s_chart: payload has no %q (short name has it)", typ, key)
			}
		}
	}
}
