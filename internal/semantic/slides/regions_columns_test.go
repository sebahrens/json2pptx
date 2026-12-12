package slides

import "testing"

// go-slide-creator-2kee4: side by side, a KPI row beside a wide table gives the
// table the width of its columns, and two content regions share the slack in
// proportion to need.
func TestRegionsColumnsKPIBesideTableFollowsNeed(t *testing.T) {
	kpis := map[string]any{"kind": RegionKPIs, "kpis": []any{
		map[string]any{"value": "32%", "label": "Margin"}, map[string]any{"value": "3.1%", "label": "Churn"}}}
	row := func(v ...any) []any { return v }
	table := map[string]any{"kind": RegionTable, "headers": row("Segment", "Revenue", "Margin", "Churn"),
		"rows": []any{row("Enterprise", "€14m", "36%", "1.2%"), row("Mid-market", "€5m", "29%", "2.4%")}}
	axis, _, err := RegionGroupShares(policyBody(ArrangeColumns, kpis, table))
	if err != nil {
		t.Fatal(err)
	}
	if axis[1] <= axis[0] || axis[0]+axis[1] < 99.9 || axis[0]+axis[1] > 100.1 {
		t.Errorf("kpis beside a table = %v, want the table wider and the shares at 100", axis)
	}
	// A chart still takes what a table leaves.
	chart := map[string]any{"kind": RegionChart}
	axis, _, err = RegionGroupShares(policyBody(ArrangeColumns, chart, table))
	if err != nil {
		t.Fatal(err)
	}
	if axis[0] < 35 {
		t.Errorf("chart beside a table = %v, want the chart to keep at least 35%%", axis)
	}
	// An authored share is kept.
	kpis["size_pct"] = 30.0
	axis, _, err = RegionGroupShares(policyBody(ArrangeColumns, kpis, table))
	if err != nil || axis[0] != 30 || axis[1] != 70 {
		t.Errorf("authored share: got %v, %v", axis, err)
	}
}
