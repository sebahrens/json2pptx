package semantic

import (
	"strings"
	"testing"
)

// oefd9: a rhythm message that names slides by path says the paths are
// 0-based, so it is not read against the 1-based slide_number.
func TestRhythmMessagesStateTheirIndexBase(t *testing.T) {
	spec := &DeckSpec{Slides: []SlideSpec{titledKPI("Savings by lever"), titledKPI("Costs by region"), titledKPI("Run rate")}}
	n := 0
	for _, w := range Normalize(spec).RhythmWarnings() {
		if strings.Contains(w.Message, "slides[") {
			n++
			if !strings.Contains(w.Message, "0-based") || !strings.Contains(w.Message, "slide_number") {
				t.Errorf("message names paths without their base: %q", w.Message)
			}
		}
	}
	if n == 0 {
		t.Fatal("no rhythm warning named a slide path")
	}
}
