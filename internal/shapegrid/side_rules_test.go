package shapegrid

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// A "sides" row is ruled at both outer edges and once per column gap, at the
// row's height, so neighbouring panels share one rule (go-slide-creator-hy3ro).
func TestResolveSideRules(t *testing.T) {
	grid := &Grid{Rows: []Row{{}, {Rule: RowRuleSides}}}
	got := resolveSideRules(grid, []int64{0, 1100000, 2200000}, []int64{1000000, 1000000, 1000000}, 100000,
		[]int64{0, 500000}, []int64{400000, 900000}, &pptx.ShapeIDAllocator{})
	thick := PtToEMU(RowRulePt)
	want := []int64{0, 1050000 - thick/2, 2150000 - thick/2, 3200000 - thick}
	if len(got) != len(want) {
		t.Fatalf("got %d rules, want %d", len(got), len(want))
	}
	for i, r := range got {
		if r.Bounds.X != want[i] || r.Bounds.Y != 500000 || r.Bounds.CY != 900000 || r.Bounds.CX != thick {
			t.Errorf("rule %d = %+v, want x %d over the second row", i, r.Bounds, want[i])
		}
	}
}
