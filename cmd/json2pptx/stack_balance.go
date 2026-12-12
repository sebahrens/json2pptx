package main

import (
	"math"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A stack whose panes all have a ceiling (a text at its largest type step, a
// table at its largest type and row pitch) can hold less than the area it is
// given. The slack is then spread the way a person lays out a short block:
// the panes keep the size they are drawn at, the gaps between them are even,
// and the same gap is left above the first and below the last, so the block is
// balanced in the content frame instead of hanging from its top with the
// empty band below (go-slide-creator-2kee4). A pane that takes a chart or an
// image has no ceiling: it absorbs the slack and none remains.

const (
	// stackBalanceMinSlackPct is the least slack, as a share of the stack,
	// worth re-spacing the panes for; under it the stack keeps its rows.
	stackBalanceMinSlackPct = 4.0
)

// stackAllTables reports whether every visual row of a stack is a table.
func stackAllTables(grid *jsonschema.ShapeGridInput, visualRows []int) bool {
	if len(visualRows) == 0 {
		return false
	}
	for _, j := range visualRows {
		if regionTableOf(grid.Rows[j].Cells[0]) == nil {
			return false
		}
	}
	return true
}

// stackTableCellPt is the height (design points) a table region holds the
// table at its grown size in: the cell the grow plan draws it at its
// ceiling in, plus the heading row, gaps and inset a nested grid adds.
// Zero when the table cannot be measured.
func stackTableCellPt(grid *jsonschema.ShapeGridInput, cell *jsonschema.GridCellInput, table *jsonschema.TableInput, widthEMU int64, k float64) float64 {
	extra := 0.0
	if cell.Grid != nil {
		extra = regionTableNeedPt(cell, table) - regionTableRowNeedPt*float64(len(table.Rows)+1)
		widthEMU -= 2 * subGridInsetEMU
	}
	grown := generator.TableGrownHeight(table.ToTableSpec(), widthEMU, grid.TypeScale, grid.BodyPt)
	if grown <= 0 {
		return 0
	}
	return float64(generator.TableGrownCellHeight(grown))/types.EMUPerPoint/k + extra
}

// stackTextCeilingPt is the height (design points) a text row holds its text
// in at the largest step the scale lets it grow to (lead, then subhead, up to
// the body ceiling) while the room (pt) pays for it. A statement does not go
// past the lead step: the display step is the title's size.
func stackTextCeilingPt(m regionTextMeasure, fill, ceilingPt, fullPt, room float64) float64 {
	base := m.needPt + regionsStackTextSlackPt
	need := base
	if fill <= 0 {
		return need
	}
	try := func(sizes []float64, maxShare float64) {
		for _, size := range sizes {
			row, grown := shapegrid.GrownTextRowPt(m.text, m.widthEM, size, fill)
			if !grown {
				continue
			}
			if want := row + m.fixedPt + regionsStackTextSlackPt; want <= maxShare*fullPt && want-base <= room {
				need = math.Max(need, want)
				return
			}
		}
	}
	try(regionsStackTextSteps(m, ceilingPt), regionsStackTextMaxShare)
	return need
}

// stackPane is one pane of a stack that has a ceiling: it is drawn no shorter
// than min and no taller than limit. A text pane carries grow, which returns
// its height at the largest type step the room (pt) pays for.
type stackPane struct {
	min, limit float64
	grow       func(room float64) float64
}

// growStackPanes sizes panes that start at their minimum and share room (pt):
// the texts take their larger step first, the other panes then take what is
// left up to their limit.
func growStackPanes(panes []stackPane, room float64) (h []float64, left float64) {
	h = make([]float64, len(panes))
	for i, p := range panes {
		h[i] = p.min
	}
	for i, p := range panes {
		if p.grow != nil && room > 0 {
			before := h[i]
			h[i] = math.Max(p.grow(room), before)
			room -= h[i] - before
		}
	}
	want := 0.0
	for i, p := range panes {
		if p.grow == nil {
			want += math.Max(p.limit-h[i], 0)
		}
	}
	if want > 0 && room > 0 {
		give := math.Min(room, want)
		for i, p := range panes {
			if p.grow == nil {
				h[i] += give * math.Max(p.limit-h[i], 0) / want
			}
		}
		room -= give
	}
	return h, math.Max(room, 0)
}

// layoutStackPanes sizes the panes of a stack fullPt tall whose rows are rowGap
// apart (growStackPanes), and spreads what remains as even gaps with the same
// gap above the first and below the last. gap is that gap (at least rowGap).
// ok is false when the panes do not fit.
func layoutStackPanes(fullPt, rowGap float64, panes []stackPane) (h []float64, gap float64, ok bool) {
	n := len(panes)
	room := fullPt - rowGap*float64(n-1)
	for _, p := range panes {
		room -= p.min
	}
	if room < 0 {
		return nil, 0, false
	}
	h, _ = growStackPanes(panes, room)
	block := 0.0
	for _, v := range h {
		block += v
	}
	gap = math.Max((fullPt-block)/float64(n+1), rowGap)
	if fullPt-block-gap*float64(n-1) < 0 {
		return nil, 0, false
	}
	return h, gap, true
}

// balanceStackSlack lays out a stack of text and table rows that holds less
// than its area: every row takes its ceiling height, the gaps between rows are
// equal, and the block is centred so the gap above and below equals them. It
// changes nothing when a visual row is not a table, when a row cannot be
// measured, or when the stack holds more than its area.
func balanceStackSlack(grid *jsonschema.ShapeGridInput, bounds pptx.RectEmu, k float64, textRows, visualRows []int, texts []regionTextMeasure) {
	n := len(grid.Rows)
	if !stackAllTables(grid, visualRows) || len(textRows)+len(visualRows) != n || n < 2 {
		return
	}
	fullPt := float64(bounds.CY) / types.EMUPerPoint / k
	fill, ceilingPt := shapegrid.TextGrowPolicy(grid.TypeScale, bounds.CX, grid.BodyPt)
	panes := make([]stackPane, n)
	for _, j := range visualRows {
		cell := grid.Rows[j].Cells[0]
		table := regionTableOf(cell)
		panes[j] = stackPane{min: regionTableNeedPt(cell, table), limit: stackTableCellPt(grid, cell, table, bounds.CX, k)}
		if panes[j].limit < panes[j].min {
			return
		}
	}
	for n2, i := range textRows {
		m := texts[n2]
		panes[i] = stackPane{min: m.needPt + regionsStackTextSlackPt, grow: func(room float64) float64 {
			return stackTextCeilingPt(m, fill, ceilingPt, fullPt, room)
		}}
	}
	rowGap := stackRowGap(grid)
	h, gap, ok := layoutStackPanes(fullPt, rowGap, panes)
	if !ok {
		return
	}
	avail := fullPt - gap*float64(n-1)
	grid.RowGap, grid.Gap = gap, 0
	grid.VerticalAlign = "center"
	for i := range grid.Rows {
		grid.Rows[i].Height, grid.Rows[i].Flex = h[i]/avail*100, 0
		grid.Rows[i].MaxHeight = math.Ceil(h[i]) + 1
	}
}
