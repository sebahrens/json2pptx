package shapegrid

import (
	"math"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// growAvail is a 400pt grid, so one point is 0.25 percent.
const growAvail = int64(400 * types.EMUPerPoint)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestDistributeGrowNoGrowRowsIsIdentity(t *testing.T) {
	rows := []Row{{MaxHeight: 40}, {MaxHeight: 60}}
	heights := []float64{10, 15}
	distributeGrow(rows, heights, growAvail, 100)
	if heights[0] != 10 || heights[1] != 15 {
		t.Fatalf("heights changed without grow rows: %v", heights)
	}
}

func TestDistributeGrowOneRowTakesTheSlack(t *testing.T) {
	rows := []Row{{}, {Grow: 1}}
	heights := []float64{20, 30}
	distributeGrow(rows, heights, growAvail, 100)
	if !near(heights[0], 20) || !near(heights[1], 80) {
		t.Fatalf("heights = %v, want [20 80]", heights)
	}
}

func TestDistributeGrowSharesProportionally(t *testing.T) {
	rows := []Row{{Grow: 1}, {Grow: 3}}
	heights := []float64{10, 10}
	distributeGrow(rows, heights, growAvail, 100)
	if !near(heights[0], 30) || !near(heights[1], 70) {
		t.Fatalf("heights = %v, want [30 70]", heights)
	}
}

func TestDistributeGrowRespectsMaxAndReshares(t *testing.T) {
	// 100pt cap = 25 percent. The capped row stops there; the other takes the rest.
	rows := []Row{{Grow: 1, GrowMax: 100}, {Grow: 1}}
	heights := []float64{10, 10}
	distributeGrow(rows, heights, growAvail, 100)
	if !near(heights[0], 25) || !near(heights[1], 75) {
		t.Fatalf("heights = %v, want [25 75]", heights)
	}
}

func TestDistributeGrowLeavesSlackWhenEveryRowIsCapped(t *testing.T) {
	rows := []Row{{Grow: 1, GrowMax: 100}, {Grow: 2, GrowMax: 80}}
	heights := []float64{10, 10}
	distributeGrow(rows, heights, growAvail, 100)
	if !near(heights[0], 25) || !near(heights[1], 20) {
		t.Fatalf("heights = %v, want [25 20]", heights)
	}
}

func TestDistributeGrowNothingToShare(t *testing.T) {
	rows := []Row{{Grow: 1}, {Grow: 1}}
	heights := []float64{60, 40}
	distributeGrow(rows, heights, growAvail, 100)
	if heights[0] != 60 || heights[1] != 40 {
		t.Fatalf("heights = %v, want unchanged", heights)
	}
	over := []float64{70, 50}
	distributeGrow(rows, over, growAvail, 100)
	if over[0] != 70 || over[1] != 50 {
		t.Fatalf("over-committed heights changed: %v", over)
	}
}

func TestResolveRowHeightsGrowKeepsSlackOutOfStretch(t *testing.T) {
	// Without grow a lone capped row would be one 100% row; with grow and a
	// cap the leftover stays as slack for the aligner.
	rows := []Row{{MaxHeight: 100, Grow: 1, GrowMax: 200}}
	h := resolveRowHeights(rows, growAvail)
	if !near(h[0], 50) {
		t.Fatalf("grown row = %v percent, want 50", h[0])
	}
	g := &Grid{Rows: rows, VAlign: VAlignTop}
	if effectiveVAlign(g) == VAlignStretch {
		t.Fatal("a grow row must keep the slack, not stretch")
	}
}

func TestValidateRejectsNegativeGrow(t *testing.T) {
	g := &Grid{Columns: []float64{100}, Rows: []Row{{Grow: -1, Cells: []Cell{{}}}}}
	if err := Validate(g); err == nil {
		t.Fatal("negative grow was accepted")
	}
}

func TestGridRowHeightsGrowFillStopsAtTheFraction(t *testing.T) {
	// Two 10% rows and one 10pt gap on a 400pt bounds (390pt for rows):
	// growing to 60% of the bounds leaves 240pt, 10pt of it gap.
	g := &Grid{RowGap: 10, GrowFill: 0.6, Rows: []Row{{MaxHeight: 10, Grow: 1}, {MaxHeight: 10, Grow: 1}}}
	avail := int64(390 * types.EMUPerPoint)
	h := gridRowHeights(g, avail)
	if want := 115.0 / 390 * 100; !near(h[0], want) || !near(h[1], want) {
		t.Fatalf("heights = %v, want both %.4f", h, want)
	}
	g.GrowFill = 0
	h = gridRowHeights(g, avail)
	if !near(h[0], 50) || !near(h[1], 50) {
		t.Fatalf("without grow_fill heights = %v, want [50 50]", h)
	}
}
