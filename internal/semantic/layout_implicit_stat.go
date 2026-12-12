package semantic

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Multi-body stat layouts (go-slide-creator-fdjlj).
//
// A designer's stat layout holds several text placeholders per figure: purdue's
// "BodySlide-3Column-Stat" has a heading, a 60pt value, a 16pt label and a 14pt
// description in each of three columns, plus one wide strip under the title. The
// placeholders' order in the file says little (the strip sits first, the
// description second), so the figures are read from geometry: the bodies that
// share a column are one figure, and in it the value is the one set clearly
// larger than the rest, its label the body directly under it, and the next body
// under that the figure's change line.

// minValueRatio is how much larger the value's type must be than any other body
// in its column for the layout to be read as a stat column.
const minValueRatio = 1.4

// statColumn is one figure of a stat layout: its value body, the body under it
// (the label) and, when the column has one more, the body under that (a change
// line or description).
type statColumn struct {
	value, label types.PlaceholderInfo
	extra        *types.PlaceholderInfo
}

// statColumns reads a layout's bodies as figures: n >= 2 columns of the same
// shape. A body spanning the layout (a strip under the title) is left out. It
// returns nil when the bodies are not that regular, and the caller then keeps
// the index-order reading.
func statColumns(bodies []types.PlaceholderInfo) []statColumn {
	if len(bodies) < 6 {
		return nil
	}
	for _, b := range bodies {
		if b.Bounds.Width <= 0 || b.Bounds.Height <= 0 || b.FontSize <= 0 {
			return nil
		}
	}
	sorted := slices.Clone(bodies)
	slices.SortStableFunc(sorted, func(a, b types.PlaceholderInfo) int { return int(a.Bounds.Width - b.Bounds.Width) })
	median := sorted[len(sorted)/2].Bounds.Width
	var cells []types.PlaceholderInfo
	for _, b := range bodies {
		if float64(b.Bounds.Width) <= 1.6*float64(median) {
			cells = append(cells, b)
		}
	}
	// Cluster by left edge.
	sort.SliceStable(cells, func(a, b int) bool { return cells[a].Bounds.X < cells[b].Bounds.X })
	var cols [][]types.PlaceholderInfo
	for _, c := range cells {
		if n := len(cols); n > 0 && absEMU(c.Bounds.X-cols[n-1][0].Bounds.X) <= 2*titleBoxToleranceEMU {
			cols[n-1] = append(cols[n-1], c)
			continue
		}
		cols = append(cols, []types.PlaceholderInfo{c})
	}
	if len(cols) < 2 || len(cols) > 6 {
		return nil
	}
	var out []statColumn
	valueAt := -1
	for _, col := range cols {
		if len(col) != len(cols[0]) || len(col) < 2 {
			return nil
		}
		sort.SliceStable(col, func(a, b int) bool { return col[a].Bounds.Y < col[b].Bounds.Y })
		v := valueIndex(col)
		if v < 0 || v+1 >= len(col) || (valueAt >= 0 && v != valueAt) {
			return nil
		}
		valueAt = v
		sc := statColumn{value: col[v], label: col[v+1]}
		if v+2 < len(col) {
			sc.extra = &col[v+2]
		}
		out = append(out, sc)
	}
	return out
}

// valueIndex is the index of the body set at least minValueRatio larger than
// every other in the column, or -1.
func valueIndex(col []types.PlaceholderInfo) int {
	big := 0
	for i := range col {
		if col[i].FontSize > col[big].FontSize {
			big = i
		}
	}
	for i := range col {
		if i != big && float64(col[big].FontSize) < minValueRatio*float64(col[i].FontSize) {
			return -1
		}
	}
	return big
}

// geometricKPIPairs maps the figures of a multi-body stat layout onto a value,
// label and change line per KPI; nil when the layout is not read that way.
func geometricKPIPairs(bodies []types.PlaceholderInfo) [][2]any {
	cols := statColumns(bodies)
	var pairs [][2]any
	for i, c := range cols {
		n := strconv.Itoa(i + 1)
		pairs = append(pairs, [2]any{"kpi_" + n + ".value", c.value}, [2]any{"kpi_" + n + ".label", c.label})
		if c.extra != nil {
			pairs = append(pairs, [2]any{"kpi_" + n + ".delta", *c.extra})
		}
	}
	return pairs
}

// slotsWithSuffix names the slots of the pairs that end in suffix.
func slotsWithSuffix(pairs [][2]any, suffix string) []string {
	var out []string
	for _, p := range pairs {
		if slot, _ := p[0].(string); strings.HasSuffix(slot, suffix) {
			out = append(out, slot)
		}
	}
	return out
}
