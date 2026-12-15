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
	// 384pt: the writer measures the bold leads in the bold face (TITLES,
	// go-slide-creator-lbr7u), so 16 / 12 holds from 384pt; at 380pt the leads
	// wrap in the renderer and the honest step is the 14 / 12 floor.
	_, lay := layoutExecSummary(areaCtx(824, 384), vals, &ExecSummaryOverrides{})
	// The lead stays 1.25x the support (go-slide-creator-amj2v): the 14 / 14 step
	// that once won this area is no longer a step; 18 / 12 or 16 / 12 is.
	if lay.leadSize < 1.25*lay.supportSize || lay.supportSize < scaleBodyPt {
		t.Errorf("lead/support = %v/%vpt, want a lead of at least 1.25x a support of at least %vpt", lay.leadSize, lay.supportSize, scaleBodyPt)
	}
	ctx := areaCtx(824, 384)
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
