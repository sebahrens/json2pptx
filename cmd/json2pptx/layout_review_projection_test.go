package main

import (
	"encoding/json"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/rhythm"
	"math"
	"testing"
)

func TestDetachedLabelUsesNestedGridGapAndRelatedSlot(t *testing.T) {
	for _, tc := range []struct {
		gap, space float64
		want       int
	}{{8, 13, 1}, {20, 20, 0}, {20, 31, 1}} {
		frame := pptx.RectEmu{CX: 100 * 12700, CY: 40 * 12700}
		figure := layoutReviewText{Path: "/grid/rows/0/cells/0/grid/rows/0/cells/0", Pattern: "kpi-3up", GridGap: tc.gap, Frame: frame, Ink: pptx.RectEmu{CX: 50 * 12700, CY: 30 * 12700}, Paragraphs: []geomParagraph{{Text: "Unlimited", SizePt: 24}}, Figure: true}
		label := layoutReviewText{Path: "/grid/rows/0/cells/0/grid/rows/1/cells/0", Pattern: "kpi-3up", GridGap: tc.gap, Frame: frame, Ink: pptx.RectEmu{Y: int64((30 + tc.space) * 12700), CX: 50 * 12700, CY: 12 * 12700}, Paragraphs: []geomParagraph{{Text: "Capacity", SizePt: 12}}}
		a := geomAccumulator{ReviewText: []layoutReviewText{figure, label}}
		if got := len(a.DetachedLabelFindings()); got != tc.want {
			t.Fatalf("gap%v space%v findings%d want%d", tc.gap, tc.space, got, tc.want)
		}
		a.ReviewText[1].Path = "/grid/rows/0/cells/1/grid/rows/1/cells/0"
		if len(a.DetachedLabelFindings()) != 0 {
			t.Fatal("unrelated adjacent pane treated as figure parent")
		}
	}
}
func TestGridHierarchyExcludesFiguresAndCardSubheads(t *testing.T) {
	text := func(content string, size float64, bold bool) layoutReviewText {
		return layoutReviewText{Path: "/grid/rows/0/cells/0", Paragraphs: []geomParagraph{{Text: content, SizePt: size, Bold: bold}}}
	}
	for _, tc := range []struct {
		heading float64
		pattern string
		want    int
	}{{18, "", 1}, {14, "", 0}, {18, "kpi-3up", 0}, {24, "", 0}} {
		h, b := text("Heading", tc.heading, true), text("Prose", 18, false)
		h.Pattern, b.Pattern = tc.pattern, tc.pattern
		a := geomAccumulator{ReviewText: []layoutReviewText{h, b}}
		if got := len(a.GridHierarchyFindings()); got != tc.want {
			t.Fatalf("%+v got%d", tc, got)
		}
	}
}
func TestRhythmRecursiveComposeNativeLeaves(t *testing.T) {
	inner := &ComposeInput{Direction: "vertical", Segments: []SegmentInput{composeTextLeaf("A"), {Image: &jsonschema.GridImageInput{Path: "evidence.png"}, SizePct: 75}, composeTextLeaf("B")}}
	inner.Segments[0].SizePct = 10
	inner.Segments[2].SizePct = 15
	outer := &ComposeInput{Direction: "horizontal", Segments: []SegmentInput{{Compose: inner, SizePct: 60}, composeTextLeaf("C")}}
	var rs rhythm.Slide
	projectComposeGeometry(outer, &rs)
	if rs.PaneCount != 4 || rs.VisualSide != "left" || math.Abs(rs.VisualAreaShare-.45) > 1e-9 {
		t.Fatalf("recursive projection %+v", rs)
	}
	outer.SmartCompose = true
	projectComposeGeometry(outer, &rs)
	if rs.VisualAreaShare != 0 || rs.SplitPct != 0 {
		t.Fatalf("unknown measured smart shares presented as measured: %+v", rs)
	}
}
func TestRhythmRecursiveRawGridCountsNativeLeaves(t *testing.T) {
	raw := &ShapeGridInput{Columns: json.RawMessage(`2`), Rows: []GridRowInput{{Cells: []*GridCellInput{{Grid: &ShapeGridInput{Columns: json.RawMessage(`1`), Rows: []GridRowInput{{Cells: []*GridCellInput{{Image: &jsonschema.GridImageInput{Path: "evidence.png"}}}}, {Cells: []*GridCellInput{composePaneText("Explanation", 12, false)}}}}}, composePaneText("Argument", 12, false)}}}}
	rs := rhythm.Slide{Grid: buildDensityGrid(raw)}
	projectRhythmRawGrid(raw, &rs)
	if rs.PaneCount != 3 || rs.VisualSide != "left" || rs.VisualAreaShare <= 0 || rs.VisualAreaShare >= .5 {
		t.Fatalf("raw nested projection %+v", rs)
	}
}

func TestBaselinePeersRespectKnownCenteredBlockRoles(t *testing.T) {
	for _, pattern := range []string{"contact-directory", "state-shift-hub", "swimlane", "kpi-3up", ""} {
		for _, anchor := range []string{"", "top"} {
			frame := pptx.RectEmu{CX: 100 * 12700, CY: 80 * 12700}
			a := geomAccumulator{ReviewText: []layoutReviewText{
				{Path: "/grid/rows/0/cells/0", Pattern: pattern, Anchor: anchor, Geometry: "rect", Frame: frame, Baseline: 20, Paragraphs: []geomParagraph{{Text: "First label", SizePt: 12}}},
				{Path: "/grid/rows/0/cells/1", Pattern: pattern, Anchor: anchor, Geometry: "rect", Frame: frame, Baseline: 30, Paragraphs: []geomParagraph{{Text: "Second label", SizePt: 12}, {Text: "Wrapped line", SizePt: 12}}},
			}}
			if pattern == "state-shift-hub" {
				a.ReviewText[0].Paragraphs = append(a.ReviewText[0].Paragraphs, geomParagraph{Text: "Annotation", SizePt: 12})
			}
			want := 1
			if anchor == "" && pattern != "" && pattern != "kpi-3up" {
				want = 0
			}
			if got := len(a.BaselineReviewFindings()); got != want {
				t.Fatalf("pattern%q anchor%q got%d want%d", pattern, anchor, got, want)
			}
		}
	}
}
func TestOrphanChecksHeadingRolesInsteadOfBoldMessages(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		size    float64
		want    bool
	}{{"text-sidebar", 18, false}, {"state-shift-hub", 18, false}, {"", 14, false}, {"", 18, true}} {
		text := layoutReviewText{Pattern: tc.pattern, Paragraphs: []geomParagraph{{Text: "A bold message", SizePt: tc.size, Bold: true}}}
		if got := layoutReviewIsHeading(text); got != tc.want {
			t.Fatalf("%+v heading=%v", tc, got)
		}
	}
}
