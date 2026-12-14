package patterns

import "testing"

// Wave 19 rule, as Wave 20 applies it (go-slide-creator-1hdn1): type grows into
// the room a pattern was given; stretching rows around 12pt text is not a fill.

// A four-point executive summary whose support wraps at 14pt takes the 14 / 14
// step by the writer's own measure instead of 14 / 12 with spread rows.
func TestExecSummarySupportTakesTheLargerStepWhenWrittenRowsFit(t *testing.T) {
	vals := &ExecSummaryValues{
		Points: []ExecSummaryPoint{
			{Lead: "The board cannot see risk on one page.", Support: "Each function keeps its own register and scale and reports to a different forum."},
			{Lead: "Cross-functional risks lack clear owners.", Support: "The regulator's last review found ownership of several of them unclear."},
			{Lead: "Six elements, each with a named owner.", Support: "Governance, appetite, taxonomy, assessment, controls, and monitoring and escalation."},
			{Lead: "The three lines of defence need clean separation.", Support: "The second line sets policy and runs controls in some areas today."},
		},
		BottomLine: "We ask the committee to approve the framework, the level-1 taxonomy and the appetite statements for board adoption.",
	}
	_, lay := layoutExecSummary(areaCtx(824, 380), vals, &ExecSummaryOverrides{})
	if lay.supportSize < scaleSubheadPt {
		t.Errorf("support = %vpt in an area that holds it at %vpt by the written measure", lay.supportSize, scaleSubheadPt)
	}
	ctx := areaCtx(824, 380)
	ctx.TypeScale = typeScaleCompact
	if _, lay := layoutExecSummary(ctx, vals, &ExecSummaryOverrides{}); lay.supportSize > scaleBodyPt {
		t.Errorf("a compact deck grew its support to %vpt", lay.supportSize)
	}
}

// A bridge whose two-line column labels need more than the default 15% band
// still takes the 14pt step: the band widens to what the labels need.
func TestWaterfallBridgeGrowsTo14ptWhenTheLabelBandWidens(t *testing.T) {
	vals := &WaterfallBridgeValues{Columns: []WaterfallBridgeColumn{
		{Label: "Labour savings", Value: 14.6, Type: wbTypeDelta},
		{Label: "Lower error and returns", Value: 2.1, Type: wbTypeDelta},
		{Label: "Avoided temp premium", Value: 3.2, Type: wbTypeDelta},
		{Label: "Gross benefit", Type: "subtotal"},
		{Label: "Maintenance and software", Value: -4.3, Type: wbTypeDelta},
		{Label: "Depreciation", Value: -3.8, Type: wbTypeDelta},
		{Label: "Net EBIT improvement", Type: wbTypeTotal},
	}}
	got := waterfallGrownSize(areaCtx(899, 380), &WaterfallBridgeOverrides{}, vals, resolveColumns(vals.Columns))
	if got < scaleSubheadPt {
		t.Errorf("bridge labels = %vpt, want at least %vpt", got, scaleSubheadPt)
	}
}
