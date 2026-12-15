package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// regionsStackGrid is a main_left stack as the compiler writes it: a stat
// region (a nested stat-hero pattern) over a text region under its heading.
func regionsStackGrid(bullets ...string) *jsonschema.ShapeGridInput {
	const statPct, textPct = 40.0, 60.0
	paras := make([]string, len(bullets))
	for i, b := range bullets {
		paras[i] = fmt.Sprintf(`{"content":%q,"bullet":true}`, b)
	}
	heading := &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`),
		Text: json.RawMessage(`{"paragraphs":[{"content":"Position","bold":true}],"align":"l","vertical_align":"b","inset_top":0,"inset_bottom":0}`)}}
	body := &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`),
		Text: json.RawMessage(`{"paragraphs":[` + strings.Join(paras, ",") + `],"align":"l","vertical_align":"t"}`)}}
	text := &jsonschema.GridCellInput{Grid: &jsonschema.ShapeGridInput{Columns: json.RawMessage("1"), RowGap: 4, Rows: []jsonschema.GridRowInput{
		{MinHeight: 20, MaxHeight: 20, Cells: []*jsonschema.GridCellInput{heading}},
		{Cells: []*jsonschema.GridCellInput{body}},
	}}}
	stat := &jsonschema.GridCellInput{Pattern: json.RawMessage(`{"name":"stat-hero","values":{"value":"2.3%","label":"Share of the market"}}`)}
	return &jsonschema.ShapeGridInput{Source: jsonschema.CompilerRegionsStackSource, Columns: json.RawMessage("1"), Rows: []jsonschema.GridRowInput{
		{Height: statPct, Cells: []*jsonschema.GridCellInput{stat}},
		{Height: textPct, Cells: []*jsonschema.GridCellInput{text}},
	}}
}

// A regions stack split its column by shares written without font metrics:
// two short bullets left most of a 60% share blank under them while the
// stat above stayed small, and three two-line bullets missed the same share
// by a few points and were written shrunk (go-slide-creator-18dqh, journey
// f-A12). The text region takes its measured need; the stat takes the rest,
// never less than its readable minimum.
func TestRegionsStackFollowsTheTextRegionsMeasuredNeed(t *testing.T) {
	ctx := patterns.ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	bounds := pptx.RectEmu{CX: 340 * 12700, CY: 256 * 12700}

	short := regionsStackGrid("Bossard leads with 9.1%", "Market grows 4% a year")
	rebalanceRegionsStack(short, ctx, bounds)
	if got := stackShare(short, 1); got >= 50 || got < 25 {
		t.Errorf("two one-line bullets keep %.1f%% of the stack, want their measured need (about a third)", got)
	}
	if sum := stackShare(short, 0) + stackShare(short, 1); sum < 99.5 || sum > 100.1 {
		t.Errorf("the shares sum to %.1f, want 100", sum)
	}
	measured, ok := measureRegionText(short.Rows[1].Cells[0], 340)
	if !ok {
		t.Fatal("the text region was not measured")
	}
	need := measured.needPt
	if rowPt := stackShare(short, 1) / 100 * (256 - regionsStackDefaultGapPt); rowPt < need || rowPt > need+regionsStackTextSlackPt+2 {
		t.Errorf("the text row is %.0fpt for a measured need of %.0fpt", rowPt, need)
	}

	// Journey f-A12's own bullets: three two-line items miss a 60% share by a
	// few points and take them from the stat.
	long := regionsStackGrid(
		"Top three: Bossard 9.1%, Wuerth 7.4%, Fabory 3.8%",
		"Automotive 41%, construction 27%, machinery 22% of revenue",
		"Market grows about 4% a year; did Nordbolt keep pace?")
	rebalanceRegionsStack(long, ctx, bounds)
	if got := stackShare(long, 1); got <= 60 || got > 65.01 {
		t.Errorf("text that needs a little more than its 60%% holds %.1f%%, want more, up to what the stat leaves (65%%)", got)
	}
	if got := stackShare(long, 0); got < regionsStackVisualMinPct["stat-hero"]-0.01 {
		t.Errorf("the stat is left %.1f%%, under its %.0f%% minimum", got, regionsStackVisualMinPct["stat-hero"])
	}

	// Text the stat cannot make room for keeps the split its author wrote:
	// the slide holds too much, and the finding belongs on the text.
	tooLong := regionsStackGrid(
		"Top three: Bossard 9.1%, Wuerth 7.4%, Fabory 3.8% and a long tail of regional distributors",
		"Automotive 41%, construction 27%, machinery 22% of revenue, with aerospace the only growing niche",
		"Market grows about 4% a year; did Nordbolt keep pace across each of its end markets since 2021?",
		"Pricing power is weakest where the three leaders overlap, which is two thirds of revenue")
	rebalanceRegionsStack(tooLong, ctx, bounds)
	if tooLong.Rows[0].Height != 40 || tooLong.Rows[1].Height != 60 {
		t.Errorf("a stack whose text cannot fit was re-split: %.1f / %.1f", tooLong.Rows[0].Height, tooLong.Rows[1].Height)
	}

	// Any other grid is left alone, as is a stack of two text regions.
	plain := regionsStackGrid("One", "Two")
	plain.Source = jsonschema.CompilerSourcePrefix + "regions"
	rebalanceRegionsStack(plain, ctx, bounds)
	if plain.Rows[0].Height != 40 || plain.Rows[1].Height != 60 {
		t.Errorf("a grid that is not a regions stack was re-split: %.1f / %.1f", plain.Rows[0].Height, plain.Rows[1].Height)
	}
	// A stack of text regions alone is split by what each text measures
	// (go-slide-creator-6u6ht): the region with more lines takes more height
	// and the shares still fill the stack.
	twoText := regionsStackGrid("One", "Two")
	twoText.Rows[0].Cells[0] = regionsStackGrid("Three").Rows[1].Cells[0]
	rebalanceRegionsStack(twoText, ctx, bounds)
	if sum := twoText.Rows[0].Height + twoText.Rows[1].Height; sum < 99.9 || sum > 100.1 {
		t.Errorf("a text-only stack sums to %.1f, want 100", sum)
	}
	if twoText.Rows[1].Height <= twoText.Rows[0].Height {
		t.Errorf("the two-bullet region holds %.1f against the one-bullet region's %.1f", twoText.Rows[1].Height, twoText.Rows[0].Height)
	}
}

