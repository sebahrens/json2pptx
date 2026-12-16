package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// TestMatrix2x2QuadrantItemsDrawAsBullets pins go-slide-creator-v2vu8: a
// quadrant's items are bullet paragraphs under its header, left aligned, in
// the default (tonal) and the tiles and open styles.
func TestMatrix2x2QuadrantItemsDrawAsBullets(t *testing.T) {
	vals := &Matrix2x2Values{
		XAxisLabel: "Delivery effort for the finance team", YAxisLabel: "Impact",
		XLow: "Under two weeks", XHigh: "More than a quarter",
		TopLeft:     Matrix2x2Quadrant{Header: "Quick wins", Items: []string{"Bank feed matching", "Accrual templates"}},
		TopRight:    Matrix2x2Quadrant{Header: "Major", Body: "Lead line", Items: []string{"Consolidation"}},
		BottomLeft:  Matrix2x2Quadrant{Header: "Fill-ins"},
		BottomRight: Matrix2x2Quadrant{Header: "Hard slog"},
	}
	p := &matrix2x2{}
	for _, style := range []string{"", "tiles", "open"} {
		t.Run("style="+style, func(t *testing.T) {
			grid := mustExpandTyped(t, p, ExpandContext{}, vals, &Matrix2x2Overrides{Style: style})
			raw, _ := json.Marshal(grid)
			text := string(raw)
			for _, want := range []string{"Bank feed matching", "Accrual templates", "Consolidation"} {
				if !strings.Contains(text, want) {
					t.Errorf("item %q missing from the expanded grid", want)
				}
			}
			if got := strings.Count(text, `"bullet":true`); got != 3 {
				t.Errorf("bullet paragraphs = %d, want 3 (one per item)", got)
			}
		})
	}
}

func TestMatrix2x2ItemLimits(t *testing.T) {
	p := &matrix2x2{}
	base := func() *Matrix2x2Values {
		return &Matrix2x2Values{
			XAxisLabel: "X", YAxisLabel: "Y",
			TopLeft: Matrix2x2Quadrant{Header: "A"}, TopRight: Matrix2x2Quadrant{Header: "B"},
			BottomLeft: Matrix2x2Quadrant{Header: "C"}, BottomRight: Matrix2x2Quadrant{Header: "D"},
		}
	}
	v := base()
	v.TopLeft.Items = []string{"1", "2", "3", "4", "5", "6", "7"}
	if err := p.Validate(v, nil, nil); err == nil || !strings.Contains(err.Error(), "top_left.items") {
		t.Errorf("seven items: want a top_left.items error, got %v", err)
	}
	v = base()
	v.TopLeft.Items = []string{strings.Repeat("x", matrix2x2ItemMax+1)}
	if err := p.Validate(v, nil, nil); err == nil || !strings.Contains(err.Error(), "top_left.items[0]") {
		t.Errorf("long item: want a top_left.items[0] error, got %v", err)
	}
	v = base()
	v.XAxisLabel = "Delivery effort for the finance team"
	v.XLow, v.XHigh, v.YLow, v.YHigh = "Under two weeks", "More than a quarter", "Marginal gain", "Material saving"
	if err := p.Validate(v, nil, nil); err != nil {
		t.Errorf("long wrapping axis labels rejected: %v", err)
	}
	v.XHigh = "Underserved-by-far"
	if err := p.Validate(v, nil, nil); err == nil {
		t.Error("an axis end with a word past the end box was accepted")
	}
}

func ganttPhaseRows(grid *jsonschema.ShapeGridInput, phases ...string) int {
	n := 0
	for _, row := range grid.Rows {
		if len(row.Cells) == 0 || row.Cells[0] == nil || row.Cells[0].Shape == nil {
			continue
		}
		text := string(row.Cells[0].Shape.Text)
		for _, p := range phases {
			if strings.Contains(text, `"`+p+`"`) && strings.Contains(text, `"bold":true`) && strings.Contains(text, `"align":"left"`) {
				n++
			}
		}
	}
	return n
}

// TestTimelineGanttPhaseRows pins go-slide-creator-v2vu8: consecutive stops
// sharing a phase sit under one phase row carrying a summary bar over the
// phase's dates, and a gantt holds up to 14 rows.
func TestTimelineGanttPhaseRows(t *testing.T) {
	stops := TimelineHorizontalValues{
		{Phase: "Prepare", Label: "Discovery", Date: "2027-01", EndDate: "2027-03"},
		{Phase: "Prepare", Label: "Sign-off", Date: "2027-03-31"},
		{Phase: "Build", Label: "Platform build", Date: "2027-02", EndDate: "2027-07"},
		{Phase: "Build", Label: "Data migration", Date: "2027-05", EndDate: "2027-09"},
		{Phase: "Run", Label: "Cut-over", Date: "2027-09", EndDate: "2027-10"},
	}
	p := &timelineHorizontal{}
	grid := mustExpandTyped(t, p, ExpandContext{}, &stops, &TimelineHorizontalOverrides{Style: "gantt"})
	if got := ganttPhaseRows(grid, "Prepare", "Build", "Run"); got != 3 {
		t.Fatalf("phase rows = %d, want 3 (one per phase)", got)
	}
	// The first phase row's bar spans Discovery start to Sign-off: it is a
	// shape cell with a thin max height over the track.
	var thin int
	for _, row := range grid.Rows {
		for _, c := range row.Cells {
			if c != nil && c.MaxHeight == timelineGanttPhaseBarPt && c.Shape != nil && c.Shape.Geometry == "rect" {
				thin++
			}
		}
	}
	if thin != 3 {
		t.Errorf("phase summary bars = %d, want 3", thin)
	}

	// Phase is a gantt-only field.
	if err := p.Validate(&stops, nil, nil); err == nil || !strings.Contains(err.Error(), "phase is only valid") {
		t.Errorf("phase outside gantt style: got %v", err)
	}

	// Fourteen rows are accepted, fifteen are not.
	many := make(TimelineHorizontalValues, 0, 15)
	for i := 0; i < 15; i++ {
		many = append(many, TimelineStop{Label: "Task", Date: "2027-01", EndDate: "2027-02"})
	}
	ovr := &TimelineHorizontalOverrides{Style: "gantt"}
	fourteen := many[:14]
	if err := p.Validate(&fourteen, ovr, nil); err != nil {
		t.Errorf("14 gantt rows rejected: %v", err)
	}
	if err := p.Validate(&many, ovr, nil); err == nil {
		t.Error("15 gantt rows accepted")
	}
	dots := many[:11]
	if err := p.Validate(&dots, nil, nil); err == nil {
		t.Error("11 dots stops accepted")
	}
}
