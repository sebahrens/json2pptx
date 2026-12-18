package patterns

import (
	"encoding/json"
	"strings"
	"testing"
)

func smallStepBridge(unit string) *WaterfallBridgeValues {
	return &WaterfallBridgeValues{Unit: unit, Columns: []WaterfallBridgeColumn{
		{Label: "2023 EBITDA", Value: 24, Type: "total"},
		{Label: "Price", Value: 6.5, Type: "delta"},
		{Label: "Volume", Value: 3.2, Type: "delta"},
		{Label: "Raw material", Value: -4.1, Type: "delta"},
		{Label: "Opex", Value: 1.4, Type: "delta"},
		{Label: "2025 EBITDA", Value: 31, Type: "total"},
	}}
}

// Steps that are small against the totals are slivers on an axis from zero:
// the axis starts at a round number below the lowest level and the cut totals
// carry a break mark (go-slide-creator-zluod).
func TestWaterfallBridge_SmallStepsTruncateTheAxis(t *testing.T) {
	cols := resolveColumns(smallStepBridge("").Columns)
	floor, ok := bridgeAxisFloor(cols)
	if !ok || floor <= 0 || floor >= 24 {
		t.Fatalf("a 24 -> 31 walk with steps to 6.5 should start its axis between 0 and 24, got %v (ok=%v)", floor, ok)
	}

	// Steps that are large against the totals keep the axis at zero.
	big := resolveColumns([]WaterfallBridgeColumn{
		{Label: "A", Value: 100, Type: "total"},
		{Label: "B", Value: 80, Type: "delta"},
		{Label: "C", Value: -90, Type: "delta"},
		{Label: "D", Value: 90, Type: "total"},
	})
	if _, ok := bridgeAxisFloor(big); ok {
		t.Error("steps as large as the totals must not truncate the axis")
	}
	// A walk that crosses zero never does.
	neg := resolveColumns([]WaterfallBridgeColumn{
		{Label: "A", Value: 5, Type: "total"},
		{Label: "B", Value: -9, Type: "delta"},
		{Label: "C", Value: -4, Type: "total"},
	})
	if _, ok := bridgeAxisFloor(neg); ok {
		t.Error("a walk below zero must not truncate the axis")
	}
}

func TestWaterfallBridge_TruncatedAxisMarksTheCutBars(t *testing.T) {
	p, _ := Default().Get("waterfall-bridge")
	ctx := ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	grid := mustExpand(t, p, ctx, smallStepBridge(""), nil)
	barRow := grid.Rows[0]
	for i, cell := range barRow.Cells {
		breaks := 0
		for _, r := range cell.Grid.Rows {
			if len(r.Cells) == 2 && r.Cells[0] == nil || (len(r.Cells) == 2 && r.Cells[0].Shape == nil && r.Cells[1].Shape == nil) {
				breaks++
			}
		}
		isTotal := i == 0 || i == len(barRow.Cells)-1
		if isTotal && breaks != 1 {
			t.Errorf("total column %d should carry one break band, got %d", i, breaks)
		}
		if !isTotal && breaks != 0 {
			t.Errorf("delta column %d must not be cut, got %d break bands", i, breaks)
		}
	}
}

// A unit that is a word or several is stated once, in the scale note, and the
// value labels stay bare; a symbol stays on every label.
func TestWaterfallBridge_UnitIsStatedOnce(t *testing.T) {
	p, _ := Default().Get("waterfall-bridge")
	ctx := ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}

	grid := mustExpand(t, p, ctx, smallStepBridge("EUR M"), nil)
	raw, _ := json.Marshal(grid)
	if n := strings.Count(string(raw), "EUR"); n != 1 {
		t.Errorf("unit %q should appear once (the scale note), appears %d times", "EUR M", n)
	}
	if len(grid.Rows) != 3 {
		t.Errorf("want a scale note row above the bars and labels, got %d rows", len(grid.Rows))
	}

	grid = mustExpand(t, p, ctx, smallStepBridge("%"), nil)
	raw, _ = json.Marshal(grid)
	if n := strings.Count(string(raw), "%"); n < 6 {
		t.Errorf("a symbol unit stays on every label, found it %d times", n)
	}
	if len(grid.Rows) != 2 {
		t.Errorf("a symbol unit adds no scale note, got %d rows", len(grid.Rows))
	}
}
