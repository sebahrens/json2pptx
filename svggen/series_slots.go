package svggen

// A series that recurs across a deck keeps one colour: the generator assigns
// each recurring series name a palette slot for the whole deck and hands every
// chart its series' slots (style.series_slots) and the deck's slot count
// (style.series_slot_count). The chart resolves the palette once at that
// count, so reordering, dropping or adding a series never recolours the others
// (go-slide-creator-th1xq).

// deckSeriesColors returns one palette colour per series from the deck-wide
// slots, or nil when the request carries none or they do not fit the chart.
func deckSeriesColors(style StyleSpec, guide *StyleGuide, seriesCount int) []Color {
	slots := style.SeriesSlots
	if len(slots) == 0 || guide == nil || len(slots) != seriesCount {
		return nil
	}
	count := style.SeriesSlotCount
	for _, s := range slots {
		if s < 0 {
			return nil
		}
		if s+1 > count {
			count = s + 1
		}
	}
	palette := resolveColors(nil, guide, count)
	if len(palette) < count {
		return nil
	}
	out := make([]Color, len(slots))
	for i, s := range slots {
		out[i] = palette[s]
	}
	return out
}
