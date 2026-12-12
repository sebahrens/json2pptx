package patterns

import (
	"strings"
	"testing"
)

// go-slide-creator-rc9ju: a column label wraps to two lines instead of being
// reported at about 21 characters: the label band grows to hold it and nothing
// is reported until a label needs a third line, when the finding carries the
// measured width and the length that fits.
func TestWaterfallBridge_LongLabelsWrapBeforeAnyFinding(t *testing.T) {
	p, _ := Default().Get("waterfall-bridge")
	ctx := ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	v := &WaterfallBridgeValues{Unit: "$m", Columns: []WaterfallBridgeColumn{
		{Label: "Baseline cost", Value: 20, Type: wbTypeTotal},
		{Label: "Avoided temporary labour premium", Value: -2.4, Type: wbTypeDelta},
		{Label: "Lower error and returns handling", Value: -1.7, Type: wbTypeDelta},
		{Label: "Freight consolidation", Value: -2, Type: wbTypeDelta},
		{Label: "New site running cost", Value: 0.8, Type: wbTypeDelta},
		{Label: "Run-rate cost after change", Type: wbTypeSubtotal},
	}}
	if got := p.(*waterfallBridge).PostExpandWarnings(ctx, v, nil); len(got) != 0 {
		t.Fatalf("two-line labels reported: %v", got)
	}
	grid := mustExpand(t, p, ctx, v, nil)
	if got := grid.Rows[1].Height; got <= wbLabelRowPct || got > wbLabelRowMaxPct {
		t.Errorf("label band = %v%%, want it grown past %v%% and capped at %v%%", got, wbLabelRowPct, wbLabelRowMaxPct)
	}
	if sum := grid.Rows[0].Height + grid.Rows[1].Height; sum < 99.9 || sum > 100.1 {
		t.Errorf("bands sum to %v%%, want 100", sum)
	}

	v.Columns[1].Label = strings.Repeat("Avoided temporary labour premium ", 2)[:40]
	got := p.(*waterfallBridge).PostExpandWarnings(ctx, v, nil)
	if len(got) != 1 || !strings.Contains(got[0], "columns[1].label") || !strings.Contains(got[0], "pt-wide column") || !strings.Contains(got[0], "characters of it fit") {
		t.Fatalf("a three-line label must be reported with its measured width and what fits: %v", got)
	}
}