// A text-only stack gives each region the height its text needs, so a text
// grows into the room another leaves before any text shrinks
// (go-slide-creator-6u6ht): three rows at an equal third took a long text's
// shrink while two short ones sat in half-empty rows.
func TestRegionsTextOnlyStackSplitsByNeedBeforeAnyShrink(t *testing.T) {
	ctx := patterns.ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	bounds := pptx.RectEmu{CX: 790 * 12700, CY: 330 * 12700}
	long := regionsStackGrid(
		"Top three: Bossard 9.1%, Wuerth 7.4%, Fabory 3.8% and a long tail of regional distributors across the continent",
		"Automotive 41%, construction 27%, machinery 22% of revenue, with aerospace the only growing niche in the group",
		"Market grows about 4% a year; did Nordbolt keep pace across each of its end markets since 2021 in every region?",
		"Pricing power is weakest where the three leaders overlap, which is two thirds of revenue and most of the profit")
	short := regionsStackGrid("One", "Two")
	grid := regionsStackGrid()
	grid.Rows = []jsonschema.GridRowInput{
		{Height: 100.0 / 3, Cells: []*jsonschema.GridCellInput{short.Rows[1].Cells[0]}},
		{Height: 100.0 / 3, Cells: []*jsonschema.GridCellInput{long.Rows[1].Cells[0]}},
		{Height: 100.0 / 3, Cells: []*jsonschema.GridCellInput{short.Rows[1].Cells[0]}},
	}
	rebalanceRegionsStack(grid, ctx, bounds)
	if grid.Rows[1].Height <= 40 || grid.Rows[0].Height >= 30 || grid.Rows[0].Height != grid.Rows[2].Height {
		t.Errorf("shares %.1f / %.1f / %.1f: the long text should take what the short ones do not need", grid.Rows[0].Height, grid.Rows[1].Height, grid.Rows[2].Height)
	}
	if sum := grid.Rows[0].Height + grid.Rows[1].Height + grid.Rows[2].Height; sum < 99.5 || sum > 100.1 {
		t.Errorf("the shares sum to %.1f, want 100", sum)
	}
	// With room for all of them each keeps at least its measured need, so none
	// is written shrunk.
	for i := range grid.Rows {
		m, ok := measureRegionText(grid.Rows[i].Cells[0], 790)
		if !ok {
			t.Fatal("a text region was not measured")
		}
		avail := 330.0 - 2*regionsStackDefaultGapPt
		if rowPt := grid.Rows[i].Height / 100 * avail; i != 1 && rowPt < m.needPt-1 {
			t.Errorf("row %d is %.0fpt for a measured need of %.0fpt", i, rowPt, m.needPt)
		}
	}
}

