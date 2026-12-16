package svggen

import (
	"testing"
)

func slotReq(names []string, slots []any, count int) *RequestEnvelope {
	var series []any
	for i, n := range names {
		series = append(series, map[string]any{"name": n, "values": []any{float64(10 + i), float64(20 - i)}})
	}
	req := highlightReq([]any{"A", "B"}, nil, nil, false)
	req.Data["series"] = series
	for _, v := range slots {
		req.Style.SeriesSlots = append(req.Style.SeriesSlots, int(v.(float64)))
	}
	req.Style.SeriesSlotCount = count
	req.Style.ThemeColors = append(req.Style.ThemeColors,
		ThemeColorInput{Name: "accent3", RGB: "#1B9E77"},
		ThemeColorInput{Name: "accent4", RGB: "#7B3FA0"})
	return req
}

// A series keeps its colour when a chart reorders or drops series: the fills
// follow the deck-wide slots, not the series index (go-slide-creator-th1xq).
func TestDeckSeriesSlots_ColourFollowsSlot(t *testing.T) {
	full := barFills(t, slotReq([]string{"Actual", "Plan", "Forecast"}, []any{0.0, 1.0, 2.0}, 3))
	reordered := barFills(t, slotReq([]string{"Forecast", "Actual", "Plan"}, []any{2.0, 0.0, 1.0}, 3))
	pair := barFills(t, slotReq([]string{"Plan", "Actual"}, []any{1.0, 0.0}, 3))
	if len(full) < 6 || len(reordered) < 6 || len(pair) < 4 {
		t.Fatalf("bar fills: %d %d %d", len(full), len(reordered), len(pair))
	}
	// Bars draw series by series: fills[0] is series 0's colour.
	actual, plan, forecast := full[0], full[2], full[4]
	if actual == plan || plan == forecast || actual == forecast {
		t.Fatalf("series colours not distinct: %s %s %s", actual, plan, forecast)
	}
	if reordered[0] != forecast || reordered[2] != actual || reordered[4] != plan {
		t.Errorf("reordered chart recoloured series: %v want %s %s %s", reordered, forecast, actual, plan)
	}
	if pair[0] != plan || pair[2] != actual {
		t.Errorf("two-series chart recoloured series: %v want %s %s", pair, plan, actual)
	}
}
