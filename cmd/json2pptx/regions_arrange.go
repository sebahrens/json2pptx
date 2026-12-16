package main

import (
	"encoding/json"
	"math"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A rows slide stacks its regions in the height the routed layout leaves under
// its title and chrome. The compiler cannot know that height, so a chart over a
// text on a layout whose body is shallow (a tall title band, a logo or a
// footer rule eating the frame) was given a share its plot cannot live in: the
// plot collapsed to a line and generation refused the slide
// (go-slide-creator-wod11, vbs4p). Only this expansion step sees the frame, so
// it searches the arrangements that hold the same regions: when the stack
// cannot give a chart its plot height and still keep its texts readable, the
// same regions stand side by side, where each keeps the whole body height.

const (
	// regionsFlipMinColumnPt is the narrowest column the flip is willing to
	// make, in design points: below it a text wraps to a column of words.
	regionsFlipMinColumnPt = 200.0
	// regionsFlipMaxRegions is the most regions a flipped slide holds.
	regionsFlipMaxRegions = 3
	// regionsFlipChartMargin is the headroom a stacked chart must have over
	// its measured floor before the stack is kept: the floors are measured on
	// one reference frame in one font, and a template with larger chart type
	// or a taller heading collapses a plot that only just reads there.
	regionsFlipChartMargin = 1.3
)

// flipShallowRowsToColumns turns the unauthored rows stack of a slide's own
// block into columns when the frame is too shallow for the stack and deep
// enough for columns. It reports whether it changed the grid. The regions and
// their cells are untouched; only their arrangement moves, and the columns
// are then measured like any columns slide.
func flipShallowRowsToColumns(grid *jsonschema.ShapeGridInput, ctx patterns.ExpandContext, bounds pptx.RectEmu) bool {
	if !isRegionsStack(grid, bounds) || len(grid.Rows) > regionsFlipMaxRegions {
		return false
	}
	textRows, visualRows, pctBase, total, ok := classifyStackRows(grid)
	if !ok || len(textRows)+len(visualRows) != len(grid.Rows) || len(visualRows) == 0 {
		return false
	}
	for _, j := range visualRows {
		if c := grid.Rows[j].Cells[0]; !regionCellIsChart(c) && !regionCellIsImage(c) {
			return false
		}
	}
	k := gridCanvasScale(grid, ctx.SlideWidth, ctx.SlideHeight)
	if k <= 0 {
		k = 1
	}
	widthPt := float64(bounds.CX) / types.EMUPerPoint / k
	heightPt := float64(bounds.CY) / types.EMUPerPoint / k
	availPt := heightPt - stackRowGap(grid)*float64(len(grid.Rows)-1)
	if availPt <= 0 || pctBase <= 0 || widthPt/float64(len(grid.Rows)) < regionsFlipMinColumnPt {
		return false
	}
	if stackHoldsRegions(grid, textRows, visualRows, widthPt, availPt, pctBase, total) {
		return false
	}
	if !columnsHoldRegions(grid, textRows, visualRows, widthPt, heightPt) {
		return false
	}
	flipRowsToColumns(grid)
	return true
}

// stackHoldsRegions reports whether the stack gives each chart or image the
// height its plot needs and still leaves each text a readable share.
func stackHoldsRegions(grid *jsonschema.ShapeGridInput, textRows, visualRows []int, widthPt, availPt, pctBase, total float64) bool {
	visualNeed := 0.0
	for _, j := range visualRows {
		visualNeed += regionsFlipChartMargin * stackVisualNeedPct(grid.Rows[j].Cells[0], availPt) * pctBase / 100
	}
	room := total - visualNeed
	if room <= 0 {
		return false
	}
	texts := make([]regionTextMeasure, len(textRows))
	sum := 0.0
	for n, i := range textRows {
		m, ok := measureRegionText(grid.Rows[i].Cells[0], widthPt)
		if !ok {
			return true // unmeasurable: keep the stack the author wrote
		}
		texts[n] = m
		sum += m.needPt
	}
	for _, m := range texts {
		share := room * m.needPt / sum
		if !m.readableIn(share / pctBase * availPt) {
			return false
		}
	}
	return true
}

// stackVisualNeedPct is the share of a stack of availPt a chart or image
// region needs to be drawn: a chart's plot height measured on the reference
// frame and scaled to this one (uncapped, unlike chartFrameMinPct), an image's
// design floor.
func stackVisualNeedPct(cell *jsonschema.GridCellInput, availPt float64) float64 {
	if regionCellIsChart(cell) {
		if chart := regionChartSpecOf(cell); chart != nil && availPt > 0 {
			headed := cell.Diagram == nil
			need := slides.RegionChartSpecMinPct(chart, headed)
			if headed {
				need += regionsStackHeadingPct
			}
			return need * slides.RegionReferenceFramePt / availPt
		}
		return regionsStackOtherMinPct
	}
	pct, err := regionVisualMinPct(cell)
	if err != nil {
		return regionsStackOtherMinPct
	}
	return pct
}

// columnsHoldRegions reports whether the same regions side by side each fit
// the whole body height: a chart its plot, a text readable in its column.
func columnsHoldRegions(grid *jsonschema.ShapeGridInput, textRows, visualRows []int, widthPt, heightPt float64) bool {
	n := float64(len(grid.Rows))
	colPt := widthPt / n
	for _, j := range visualRows {
		if stackVisualNeedPct(grid.Rows[j].Cells[0], heightPt) > 100 {
			return false
		}
	}
	for _, i := range textRows {
		m, ok := measureRegionText(grid.Rows[i].Cells[0], colPt)
		if !ok || !m.readableIn(heightPt) {
			return false
		}
	}
	return true
}

// flipRowsToColumns re-lays a rows stack as one row of equal columns, stamped
// so the columns are measured by rebalanceRegionsColumns like a columns slide.
func flipRowsToColumns(grid *jsonschema.ShapeGridInput) {
	cells := make([]*jsonschema.GridCellInput, len(grid.Rows))
	shares := make([]float64, len(grid.Rows))
	for i, row := range grid.Rows {
		cells[i] = row.Cells[0]
		shares[i] = math.Round(10000/float64(len(grid.Rows))) / 100
	}
	grid.Columns, _ = json.Marshal(shares)
	grid.Rows = []jsonschema.GridRowInput{{Cells: cells}}
	grid.Source = jsonschema.CompilerRegionsColumnsSource
}
