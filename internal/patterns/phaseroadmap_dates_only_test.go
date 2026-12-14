package patterns

import (
	"math"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// TestPhaseRoadmap_DatesOnlyPanelsAreContentSized: a roadmap whose phases
// carry a date range and no description keeps its panels at the height of
// that one line. They used to be grown toward 80% of the content area like
// panels of descriptions, and stood empty under the dates
// (go-slide-creator-v6f8j). With a description the growth is unchanged.
func TestPhaseRoadmap_DatesOnlyPanelsAreContentSized(t *testing.T) {
	p, _ := Default().Get("phase-roadmap")
	ctx := ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	panelRow := func(vals *PhaseRoadmapValues) jsonschema.GridRowInput {
		t.Helper()
		grid := mustExpand(t, p, ctx, vals, nil)
		row := grid.Rows[1] // band, panels (no milestones in these fixtures)
		if row.MinHeight <= 0 || row.MinHeight != row.MaxHeight {
			t.Fatalf("panel row must be pinned to one height, got min=%v max=%v", row.MinHeight, row.MaxHeight)
		}
		return row
	}

	withDescriptions := validPhaseRoadmapValues()
	datesOnly := validPhaseRoadmapValues()
	oneDescription := validPhaseRoadmapValues()
	for i := range datesOnly.Phases {
		datesOnly.Phases[i].Description = ""
		if i != 1 {
			oneDescription.Phases[i].Description = ""
		}
	}

	// One bold date line and the shape's top / bottom insets, no more.
	oneLine := phaseRoadmapDatePt*contentLineHeight + 2*defaultShapeInsetTBPt
	dates := panelRow(datesOnly)
	if dates.MinHeight > oneLine+4 {
		t.Errorf("dates-only panels are %.0fpt high for one %.0fpt date line (about %.0fpt with insets): empty panel under the date",
			dates.MinHeight, phaseRoadmapDatePt, oneLine)
	}
	for i, c := range dates.Cells {
		if c.Shape == nil || len(c.Shape.Text) == 0 {
			t.Errorf("dates-only panel %d lost its date range", i)
		}
	}

	// With descriptions the panels are elastic: the grid grows them into the
	// content area, up to GrowMax. Dates-only panels are not elastic.
	if dates.Grow != 0 {
		t.Errorf("dates-only panels must not grow, got grow=%v", dates.Grow)
	}
	full := panelRow(withDescriptions)
	if full.Grow <= 0 || full.GrowMax < 2*dates.MinHeight {
		t.Errorf("panels with descriptions: grow=%v grow_max=%.0fpt, want elastic well past the %.0fpt date line", full.Grow, full.GrowMax, dates.MinHeight)
	}
	if one := panelRow(oneDescription); one.Grow <= 0 || one.GrowMax <= dates.MinHeight {
		t.Errorf("a roadmap with one description keeps elastic panels, got grow=%v grow_max=%.0fpt vs %.0fpt dates-only", one.Grow, one.GrowMax, dates.MinHeight)
	}
}

// go-slide-creator-n4lzp: a roadmap with descriptions declares its panel row
// elastic (grow_max 2.6x the text need) and the grid grows it toward
// phaseRoadmapFillFrac of its bounds; the other rows stay pinned.
func TestPhaseRoadmap_PanelRowIsElastic(t *testing.T) {
	p, _ := Default().Get("phase-roadmap")
	grid := mustExpand(t, p, ExpandContext{}, validPhaseRoadmapValues(), nil)
	if grid.GrowFill != phaseRoadmapFillFrac {
		t.Fatalf("grow_fill = %v, want %v", grid.GrowFill, phaseRoadmapFillFrac)
	}
	n := 0
	for i, r := range grid.Rows {
		if r.Grow <= 0 {
			if r.MinHeight != r.MaxHeight {
				t.Errorf("row %d should be pinned: %+v", i, r)
			}
			continue
		}
		n++
		// At least the stretch over the text need; a sparse roadmap may be given
		// more so that it reaches phaseRoadmapZoneFillFrac of its zone (W22LEGACY).
		if want := math.Floor(r.MinHeight * phaseRoadmapPanelStretch); r.GrowMax < want {
			t.Errorf("panel grow_max = %v, want at least %v", r.GrowMax, want)
		}
	}
	if n != 1 {
		t.Errorf("%d elastic rows, want only the panel row", n)
	}
}
