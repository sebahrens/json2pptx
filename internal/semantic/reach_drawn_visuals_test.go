package semantic

import (
	"slices"
	"testing"
)

// go-slide-creator-c884f: pyramid and value-chain are drawn by kinds, so the
// table that get_started's "raw_json2pptx only" counts come from must not list
// them (consulting_visuals.go maps them at init; reach.go once also listed them).
func TestReachDoesNotListDrawnVisualsAsRawOnly(t *testing.T) {
	raw := UnreachablePatterns()
	for _, name := range []string{"pyramid", "value-chain", "swimlane"} {
		if slices.Contains(raw, name) {
			t.Errorf("%s is drawn by a kind but listed as raw-only", name)
		}
		if kind, ok := PatternReach(name); !ok || kind == "" {
			t.Errorf("PatternReach(%q) = %q, %v; want a kind", name, kind, ok)
		}
	}
}
