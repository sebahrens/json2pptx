package patterns

import (
	"math"
	"strconv"
	"strings"
)

// Heatmap value directions: which end of a metric is the problem. The
// strongest tint always marks the worse end, so a reader sees the trouble
// first whichever way the metric points; without a direction the strongest
// tint is the highest value.
const (
	heatmapHigherBetter = "higher_is_better"
	heatmapHigherWorse  = "higher_is_worse"
	heatmapNeutral      = "neutral"

	heatmapScaleGrid   = "grid"
	heatmapScaleColumn = "column"

	// heatmapPaleShare is how far the lightest cell sits from white: the
	// weakest cell is still a tint of the accent, never an empty box.
	heatmapPaleShare = 0.88
	// heatmapInkContrast is the WCAG AA bar a value must clear on its cell.
	heatmapInkContrast = 4.5
)

// heatmapProps is the numeric-heatmap value schema: the labelled grid plus
// the options that say what its shading means.
func heatmapProps() map[string]*Schema {
	dir := EnumSchema(heatmapHigherBetter, heatmapHigherWorse, heatmapNeutral)
	return map[string]*Schema{
		"row_labels":        visualArray(visualString(40), 1, 8),
		"col_labels":        visualArray(visualString(40), 1, 8),
		"values":            visualArray(visualArray(NumberSchema(0, 0), 1, 8), 1, 8),
		"direction":         dir,
		"column_directions": visualArray(EnumSchema(heatmapHigherBetter, heatmapHigherWorse, heatmapNeutral), 1, 8),
		"scale":             EnumSchema(heatmapScaleGrid, heatmapScaleColumn),
		"highlight_rows":    visualArray(IntegerSchema(0, 7), 0, 8),
		"decimals":          IntegerSchema(0, labelMaxDecimals).WithDescription("Decimals in every cell (0.750 keeps three); unset: the fewest that show each value exactly"),
	}
}

// heatmapDirections resolves the direction of each column: column_directions
// wins over the grid-wide direction, and an unset one is neutral.
func heatmapDirections(v map[string]any, cols int) []string {
	grid := visualStr(v, "direction")
	out := make([]string, cols)
	per := visualStrings(v, "column_directions")
	for j := range out {
		out[j] = grid
		if j < len(per) && per[j] != "" {
			out[j] = per[j]
		}
		if out[j] == "" {
			out[j] = heatmapNeutral
		}
	}
	return out
}

// heatmapIntensity maps a value to 0..1, 1 being the strongest tint: the worse
// end of its metric, or the highest value when the metric has no direction.
func heatmapIntensity(n, lo, hi float64, direction string) float64 {
	share := .5
	if hi > lo {
		share = (n - lo) / (hi - lo)
		if math.IsInf(hi-lo, 0) {
			share = (n/2 - lo/2) / (hi/2 - lo/2)
		}
	}
	if direction == heatmapHigherBetter {
		return 1 - share
	}
	return share
}

// heatmapTone is the cell fill at an intensity: a tint of the template's
// first accent, from nearly white to the accent itself, so the ramp follows
// the theme on every template.
func heatmapTone(intensity float64) fillTone {
	light := heatmapPaleShare * (1 - math.Max(0, math.Min(1, intensity)))
	if light < .005 {
		return fillTone{Color: "accent1"}
	}
	return fillTone{Color: "accent1", LumMod: int(math.Round((1 - light) * 100000)), LumOff: int(math.Round(light * 100000))}
}

// Numeric heatmaps keep axis labels as 12pt body copy. Only the numeric cell
// values use the 10pt dense-matrix caption role; all text is measured in full.
func drawConsultingHeatmap(c *consultingCanvas, v map[string]any) error {
	rows, cols := visualStrings(v, "row_labels"), visualStrings(v, "col_labels")
	values := visualItems(v, "values")
	directions := heatmapDirections(v, len(cols))
	directed := visualStr(v, "direction") != "" || len(visualItems(v, "column_directions")) > 0
	scale := visualStr(v, "scale")
	if scale == "" {
		scale = heatmapScaleGrid
		if directed {
			scale = heatmapScaleColumn
		}
	}
	labelW, headerH := 120.0, 54.0
	cellW := (c.w - labelW) / float64(len(cols))
	cellH := (c.h - headerH) / float64(len(rows))
	if cellW <= 0 || cellH <= 0 {
		return c.refuse("heatmap cells have no usable area")
	}
	los, his := heatmapRanges(values, len(cols), scale)
	if directed {
		// The key sits in the corner above the row labels, where no data is.
		if err := c.text(0, 0, labelW, headerH, []textPara{visualP(heatmapLegend(directions), 10, false)}); err != nil {
			return err
		}
	}
	for j, label := range cols {
		if err := c.textTightAligned(labelW+float64(j)*cellW, 0, cellW-1, headerH, "ctr", []textPara{visualP(label, 12, true)}); err != nil {
			return err
		}
	}
	if err := drawHeatmapCells(c, rows, values, directions, los, his, labelW, headerH, cellW, cellH, v); err != nil {
		return err
	}
	return drawHeatmapHighlights(c, v, len(rows), headerH, cellH)
}

