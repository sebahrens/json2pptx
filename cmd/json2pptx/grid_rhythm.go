package main

import (
	"fmt"
	"math"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// resolvedGrid holds the computed absolute EMU values derived from a GridConfig
// and slide dimensions. It is the internal representation used to snap bounds.
type resolvedGrid struct {
	TitleBaselineY int64 // Y where title bottom should align
	ContentTopY    int64 // Y where content starts
	ContentBottomY int64 // Y where content ends
	LeftMarginX    int64 // X left content edge
	RightEdgeX     int64 // X right content edge
	SlideWidth     int64
	SlideHeight    int64
}

// resolvedValidRhythmGrid returns the deck's configured grid for preview and
// preflight measurements. Invalid grid settings are reported by validation;
// geometry checks keep using template bounds until those errors are fixed.
func resolvedValidRhythmGrid(input *PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) *resolvedGrid {
	if input == nil || input.Grid == nil || validateGridConfig(input.Grid) != nil {
		return nil
	}
	return resolveGrid(input.Grid, layouts, slideWidth, slideHeight)
}

// defaultContentBottomPct is the default content bottom as a percentage of slide height.
const defaultContentBottomPct = 92.0

// resolveGrid computes absolute EMU positions from a GridConfig, filling in
// defaults from template layout metadata when fields are omitted.
func resolveGrid(cfg *GridConfig, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) *resolvedGrid {
	if slideWidth <= 0 {
		slideWidth = shapegrid.DefaultSlideWidthEMU
	}
	if slideHeight <= 0 {
		slideHeight = shapegrid.DefaultSlideHeightEMU
	}

	rg := &resolvedGrid{
		SlideWidth:  slideWidth,
		SlideHeight: slideHeight,
	}

	// Derive defaults from template layouts if possible.
	var tmplTitleBottom, tmplContentTop, tmplLeftMargin, tmplRightEdge int64
	if len(layouts) > 0 {
		tmplTitleBottom, tmplContentTop, tmplLeftMargin, tmplRightEdge = extractLayoutDefaults(layouts, slideWidth, slideHeight)
	}

	// Title baseline.
	if cfg.TitleBaselinePct > 0 {
		rg.TitleBaselineY = shapegrid.PctToEMU(cfg.TitleBaselinePct, slideHeight)
	} else if tmplTitleBottom > 0 {
		rg.TitleBaselineY = tmplTitleBottom
	} else {
		// Fallback: 8% of slide height (sensible default for 16:9).
		rg.TitleBaselineY = shapegrid.PctToEMU(8, slideHeight)
	}

	// Content top.
	if cfg.ContentTopPct > 0 {
		rg.ContentTopY = shapegrid.PctToEMU(cfg.ContentTopPct, slideHeight)
	} else if tmplContentTop > 0 {
		rg.ContentTopY = tmplContentTop
	} else {
		// Fallback: title baseline + 2% gap.
		rg.ContentTopY = rg.TitleBaselineY + shapegrid.PctToEMU(2, slideHeight)
	}

	// Content bottom.
	if cfg.ContentBottomPct > 0 {
		rg.ContentBottomY = shapegrid.PctToEMU(cfg.ContentBottomPct, slideHeight)
	} else {
		rg.ContentBottomY = shapegrid.PctToEMU(defaultContentBottomPct, slideHeight)
	}

	// Left margin.
	if cfg.LeftMarginPct > 0 {
		rg.LeftMarginX = shapegrid.PctToEMU(cfg.LeftMarginPct, slideWidth)
	} else if tmplLeftMargin > 0 {
		rg.LeftMarginX = tmplLeftMargin
	} else {
		rg.LeftMarginX = shapegrid.PctToEMU(5, slideWidth)
	}

	// Right edge.
	if cfg.RightMarginPct > 0 {
		rg.RightEdgeX = slideWidth - shapegrid.PctToEMU(cfg.RightMarginPct, slideWidth)
	} else if tmplRightEdge > 0 {
		rg.RightEdgeX = tmplRightEdge
	} else {
		// Mirror left margin.
		rg.RightEdgeX = slideWidth - rg.LeftMarginX
	}

	return rg
}

// isGridExcludedLayout returns true for layouts that should be excluded from
// grid baseline computation (title slides, section headers) because they
// intentionally use different positioning than content layouts.
func isGridExcludedLayout(layout types.LayoutMetadata) bool {
	for _, tag := range layout.Tags {
		switch tag {
		case "title-slide", "section-header", "closing":
			return true
		}
	}
	return false
}

// extractLayoutDefaults derives the template's title bottom, content top and
// margins as medians over its content layouts — One Content and Two Content
// (auto-selectable ones; a photo or bio variant places its text elsewhere).
// Each layout contributes ONE sample per measure, so a six-column layout does
// not outvote the plain ones and a catalog dominated by photo, statement and
// closing variants does not move the defaults (go-slide-creator-wuqen). A
// template with no such layout falls back to every non-title/section/closing
// layout, one sample per placeholder.
func extractLayoutDefaults(layouts []types.LayoutMetadata, slideWidth, slideHeight int64) (titleBottom, contentTop, leftMargin, rightEdge int64) {
	var titleBottoms, contentTops, leftMargins, rightEdges []int64

	contentRole := func(l *types.LayoutMetadata) bool {
		switch template.EffectiveCanonicalType(l) {
		case types.CanonicalLayoutOneContent, types.CanonicalLayoutTwoContent:
			return l.AutoSelectable()
		}
		return false
	}
	hasRole := false
	for i := range layouts {
		if !isGridExcludedLayout(layouts[i]) && contentRole(&layouts[i]) {
			hasRole = true
			break
		}
	}

	for i := range layouts {
		layout := &layouts[i]
		if isGridExcludedLayout(*layout) || (hasRole && !contentRole(layout)) {
			continue
		}
		var bodyTop, bodyLeft, bodyRight int64
		haveBody := false
		for _, ph := range layout.Placeholders {
			switch ph.Type {
			case types.PlaceholderTitle:
				tb := ph.Bounds.Y + ph.Bounds.Height
				if tb > 0 {
					titleBottoms = append(titleBottoms, tb)
				}
			case types.PlaceholderBody, types.PlaceholderContent:
				re := ph.Bounds.X + ph.Bounds.Width
				if !hasRole {
					// Fallback: one sample per placeholder.
					if ph.Bounds.Y > 0 {
						contentTops = append(contentTops, ph.Bounds.Y)
					}
					if ph.Bounds.X > 0 {
						leftMargins = append(leftMargins, ph.Bounds.X)
					}
					if re > 0 {
						rightEdges = append(rightEdges, re)
					}
					continue
				}
				if !haveBody || (ph.Bounds.Y > 0 && ph.Bounds.Y < bodyTop) {
					bodyTop = ph.Bounds.Y
				}
				if !haveBody || ph.Bounds.X < bodyLeft {
					bodyLeft = ph.Bounds.X
				}
				if !haveBody || re > bodyRight {
					bodyRight = re
				}
				haveBody = true
			}
		}
		if haveBody {
			if bodyTop > 0 {
				contentTops = append(contentTops, bodyTop)
			}
			if bodyLeft > 0 {
				leftMargins = append(leftMargins, bodyLeft)
			}
			if bodyRight > 0 {
				rightEdges = append(rightEdges, bodyRight)
			}
		}
	}

	titleBottom = medianInt64(titleBottoms)
	contentTop = medianInt64(contentTops)
	leftMargin = medianInt64(leftMargins)
	rightEdge = medianInt64(rightEdges)
	return
}

// medianInt64 returns the median of an int64 slice, or 0 if empty.
// For even-length slices, it returns the average of the two middle values.
func medianInt64(vals []int64) int64 {
	if len(vals) == 0 {
		return 0
	}
	// Simple insertion sort for small slices.
	sorted := make([]int64, len(vals))
	copy(sorted, vals)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j] < sorted[j-1]; j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	mid := len(sorted) / 2
	if len(sorted)%2 == 0 {
		return (sorted[mid-1] + sorted[mid]) / 2
	}
	return sorted[mid]
}

