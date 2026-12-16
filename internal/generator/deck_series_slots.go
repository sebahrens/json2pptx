package generator

import (
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// DeckSeriesSlots gives every series name that recurs across a deck's charts
// one palette slot, so "Actual", "Plan" and "Forecast" keep their colours
// whatever order a chart lists them in, whichever it drops, and however many
// series a later chart adds (go-slide-creator-th1xq). Bar and line renderers
// colour by series index; without this, reordering recolours.
//
// Only names that recur are pinned: a series that appears in a single chart
// has no other chart to agree with, so it takes the lowest slot the chart's
// pinned series leave free. A deck whose charts share no series name is left
// exactly as before.
type DeckSeriesSlots struct {
	slot  map[string]int
	count int
}

// deckSeriesSlotChartTypes are the charts whose series are coloured by index
// from the palette and that read the deck slots.
var deckSeriesSlotChartTypes = map[string]bool{
	"bar_chart": true, "grouped_bar_chart": true, "stacked_bar_chart": true,
	"line_chart": true, "area_chart": true, "stacked_area_chart": true,
}

func seriesSlotKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// NewDeckSeriesSlots builds the deck's slots from the series names of every
// multi-series chart, in deck order. It returns nil when no name recurs.
func NewDeckSeriesSlots(charts [][]string) *DeckSeriesSlots {
	seen := map[string]int{}
	for _, names := range charts {
		own := map[string]bool{}
		for _, n := range names {
			if k := seriesSlotKey(n); k != "" && !own[k] {
				own[k] = true
				seen[k]++
			}
		}
	}
	d := &DeckSeriesSlots{slot: map[string]int{}}
	for _, names := range charts {
		for _, n := range names {
			k := seriesSlotKey(n)
			if _, done := d.slot[k]; k != "" && !done && seen[k] > 1 {
				d.slot[k] = len(d.slot)
			}
		}
	}
	if len(d.slot) == 0 {
		return nil
	}
	d.count = len(d.slot)
	for _, names := range charts {
		if slots := d.slotsFor(names); len(slots) > 0 {
			for _, s := range slots {
				if s+1 > d.count {
					d.count = s + 1
				}
			}
		}
	}
	return d
}

// slotsFor assigns each series of one chart its slot: a pinned name its deck
// slot, any other the lowest slot not already taken in this chart. It returns
// nil when a name repeats within the chart (the mapping would be ambiguous).
func (d *DeckSeriesSlots) slotsFor(names []string) []int {
	out := make([]int, len(names))
	taken := map[int]bool{}
	own := map[string]bool{}
	for i, n := range names {
		k := seriesSlotKey(n)
		if own[k] {
			return nil
		}
		own[k] = true
		out[i] = -1
		if s, ok := d.slot[k]; ok {
			out[i] = s
			taken[s] = true
		}
	}
	next := 0
	for i := range out {
		if out[i] >= 0 {
			continue
		}
		for taken[next] {
			next++
		}
		out[i] = next
		taken[next] = true
	}
	return out
}

// Apply returns spec with the deck slots of its series set, or spec itself
// when it is not a multi-series chart, carries its own colours, or shares no
// series name with the rest of the deck. The caller's spec is not mutated.
func (d *DeckSeriesSlots) Apply(spec *types.DiagramSpec) *types.DiagramSpec {
	if d == nil || spec == nil || !deckSeriesSlotChartTypes[spec.Type] {
		return spec
	}
	if spec.Style != nil && len(spec.Style.Colors) > 0 {
		return spec
	}
	if _, authored := spec.Data["colors"]; authored {
		return spec
	}
	names := chartSeriesNamesOf(spec.Data["series"])
	if len(names) < 2 || seriesHaveOwnColour(spec.Data["series"]) {
		return spec
	}
	pinned := false
	for _, n := range names {
		if _, ok := d.slot[seriesSlotKey(n)]; ok {
			pinned = true
			break
		}
	}
	if !pinned {
		return spec
	}
	slots := d.slotsFor(names)
	if slots == nil {
		return spec
	}
	cp := *spec
	cp.SeriesSlots = slots
	cp.SeriesSlotCount = d.count
	return &cp
}

// seriesHaveOwnColour reports whether any series of a chart names its own colour.
func seriesHaveOwnColour(raw any) bool {
	var maps []map[string]any
	switch s := raw.(type) {
	case []map[string]any:
		maps = s
	case []any:
		for _, e := range s {
			if m, ok := e.(map[string]any); ok {
				maps = append(maps, m)
			}
		}
	}
	for _, m := range maps {
		if c, ok := m["color"]; ok && c != nil && c != "" {
			return true
		}
	}
	return false
}

// CollectSeriesNames walks a decoded JSON value and appends the series names
// of every object that carries a "series" array of two or more named entries,
// in document order: one name list per chart.
func CollectSeriesNames(v any, into *[][]string) {
	switch t := v.(type) {
	case map[string]any:
		if raw, ok := t["series"]; ok {
			if names := namedSeries(raw); len(names) >= 2 {
				*into = append(*into, names)
			}
		}
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			CollectSeriesNames(t[k], into)
		}
	case []any:
		for _, e := range t {
			CollectSeriesNames(e, into)
		}
	}
}

func namedSeries(raw any) []string {
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	var names []string
	for _, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			return nil
		}
		name, ok := m["name"].(string)
		if !ok || strings.TrimSpace(name) == "" {
			return nil
		}
		names = append(names, name)
	}
	return names
}
