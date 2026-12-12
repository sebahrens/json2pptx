package slides

import "testing"

func policyBody(arrangement string, regions ...map[string]any) map[string]any {
	list := make([]any, len(regions))
	for i, r := range regions {
		list[i] = r
	}
	return map[string]any{"arrangement": arrangement, "regions": list}
}

// The composition policy of regions (go-slide-creator-2kee4): panes take what
// they need and a pane with slack gives it to a neighbour that needs it.
//
// Side by side, a chart takes the width a short text beside it does not need.
func TestRegionsColumnsChartAbsorbsAShortTextsSlack(t *testing.T) {
	chart := map[string]any{"kind": RegionChart}
	short := map[string]any{"kind": RegionText, "bullets": []any{"Enterprise renewals rose 18%", "Two new partners", "Churn under 3%"}}
	long := map[string]any{"kind": RegionText, "bullets": []any{
		"Enterprise renewals rose 18% as the account teams moved to multi-year terms and the larger customers expanded",
		"Two new channel partners signed in the quarter and both opened pipeline in the mid-market segment",
		"Logo churn held under 3% although the smallest accounts were the least engaged, which the next plan addresses",
	}}
	axisShort, _, err := RegionGroupShares(policyBody(ArrangeColumns, chart, short))
	if err != nil {
		t.Fatal(err)
	}
	axisLong, _, err := RegionGroupShares(policyBody(ArrangeColumns, chart, long))
	if err != nil {
		t.Fatal(err)
	}
	if axisShort[0] < 62 || axisShort[1] > 38 {
		t.Errorf("chart beside a short text = %v, want the chart at 62%% or more", axisShort)
	}
	if axisLong[0] >= axisShort[0] {
		t.Errorf("chart beside a long text (%v) must not take as much as beside a short one (%v)", axisLong, axisShort)
	}
	if axisLong[1] < 40 {
		t.Errorf("a long text keeps its claim on the width: got %v", axisLong)
	}
	// An authored size_pct is never overridden.
	authored := map[string]any{"kind": RegionText, "size_pct": 50.0, "bullets": []any{"one"}}
	axis, _, err := RegionGroupShares(policyBody(ArrangeColumns, chart, authored))
	if err != nil {
		t.Fatal(err)
	}
	if axis[1] != 50 {
		t.Errorf("authored share = %v, want 50", axis[1])
	}
}

// Stacked, a table keeps the rows it needs and the text below it takes the
// rest (rows shares: each region at least its readable minimum).
func TestRegionsRowsTableAboveQuoteHoldsBothMinimums(t *testing.T) {
	table := map[string]any{"kind": RegionTable, "headers": []any{"A", "B"}, "rows": []any{[]any{"1", "2"}, []any{"3", "4"}, []any{"5", "6"}}}
	quote := map[string]any{"kind": RegionText, "body": "We chase the large invoices first."}
	axis, _, err := RegionGroupShares(policyBody(ArrangeRows, table, quote))
	if err != nil {
		t.Fatal(err)
	}
	if want := regionMinHeightPct(table, true); axis[0] < want {
		t.Errorf("table share %v under its minimum %v", axis[0], want)
	}
	if axis[0]+axis[1] < 99 || axis[0]+axis[1] > 101 {
		t.Errorf("rows shares %v do not sum to 100", axis)
	}
}

// A KPI strip above a cycle diagram: the strip is raised to its minimum and
// the diagram, the elastic pane, takes the rest.
func TestRegionsRowsKPIStripAboveCycleLeavesTheRestToTheDiagram(t *testing.T) {
	kpis := map[string]any{"kind": RegionKPIs}
	cycle := map[string]any{"kind": RegionCycle}
	axis, _, err := RegionGroupShares(policyBody(ArrangeRows, kpis, cycle))
	if err != nil {
		t.Fatal(err)
	}
	if axis[0] < regionMinHeightPct(kpis, true) {
		t.Errorf("KPI strip share %v under its minimum", axis[0])
	}
	if axis[1] <= axis[0] {
		t.Errorf("cycle share %v must exceed the KPI strip's %v: the diagram absorbs the slack", axis[1], axis[0])
	}
}

// Beside an exhibit, a text column is centred on it: hung from the top it
// floats over an empty band when it is the shorter pane. Text beside text
// keeps its top line.
func TestRegionsColumnsCentreAShortTextBesideAnExhibit(t *testing.T) {
	table := map[string]any{"kind": RegionTable, "headers": []any{"A", "B"}, "rows": []any{[]any{"1", "2"}}}
	text := map[string]any{"kind": RegionText, "bullets": []any{"Pick B for speed"}}
	got := regionAnchors(ArrangeColumns, []map[string]any{table, text})
	if got[0] != "" || got[1] != regionAnchorCenter {
		t.Errorf("anchors beside a table = %q, want the text centred", got)
	}
	got = regionAnchors(ArrangeColumns, []map[string]any{text, text})
	if got[0] != "" || got[1] != "" {
		t.Errorf("text beside text = %q, want both left at the top", got)
	}
}
