package patterns

import "testing"

// go-slide-creator-1ubis: a 5x4 heatmap in a 264pt frame (the midnight-blue
// body zone under a takeaway) gives each row 42pt. A 12pt label needs 14.4pt of
// text; with the default 0.2in top and bottom inset it was measured at 43pt and
// the whole slide refused by one point. The labels and values carry a 3.6pt
// inset, so the grid is drawn.
func TestHeatmapFiveRowsFitAClampedFrame(t *testing.T) {
	ctx := heatmapOrangeCtx()
	ctx.LayoutBounds = LayoutBounds{Width: 10500000, Height: 3352800} // 264pt
	rows := []any{"North", "South", "East", "West", "Central"}
	var values []any
	for i := range rows {
		values = append(values, []any{float64(i + 1), 2.0, 3.0, 4.0})
	}
	v := map[string]any{"row_labels": rows, "col_labels": []any{"Q1", "Q2", "Q3", "Q4"}, "values": values}
	p, _ := Default().Get("numeric-heatmap")
	grid := mustExpand(t, p, ctx, &v, nil)
	if len(grid.Rows) == 0 || len(grid.Rows[0].Cells[0].Layers) == 0 {
		t.Fatal("heatmap drew no layers")
	}
}
