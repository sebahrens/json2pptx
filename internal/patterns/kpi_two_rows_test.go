package patterns

import "testing"

// Six KPI cards stand as two rows of three where that sets clearly larger
// values; the open strip and a short area keep one row.
func TestSixKPICardsBendOntoTwoRows(t *testing.T) {
	p, _ := Default().Get("kpi-6up")
	cells := KPINupValues{{Big: "€41.8M", Small: "Annual cloud spend", Sub: "+23%"}, {Big: "€7.8M", Small: "Over budget"}, {Big: "31%", Small: "Idle compute"}, {Big: "38%", Small: "Commitment coverage"}, {Big: "44%", Small: "Untagged spend"}, {Big: "€9.6M", Small: "Savings target"}}
	rows := func(ctx ExpandContext, style string) (count, columns int) {
		t.Helper()
		grid, err := p.Expand(ctx, &cells, &KPIOverrides{Style: style, BigSize: 44, SmallSize: 12}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return len(grid.Rows), len(grid.Rows[0].Cells)
	}
	ctx := kpiTestCtx()
	if r, c := rows(ctx, "cards"); r != 2 || c != 3 {
		t.Errorf("cards draw %d rows of %d, want 2 rows of 3", r, c)
	}
	if r, c := rows(ctx, "open"); r != 1 || c != 6 {
		t.Errorf("the open strip draws %d rows of %d, want 1 row of 6", r, c)
	}
	ctx.LayoutBounds.Height = 1500000
	if ctx.LayoutBounds.Width == 0 {
		ctx.LayoutBounds.Width = 10515600
	}
	if r, _ := rows(ctx, "cards"); r != 1 {
		t.Errorf("a short area draws %d rows, want 1", r)
	}
}
