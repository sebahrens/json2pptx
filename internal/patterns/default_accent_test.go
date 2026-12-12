package patterns

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func themeOf(pairs ...string) []types.ThemeColor {
	var out []types.ThemeColor
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, types.ThemeColor{Name: pairs[i], RGB: pairs[i+1]})
	}
	return out
}

// A template whose first white-text accent is a grey (iowa: gold accent1,
// grey accent2) leads with its brand colour (go-slide-creator-saxwr).
func TestPrimaryFillPrefersBrandOverGrey(t *testing.T) {
	iowa := themeOf("accent1", "#FFCD00", "accent2", "#616669", "accent3", "#BBBCBC", "accent4", "#00A9E0", "dk2", "#62666A")
	if got := PrimaryFill(iowa); got != "accent1" {
		t.Errorf("iowa-like primary fill = %s, want accent1", got)
	}
	// Chromatic first white-safe accent: unchanged (warm-coral's brown).
	coral := themeOf("accent1", "#E64A19", "accent2", "#5D4037", "accent3", "#FF8A65")
	if got := PrimaryFill(coral); got != "accent2" {
		t.Errorf("coral-like primary fill = %s, want accent2", got)
	}
	// A grey first accent with no chromatic accent before it stays.
	grey := themeOf("accent1", "#616669", "accent2", "#00558C")
	if got := PrimaryFill(grey); got != "accent1" {
		t.Errorf("grey-led primary fill = %s, want accent1", got)
	}
}
