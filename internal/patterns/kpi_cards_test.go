package patterns

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

type kpiCardPara struct {
	Content    string  `json:"content"`
	Size       float64 `json:"size"`
	SpaceAfter float64 `json:"space_after"`
}

func kpiCardParas(t *testing.T, cell *jsonschema.GridCellInput) ([]kpiCardPara, float64) {
	t.Helper()
	var txt struct {
		Paragraphs []kpiCardPara `json:"paragraphs"`
		InsetTop   float64       `json:"inset_top"`
	}
	if err := json.Unmarshal(cell.Shape.Text, &txt); err != nil {
		t.Fatalf("cell text: %v", err)
	}
	return txt.Paragraphs, txt.InsetTop
}

// W23FILL2 decision B: a KPI row styled "cards" carries the content area. The
// cards are taller than the hugging tiles, peers share one value offset (one
// baseline), and a comparator is anchored to the card's foot by the air under
// its caption; no line is set under the 12pt floor.
func TestKPICardsCarryTheZone(t *testing.T) {
	ctx := kpiThemeCtx()
	cells := KPINupValues{
		{Big: "Below EUR 0.90", Small: "Cost per line", Comparator: "FY25: EUR 1.21"},
		{Big: "Above 97%", Small: "On-time dispatch for three consecutive months", Comparator: "FY25 network: 91.4%"},
		{Big: "Zero", Small: "Lost-time incidents"},
	}
	tiles := expandFor(t, "kpi-3up", ctx, &cells, &KPIOverrides{Style: "tiles", BigSize: 44, SmallSize: 18})
	cards := expandFor(t, "kpi-3up", ctx, &cells, &KPIOverrides{Style: "cards", BigSize: 44, SmallSize: 18})

	if got, base := cards.Rows[0].MaxHeight, tiles.Rows[0].MaxHeight; got <= base*1.3 {
		t.Fatalf("card row is %.0fpt, hugging tiles are %.0fpt: the cards do not carry the zone", got, base)
	}
	var tops []float64
	for i, c := range cards.Rows[0].Cells {
		paras, top := kpiCardParas(t, c)
		tops = append(tops, top)
		for _, p := range paras {
			if p.Size < 12 {
				t.Errorf("card %d: line %q is %.0fpt, under the 12pt floor", i, p.Content, p.Size)
			}
		}
		last := paras[len(paras)-1]
		hasContext := i < 2
		if hasContext && last.Content == cells[i].Comparator {
			if before := paras[len(paras)-2]; before.SpaceAfter <= 0 {
				t.Errorf("card %d: the comparator is not anchored to the foot (no air under the caption)", i)
			}
		}
		if !hasContext {
			for _, p := range paras {
				if p.SpaceAfter != 0 {
					t.Errorf("card %d has no context line yet carries %.0fpt of air", i, p.SpaceAfter)
				}
			}
		}
	}
	// Every card of the row, bare or not, starts its value at one top: the
	// values share one baseline and the row band is centred (W25MARK2).
	if math.Abs(tops[1]-tops[0]) > 0.01 || math.Abs(tops[2]-tops[0]) > 0.01 {
		t.Errorf("cards start their values at different heights: %v", tops)
	}
	if tops[0] < 10 {
		t.Errorf("the value starts %.0fpt down a %.0fpt card: not spread over it", tops[0], cards.Rows[0].MaxHeight)
	}
}

// A cell with an icon keeps the hugging tiles: cards are for plain value and
// caption cells.
func TestKPICardsFallBackForIcons(t *testing.T) {
	ctx := kpiThemeCtx()
	cells := plainKPIs(3)
	(*cells)[0].Icon = &IconRef{Name: "star"}
	tiles := expandFor(t, "kpi-3up", ctx, cells, &KPIOverrides{Style: "tiles"})
	cards := expandFor(t, "kpi-3up", ctx, cells, &KPIOverrides{Style: "cards"})
	if cards.Rows[0].MaxHeight != tiles.Rows[0].MaxHeight {
		t.Errorf("a row with an icon is %.0fpt as cards and %.0fpt as tiles", cards.Rows[0].MaxHeight, tiles.Rows[0].MaxHeight)
	}
}

