package diagnostics

import "testing"

func TestDescribeChartPaletteIndistinguishable(t *testing.T) {
	meta, ok := Describe("chart.palette_indistinguishable")
	if !ok || meta.Summary == "" || len(meta.RemediationSteps) == 0 {
		t.Fatalf("describe_finding cannot resolve chart.palette_indistinguishable: %+v ok=%v", meta, ok)
	}
}
