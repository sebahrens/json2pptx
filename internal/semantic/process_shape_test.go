package semantic

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// Validate says which shape a process payload draws, as an info that costs no
// score (go-slide-creator-b0nc2).
func TestProcessShapeIsReported(t *testing.T) {
	described := func(n int) []any {
		var steps []any
		for i := 0; i < n; i++ {
			steps = append(steps, map[string]any{"label": fmt.Sprintf("Step %d", i+1), "description": "A short sentence"})
		}
		return steps
	}
	for _, tc := range []struct {
		name  string
		steps []any
		want  string
	}{
		{"three described", described(3), "arrow steps"},
		{"six described", described(6), "numbered rows"},
		{"bare labels", []any{"Identify", "Assess", "Respond", "Monitor"}, "flow diagram"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{{Kind: KindProcess, Body: map[string]any{"title": "Risks move through one cycle", "steps": tc.steps}}}}
			_, result, err := Compile(spec, CompileOptions{})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range result.Diagnostics {
				if d.Code != string(diagnostics.CodeSemanticLayoutRoute) {
					continue
				}
				if d.Severity != diagnostics.SeverityInfo || d.Details["shape"] != tc.want {
					t.Fatalf("route finding = %+v, want an info with shape %q", d, tc.want)
				}
				return
			}
			t.Fatalf("no SEMANTIC_LAYOUT_ROUTE finding naming the shape %q: %+v", tc.want, result.Diagnostics)
		})
	}
}