// snapBoundsToGrid adjusts shape grid bounds to align with the resolved grid.
// It returns the snapped bounds and a list of adjustments made.
func snapBoundsToGrid(bounds pptx.RectEmu, rg *resolvedGrid) (pptx.RectEmu, []gridAdjustment) {
	var adjustments []gridAdjustment
	snapped := bounds

	// Snap top edge to content top.
	if snapped.Y != rg.ContentTopY {
		adj := gridAdjustment{
			Field:    "content_top",
			Original: snapped.Y,
			Snapped:  rg.ContentTopY,
		}
		delta := rg.ContentTopY - snapped.Y
		snapped.Y = rg.ContentTopY
		snapped.CY -= delta
		if snapped.CY < 0 {
			snapped.CY = 0
		}
		adjustments = append(adjustments, adj)
	}

	// Snap bottom edge to content bottom.
	bottom := snapped.Y + snapped.CY
	if bottom != rg.ContentBottomY {
		adj := gridAdjustment{
			Field:    "content_bottom",
			Original: bottom,
			Snapped:  rg.ContentBottomY,
		}
		snapped.CY = rg.ContentBottomY - snapped.Y
		if snapped.CY < 0 {
			snapped.CY = 0
		}
		adjustments = append(adjustments, adj)
	}

	// Snap left margin.
	if snapped.X != rg.LeftMarginX {
		adj := gridAdjustment{
			Field:    "left_margin",
			Original: snapped.X,
			Snapped:  rg.LeftMarginX,
		}
		delta := rg.LeftMarginX - snapped.X
		snapped.X = rg.LeftMarginX
		snapped.CX -= delta
		if snapped.CX < 0 {
			snapped.CX = 0
		}
		adjustments = append(adjustments, adj)
	}

	// Snap right edge.
	right := snapped.X + snapped.CX
	if right != rg.RightEdgeX {
		adj := gridAdjustment{
			Field:    "right_edge",
			Original: right,
			Snapped:  rg.RightEdgeX,
		}
		snapped.CX = rg.RightEdgeX - snapped.X
		if snapped.CX < 0 {
			snapped.CX = 0
		}
		adjustments = append(adjustments, adj)
	}

	return snapped, adjustments
}