// stackShare is the share (percent of the stack) a row resolves to: its
// height, or for an elastic (flex) row its part of what the fixed rows leave.
func stackShare(grid *jsonschema.ShapeGridInput, i int) float64 {
	fixed, flex := 0.0, 0.0
	for _, r := range grid.Rows {
		if r.Height > 0 {
			fixed += r.Height
		} else {
			flex += r.Flex
		}
	}
	if r := grid.Rows[i]; r.Height > 0 || flex <= 0 {
		return r.Height
	}
	return (100 - fixed) * grid.Rows[i].Flex / flex
}

// regionsStackSpec is journey f-A12's slide: a chart beside a stat over three
// two-line bullets, the stack split 40 / 60 by its author.
const regionsStackSpec = `{"meta":{"template":"%s","title":"Stack"},"slides":[{"kind":"regions","arrangement":"main_left",
"title":"The market adds EUR 1.2bn by 2028, but Nordbolt holds only 2.3%% of it",
"takeaway":"Growth is in the market, not yet in Nordbolt's share.",
"source":"Market model desk research 2026; Nordbolt information memorandum",
"regions":[
{"kind":"chart","size_pct":60,"heading":"European industrial fastener market","unit":"EUR bn","chart":{"type":"bar","data":{"categories":["2021","2025","2028F"],"series":[{"name":"Market size","values":[8.1,9.4,10.6]}]}}},
{"kind":"stat","size_pct":40,"value":"2.3%%","label":"Nordbolt share of the European market","context":"Number six in Europe"},
{"kind":"text","size_pct":60,"heading":"Nordbolt's position","bullets":["Top three: Bossard 9.1%%, Wuerth 7.4%%, Fabory 3.8%%","Automotive 41%%, construction 27%%, machinery 22%% of revenue","Market grows about 4%% a year; did Nordbolt keep pace?"]}]}]}`

// The same slide validated on p-style and was refused on midnight-blue, where
// the bullets were written at 11.5pt in their 60% of a shorter content area.
func TestRegionsStackTextIsNotRefusedForAShareItCanTake(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	res, err := mc.handleValidateDeckSpec(context.Background(), makeRequest(map[string]any{"spec": decodeSpecObject(t, fmt.Sprintf(regionsStackSpec, "midnight-blue"))}))
	if err != nil {
		t.Fatal(err)
	}
	var env deckSpecEnvelopeResponse
	structuredInto(t, res.StructuredContent, &env)
	for _, f := range env.Findings {
		if f.Code == "INPUT.TEXT_BELOW_READABLE_MIN" {
			t.Errorf("the stack's text region is still refused: %s", f.Message)
		}
	}
	if !env.OK {
		t.Errorf("validate does not approve the slide: %+v", env.Findings)
	}
}

