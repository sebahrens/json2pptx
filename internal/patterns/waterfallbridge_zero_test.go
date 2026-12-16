package patterns

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// go-slide-creator-ixlut: a net loss keeps its minus sign, and a bridge that
// crosses zero draws the zero level its bars hang from.
func lossBridge() *WaterfallBridgeValues {
	return &WaterfallBridgeValues{
		Unit: "$m",
		Columns: []WaterfallBridgeColumn{
			{Label: "EBITDA", Type: wbTypeTotal, Value: 20},
			{Label: "D&A", Type: wbTypeDelta, Value: -25},
			{Label: "EBIT", Type: wbTypeSubtotal},
			{Label: "Interest", Type: wbTypeDelta, Value: -10},
			{Label: "Net result", Type: wbTypeTotal, Value: -15},
		},
	}
}

// wbColumnTexts returns every text a column sub-grid carries.
func wbColumnTexts(t *testing.T, g *jsonschema.ShapeGridInput, col int) []string {
	t.Helper()
	var out []string
	for _, r := range wbColumnRows(t, g, col) {
		for _, c := range r.Cells {
			if c != nil && c.Shape != nil && len(c.Shape.Text) > 0 {
				out = append(out, string(c.Shape.Text))
			}
		}
	}
	return out
}

func TestWaterfallBridge_NegativeTotalsKeepTheirSign(t *testing.T) {
	p, _ := Default().Get("waterfall-bridge")
	ctx := ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	grid := mustExpand(t, p, ctx, lossBridge(), nil)
	for col, want := range map[int]string{0: "$20m", 2: "−$5m", 4: "−$15m"} {
		texts := wbColumnTexts(t, grid, col)
		if len(texts) != 1 || !strings.Contains(texts[0], want) {
			t.Errorf("column %d labels = %v, want one containing %q", col, texts, want)
		}
	}
}

func TestWaterfallBridge_CrossingZeroDrawsAZeroLine(t *testing.T) {
	p, _ := Default().Get("waterfall-bridge")
	ctx := ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	grid := mustExpand(t, p, ctx, lossBridge(), nil)
	for col := range grid.Rows[0].Cells {
		var full int
		var total float64
		for _, r := range wbColumnRows(t, grid, col) {
			total += r.Height
			if len(r.Cells) == 1 && r.Cells[0].ColSpan == 3 && r.Cells[0].Shape != nil && len(r.Cells[0].Shape.Text) == 0 &&
				strings.Contains(string(r.Cells[0].Shape.Fill), "lumOff") {
				full++
			}
		}
		if full < 1 {
			t.Errorf("column %d has no full-width zero line", col)
		}
		if total < 99.9 || total > 100.1 {
			t.Errorf("column %d rows sum to %.2f%%, want 100", col, total)
		}
	}

	// A bridge that never goes below zero draws no zero line.
	plain := mustExpand(t, p, ctx, validWaterfallBridgeValues(), nil)
	for col := range plain.Rows[0].Cells {
		for _, r := range wbColumnRows(t, plain, col) {
			if len(r.Cells) == 1 && r.Cells[0].ColSpan == 3 && r.Cells[0].Shape != nil && len(r.Cells[0].Shape.Text) == 0 &&
				strings.Contains(string(r.Cells[0].Shape.Fill), "lumOff") && r.Height > 0 {
				// A bridge line spans all three columns only where the level
				// enters and leaves on one edge; a zero line must not appear
				// on a bridge that stays above zero.
				if col == 0 || col == len(plain.Rows[0].Cells)-1 {
					t.Errorf("column %d of a bridge above zero carries a full-width line", col)
				}
			}
		}
	}
}

// Bridge labels keep the precision the author wrote: 12.34 is not rounded to
// 12.3 because the other values need one decimal (go-slide-creator-7aa56).
func TestWaterfallBridge_LabelsKeepAuthoredPrecision(t *testing.T) {
	p, _ := Default().Get("waterfall-bridge")
	ctx := ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	vals := &WaterfallBridgeValues{
		Unit: "m",
		Columns: []WaterfallBridgeColumn{
			{Label: "Start", Type: wbTypeTotal, Value: 100},
			{Label: "Price", Type: wbTypeDelta, Value: 12.34},
			{Label: "Volume", Type: wbTypeDelta, Value: -4.5},
			{Label: "End", Type: wbTypeTotal, Value: 107.84},
		},
	}
	grid := mustExpand(t, p, ctx, vals, nil)
	for col, want := range map[int]string{1: "12.34", 3: "107.84"} {
		texts := wbColumnTexts(t, grid, col)
		if len(texts) != 1 || !strings.Contains(texts[0], want) {
			t.Errorf("column %d labels = %v, want one containing %q", col, texts, want)
		}
	}
}
