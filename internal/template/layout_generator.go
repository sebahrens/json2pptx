package template

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Default layout generation constants.
const (
	// DefaultGapBetweenPlaceholders is 0.2 inch in EMUs (914400 EMU/inch * 0.2).
	DefaultGapBetweenPlaceholders = 182880

	// DefaultRatioTolerance is the acceptable variance when matching ratios.
	DefaultRatioTolerance = 0.05
)

// LayoutGeneratorConfig configures layout generation behavior.
type LayoutGeneratorConfig struct {
	// GapBetweenPlaceholders is the space between adjacent placeholders in EMUs.
	// Default: 182880 (0.2 inch)
	GapBetweenPlaceholders int64

	// RatioTolerance is the acceptable variance when matching content to layouts.
	// For example, 0.05 means ±5% tolerance.
	RatioTolerance float64
}

// DefaultLayoutGeneratorConfig returns a config with sensible defaults.
func DefaultLayoutGeneratorConfig() LayoutGeneratorConfig {
	return LayoutGeneratorConfig{
		GapBetweenPlaceholders: DefaultGapBetweenPlaceholders,
		RatioTolerance:         DefaultRatioTolerance,
	}
}

// GeneratedLayout represents a programmatically created layout.
// These layouts are generated from a base content layout's style and dimensions.
type GeneratedLayout struct {
	ID           string                 // Unique layout identifier (e.g., "content-2-50-50")
	Name         string                 // Human-readable name (e.g., "Two Column (50/50)")
	BasedOnIdx   int                    // Index of the source content layout
	Placeholders []GeneratedPlaceholder // Placeholders in this layout
	TitleBounds  *types.BoundingBox     // Resolved title bounds from base layout (nil = inherit from master)
}

// GeneratedPlaceholder represents a placeholder in a generated layout.
type GeneratedPlaceholder struct {
	ID     string            // Slot identifier (e.g., "slot1", "slot2")
	Index  int               // Placeholder index (1-based)
	Type   string            // Placeholder type (always "body" for universal content)
	Bounds types.BoundingBox // Position and size in EMUs
	Style  PlaceholderStyle  // Visual style copied from base layout
}

// HorizontalLayoutSpec defines a horizontal layout configuration.
type HorizontalLayoutSpec struct {
	ID     string    // Layout identifier
	Name   string    // Human-readable name
	Ratios []float64 // Width ratios (must sum to approximately 1.0)
}

// HorizontalLayouts defines the available horizontal layout configurations.
// These range from single content to five-column layouts with various ratio splits.
var HorizontalLayouts = []HorizontalLayoutSpec{
	{ID: "content-1", Name: "Single Content", Ratios: []float64{1.0}},
	{ID: "content-2-50-50", Name: "Two Column (50/50)", Ratios: []float64{0.5, 0.5}},
	{ID: "content-2-70-30", Name: "Two Column (70/30)", Ratios: []float64{0.7, 0.3}},
	{ID: "content-2-30-70", Name: "Two Column (30/70)", Ratios: []float64{0.3, 0.7}},
	{ID: "content-2-60-40", Name: "Two Column (60/40)", Ratios: []float64{0.6, 0.4}},
	{ID: "content-2-40-60", Name: "Two Column (40/60)", Ratios: []float64{0.4, 0.6}},
	{ID: "content-3", Name: "Three Column", Ratios: []float64{0.333, 0.334, 0.333}},
	{ID: "content-3-50-25-25", Name: "Three Column (50/25/25)", Ratios: []float64{0.5, 0.25, 0.25}},
	{ID: "content-3-25-50-25", Name: "Three Column (25/50/25)", Ratios: []float64{0.25, 0.5, 0.25}},
	{ID: "content-3-25-25-50", Name: "Three Column (25/25/50)", Ratios: []float64{0.25, 0.25, 0.5}},
	{ID: "content-4", Name: "Four Column", Ratios: []float64{0.25, 0.25, 0.25, 0.25}},
	{ID: "content-5", Name: "Five Column", Ratios: []float64{0.2, 0.2, 0.2, 0.2, 0.2}},
}

// CalculateHorizontalPositions calculates placeholder positions for a horizontal layout.
// It distributes available width according to the given ratios, with gaps between columns.
func CalculateHorizontalPositions(
	contentArea ContentAreaBounds,
	ratios []float64,
	gap int64,
) []types.BoundingBox {
	n := len(ratios)
	if n == 0 {
		return nil
	}

	// Calculate total gap space needed
	totalGaps := int64(n-1) * gap
	if totalGaps < 0 {
		totalGaps = 0
	}

	// Available width after accounting for gaps
	availableWidth := contentArea.Width - totalGaps
	if availableWidth < 0 {
		// Fallback: ignore gaps if they exceed width
		availableWidth = contentArea.Width
		gap = 0
	}

	positions := make([]types.BoundingBox, n)
	currentX := contentArea.X

	// Calculate width for each column based on ratios
	// Use cumulative calculation to avoid rounding errors
	for i := range n {
		var width int64
		if i == n-1 {
			// Last column gets remaining width to avoid rounding errors.
			// currentX already sits past the preceding gap, so the remainder
			// runs exactly to the content area's right edge; subtracting the
			// gap again left every synthesized multi-column layout one gap
			// short on the right (go-slide-creator-gdi5r).
			width = contentArea.X + contentArea.Width - currentX
		} else {
			width = int64(float64(availableWidth) * ratios[i])
		}

		positions[i] = types.BoundingBox{
			X:      currentX,
			Y:      contentArea.Y,
			Width:  width,
			Height: contentArea.Height,
		}

		currentX += width + gap
	}

	return positions
}

// GenerateHorizontalLayouts generates all horizontal layout variations
// based on the content area dimensions and base style.
func GenerateHorizontalLayouts(
	contentArea ContentAreaBounds,
	baseStyle PlaceholderStyle,
	config LayoutGeneratorConfig,
) []GeneratedLayout {
	layouts := make([]GeneratedLayout, 0, len(HorizontalLayouts))

	for _, spec := range HorizontalLayouts {
		layout := generateHorizontalLayout(contentArea, baseStyle, config, spec)
		layouts = append(layouts, layout)
	}

	return layouts
}

// generateHorizontalLayout creates a single horizontal layout from a spec.
func generateHorizontalLayout(
	contentArea ContentAreaBounds,
	baseStyle PlaceholderStyle,
	config LayoutGeneratorConfig,
	spec HorizontalLayoutSpec,
) GeneratedLayout {
	positions := CalculateHorizontalPositions(
		contentArea,
		spec.Ratios,
		config.GapBetweenPlaceholders,
	)

	layout := GeneratedLayout{
		ID:           spec.ID,
		Name:         spec.Name,
		BasedOnIdx:   -1, // Will be set by caller if needed
		Placeholders: make([]GeneratedPlaceholder, len(positions)),
	}

	for i, pos := range positions {
		// Create a copy of the base style for this placeholder
		slotStyle := baseStyle
		slotStyle.Bounds = pos

		layout.Placeholders[i] = GeneratedPlaceholder{
			ID:     fmt.Sprintf("slot%d", i+1),
			Index:  i + 1,
			Type:   "body",
			Bounds: pos,
			Style:  slotStyle,
		}
	}

	return layout
}
