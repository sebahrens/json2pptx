package generator

import (
	"reflect"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func slotChart(names ...string) *types.DiagramSpec {
	series := make([]any, len(names))
	for i, n := range names {
		series[i] = map[string]any{"name": n, "values": []any{1.0, 2.0}}
	}
	return &types.DiagramSpec{Type: "line_chart", Data: map[string]any{"series": series}}
}

// go-slide-creator-th1xq: a series keeps its slot across reorder, drop and a
// fourth series.
func TestDeckSeriesSlots_StableAcrossReorderDropAdd(t *testing.T) {
	charts := [][]string{
		{"Actual", "Plan", "Forecast"},
		{"Forecast", "Actual", "Plan"},
		{"Plan", "Actual"},
		{"Actual", "Plan", "Forecast", "Stretch"},
	}
	d := NewDeckSeriesSlots(charts)
	want := [][]int{{0, 1, 2}, {2, 0, 1}, {1, 0}, {0, 1, 2, 3}}
	for i, names := range charts {
		got := d.Apply(slotChart(names...))
		if !reflect.DeepEqual(got.SeriesSlots, want[i]) {
			t.Errorf("chart %d %v: slots %v, want %v", i, names, got.SeriesSlots, want[i])
		}
		if got.SeriesSlotCount != 4 {
			t.Errorf("chart %d: slot count %d, want 4", i, got.SeriesSlotCount)
		}
	}
}

func TestDeckSeriesSlots_NoRecurrenceLeavesDeckAlone(t *testing.T) {
	d := NewDeckSeriesSlots([][]string{{"A", "B"}, {"C", "D"}})
	if d != nil {
		t.Fatalf("no series name recurs, want nil slots, got %+v", d)
	}
	spec := slotChart("A", "B")
	if got := d.Apply(spec); got != spec {
		t.Error("nil slots must return the spec unchanged")
	}
}

func TestDeckSeriesSlots_AuthoredColoursWin(t *testing.T) {
	d := NewDeckSeriesSlots([][]string{{"A", "B"}, {"B", "A"}})
	spec := slotChart("A", "B")
	spec.Data["colors"] = []any{"#112233", "#445566"}
	if got := d.Apply(spec); got != spec {
		t.Error("a chart with authored colours must be left alone")
	}
	own := slotChart("A", "B")
	own.Data["series"].([]any)[0].(map[string]any)["color"] = "#112233"
	if got := d.Apply(own); got != own {
		t.Error("a chart with a series colour must be left alone")
	}
}
