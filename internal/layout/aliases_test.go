package layout

import (
	"testing"
)

func TestIsGeneratedLayout(t *testing.T) {
	tests := []struct {
		name     string
		layoutID string
		expected bool
	}{
		// Content layouts
		{"content-1 is generated", "content-1", true},
		{"content-2-50-50 is generated", "content-2-50-50", true},
		{"content-2-70-30 is generated", "content-2-70-30", true},
		{"content-2-30-70 is generated", "content-2-30-70", true},
		{"content-3 is generated", "content-3", true},
		{"content-4 is generated", "content-4", true},
		{"content-5 is generated", "content-5", true},

		// Grid layouts
		{"grid-2x2 is generated", "grid-2x2", true},
		{"grid-2x3 is generated", "grid-2x3", true},
		{"grid-3x2 is generated", "grid-3x2", true},
		{"grid-3x3 is generated", "grid-3x3", true},
		{"grid-4x2 is generated", "grid-4x2", true},
		{"grid-4x3 is generated", "grid-4x3", true},

		// Special layouts
		{"agenda is generated", "agenda", true},

		// Non-generated layouts
		{"custom layout is not generated", "my-layout", false},
		{"title-slide is not generated", "title-slide", false},
		{"section-header is not generated", "section-header", false},
		{"empty is not generated", "", false},
		{"content without hyphen is not generated", "content", false},
		{"grid without hyphen is not generated", "grid", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsGeneratedLayout(tt.layoutID)
			if result != tt.expected {
				t.Errorf("IsGeneratedLayout(%q) = %v, want %v", tt.layoutID, result, tt.expected)
			}
		})
	}
}

// TestLayoutAliasesCompleteness verifies that all expected aliases are defined.
func TestLayoutAliasesCompleteness(t *testing.T) {
	// Verify key aliases exist
	expectedAliases := []string{
		"two-column", "2-col", "split",
		"three-column", "3-col",
		"four-column", "4-col",
		"five-column", "5-col",
		"sidebar-right", "sidebar-left",
		"2x2", "grid", "3x3", "matrix",
		"agenda", "contents", "outline",
	}

	for _, alias := range expectedAliases {
		if _, ok := LayoutAliases[alias]; !ok {
			t.Errorf("expected alias %q to be defined in LayoutAliases", alias)
		}
	}
}
