package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

func composeBulletLeaf(bullets ...string) SegmentInput {
	return SegmentInput{Text: &deckComposeText{Bullets: bullets}}
}

// go-slide-creator-2kee4: side by side, a pane's width follows what its content
// needs. A chart beside two short bullets takes the width the bullets leave,
// and more text beside it takes more of the width.
func TestComposeHorizontalChartTakesTheSlackOfShortBullets(t *testing.T) {
	ctx := composeElasticCtx()
	chart := SegmentInput{Diagram: &types.DiagramSpec{Type: "bar_chart"}}
	short := &ComposeInput{Direction: "horizontal", Segments: []SegmentInput{chart, composeBulletLeaf("Revenue up 75%", "Q4 is the strongest")}}
	_, sizes, _, err := measuredComposeSegments(short, ctx, patterns.Default())
	if err != nil {
		t.Fatal(err)
	}
	if len(sizes) != 2 || sizes[0] < 62 || sizes[0]+sizes[1] < 99.9 || sizes[0]+sizes[1] > 100.1 {
		t.Errorf("shares = %v, want the chart at 62%% or more beside two short bullets", sizes)
	}
	long := &ComposeInput{Direction: "horizontal", Segments: []SegmentInput{chart, composeBulletLeaf(
		strings.Repeat("Enterprise renewals rose as the account teams moved to multi-year terms. ", 2),
		strings.Repeat("Two new channel partners signed and opened pipeline in the mid-market. ", 2))}}
	_, longSizes, _, err := measuredComposeSegments(long, ctx, patterns.Default())
	if err != nil {
		t.Fatal(err)
	}
	if longSizes[1] <= sizes[1] {
		t.Errorf("longer bullets kept %.1f%% (short: %.1f%%), want them to take more", longSizes[1], sizes[1])
	}
	// Authored size_pct stays as written.
	authored := &ComposeInput{Direction: "horizontal", Segments: []SegmentInput{{SizePct: 50, Diagram: chart.Diagram}, {SizePct: 50, Text: composeBulletLeaf("One").Text}}}
	_, fixed, _, err := measuredComposeSegments(authored, ctx, patterns.Default())
	if err != nil {
		t.Fatal(err)
	}
	if fixed[0] != 50 || fixed[1] != 50 {
		t.Errorf("authored shares moved to %v", fixed)
	}
}

// A wide table beside a short text takes the width of its columns, not half.
func TestComposeHorizontalTableTakesItsColumns(t *testing.T) {
	cells := func(v ...string) []jsonschema.TableCellInput {
		out := make([]jsonschema.TableCellInput, len(v))
		for i, s := range v {
			out[i] = jsonschema.TableCellInput{Content: s}
		}
		return out
	}
	table := &jsonschema.TableInput{
		Headers: []string{"Segment", "Revenue", "Margin", "Churn", "Accounts"},
		Rows:    [][]jsonschema.TableCellInput{cells("Enterprise", "€14m", "36%", "1.2%", "140"), cells("Mid-market", "€5m", "29%", "2.4%", "310")},
	}
	c := &ComposeInput{Direction: "horizontal", Segments: []SegmentInput{composeBulletLeaf("32% margin"), {Table: table}}}
	_, sizes, _, err := measuredComposeSegments(c, composeElasticCtx(), patterns.Default())
	if err != nil {
		t.Fatal(err)
	}
	if sizes[1] < 55 || sizes[0] < composeWidthMinPct-0.5 {
		t.Errorf("shares = %v, want the table at 55%% or more and the text not under %g%%", sizes, composeWidthMinPct)
	}
}

// size: content side by side is the width the content needs, not its height.
func TestComposeHorizontalSizeContentIsAWidth(t *testing.T) {
	c := &ComposeInput{Direction: "horizontal", Segments: []SegmentInput{
		{Size: "content", Text: composeBulletLeaf("Short").Text},
		{Diagram: &types.DiagramSpec{Type: "bar_chart"}},
	}}
	_, sizes, _, err := measuredComposeSegments(c, composeElasticCtx(), patterns.Default())
	if err != nil {
		t.Fatal(err)
	}
	if sizes[0] > 30 || sizes[1] < 70 {
		t.Errorf("shares = %v, want a short content pane under 30%% of the width", sizes)
	}
}
