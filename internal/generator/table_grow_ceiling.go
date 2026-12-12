package generator

import (
	"github.com/sebahrens/json2pptx/internal/types"
)

// TableGrownHeight is the tallest a grid table is drawn: the height the grow
// plan (type steps, then row pitch, capped at tableGrowMaxRowScale) takes when
// its cell has all the room it could want. A caller that sizes a pane for a
// table (a regions or compose stack) gives the table no more than
// TableGrownCellHeight and hands the rest of the stack to the panes beside it
// (go-slide-creator-2kee4). Zero when the table cannot be measured.
func TableGrownHeight(table *types.TableSpec, width int64, typeScale string, bodyPt float64) int64 {
	if table == nil || width <= 0 {
		return 0
	}
	spec := *table
	res, err := GenerateTableXML(&spec, TableRenderConfig{
		Bounds:      types.BoundingBox{Width: width, Height: int64(1) << 36},
		GrowMaxFont: TableGrowCeilingFor(typeScale, bodyPt),
	})
	if err != nil || res == nil {
		return 0
	}
	return res.Height
}

// TableGrownCellHeight is the cell height (EMU) at which a table is drawn at
// its TableGrownHeight: the grow plan fills tableGrowTargetFill of its cell,
// so the cell is that much taller than the table it holds.
func TableGrownCellHeight(grown int64) int64 {
	return int64(float64(grown)/tableGrowTargetFill) + 1
}

// TableMinWidth is the narrowest width (EMU) at which the table's columns each
// hold their longest word at fontSize (hundredths of a point): under it the
// column widths fall back to the global floor and a word is broken across
// lines. Zero when the table has no columns.
func TableMinWidth(table *types.TableSpec, fontSize int) int64 {
	if table == nil || len(table.Headers) == 0 {
		return 0
	}
	lo, hi := int64(0), int64(40)*types.EMUPerInch
	if _, deficit := tableSpecColumnWidths(table, hi, fontSize); deficit {
		return hi
	}
	for hi-lo > types.EMUPerPoint {
		mid := (lo + hi) / 2
		if _, deficit := tableSpecColumnWidths(table, mid, fontSize); deficit {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}
