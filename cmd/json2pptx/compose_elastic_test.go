package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

func composeElasticCtx() patterns.ExpandContext {
	return patterns.ExpandContext{
		SlideWidth: 12192000, SlideHeight: 6858000,
		LayoutBounds: patterns.LayoutBounds{X: 838200, Y: 1500000, Width: 10515600, Height: 3913340},
	}
}

// go-slide-creator-2kee4: in a vertical stack with no authored share, a chart
// is an elastic pane. The text pane takes its measured need and the chart the
// rest, where equal shares left one line of text half a slide.
func TestComposeChartPaneAbsorbsTheSlackOfATextPane(t *testing.T) {
	ctx := composeElasticCtx()
	c := &ComposeInput{Direction: "vertical", Segments: []SegmentInput{
		{Diagram: &types.DiagramSpec{Type: "bar_chart"}},
		composeTextLeaf("One short line of text."),
	}}
	if !composeElasticMix(c) || !composeUsesMeasuredLayout(c) {
		t.Fatal("a chart over a text pane is the elastic mix and a measured layout")
	}
	_, sizes, _, err := measuredComposeSegments(c, ctx, patterns.Default())
	if err != nil {
		t.Fatal(err)
	}
	if len(sizes) != 2 || sizes[0] < 70 || sizes[1] > 30 || sizes[0]+sizes[1] < 99.9 || sizes[0]+sizes[1] > 100.1 {
		t.Errorf("shares = %v, want the chart to take the slack of the one-line text (about 70/30 or more)", sizes)
	}

	// More text takes more of the stack, and the chart gives it up.
	long := &ComposeInput{Direction: "vertical", Segments: []SegmentInput{
		{Diagram: &types.DiagramSpec{Type: "bar_chart"}},
		composeTextLeaf(strings.Repeat("Evidence requires careful interpretation of the figures. ", 6)),
	}}
	_, longSizes, _, err := measuredComposeSegments(long, ctx, patterns.Default())
	if err != nil {
		t.Fatal(err)
	}
	if longSizes[1] <= sizes[1] {
		t.Errorf("longer text kept %.1f%% (one line: %.1f%%), want it to take more", longSizes[1], sizes[1])
	}
}

// Authored size_pct stays authoritative, and a stack of one kind keeps its
// shares and its legacy layout.
func TestComposeElasticMixLeavesAuthoredSharesAlone(t *testing.T) {
	chart := SegmentInput{Diagram: &types.DiagramSpec{Type: "bar_chart"}}
	text := composeTextLeaf("Short")
	for name, c := range map[string]*ComposeInput{
		"authored":   {Direction: "vertical", Segments: []SegmentInput{{SizePct: 50, Diagram: chart.Diagram}, {SizePct: 50, Text: text.Text}}},
		"half":       {Direction: "vertical", Segments: []SegmentInput{{SizePct: 60, Diagram: chart.Diagram}, text}},
		"horizontal": {Direction: "horizontal", Segments: []SegmentInput{chart, text}},
		"charts":     {Direction: "vertical", Segments: []SegmentInput{chart, chart}},
	} {
		if composeElasticMix(c) {
			t.Errorf("%s: must not be an elastic mix", name)
		}
	}
	c := &ComposeInput{Direction: "vertical", Segments: []SegmentInput{{SizePct: 35, Diagram: chart.Diagram}, {SizePct: 65, Text: text.Text}}}
	_, sizes, _, err := measuredComposeSegments(c, composeElasticCtx(), patterns.Default())
	if err != nil {
		t.Fatal(err)
	}
	if sizes[0] != 35 || sizes[1] != 65 {
		t.Errorf("authored shares moved to %v", sizes)
	}
}
