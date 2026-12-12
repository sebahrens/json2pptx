package main

import (
	"math"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// composeFiniteShares sizes the panes of a finite stack (composeFiniteStack)
// by what they hold: a text pane takes the height of its largest type step the
// slack pays for, a table pane its row pitch and type up to the grown plan
// (generator.TableGrownHeight). The shares come back as a share of the axis and
// sum to less than 100 when the panes hold less than the area; the merge then
// spreads the rest as even gaps (mergeMeasuredPanes). ok is false when a pane
// cannot be measured or the panes do not fit, and the panes keep the weights.
func composeFiniteShares(c *ComposeInput, ctx patterns.ExpandContext, grids []*jsonschema.ShapeGridInput, bounds []patterns.LayoutBounds, needs []float64, axis float64) ([]float64, bool) {
	if !composeFiniteStack(c) {
		return nil, false
	}
	seams := composeSeams(c, ctx)
	rowGap, full := math.Inf(1), axis
	for _, g := range seams {
		rowGap = math.Min(rowGap, g)
		full += g
	}
	fill, ceilingPt := shapegrid.TextGrowPolicy(c.TypeScale, ctx.LayoutBounds.Width, 0)
	leaves := composeLeafBounds(c, bounds, ctx)
	panes := make([]stackPane, len(grids))
	for i, g := range grids {
		var ok bool
		if panes[i], ok = composeFinitePaneCeiling(c, ctx, i, g, leaves[i], needs[i], full, fill, ceilingPt); !ok {
			return nil, false
		}
	}
	h, _, ok := layoutStackPanes(full, rowGap, panes)
	if !ok {
		return nil, false
	}
	sizes, sum := make([]float64, len(h)), 0.0
	for i := range h {
		sizes[i] = h[i] / axis * 100
		sum += sizes[i]
	}
	if sum > 100 {
		for i := range sizes {
			sizes[i] *= 100 / sum
		}
	}
	return sizes, true
}

// composeFinitePaneCeiling measures one text or table pane of a stack full
// points tall: its least height (the frame round the leaf and any heading and
// caption rows included) and what it grows to. ok is false for any other pane
// or when it cannot be measured.
func composeFinitePaneCeiling(c *ComposeInput, ctx patterns.ExpandContext, i int, g *jsonschema.ShapeGridInput, leaf patterns.LayoutBounds, need, full, fill, ceilingPt float64) (stackPane, bool) {
	if g == nil || len(g.Rows) != 1 || len(g.Rows[0].Cells) != 1 || g.Rows[0].Cells[0] == nil || !composeFinitePane(c.Segments[i]) {
		return stackPane{}, false
	}
	cell := g.Rows[0].Cells[0]
	widthPt := float64(leaf.Width) / types.EMUPerPoint
	natural, err := composeNaturalHeight(g, widthPt, ctx)
	if err != nil {
		return stackPane{}, false
	}
	// Heading and caption rows, when the pane has them, are inside need.
	extra := 2 * float64(subGridInsetEMU) / types.EMUPerPoint
	if c.Segments[i].Heading != "" || c.Segments[i].Caption != "" {
		extra = need - natural
	}
	pane := stackPane{min: natural + extra}
	switch {
	case cell.Table != nil:
		grown := generator.TableGrownHeight(cell.Table.ToTableSpec(), leaf.Width, c.TypeScale, 0)
		if grown <= 0 {
			return stackPane{}, false
		}
		pane.limit = math.Max(float64(generator.TableGrownCellHeight(grown))/types.EMUPerPoint+extra, pane.min)
	case cell.Shape != nil:
		m, ok := measureRegionText(cell, widthPt)
		if !ok {
			return stackPane{}, false
		}
		pane.grow = func(room float64) float64 {
			return stackTextCeilingPt(m, fill, ceilingPt, full, room) + extra
		}
	default:
		return stackPane{}, false
	}
	return pane, true
}
