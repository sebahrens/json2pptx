package semantic

import (
	"testing"
)

// go-slide-creator-kqxee: the staircase, the iceberg, the arrowed blocks and
// the share bars were authorable only through raw_json2pptx, so agents drew
// tables instead. Each now has a kind that compiles to its pattern, validates
// its own copy-ready example without findings, and is published as reachable.
func TestDrawnExhibitKindsRouteToTheirPatterns(t *testing.T) {
	want := map[SlideKind]string{
		KindMaturityStages: "journey-maturity-model",
		KindIceberg:        "iceberg",
		KindLayerFlow:      "layer-flow",
		KindShareBars:      "horizontal-bar-with-callouts",
	}
	for kind, pattern := range want {
		t.Run(string(kind), func(t *testing.T) {
			if got, ok := PatternReach(pattern); !ok || got != kind {
				t.Errorf("PatternReach(%s) = %q, %v; want %q", pattern, got, ok, kind)
			}
			ex := KindExample(kind)
			delete(ex, "kind")
			if ex == nil {
				t.Fatal("no copy-ready example")
			}
			spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{{Kind: kind, Body: ex}}}
			input, result, err := Compile(spec, CompileOptions{DefaultTemplate: "midnight-blue"})
			if err != nil {
				t.Fatalf("compile: %v; %+v", err, result.Diagnostics)
			}
			var found bool
			for _, s := range input.Slides {
				if s.Pattern != nil && s.Pattern.Name == pattern {
					found = true
				}
			}
			if !found {
				t.Errorf("example did not compile to a %s slide", pattern)
			}
		})
	}
}
