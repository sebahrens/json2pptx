package main

import (
	"github.com/sebahrens/json2pptx/internal/fitfindings"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The fit-finding collectors live in internal/fitfindings; the services below
// share code with the renderer and the authoring-diagnostics layer, so they
// stay in this package and are handed to the collectors once at start-up.
func init() {
	fitfindings.SetHooks(fitfindings.Hooks{
		ExpandSlidePatternGrid:                     expandSlidePatternGrid,
		ExpandSlidePatternGridDefault:              expandSlidePatternGridDefault,
		ExpandSlidePatternGridWithWarningsAtBounds: expandSlidePatternGridWithWarningsAtBounds,
		ExpandSlidePatternGridWithWarningsForDeck:  expandSlidePatternGridWithWarningsForDeck,
		ExpandCompose:                              expandCompose,
		ExpandNestedCellPatternsInBounds:           expandNestedCellPatternsInBounds,
		ConvertPresentationContent:                 convertPresentationContent,
		PredictGridShapes:                          predictGridShapesForFit,
		PatternAreaRefusals:                        patternAreaRefusals,
		PatternWarningFinding:                      patternWarningFinding,
		ComposeWarningAsFinding:                    composeWarningAsFinding,
		SpecPointer:                                specPointer,
		RetargetUnadvertisedSuggestions:            retargetUnadvertisedSuggestions,
		CollectStencilFindings:                     collectStencilFindings,
		ContentFrameFindings:                       contentFrameFindings,
	})
}

// predictedGridShapes is the shape list generation writes for a slide's grid.
// It is not a second implementation: it calls resolveShapeGrid, the function
// generation calls, in the geometry the slide renders in (overrideBounds /
// zone). Only the media is left out (ShapesOnly): a diagram cell is not
// rendered to an image and icons are not resolved, neither of which is a shape.
// nil means generation refuses the grid; there is no repair to predict.
func predictedGridShapes(grid *ShapeGridInput, slideIdx int, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64, themeColors []types.ThemeColor, bodyFont string) *ShapeGridResult {
	if grid == nil || len(grid.Rows) == 0 {
		return nil
	}
	if slideWidth <= 0 {
		slideWidth = shapegrid.DefaultSlideWidthEMU
	}
	if slideHeight <= 0 {
		slideHeight = shapegrid.DefaultSlideHeightEMU
	}
	// The allocator generation uses, so the shapes are the same bytes.
	alloc := &pptx.ShapeIDAllocator{}
	alloc.SetMinID(200)
	result, err := resolveShapeGrid(grid, alloc, overrideBounds, zone, slideWidth, slideHeight, &GridDiagramContext{
		ThemeColors: themeColors,
		FontFamily:  bodyFont,
		SlideNum:    slideIdx + 1,
		ShapesOnly:  true,
	})
	if err != nil {
		return nil
	}
	return result
}

// predictGridShapesForFit adapts predictedGridShapes to the collectors' view
// of a resolved grid: the shapes and the authored element behind each.
func predictGridShapesForFit(grid *ShapeGridInput, slideIdx int, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64, themeColors []types.ThemeColor, bodyFont string) *fitfindings.ShapeGridResult {
	result := predictedGridShapes(grid, slideIdx, overrideBounds, zone, slideWidth, slideHeight, themeColors, bodyFont)
	if result == nil {
		return nil
	}
	return &fitfindings.ShapeGridResult{Shapes: result.Shapes, ShapeSources: result.ShapeSources, Cells: result.Cells}
}
