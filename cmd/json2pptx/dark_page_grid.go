package main

import (
	"maps"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// darkPageGrid applies the dark-page colour rules to a slide's own shape grid
// (go-slide-creator-0q0io). A pattern's grid has had them applied at
// expansion; a grid a DeckSpec kind compiles to directly (a big statement, a
// numbered list) never went through a pattern, so text it leaves in the page's
// own ink would vanish on a dark layout. The rules are idempotent and a no-op
// on a light page, which leaves the input untouched. On a dark page the grid's
// colours are rewritten in place (a copy would drop the runtime-only fields a
// grid carries).
func darkPageGrid(input *ShapeGridInput, zone *shapegrid.ContentZone, slideHeight int64, diagCtx *GridDiagramContext) *ShapeGridInput {
	if input == nil || diagCtx == nil || len(diagCtx.ThemeColors) == 0 || !patterns.DarkPageRulesEnabled() {
		return input
	}
	ctx := patterns.ExpandContext{
		Theme:       types.ThemeInfo{Colors: diagCtx.ThemeColors, ColorMap: diagCtx.ColorMap},
		CanvasHex:   zone.CanvasHex,
		CanvasBands: zone.CanvasBands,
		ContentZone: zone,
		SlideHeight: slideHeight,
	}
	if !patterns.DarkCanvasApplies(ctx) {
		return input
	}
	patterns.ApplyCanvasColours(ctx, input)
	return input
}

// darkGroundColorMap is colorMap with the page slot on dk1: a grid over a dark
// gradient under a light colour map draws its tables and diagrams in light ink.
func darkGroundColorMap(colorMap map[string]string) map[string]string {
	out := maps.Clone(colorMap)
	if out == nil {
		out = map[string]string{}
	}
	out["bg1"] = "dk1"
	return out
}
