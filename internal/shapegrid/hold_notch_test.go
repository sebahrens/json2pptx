package shapegrid

import "testing"

// Wave 21 (go-slide-creator-7fn58): a chevron's notch is a share of its
// shorter side, so growing the row k times held the share and deepened the
// notch k times, narrowing the text rectangle the grown type had to fit. The
// scaled grid divides the share by k.
func TestScaledGridHoldsChevronNotchDepth(t *testing.T) {
	chev := &ShapeSpec{Geometry: "chevron", Adjustments: map[string]int64{"adj": 20000}}
	pent := &ShapeSpec{Geometry: "homePlate", Adjustments: map[string]int64{"adj": 20000}}
	rect := &ShapeSpec{Geometry: "rect"}
	grid := &Grid{Rows: []Row{{Height: 20, Cells: []Cell{{Shape: chev}, {Shape: pent}, {Shape: rect}}}}}
	out := scaledGrid(grid, 2)
	cells := out.Rows[0].Cells
	for i, want := range []int64{10000, 10000} {
		if got := cells[i].Shape.Adjustments["adj"]; got != want {
			t.Errorf("cell %d adj = %d, want %d", i, got, want)
		}
	}
	if chev.Adjustments["adj"] != 20000 {
		t.Error("the source shape was changed")
	}
	if cells[2].Shape != rect {
		t.Error("a rectangle must be shared untouched")
	}
}