// gridAdjustment records a single snap adjustment for diagnostic purposes.
type gridAdjustment struct {
	Field    string // which edge was adjusted
	Original int64  // original EMU value
	Snapped  int64  // snapped EMU value
}

// gridToContentZone converts a resolvedGrid to a shapegrid.ContentZone, making
// the grid compatible with the existing bounds computation pipeline.
func gridToContentZone(rg *resolvedGrid) *shapegrid.ContentZone {
	return &shapegrid.ContentZone{
		TitleBottom: rg.TitleBaselineY,
		FooterTop:   rg.ContentBottomY,
		LeftMargin:  rg.LeftMarginX,
		RightEdge:   rg.RightEdgeX,
		SlideWidth:  rg.SlideWidth,
		SlideHeight: rg.SlideHeight,
	}
}

// validateGridConfig checks a GridConfig for out-of-range or contradictory values.
func validateGridConfig(cfg *GridConfig) error {
	if cfg == nil {
		return nil
	}

	if cfg.Columns < 0 || cfg.Columns > 24 {
		return fmt.Errorf("grid.columns must be 1-24, got %d", cfg.Columns)
	}
	if cfg.GutterEMU < 0 {
		return fmt.Errorf("grid.gutter_emu must be >= 0, got %d", cfg.GutterEMU)
	}

	// Percentage fields must be in (0, 100] if set.
	pctFields := []struct {
		name string
		val  float64
	}{
		{"title_baseline_pct", cfg.TitleBaselinePct},
		{"content_top_pct", cfg.ContentTopPct},
		{"content_bottom_pct", cfg.ContentBottomPct},
		{"left_margin_pct", cfg.LeftMarginPct},
		{"right_margin_pct", cfg.RightMarginPct},
	}
	for _, f := range pctFields {
		if f.val != 0 && (f.val < 0 || f.val > 100) {
			return fmt.Errorf("grid.%s must be 0-100, got %.1f", f.name, f.val)
		}
	}

	// Ordering constraints.
	if cfg.TitleBaselinePct > 0 && cfg.ContentTopPct > 0 && cfg.TitleBaselinePct >= cfg.ContentTopPct {
		return fmt.Errorf("grid.title_baseline_pct (%.1f) must be < grid.content_top_pct (%.1f)",
			cfg.TitleBaselinePct, cfg.ContentTopPct)
	}
	if cfg.ContentTopPct > 0 && cfg.ContentBottomPct > 0 && cfg.ContentTopPct >= cfg.ContentBottomPct {
		return fmt.Errorf("grid.content_top_pct (%.1f) must be < grid.content_bottom_pct (%.1f)",
			cfg.ContentTopPct, cfg.ContentBottomPct)
	}
	if cfg.LeftMarginPct > 0 && cfg.RightMarginPct > 0 && cfg.LeftMarginPct+cfg.RightMarginPct >= 100 {
		return fmt.Errorf("grid.left_margin_pct (%.1f) + grid.right_margin_pct (%.1f) must be < 100",
			cfg.LeftMarginPct, cfg.RightMarginPct)
	}

	return nil
}

// gridViolationThresholdEMU is the minimum deviation (in EMU) between a
// layout's natural position and the grid position before a violation is emitted.
// ~0.05 inch = 45720 EMU. Small rounding differences are ignored.
const gridViolationThresholdEMU int64 = 45720

// detectGridViolations checks the rendered content of a deck against its
// configured grid: the title, body placeholders and takeaway bands the slides
// actually fill (go-slide-creator-5ms8c). Unfilled template placeholders are
// no longer measured. Shape grids and patterns are snapped to the deck grid at
// generation (snapBoundsToGrid), so their blocks are not re-checked here.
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

// absInt64 returns the absolute value of an int64.
func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