// go-slide-creator-2kee4: a stack of more than two rows. Each text region
// takes its measured need; the chart and the image are elastic rows that share
// what the text leaves in proportion to the shares they were given, and a
// table row is elastic too: it grows its type and row pitch to the height it
// is given (a527w).
func TestRegionsStackOfSeveralRowsLetsChartAndImageAbsorbTheSlack(t *testing.T) {
	ctx := patterns.ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	bounds := pptx.RectEmu{CX: 340 * 12700, CY: 300 * 12700}
	textRow := func(h float64) jsonschema.GridRowInput {
		r := regionsStackGrid("Bossard leads with 9.1%").Rows[1]
		r.Height = h
		return r
	}
	chart := jsonschema.GridRowInput{Height: 30, Cells: []*jsonschema.GridCellInput{{Diagram: &types.DiagramSpec{Type: "bar_chart"}}}}
	image := jsonschema.GridRowInput{Height: 20, Cells: []*jsonschema.GridCellInput{{Image: &jsonschema.GridImageInput{Path: "x.png"}}}}
	table := jsonschema.GridRowInput{Height: 20, Cells: []*jsonschema.GridCellInput{{Table: &jsonschema.TableInput{}}}}
	grid := &jsonschema.ShapeGridInput{Source: jsonschema.CompilerRegionsStackSource, Columns: json.RawMessage("1"),
		Rows: []jsonschema.GridRowInput{textRow(30), chart, image, table}}
	if !regionCellIsImage(image.Cells[0]) || regionCellIsChart(image.Cells[0]) {
		t.Fatal("the image row is not recognised")
	}
	rebalanceRegionsStack(grid, ctx, bounds)
	if got := grid.Rows[0].Height; got <= 0 || got >= 30 {
		t.Errorf("a one-line text keeps %.1f%% of 30%%, want its measured need (less)", got)
	}
	for _, i := range []int{1, 2, 3} {
		if r := grid.Rows[i]; r.Height != 0 || r.Flex <= 0 {
			t.Errorf("row %d must be elastic (flex, no height): height=%v flex=%v", i, r.Height, r.Flex)
		}
	}
	if grid.Rows[1].Flex/grid.Rows[2].Flex != 30.0/20.0 {
		t.Errorf("the visual rows share the slack in proportion to their shares, flex %v / %v", grid.Rows[1].Flex, grid.Rows[2].Flex)
	}
	if got := stackShare(grid, 1) + stackShare(grid, 2) + stackShare(grid, 3); got < 70 || got > 100 {
		t.Errorf("chart, image and table hold %.1f%%, want the 70%% they had plus the text's slack", got)
	}
}

// A table above a short text no longer floats over an empty band (a527w,
// 2kee4): the text row is sized for the larger body step it grows to and the
// table is the elastic row that takes the rest.
func TestRegionsStackTableAboveTextTakesTheSlack(t *testing.T) {
	ctx := patterns.ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	bounds := pptx.RectEmu{CX: 800 * 12700, CY: 300 * 12700}
	text := regionsStackGrid("We should move now").Rows[1]
	text.Height = 50
	table := jsonschema.GridRowInput{Height: 50, Cells: []*jsonschema.GridCellInput{{Table: &jsonschema.TableInput{
		Headers: []string{"A", "B"}, Rows: [][]jsonschema.TableCellInput{{{}, {}}, {{}, {}}, {{}, {}}}}}}}
	grid := &jsonschema.ShapeGridInput{Source: jsonschema.CompilerRegionsStackSource, Columns: json.RawMessage("1"), TypeScale: "comfortable",
		Rows: []jsonschema.GridRowInput{table, text}}
	rebalanceRegionsStack(grid, ctx, bounds)
	// Table and text both have a ceiling and the area holds more than that,
	// so neither is stretched: the table takes its grown size, the text its
	// step, and the rest is spread as even gaps (stack_balance.go).
	if r := grid.Rows[0]; r.Height <= 0 || r.Flex != 0 || r.MaxHeight <= 0 {
		t.Errorf("the table row must hold its grown size: height=%v flex=%v max=%v", r.Height, r.Flex, r.MaxHeight)
	}
	if got := grid.Rows[1].Height; got <= 0 || got >= 40 {
		t.Errorf("a one-line text under a heading keeps %.1f%%, want its need at the body step (under the 50%% it had)", got)
	}
	if grid.VerticalAlign != "center" || grid.RowGap < regionsStackDefaultGapPt {
		t.Errorf("the block is not centred with at least the default gap: vertical_align=%q row_gap=%v", grid.VerticalAlign, grid.RowGap)
	}
	if grid.Rows[0].Height <= grid.Rows[1].Height {
		t.Errorf("the table holds %.1f%% beside a one-line text's %.1f%%, want it to take the room", grid.Rows[0].Height, grid.Rows[1].Height)
	}
}
