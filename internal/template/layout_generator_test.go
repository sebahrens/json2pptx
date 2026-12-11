package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func TestCalculateHorizontalPositions_SingleColumn(t *testing.T) {
	contentArea := ContentAreaBounds{
		X:      100000,
		Y:      200000,
		Width:  8000000,
		Height: 4000000,
	}

	positions := CalculateHorizontalPositions(contentArea, []float64{1.0}, 182880)

	if len(positions) != 1 {
		t.Fatalf("Expected 1 position, got %d", len(positions))
	}

	pos := positions[0]
	if pos.X != contentArea.X {
		t.Errorf("X = %d, want %d", pos.X, contentArea.X)
	}
	if pos.Y != contentArea.Y {
		t.Errorf("Y = %d, want %d", pos.Y, contentArea.Y)
	}
	if pos.Width != contentArea.Width {
		t.Errorf("Width = %d, want %d", pos.Width, contentArea.Width)
	}
	if pos.Height != contentArea.Height {
		t.Errorf("Height = %d, want %d", pos.Height, contentArea.Height)
	}
}

func TestCalculateHorizontalPositions_TwoColumns(t *testing.T) {
	contentArea := ContentAreaBounds{
		X:      100000,
		Y:      200000,
		Width:  8000000, // 8 million EMUs
		Height: 4000000,
	}
	gap := int64(182880) // ~0.2 inch

	positions := CalculateHorizontalPositions(contentArea, []float64{0.5, 0.5}, gap)

	if len(positions) != 2 {
		t.Fatalf("Expected 2 positions, got %d", len(positions))
	}

	// Available width after gap
	availableWidth := contentArea.Width - gap

	// First column
	expectedWidth1 := int64(float64(availableWidth) * 0.5)
	if positions[0].X != contentArea.X {
		t.Errorf("First column X = %d, want %d", positions[0].X, contentArea.X)
	}
	if positions[0].Width != expectedWidth1 {
		t.Errorf("First column Width = %d, want %d", positions[0].Width, expectedWidth1)
	}

	// Second column should start after first column + gap
	expectedX2 := contentArea.X + expectedWidth1 + gap
	if positions[1].X != expectedX2 {
		t.Errorf("Second column X = %d, want %d", positions[1].X, expectedX2)
	}

	// Both columns should have same Y and Height
	for i, pos := range positions {
		if pos.Y != contentArea.Y {
			t.Errorf("Column %d Y = %d, want %d", i+1, pos.Y, contentArea.Y)
		}
		if pos.Height != contentArea.Height {
			t.Errorf("Column %d Height = %d, want %d", i+1, pos.Height, contentArea.Height)
		}
	}

	// Total width must equal the content area width
	// exactly: the last column takes the remainder. This was only logged, and
	// hid a last column one gap too narrow (go-slide-creator-gdi5r).
	totalWidth := positions[0].Width + gap + positions[1].Width
	if diff := contentArea.Width - totalWidth; diff != 0 {
		t.Errorf("total width %d differs from content width %d by %d EMUs",
			totalWidth, contentArea.Width, diff)
	}
}

func TestCalculateHorizontalPositions_ThreeColumns(t *testing.T) {
	contentArea := ContentAreaBounds{
		X:      0,
		Y:      0,
		Width:  9000000,
		Height: 5000000,
	}
	gap := int64(100000)

	positions := CalculateHorizontalPositions(contentArea, []float64{0.333, 0.334, 0.333}, gap)

	if len(positions) != 3 {
		t.Fatalf("Expected 3 positions, got %d", len(positions))
	}

	// Verify all columns have the same Y and Height
	for i, pos := range positions {
		if pos.Y != 0 {
			t.Errorf("Column %d Y = %d, want 0", i+1, pos.Y)
		}
		if pos.Height != contentArea.Height {
			t.Errorf("Column %d Height = %d, want %d", i+1, pos.Height, contentArea.Height)
		}
	}

	// Verify columns don't overlap
	for i := 0; i < len(positions)-1; i++ {
		endOfCurrent := positions[i].X + positions[i].Width
		startOfNext := positions[i+1].X
		if endOfCurrent > startOfNext {
			t.Errorf("Column %d overlaps with column %d: end %d > start %d",
				i+1, i+2, endOfCurrent, startOfNext)
		}
	}
}

func TestCalculateHorizontalPositions_EmptyRatios(t *testing.T) {
	contentArea := ContentAreaBounds{
		X:      0,
		Y:      0,
		Width:  8000000,
		Height: 4000000,
	}

	positions := CalculateHorizontalPositions(contentArea, []float64{}, 182880)

	if positions != nil {
		t.Errorf("Expected nil for empty ratios, got %v", positions)
	}
}

func TestCalculateHorizontalPositions_AsymmetricRatios(t *testing.T) {
	contentArea := ContentAreaBounds{
		X:      0,
		Y:      0,
		Width:  10000000,
		Height: 5000000,
	}
	gap := int64(200000)

	// 70/30 split
	positions := CalculateHorizontalPositions(contentArea, []float64{0.7, 0.3}, gap)

	if len(positions) != 2 {
		t.Fatalf("Expected 2 positions, got %d", len(positions))
	}

	// First column should be roughly 70% of available width
	availableWidth := contentArea.Width - gap
	expectedWidth1 := int64(float64(availableWidth) * 0.7)

	if positions[0].Width != expectedWidth1 {
		t.Errorf("First column width = %d, want approximately %d", positions[0].Width, expectedWidth1)
	}

	// Second column takes remaining space
	if positions[1].Width <= 0 {
		t.Error("Second column should have positive width")
	}
}

