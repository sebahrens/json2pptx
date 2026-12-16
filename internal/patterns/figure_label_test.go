package patterns

import (
	"encoding/json"
	"testing"
)

func TestIsFigureLabel(t *testing.T) {
	for s, want := range map[string]bool{
		"2023 EBITDA": true, "Q3 2027": true, "9.5 h": true, "Q1-Q2 2027": true,
		"Price": false, "Raw material": false, "2023": false, "Net revenue growth 2023-2025": false, "": false,
	} {
		if got := isFigureLabel(s); got != want {
			t.Errorf("isFigureLabel(%q) = %v, want %v", s, got, want)
		}
	}
}

// A bridge column label that carries a figure ("2023 EBITDA") must not break
// across two lines: its cell holds it on one line, by a narrower side margin or
// a smaller type step, in every column count and width.
func TestWaterfallBridgeFigureLabelsStayOnOneLine(t *testing.T) {
	vals := &WaterfallBridgeValues{Columns: []WaterfallBridgeColumn{
		{Label: "2023 EBITDA", Type: wbTypeTotal, Value: 24},
		{Label: "Price", Type: wbTypeDelta, Value: 6.5},
		{Label: "Volume", Type: wbTypeDelta, Value: 3.2},
		{Label: "Raw material", Type: wbTypeDelta, Value: -4.1},
		{Label: "Opex", Type: wbTypeDelta, Value: 1.4},
		{Label: "2025 EBITDA", Type: wbTypeTotal, Value: 31},
	}}
	for _, w := range []float64{600, 560, 540, 520} {
		ctx := areaCtx(w, 330)
		grid, err := (&waterfallBridge{}).Expand(ctx, vals, &WaterfallBridgeOverrides{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		labels := grid.Rows[len(grid.Rows)-1].Cells
		colPt := w / float64(len(labels))
		for i, c := range labels {
			if !isFigureLabel(vals.Columns[i].Label) {
				continue
			}
			var box struct {
				Left  *float64 `json:"inset_left"`
				Right *float64 `json:"inset_right"`
			}
			if err := json.Unmarshal(c.Shape.Text, &box); err != nil {
				t.Fatal(err)
			}
			inset := defaultShapeInsetLRPt
			if box.Left != nil && box.Right != nil {
				inset = *box.Left
			}
			if !figureHoldsLine(ctx.themeFonts(), c.Shape.Text, colPt, inset) {
				t.Errorf("width %.0fpt: label %q breaks in its %.1fpt column (side margin %.1fpt)", w, vals.Columns[i].Label, colPt, inset)
			}
		}
	}
}
