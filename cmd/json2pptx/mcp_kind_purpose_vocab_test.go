package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
)

// The six kinds no agent chose across eight Haiku runs are described in the
// words a memo uses for what they draw (go-slide-creator-wskg3), at no more
// bytes than the wording they replaced, because tools/list is at its cap.
func TestCatalogueKindPurposesUseMemoVocabulary(t *testing.T) {
	want := map[semantic.SlideKind]string{
		"spectrum":       "appetite",
		"risk_heatmap":   "likelihood and impact",
		"issue_tree":     "root cause",
		"three_horizons": "next",
		"pyramid":        "base",
		"ipo_flow":       "inputs",
	}
	for kind, word := range want {
		purpose := catalogueKindPurposes[kind]
		if !strings.Contains(strings.ToLower(purpose), word) {
			t.Errorf("%s purpose %q lacks %q", kind, purpose, word)
		}
	}
	// tools/list is at its cap, so the whole catalogue of purposes may not grow
	// past what it was before the "when to use / what it beats" rewrite
	// (go-slide-creator-zbsi4); the six kinds above gave up their own byte pin
	// so spectrum, risk_heatmap and the other kinds can say what they beat.
	const catalogueBytes = 1162 + 100 + 32 // +100: the four drawn-exhibit kinds (go-slide-creator-kqxee); +32: panel_bars (go-slide-creator-566v3)
	all := 0
	for _, purpose := range catalogueKindPurposes {
		all += len(purpose)
	}
	if all > catalogueBytes {
		t.Errorf("catalogue purposes total %d bytes, cap %d", all, catalogueBytes)
	}
}