// heatmapRanges is each column's value range, or the grid's range in every
// column when the scale is the grid's.
func heatmapRanges(values []any, ncols int, scale string) (los, his []float64) {
	los, his = make([]float64, ncols), make([]float64, ncols)
	for j := range los {
		los[j], his[j] = math.Inf(1), math.Inf(-1)
	}
	gridLo, gridHi := math.Inf(1), math.Inf(-1)
	for _, raw := range values {
		nums, _ := raw.([]any)
		for j, x := range nums {
			n, _ := x.(float64)
			gridLo, gridHi = min(gridLo, n), max(gridHi, n)
			if j < ncols {
				los[j], his[j] = min(los[j], n), max(his[j], n)
			}
		}
	}
	if scale == heatmapScaleGrid {
		for j := range los {
			los[j], his[j] = gridLo, gridHi
		}
	}
	return los, his
}

// drawHeatmapCells draws each row's label and its tinted value cells.
func drawHeatmapCells(c *consultingCanvas, rows []string, values []any, directions []string, los, his []float64, labelW, headerH, cellW, cellH float64, v map[string]any) error {
	var all []float64
	for _, raw := range values {
		nums, _ := raw.([]any)
		for _, x := range nums {
			n, _ := x.(float64)
			all = append(all, n)
		}
	}
	cellDecimals, fixed := exactLabelDecimals(all), false
	if d, ok := v["decimals"].(float64); ok && d >= 0 {
		cellDecimals, fixed = min(int(d), labelMaxDecimals), true
	}
	for i, label := range rows {
		y := headerH + float64(i)*cellH
		if err := c.textTight(0, y, labelW, cellH, []textPara{visualP(label, 12, true)}); err != nil {
			return err
		}
		nums, _ := values[i].([]any)
		for j, raw := range nums {
			n, _ := raw.(float64)
			intensity := heatmapIntensity(n, los[j], his[j], directions[j])
			tone := heatmapTone(intensity)
			x := labelW + float64(j)*cellW
			if err := c.shapeFill(x, y, cellW-1, cellH-1, "rect", tone.fillJSON(), nil); err != nil {
				return err
			}
			text := FormatMagnitudeLabelDecimals(n, "", false, cellDecimals)
			if fixed {
				text = heatmapFixedDecimals(n, cellDecimals)
			}
			value := visualP(text, 10, false)
			value.Color = heatmapInk(c.ctx, tone, intensity)
			if err := c.textTightAligned(x, y, cellW-1, cellH-1, "ctr", []textPara{value}); err != nil {
				return err
			}
		}
	}
	return nil
}

// drawHeatmapHighlights frames the highlighted rows (the sites the title
// names) in dark ink.
func drawHeatmapHighlights(c *consultingCanvas, v map[string]any, nrows int, headerH, cellH float64) error {
	highlighted := map[int]bool{}
	for _, raw := range visualItems(v, "highlight_rows") {
		if n, ok := raw.(float64); ok {
			highlighted[int(n)] = true
		}
	}
	for i := 0; i < nrows; i++ {
		if !highlighted[i] {
			continue
		}
		y := headerH + float64(i)*cellH
		const t = 2.0
		for _, r := range [][4]float64{{0, y, c.w, t}, {0, y + cellH - 1 - t, c.w, t}, {0, y, t, cellH - 1}, {c.w - t, y, t, cellH - 1}} {
			if err := c.rule(r[0], r[1], r[2], r[3], "dk1"); err != nil {
				return err
			}
		}
	}
	return nil
}

// heatmapFixedDecimals prints n with exactly d decimals (trailing zeros kept),
// thousands grouped, for a source that states its figures to a fixed precision.
func heatmapFixedDecimals(n float64, d int) string {
	out := groupThousands(strconv.FormatFloat(math.Abs(n), 'f', d, 64))
	if n < 0 && strings.Trim(out, "0.") != "" {
		return "−" + out
	}
	return out
}

// heatmapLegend names what the strongest tint marks. The strongest tint is
// always the worse end, so for higher_is_better columns the key says the dark
// cells are the low values instead of leaving "worse" unexplained.
func heatmapLegend(directions []string) string {
	var worseHigh, worseLow, higher bool
	for _, d := range directions {
		switch d {
		case heatmapHigherBetter:
			worseLow = true
		case heatmapHigherWorse:
			worseHigh = true
		default:
			higher = true
		}
	}
	switch {
	case worseLow && (worseHigh || higher):
		return "Darker = worse"
	case worseLow:
		return "Darker = lower"
	case worseHigh && higher:
		return "Darker = worse (or higher)"
	case worseHigh:
		return "Darker = worse"
	}
	return "Darker = higher"
}

// heatmapInk is the value ink on a cell: whichever theme ink reads best on the
// tint, written as the theme colour's own hex. The value sits in a text-only
// layer above the cell, and a scheme-named ink there is re-judged against the
// slide background by the contrast pass, which put dark type on the darkest
// cells; an explicit colour stays. Without a theme the ink falls back to white
// or black by tint strength.
func heatmapInk(ctx ExpandContext, tone fillTone, intensity float64) string {
	fallback := "dk1"
	if intensity > .75 {
		fallback = "lt1"
	}
	scheme := readableInkOn(ctx, tone, fallback, heatmapInkContrast)
	if c, ok := resolveThemeColor(ctx, scheme); ok {
		return c.Hex()
	}
	if scheme == "lt1" {
		return "#FFFFFF"
	}
	return "#000000"
}
