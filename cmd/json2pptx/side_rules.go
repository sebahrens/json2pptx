package main

import (
	"encoding/json"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// sideRuleFill is the fill of input's side rules (patterns.SideRuleInk),
// measured against the page under the grid and the panels of its ruled rows.
// nil when no row asks for side rules.
func sideRuleFill(input *ShapeGridInput, zone *shapegrid.ContentZone, diagCtx *GridDiagramContext) json.RawMessage {
	if diagCtx == nil || len(diagCtx.ThemeColors) == 0 {
		return nil
	}
	var panels []json.RawMessage
	var collect func(cells []*GridCellInput)
	collect = func(cells []*GridCellInput) {
		for _, c := range cells {
			switch {
			case c == nil:
			case c.Shape != nil:
				panels = append(panels, c.Shape.Fill)
			case c.Grid != nil:
				for _, row := range c.Grid.Rows {
					collect(row.Cells)
				}
			}
		}
	}
	ruled := false
	for _, row := range input.Rows {
		if row.Rule == shapegrid.RowRuleSides {
			ruled = true
			collect(row.Cells)
		}
	}
	if !ruled {
		return nil
	}
	var pages []string
	if zone != nil {
		for _, band := range zone.CanvasBands {
			pages = append(pages, band.Light, band.Dark)
		}
		if len(pages) == 0 && zone.CanvasHex != "" {
			pages = []string{zone.CanvasHex}
		}
	}
	theme := types.ThemeInfo{Colors: diagCtx.ThemeColors, ColorMap: diagCtx.ColorMap}
	ink, err := json.Marshal(patterns.SideRuleInk(theme, pages, panels))
	if err != nil {
		return nil
	}
	return ink
}
