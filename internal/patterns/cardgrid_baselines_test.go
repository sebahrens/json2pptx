package patterns

import (
	"encoding/json"
	"testing"
)

// Option cards share heading and body baselines: the card without a
// RECOMMENDED badge takes the badge's line, a shorter heading takes blank
// lines, and a row of unequal texts hangs from the top instead of centring
// each card on its own (go-slide-creator-vb65n).
func TestCardGridRecommendedRowSharesBaselines(t *testing.T) {
	grid, err := (&cardGrid{}).Expand(ExpandContext{}, &CardGridValues{Cells: []CardGridCell{
		{Header: "Option 1: Advisory only, EUR 0.9M", Body: "We design the framework; the bank implements it. Lowest cost, highest delivery risk."},
		{Header: "Option 2: Co-delivery, EUR 2.1M", Body: "Joint team designs and builds.", Recommended: true},
		{Header: "Option 3: Full programme office, EUR 3.4M", Body: "We run it end to end."},
	}}, &CardGridOverrides{Style: "soft-card"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantHeader := -1
	for i, cell := range grid.Rows[0].Cells {
		var box textBox
		if err := json.Unmarshal(cell.Shape.Text, &box); err != nil {
			t.Fatal(err)
		}
		if box.VerticalAlign != "t" {
			t.Errorf("card %d anchored %q, want t", i, box.VerticalAlign)
		}
		header := -1
		for j, p := range box.Paragraphs {
			if len(p.Content) > 6 && p.Content[:6] == "Option" {
				header = j
				if p.SpaceAfter != cardHeadingGapPt {
					t.Errorf("card %d heading space_after = %v, want %v", i, p.SpaceAfter, cardHeadingGapPt)
				}
			}
		}
		if wantHeader < 0 {
			wantHeader = header
		}
		if header != wantHeader || header != 1 || box.Paragraphs[0].Size != cardBadgeRowPt {
			t.Errorf("card %d: heading at paragraph %d after size %v, want 1 after the badge line", i, header, box.Paragraphs[0].Size)
		}
	}
}
