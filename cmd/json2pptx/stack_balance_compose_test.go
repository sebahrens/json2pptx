package main

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

func composeShortTable() SegmentInput {
	cells := func(v ...string) []jsonschema.TableCellInput {
		out := make([]jsonschema.TableCellInput, len(v))
		for i, s := range v {
			out[i] = jsonschema.TableCellInput{Content: s}
		}
		return out
	}
	return SegmentInput{Table: &jsonschema.TableInput{Headers: []string{"Segment", "Revenue"}, Rows: [][]jsonschema.TableCellInput{cells("Enterprise", "14"), cells("SMB", "7")}}}
}

// go-slide-creator-2kee4: a vertical compose of a table over a text, with no
// authored share, is a measured layout whose panes keep the size they are
// drawn at; the merge spreads the slack as even seams and centres the block.
func TestComposeTableOverTextIsBalanced(t *testing.T) {
	ctx := composeElasticCtx()
	c := &ComposeInput{Direction: "vertical", TypeScale: "comfortable", Segments: []SegmentInput{composeShortTable(), composeTextLeaf("One short line.")}}
	if !composeFiniteStack(c) || !composeUsesMeasuredLayout(c) {
		t.Fatal("a table over a text is a finite stack and a measured layout")
	}
	grids, sizes, _, err := measuredComposeSegments(c, ctx, patterns.Default())
	if err != nil {
		t.Fatal(err)
	}
	// A short table grows its row pitch towards 95% of its pane (the zone must
	// be filled, go-slide-creator-v0q2z), so a table and one line may now take
	// the whole stack: the shares may not exceed it, and the seam and centring
	// rules below hold whenever any slack is left.
	sum := composeSharesSum(sizes)
	if sum > 100.5 {
		t.Fatalf("shares %v overfill the stack", sizes)
	}
	merged := mergeMeasuredPanes(c, grids, sizes, ctx)
	if sum >= 99.5 {
		return
	}
	if merged.VerticalAlign != "center" {
		t.Errorf("vertical_align = %q, want the block centred", merged.VerticalAlign)
	}
	// rows: pane, two seam halves, pane. The seam is wider than the default gap.
	if len(merged.Rows) != 4 {
		t.Fatalf("rows = %d, want pane, two seam halves, pane", len(merged.Rows))
	}
	axisPt := float64(ctx.LayoutBounds.Height) / types.EMUPerPoint
	// The slack is shared by the gap above the block, the seam and the gap
	// below it: it only widens the seam past the default gap when each third
	// of it is wider than that gap (a grown table leaves a few points).
	widens := axisPt*(100-sum)/100/3 > composeGapPt(c, ctx)+1
	if seam := (merged.Rows[1].Height + merged.Rows[2].Height) / 100 * axisPt; widens && seam <= composeGapPt(c, ctx)+1 {
		t.Errorf("seam = %.1fpt, want the slack spread over it (more than the %.1fpt default)", seam, composeGapPt(c, ctx))
	}
	for _, i := range []int{0, 3} {
		if merged.Rows[i].MaxHeight <= 0 {
			t.Errorf("pane row %d has no max_height, so the block would be stretched", i)
		}
	}

	// A stack with an authored share keeps its share and its layout.
	authored := &ComposeInput{Direction: "vertical", Segments: []SegmentInput{composeShortTable(), composeTextLeaf("One short line.")}}
	authored.Segments[0].SizePct = 50
	if composeFiniteStack(authored) {
		t.Error("an authored size_pct must keep the legacy shares")
	}
}

// A table over a pull quote: the quote is the elastic pane, so the table grows
// its type and row pitch only into what the quote can spare.
func TestComposeTableOverQuoteLetsTheQuoteKeepItsShare(t *testing.T) {
	ctx := composeElasticCtx()
	quote := SegmentInput{Pattern: PatternInput{Name: "pull-quote", Values: json.RawMessage(`{"quote":"We lost SMB accounts because the first month felt slow.","attribution":"Head of CS"}`)}}
	c := &ComposeInput{Direction: "vertical", TypeScale: "comfortable", Segments: []SegmentInput{composeShortTable(), quote}}
	if !composeElasticMix(c) {
		t.Fatal("a table over a pull quote is an elastic mix")
	}
	_, sizes, _, err := measuredComposeSegments(c, ctx, patterns.Default())
	if err != nil {
		t.Fatal(err)
	}
	if sizes[1] < composeElasticKeepPct-0.5 {
		t.Errorf("the quote holds %.1f%%, want at least the %.0f%% it keeps", sizes[1], composeElasticKeepPct)
	}
	// A KPI row over a quote is not this mix: nothing in it grows.
	kpi := SegmentInput{Pattern: PatternInput{Name: "kpi-2up", Values: json.RawMessage(`[{"big":"1","small":"a"},{"big":"2","small":"b"}]`)}}
	if composeElasticMix(&ComposeInput{Direction: "vertical", Segments: []SegmentInput{kpi, quote}}) {
		t.Error("a KPI row over a quote must keep its legacy layout")
	}
}

// go-slide-creator-2kee4: columns of a text and a chart with no authored share
// are re-split by the text's measured width, not the compiler's estimate.
func TestRegionsColumnsFollowTheMeasuredTextWidth(t *testing.T) {
	ctx := patterns.ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	bounds := pptx.RectEmu{CX: 800 * 12700, CY: 300 * 12700}
	chart := &jsonschema.GridCellInput{Diagram: &types.DiagramSpec{Type: "bar_chart"}}
	textCell := func(lines ...string) *jsonschema.GridCellInput {
		paras := make([]map[string]any, len(lines))
		for i, l := range lines {
			paras[i] = map[string]any{"content": l, "bullet": true}
		}
		raw, _ := json.Marshal(map[string]any{"paragraphs": paras, "align": "l", "vertical_align": "t"})
		return &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`), Text: raw}}
	}
	grid := func(cell *jsonschema.GridCellInput) *jsonschema.ShapeGridInput {
		return &jsonschema.ShapeGridInput{Source: jsonschema.CompilerRegionsColumnsSource, TypeScale: "comfortable", Columns: json.RawMessage(`[50,50]`),
			Rows: []jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{chart, cell}}}}
	}
	shares := func(g *jsonschema.ShapeGridInput) []float64 {
		var s []float64
		if err := json.Unmarshal(g.Columns, &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	short := grid(textCell("Revenue up 75%", "Q4 strongest"))
	rebalanceRegionsColumns(short, ctx, bounds)
	s := shares(short)
	if s[0] <= 55 || math.Abs(s[0]+s[1]-100) > 0.1 {
		t.Errorf("shares %v: two short bullets beside a chart, want the chart over 55%%", s)
	}
	long := grid(textCell(
		"Enterprise renewals rose as the account teams moved to multi-year terms and the discount band narrowed",
		"Two new channel partners signed and opened pipeline in the mid-market across three regions"))
	rebalanceRegionsColumns(long, ctx, bounds)
	if l := shares(long); l[1] <= s[1] {
		t.Errorf("long bullets kept %.1f%% (short: %.1f%%), want them to take more width", l[1], s[1])
	}

	// Any other grid is left alone.
	other := grid(textCell("One"))
	other.Source = jsonschema.CompilerSourcePrefix + "regions"
	rebalanceRegionsColumns(other, ctx, bounds)
	if got := shares(other); got[0] != 50 || got[1] != 50 {
		t.Errorf("a grid that is not a regions column split moved to %v", got)
	}
}
