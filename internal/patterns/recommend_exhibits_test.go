package patterns

import "testing"

// The drawn exhibits of go-slide-creator-kqxee must each be a top
// recommend_visual hit for the way a memo words them.
func TestRecommendVisualDrawnExhibits(t *testing.T) {
	cases := []struct{ intent, want string }{
		{"maturity stages with the share of companies at each stage", "journey-maturity-model"},
		{"staircase of maturity stages", "journey-maturity-model"},
		{"hidden vs visible factors", "iceberg"},
		{"visible results rest on a larger hidden part below the surface", "iceberg"},
		{"supporting capability feeds core functions", "layer-flow"},
		{"support functions then core functions with an arrow", "layer-flow"},
		{"layered architecture with setup feeding the layers", "layer-flow"},
		{"bars sized by share of effort with a label for each", "horizontal-bar-with-callouts"},
	}
	// A bare "share by segment" is a chart question first (pie, donut); the
	// labelled stepped bars must still be on the list.
	got := RecommendVisual(Default(), "share by segment", nil, 8)
	found := false
	for _, c := range got.Candidates {
		found = found || c.Name == "horizontal-bar-with-callouts"
	}
	if !found {
		t.Errorf("share by segment: horizontal-bar-with-callouts missing from %+v", got.Candidates)
	}
	for _, tc := range cases {
		t.Run(tc.intent, func(t *testing.T) {
			got := RecommendVisual(Default(), tc.intent, nil, 5)
			var names []string
			for _, c := range got.Candidates {
				names = append(names, c.Name)
			}
			if len(names) == 0 || names[0] != tc.want {
				t.Fatalf("%q: want %s first, got %v", tc.intent, tc.want, names)
			}
		})
	}
}
