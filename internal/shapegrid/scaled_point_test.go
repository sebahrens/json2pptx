package shapegrid

import "testing"

// go-slide-creator-fsc6i: a grown row holds a pentagon's or chevron's authored
// point depth, so its overhang stays too; scaled alone it closed the separator
// into the next phase's notch. A preset depth grows with the row, and its
// overhang with it.
func TestScaledGridKeepsHeldPointOverhang(t *testing.T) {
	for _, geometry := range []string{"homePlate", "chevron"} {
		grid := &Grid{Rows: []Row{{Cells: []Cell{
			{BleedRight: 16, Shape: &ShapeSpec{Geometry: geometry, Adjustments: map[string]int64{"adj": 32000}}},
			{BleedRight: 16, Shape: &ShapeSpec{Geometry: geometry}},
		}}}}
		got := scaledGrid(grid, 1.5).Rows[0].Cells
		if got[0].BleedRight != 16 {
			t.Errorf("%s with a held depth: bleed %.1f, want 16", geometry, got[0].BleedRight)
		}
		if got[1].BleedRight != 24 {
			t.Errorf("%s with a preset depth: bleed %.1f, want 24", geometry, got[1].BleedRight)
		}
	}
	// The last phase's notched rectangle takes the point before it: its notch
	// is held at the same depth.
	last := scaledGrid(&Grid{Rows: []Row{{Cells: []Cell{{Shape: &ShapeSpec{Geometry: "notchedRect", Adjustments: map[string]int64{"adj": 32000}}}}}}}, 1.6)
	if adj := last.Rows[0].Cells[0].Shape.Adjustments["adj"]; adj != 20000 {
		t.Errorf("notchedRect adj %d, want 20000", adj)
	}
}
