package patterns

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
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

// Headings of unequal length carry their line breaks and padding lines in the
// text, and the cards keep their size, so no renderer or later type step can
// move one card's body below its neighbours' (go-slide-creator-56991).
func TestCardGridHeadingBreaksAreWritten(t *testing.T) {
	ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 10515600, Height: 4572000}}
	grid, err := (&cardGrid{}).Expand(ctx, &CardGridValues{Cells: []CardGridCell{
		{Header: "90-day pilot on two workflows before any commitment to scale", Body: "Instrument two workflows.", Recommended: true},
		{Header: "Paid discovery first", Body: "Six weeks mapping data sources."},
		{Header: "Defer to the next budget cycle", Body: "No spend this year."},
	}}, &CardGridOverrides{Style: "soft-card"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := -1
	for i, cell := range grid.Rows[0].Cells {
		if cell.Shape.TypeScale != peerTextTypeScale {
			t.Errorf("card %d takes a later type step", i)
		}
		var box textBox
		if err := json.Unmarshal(cell.Shape.Text, &box); err != nil {
			t.Fatal(err)
		}
		if len(box.Paragraphs) != 3 {
			t.Fatalf("card %d has %d paragraphs, want badge line, heading, body", i, len(box.Paragraphs))
		}
		lines := strings.Count(box.Paragraphs[1].Content, "\n") + 1
		if want < 0 {
			want = lines
		}
		if lines != want || want < 2 {
			t.Errorf("card %d heading takes %d lines, want %d in every card", i, lines, want)
		}
	}
}

// Every heading row of an open grid is one height, so the gap from a heading
// to its rule is the same in each row of cards (go-slide-creator-56991).
func TestCardGridOpenHeadingRowsShareOneHeight(t *testing.T) {
	ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 10515600, Height: 4572000}}
	cells := []CardGridCell{
		{Header: "Pricing", Body: "b"},
		{Header: "Key account coverage and renewal planning across all of the regions we serve", Body: "b"},
		{Header: "Data", Body: "b"}, {Header: "Onboarding", Body: "b"}, {Header: "Service", Body: "b"}, {Header: "Partners", Body: "b"},
	}
	grid, err := (&cardGrid{}).Expand(ctx, &CardGridValues{Columns: 3, Cells: cells}, &CardGridOverrides{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Rows: heading, rule, body, band, heading, rule, body.
	if len(grid.Rows) != 7 || grid.Rows[0].MaxHeight != grid.Rows[4].MaxHeight {
		t.Errorf("heading rows are %v and %v high (%d rows)", grid.Rows[0].MaxHeight, grid.Rows[4].MaxHeight, len(grid.Rows))
	}
}

// The bodies of an option row share a top edge on every shipped template: each
// card sets the same lines, at the same sizes, above its body, and no written
// line wraps again in the template's body face (go-slide-creator-llg26).
func TestCardGridBodiesShareATopOnShippedTemplates(t *testing.T) {
	values := &CardGridValues{Cells: []CardGridCell{
		{Header: "Build in-house", Body: "Peak funding EUR 24M and 14 months to first install."},
		{Header: "Partner with a battery manufacturer", Body: "Peak funding EUR 17M and 6 months to first install.", Recommended: true},
		{Header: "Acquire an installer", Body: "EUR 46M and 3 months to first install."},
	}}
	// The shipped templates' body (minor) faces.
	faces := map[string]string{"atlas-multimaster": "Arial", "harbor-artwork": "Poppins", "midnight-blue": "Calibri", "studio-rail": "Poppins", "warm-coral": "Calibri"}
	for name, face := range faces {
		t.Run(name, func(t *testing.T) {
			ctx := ExpandContext{Theme: types.ThemeInfo{BodyFont: face}, LayoutBounds: LayoutBounds{Width: 10515600, Height: 4432300}}
			grid, err := (&cardGrid{}).Expand(ctx, values, &CardGridOverrides{Style: "soft-card"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			contentW, _ := contentAreaPt(ctx)
			width := equalColumnWidthPt(contentW, 3, ctx.Gap(contentSizedRowGapPt)) - 2*defaultShapeInsetLRPt
			var want []float64
			for i, cell := range grid.Rows[0].Cells {
				var box textBox
				if err := json.Unmarshal(cell.Shape.Text, &box); err != nil {
					t.Fatal(err)
				}
				var above []float64 // size of every line above the body
				for _, p := range box.Paragraphs[:len(box.Paragraphs)-1] {
					for _, line := range strings.Split(p.Content, "\n") {
						if measuredLines(line, face, p.Bold, p.Size, width) > 1 {
							t.Errorf("card %d: %q wraps again", i, line)
						}
						above = append(above, p.Size)
					}
				}
				if i == 0 {
					want = above
				} else if !slices.Equal(above, want) {
					t.Errorf("card %d sets lines of %v above its body, card 0 %v", i, above, want)
				}
				if a := box.VerticalAlign; a != "t" {
					t.Errorf("card %d is anchored %q, want top", i, a)
				}
			}
		})
	}
}
