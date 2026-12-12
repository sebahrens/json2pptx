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
	total := 0
	for kind, word := range want {
		purpose := catalogueKindPurposes[kind]
		total += len(purpose)
		if !strings.Contains(strings.ToLower(purpose), word) {
			t.Errorf("%s purpose %q lacks %q", kind, purpose, word)
		}
	}
	const before = len("Positions on an axis") + len("Risks by likelihood/impact") + len("Hypothesis branches") +
		len("Strategy over three horizons") + len("Hierarchy in stacked tiers") + len("Input to process to output")
	if total > before {
		t.Errorf("the six purposes total %d bytes, was %d", total, before)
	}
}
