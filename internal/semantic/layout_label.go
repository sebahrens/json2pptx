package semantic

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/layoutlabel"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout whose name cannot label it (a number, a name the template repeats,
// a name its measured page contradicts) is named on every agent-facing surface
// by its description and id, "dark ground, picture, title only (slideLayout83)"
// (go-slide-creator-dgxkb). These helpers are the one place that choice is made.

// layoutRef is how a listing or a finding names a layout and what a slide's
// `layout` or a layout_map entry accepts back: the description and id of a
// described layout, else its trimmed name.
func layoutRef(lm *types.LayoutMetadata) string {
	if layoutlabel.Described(lm) {
		return layoutlabel.Label(lm)
	}
	return strings.TrimSpace(lm.Name)
}

// layoutNames are the spellings a bound layout answers to: its id, its name, the
// aliases its hint declares and, for a described layout, its label.
func layoutNames(lm *types.LayoutMetadata) []string {
	names := []string{lm.ID, lm.Name}
	if lm.Hint != nil {
		names = append(names, lm.Hint.Aliases...)
	}
	if layoutlabel.Described(lm) {
		names = append(names, layoutlabel.Label(lm), strings.TrimSpace(lm.Hint.IntendedUse))
	}
	return names
}

// layoutAnswersTo reports whether want (lower-cased, spaces folded) picks lm:
// its id, a hint alias, or its label. The display name is matched by the
// caller, which has to settle names several layouts share.
func layoutAnswersTo(lm *types.LayoutMetadata, want string) bool {
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	if norm(lm.ID) == want {
		return true
	}
	if lm.Hint != nil {
		for _, a := range lm.Hint.Aliases {
			if norm(a) == want {
				return true
			}
		}
	}
	return layoutlabel.Described(lm) && norm(layoutlabel.Label(lm)) == want
}
