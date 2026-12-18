package patterns

import (
	"math"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// milestoneCellOf returns the milestone row's cell for phase i.
func milestoneCellOf(t *testing.T, grid *jsonschema.ShapeGridInput, i int) *jsonschema.GridCellInput {
	t.Helper()
	row := grid.Rows[0] // the milestone row leads when any phase has a milestone
	if i >= len(row.Cells) {
		t.Fatalf("milestone row has %d cells, want index %d", len(row.Cells), i)
	}
	return row.Cells[i]
}

// diamondFirst reports whether the marker sub-grid starts with the diamond
// (a milestone at its phase's start) rather than ending with it.
func diamondFirst(t *testing.T, c *jsonschema.GridCellInput) bool {
	t.Helper()
	if c.Grid == nil || len(c.Grid.Rows) == 0 || len(c.Grid.Rows[0].Cells) != 2 {
		t.Fatalf("milestone cell is not a diamond-and-label sub-grid: %+v", c)
	}
	first := c.Grid.Rows[0].Cells[0]
	return first.Shape != nil && first.Shape.Geometry == "diamond"
}

// A milestone whose string cannot say where it falls takes milestone_at: "end"
// to stand on the boundary with the next phase, "start" (the default) at its
// phase's left edge (go-slide-creator-s8uxt).
func TestPhaseRoadmap_MilestoneAtEndStandsOnBoundary(t *testing.T) {
	p, _ := Default().Get("phase-roadmap")
	vals := validPhaseRoadmapValues()
	vals.Phases[0].Milestone = "Baseline signed off"
	vals.Phases[1].Milestone = "All findings closed"
	vals.Phases[1].MilestoneAt = "end"
	grid := mustExpand(t, p, ExpandContext{}, vals, nil)

	if !diamondFirst(t, milestoneCellOf(t, grid, 0)) {
		t.Error("default milestone: diamond should lead at the phase's start")
	}
	if diamondFirst(t, milestoneCellOf(t, grid, 1)) {
		t.Error(`milestone_at "end": the diamond should close the phase, at its boundary with the next`)
	}
}

func TestPhaseRoadmap_MilestoneAtRejectsUnknownValue(t *testing.T) {
	p, _ := Default().Get("phase-roadmap")
	vals := validPhaseRoadmapValues()
	vals.Phases[0].Milestone = "Go-live"
	vals.Phases[0].MilestoneAt = "middle"
	err := p.Validate(vals, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "milestone_at") {
		t.Fatalf("want a milestone_at error for %q, got %v", "middle", err)
	}
}

// Cards are sized to their content: the panel row grows at most the panel
// stretch over its text need, with no zone-fill floor that would leave the
// lower half of every card empty (go-slide-creator-s8uxt).
func TestPhaseRoadmap_PanelsAreNotGrownPastStretch(t *testing.T) {
	p, _ := Default().Get("phase-roadmap")
	vals := validPhaseRoadmapValues()
	for i := range vals.Phases {
		vals.Phases[i].Description = "One short line."
	}
	grid := mustExpand(t, p, ExpandContext{}, vals, nil)
	for _, r := range grid.Rows {
		if r.Grow > 0 {
			if want := math.Floor(r.MinHeight * phaseRoadmapPanelStretch); r.GrowMax != want {
				t.Errorf("panel grow_max = %v, want %v (text need x stretch)", r.GrowMax, want)
			}
		}
	}
}
