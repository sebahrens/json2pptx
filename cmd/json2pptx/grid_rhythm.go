package main

import (
	"math"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
)

// gridViolationThresholdEMU is the minimum deviation (in EMU) between a
// layout's natural position and the grid position before a violation is emitted.
// ~0.05 inch = 45720 EMU. Small rounding differences are ignored.
const gridViolationThresholdEMU int64 = 45720

// detectGridViolations checks the rendered content of a deck against its
// configured grid: the title, body placeholders and takeaway bands the slides
// actually fill (go-slide-creator-5ms8c). Unfilled template placeholders are
// no longer measured. Shape grids and patterns are snapped to the deck grid at
// generation (the grid snap), so their blocks are not re-checked here.
func detectGridViolations(rg *resolvedGrid, layouts []types.LayoutMetadata, slides []SlideInput) []patterns.FitFinding {
	return detectContentFrameViolations(deckGridFrame(rg), layouts, slides)
}

// gridPlaceholderAuthoredPath targets the matching authored item when one
// exists. Grid violations can also concern an unpopulated template placeholder;
// in that case the slide is the nearest addressable part of the authored deck.
func gridPlaceholderAuthoredPath(slideIdx int, slide *SlideInput, placeholderID string) string {
	for contentIdx := range slide.Content {
		if slide.Content[contentIdx].PlaceholderID == placeholderID {
			return slidepath.ContentIndex(slideIdx, contentIdx)
		}
	}
	return slidepath.Slide(slideIdx)
}

// emuToPct converts an EMU value to a percentage of a reference dimension.
func emuToPct(emu, ref int64) float64 {
	if ref <= 0 {
		return 0
	}
	return math.Round(float64(emu)/float64(ref)*10000) / 100
}

// abs returns the absolute value of v.
func abs[T ~int | ~int64](v T) T {
	if v < 0 {
		return -v
	}
	return v
}
