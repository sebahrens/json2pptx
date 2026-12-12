package main

import (
	"encoding/json"
	"math"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Side by side, a regions slide's columns were split by an estimate from
// character counts (internal/semantic has no font metrics): a text the width
// of its longest line at an assumed glyph width, a table at an average glyph.
// When the grid is expanded the text and table columns are measured instead,
// the way rebalanceRegionsStack measures rows: a text takes the narrowest
// width at which it wraps no line it did not wrap at the full width (at the
// type step it grows to), a table the narrowest width at which no cell wraps
// at its grown size. A chart or an image takes what the others leave. Columns
// with a pattern (a KPI row, a stat) keep the share the compiler gave them:
// a pattern's width has no measurement short of expanding it, so those stay on
// the compiler's estimate (slides.regionKPITilePt, regionStatPt)
// (go-slide-creator-2kee4).
const (
	// regionsColumnReflow is the height a column may grow, over its height
	// at the full width, before it counts as wrapped.
	regionsColumnReflow = 1.1
	// regionsColumnMinPt is the narrowest a text column is measured down to.
	regionsColumnMinPt = 64.0
	// regionsColumnMinShare is the least share of the width a measured
	// column takes; regionsColumnElasticMin the least the chart / image
	// columns keep between them.
	regionsColumnMinShare   = 18.0
	regionsColumnElasticMin = 35.0
)

// regionsColumnsBoundsHook, when set by a test, receives the parent bounds each
// column rebalance runs in.
var regionsColumnsBoundsHook func(bounds pptx.RectEmu)

// rebalanceRegionsColumns re-splits the columns of a regions slide whose
// shares were not authored by what its text and table regions measure. It
// changes nothing for any other grid, when no column can be measured, or when
// a column cannot be classified.
func rebalanceRegionsColumns(grid *jsonschema.ShapeGridInput, ctx patterns.ExpandContext, bounds pptx.RectEmu) {
	if grid == nil || grid.Source != jsonschema.CompilerRegionsColumnsSource || len(grid.Rows) != 1 || len(grid.Rows[0].Cells) < 2 || bounds.CX <= 0 {
		return
	}
	if regionsColumnsBoundsHook != nil {
		regionsColumnsBoundsHook(bounds)
	}
	cells := grid.Rows[0].Cells
	var shares []float64
	if json.Unmarshal(grid.Columns, &shares) != nil || len(shares) != len(cells) {
		return
	}
	k := gridCanvasScale(grid, ctx.SlideWidth, ctx.SlideHeight)
	if k <= 0 {
		k = 1
	}
	gap := grid.ColGap
	if gap == 0 {
		gap = grid.Gap
	}
	if gap == 0 {
		gap = ctx.GutterPt()
	}
	widthPt := float64(bounds.CX)/types.EMUPerPoint/k - gap*float64(len(cells)-1)
	if widthPt <= 0 {
		return
	}
	kinds, need := make([]columnKind, len(cells)), make([]float64, len(cells))
	measured := 0
	for i, cell := range cells {
		if cell == nil {
			return
		}
		switch {
		case regionCellIsChart(cell), regionCellIsImage(cell):
			kinds[i] = columnElastic
		case regionTextCell(cell) != nil:
			w, ok := regionsTextWidthPt(grid, cell, widthPt, bounds)
			if !ok {
				return
			}
			kinds[i], need[i], measured = columnMeasured, w, measured+1
		case regionTableOf(cell) != nil:
			w, ok := regionsTableWidthPt(grid, cell, widthPt)
			if !ok {
				return
			}
			kinds[i], need[i], measured = columnMeasured, w, measured+1
		}
	}
	if measured == 0 {
		return
	}
	if out := regionsColumnShares(shares, kinds, need, widthPt); out != nil {
		grid.Columns, _ = json.Marshal(out)
	}
}

// columnKind says how a regions column takes its width.
type columnKind int

const (
	// columnFixed is a column the compiler's share stays on (a pattern).
	columnFixed columnKind = iota
	// columnMeasured is a text or table column that takes the width it needs.
	columnMeasured
	// columnElastic is a chart or image column: it takes what is left.
	columnElastic
)

// regionsColumnShares splits what the fixed columns leave: measured columns
// take their need in points (a squeeze scales them together), the elastic
// columns share the rest equally, and without an elastic column the measured
// ones share it in proportion to their need. It returns nil when nothing is
// left for them.
func regionsColumnShares(shares []float64, kinds []columnKind, needPt []float64, widthPt float64) []float64 {
	rest := 100.0
	for i, kind := range kinds {
		if kind == columnFixed {
			rest -= shares[i]
		}
	}
	if rest <= 0 {
		return nil
	}
	out := append([]float64(nil), shares...)
	need, sum, elastic := make([]float64, len(shares)), 0.0, 0
	for i, kind := range kinds {
		switch kind {
		case columnMeasured:
			need[i] = math.Max(needPt[i]/widthPt*100, regionsColumnMinShare*rest/100)
			sum += need[i]
		case columnElastic:
			elastic++
		}
	}
	if elastic == 0 {
		for i, kind := range kinds {
			if kind == columnMeasured {
				out[i] = math.Round(rest*need[i]/sum*100) / 100
			}
		}
		return out
	}
	if room := rest * (1 - regionsColumnElasticMin/100); sum > room {
		for i := range need {
			need[i] *= room / sum
		}
		sum = room
	}
	for i, kind := range kinds {
		switch kind {
		case columnMeasured:
			out[i] = math.Round(need[i]*100) / 100
		case columnElastic:
			out[i] = math.Round((rest-sum)/float64(elastic)*100) / 100
		}
	}
	return out
}

// regionsTextWidthPt is the width a text region holds its lines in: the
// narrowest width at which it is no taller than regionsColumnReflow times its
// height at the full width, measured at the type step the text grows to.
func regionsTextWidthPt(grid *jsonschema.ShapeGridInput, cell *jsonschema.GridCellInput, fullPt float64, bounds pptx.RectEmu) (float64, bool) {
	grow := regionsColumnGrow(grid, bounds)
	ref, ok := measureRegionText(cell, fullPt/grow)
	if !ok {
		return 0, false
	}
	limit := ref.needPt*regionsColumnReflow + 2
	fits := func(w float64) bool {
		m, ok := measureRegionText(cell, w/grow)
		return ok && m.needPt <= limit
	}
	lo, hi := regionsColumnMinPt, fullPt
	if lo >= hi {
		return hi, true
	}
	if fits(lo) {
		return lo, true
	}
	for hi-lo > 4 {
		mid := math.Floor((lo + hi) / 2)
		if fits(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi, true
}

// regionsColumnGrow is the ratio of the body size a text grows to over the
// 12pt it is written at (1 without a type scale), capped at 1.6.
func regionsColumnGrow(grid *jsonschema.ShapeGridInput, bounds pptx.RectEmu) float64 {
	_, ceiling := shapegrid.TextGrowPolicy(grid.TypeScale, bounds.CX, grid.BodyPt)
	return math.Min(math.Max(ceiling/12, 1), 1.6)
}

// regionsTableWidthPt is the narrowest width at which a table region breaks no
// word across lines at the size it grows to (generator.TableMinWidth), floored
// at the width its cells hold on one line at an average glyph, the way a table
// of short cells is read.
func regionsTableWidthPt(grid *jsonschema.ShapeGridInput, cell *jsonschema.GridCellInput, fullPt float64) (float64, bool) {
	table := regionTableOf(cell)
	if table == nil {
		return 0, false
	}
	size := generator.TableGrowCeilingFor(grid.TypeScale, grid.BodyPt)
	if size <= 0 {
		size = 1200
	}
	w := float64(generator.TableMinWidth(table.ToTableSpec(), size)) / types.EMUPerPoint
	if w <= 0 {
		return 0, false
	}
	if cell.Grid != nil {
		w += 2 * float64(subGridInsetEMU) / types.EMUPerPoint
	}
	return math.Min(w, fullPt), true
}
