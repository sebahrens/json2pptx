package fitfindings

import (
	"encoding/json"
	"testing"
)

// go-slide-creator-d2by2: a dots timeline's crowding is its stops, not the
// spacer cells the date spacing adds.
func TestPatternContentSlotsCountsTimelineStops(t *testing.T) {
	stops := json.RawMessage(`[{"date":"Mar 2024","label":"A"},{"date":"Sep 2024","label":"B"},{"date":"Jun 2025","label":"C"},{"date":"May 2027","label":"D"}]`)
	p := &PatternInput{Name: "timeline-horizontal", Values: stops}
	if got := patternContentSlots("timeline-horizontal", p, &ShapeGridInput{}, 51, 17); got != 12 {
		t.Errorf("content slots = %d, want 12 (4 stops x 3 cells)", got)
	}
}