// A card row with no foot line centres the value and caption block in the
// card; with foot lines the block is centred on the card's upper third.
func TestKPICardsCentreTheirContent(t *testing.T) {
	ctx := kpiThemeCtx()
	plain := KPINupValues{{Big: "EUR 410m", Small: "Addressable market"}, {Big: "7.5%", Small: "Annual growth"}, {Big: "6.3%", Small: "Over-80s share"}}
	row := expandFor(t, "kpi-3up", ctx, &plain, &KPIOverrides{Style: "cards", BigSize: 44, SmallSize: 18})
	h := row.Rows[0].MaxHeight
	_, top := kpiCardParas(t, row.Rows[0].Cells[0])
	if block := 80.0; top < (h-block)/2 {
		t.Errorf("no foot line: value starts %.0fpt down a %.0fpt card, not centred", top, h)
	}
	foot := KPINupValues{{Big: "A", Small: "a", Comparator: "FY25: 1"}, {Big: "B", Small: "b"}, {Big: "C", Small: "c"}}
	row = expandFor(t, "kpi-3up", ctx, &foot, &KPIOverrides{Style: "cards", BigSize: 44, SmallSize: 18})
	h = row.Rows[0].MaxHeight
	_, top = kpiCardParas(t, row.Rows[0].Cells[0])
	// The value, caption and chip are one group centred on the card (W25MARK):
	// the group is about 120pt tall, so it starts a good way down the card.
	if top < h/6 || top > h/2 {
		t.Errorf("chip row: value starts %.0fpt down a %.0fpt card, so the value, caption and chip group is not centred", top, h)
	}
}

// Every card of a row has its text block centred: the space above the value
// and the space below the last line (the caption or the chip) differ by no
// more than 12% of the card, whether or not the card carries a chip (the row
// band is centred, so a bare card only leaves its chip slot empty), and every
// value shares one top. The
// first version of this check read only the chip cards and passed while the
// bare cards of a mixed row sat in the top half of their slab (W25MARK).
func TestKPICardsEveryCardIsCentredAboveAndBelow(t *testing.T) {
	ctx := kpiThemeCtx()
	rows := map[string]KPINupValues{
		"chip and bare": {
			{Big: "Below EUR 0.90", Small: "Cost per line at Milton Keynes", Comparator: "FY25: EUR 1.21"},
			{Big: "Above 97%", Small: "On-time dispatch for three consecutive months", Comparator: "FY25 network: 91.4%"},
			{Big: "Zero", Small: "Lost-time incidents attributable to the system"},
		},
		"one chip of four": {
			{Big: "EUR 410m", Small: "Addressable market, 2026"},
			{Big: "7.5%", Small: "Annual growth to 2030"},
			{Big: "6.3%", Small: "Share of over-80s by 2030", Comparator: "\u2191 from 5.1%"},
			{Big: "61%", Small: "Of spend through municipal framework tenders"},
		},
		"all bare": *plainKPIs(3),
	}
	for name, cells := range rows {
		name, cells := name, cells
		t.Run(name, func(t *testing.T) {
			p, _ := Default().Get("kpi-" + string(rune('0'+len(cells))) + "up")
			ovr := &KPIOverrides{Style: "cards", BigSize: 44, SmallSize: 18}
			grid := expandFor(t, p.Name(), ctx, &cells, ovr)
			lay, _ := p.(*kpiNup).layout(ctx, cells, ovr)
			h := grid.Rows[0].MaxHeight
			_, top0 := kpiCardParas(t, grid.Rows[0].Cells[0])
			for i, c := range grid.Rows[0].Cells {
				_, top := kpiCardParas(t, c)
				if math.Abs(top-top0) > 0.01 {
					t.Errorf("card %d starts its value at %.1fpt, card 0 at %.1fpt: no shared baseline", i, top, top0)
				}
				need := writtenFitHeightPt(ctx.themeFonts(), c.Shape.Text, lay.geo.wPt, 0)
				below := h - need + defaultShapeInsetTBPt // the bottom inset is air, not text
				if math.Abs(top-below) > 0.12*h {
					t.Errorf("card %d: %.0fpt above its text and %.0fpt below it on a %.0fpt card", i, top, below, h)
				}
			}
		})
	}
}