func TestGenerateHorizontalLayouts(t *testing.T) {
	contentArea := ContentAreaBounds{
		X:      500000,
		Y:      1500000,
		Width:  8000000,
		Height: 4500000,
	}

	baseStyle := PlaceholderStyle{
		FontFamily: "Arial",
		FontSize:   1800,
		FontColor:  "#000000",
	}

	config := DefaultLayoutGeneratorConfig()

	layouts := GenerateHorizontalLayouts(contentArea, baseStyle, config)

	// Should generate all horizontal layouts
	if len(layouts) != len(HorizontalLayouts) {
		t.Errorf("Generated %d layouts, expected %d", len(layouts), len(HorizontalLayouts))
	}

	// Verify each layout
	for _, layout := range layouts {
		if layout.ID == "" {
			t.Error("Layout ID should not be empty")
		}
		if layout.Name == "" {
			t.Error("Layout Name should not be empty")
		}
		if len(layout.Placeholders) == 0 {
			t.Errorf("Layout %s has no placeholders", layout.ID)
		}

		// Verify placeholders
		for i, ph := range layout.Placeholders {
			if ph.Index != i+1 {
				t.Errorf("Placeholder index = %d, want %d", ph.Index, i+1)
			}
			if ph.Type != "body" {
				t.Errorf("Placeholder type = %s, want body", ph.Type)
			}
			if ph.Style.FontFamily != "Arial" {
				t.Errorf("Placeholder style FontFamily = %s, want Arial", ph.Style.FontFamily)
			}
		}
	}
}

func TestDefaultLayoutGeneratorConfig(t *testing.T) {
	config := DefaultLayoutGeneratorConfig()

	if config.GapBetweenPlaceholders != DefaultGapBetweenPlaceholders {
		t.Errorf("Default gap = %d, want %d",
			config.GapBetweenPlaceholders, DefaultGapBetweenPlaceholders)
	}
	if config.RatioTolerance != DefaultRatioTolerance {
		t.Errorf("Default tolerance = %f, want %f",
			config.RatioTolerance, DefaultRatioTolerance)
	}
}

func TestHorizontalLayoutsValidRatios(t *testing.T) {
	for _, spec := range HorizontalLayouts {
		var sum float64
		for _, r := range spec.Ratios {
			sum += r
		}
		if len(spec.Ratios) == 0 || sum < 0.99 || sum > 1.01 {
			t.Errorf("Layout %s has invalid ratios: %v", spec.ID, spec.Ratios)
		}
	}
}

func TestCalculateHorizontalPositions_NoGaps(t *testing.T) {
	contentArea := ContentAreaBounds{
		X:      0,
		Y:      0,
		Width:  9000000,
		Height: 5000000,
	}

	positions := CalculateHorizontalPositions(contentArea, []float64{0.5, 0.5}, 0)

	if len(positions) != 2 {
		t.Fatalf("Expected 2 positions, got %d", len(positions))
	}

	// With no gap, columns should be adjacent
	expectedWidth := contentArea.Width / 2
	if positions[0].Width != expectedWidth {
		t.Errorf("First column width = %d, want %d", positions[0].Width, expectedWidth)
	}

	// Second column should start exactly where first ends
	if positions[1].X != positions[0].Width {
		t.Errorf("Second column X = %d, want %d (no gap)", positions[1].X, positions[0].Width)
	}
}

func TestGeneratedPlaceholder_SlotNaming(t *testing.T) {
	contentArea := ContentAreaBounds{
		X:      0,
		Y:      0,
		Width:  8000000,
		Height: 4000000,
	}

	config := DefaultLayoutGeneratorConfig()
	layout := generateHorizontalLayout(contentArea, PlaceholderStyle{}, config,
		HorizontalLayoutSpec{ID: "test", Name: "Test", Ratios: []float64{0.25, 0.25, 0.25, 0.25}})

	expectedNames := []string{"slot1", "slot2", "slot3", "slot4"}
	for i, ph := range layout.Placeholders {
		if ph.ID != expectedNames[i] {
			t.Errorf("Placeholder %d ID = %s, want %s", i, ph.ID, expectedNames[i])
		}
	}
}

func TestGeneratedLayout_TypesMatch(t *testing.T) {
	contentArea := ContentAreaBounds{
		X:      100000,
		Y:      200000,
		Width:  8000000,
		Height: 4000000,
	}

	baseStyle := PlaceholderStyle{
		Bounds: types.BoundingBox{X: 0, Y: 0, Width: 100, Height: 100},
	}

	config := DefaultLayoutGeneratorConfig()
	layouts := GenerateHorizontalLayouts(contentArea, baseStyle, config)

	for _, layout := range layouts {
		for _, ph := range layout.Placeholders {
			// Bounds should be within content area
			if ph.Bounds.X < contentArea.X {
				t.Errorf("Layout %s: placeholder X %d < content area X %d",
					layout.ID, ph.Bounds.X, contentArea.X)
			}
			if ph.Bounds.Y != contentArea.Y {
				t.Errorf("Layout %s: placeholder Y %d != content area Y %d",
					layout.ID, ph.Bounds.Y, contentArea.Y)
			}
			// Style bounds should match position bounds
			if ph.Style.Bounds != ph.Bounds {
				t.Errorf("Layout %s: style bounds don't match placeholder bounds", layout.ID)
			}
		}
	}
}

// Grid Layout Tests
