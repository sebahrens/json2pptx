package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

func raciPattern(roles, activities int) *PatternInput {
	var rs, as []any
	for i := 0; i < roles; i++ {
		rs = append(rs, "Role")
	}
	for i := 0; i < activities; i++ {
		scores := make([]any, roles)
		as = append(as, map[string]any{"activity": "Do it", "scores": scores})
	}
	raw, _ := json.Marshal(map[string]any{"roles": rs, "activities": as})
	return &PatternInput{Name: "raci-matrix", Values: raw}
}

// The refusal ladder splits a responsibility matrix by activities, never by
// roles: halving the roles leaves scores that no longer match them and hid the
// true error behind "requires one responsibility per role"
// (go-slide-creator-zmqzb).
func TestRACISplitDividesActivitiesNeverRoles(t *testing.T) {
	if got := longestPatternValuesArray(raciPattern(11, 4)); got != "activities" {
		t.Fatalf("split array of a wide raci = %q, want activities", got)
	}
	if got := longestPatternValuesArray(raciPattern(3, 8)); got != "activities" {
		t.Fatalf("split array = %q, want activities", got)
	}
}

// A role header that does not fit is not cleared by a page of fewer
// activities, so the ladder leaves the refusal standing and says why.
func TestRACIHeaderFitRefusalIsNotSplit(t *testing.T) {
	pat := raciPattern(11, 8)
	in := &PresentationInput{Slides: []SlideInput{{Pattern: pat}}}
	loss := &patterns.ValidationError{Code: patterns.ErrCodeBodyTooLong, Path: "values.roles[2]", Message: "role header word \"Executives\" does not fit"}
	if _, why, ok := splitRefusedTextWhy(in, 0, loss); ok || !strings.Contains(why, "role") {
		t.Fatalf("header-fit refusal was split (ok=%v, why=%q)", ok, why)
	}
	if len(in.Slides) != 1 {
		t.Fatalf("the deck changed: %d slides", len(in.Slides))
	}
	other := &patterns.ValidationError{Code: patterns.ErrCodeBodyTooLong, Path: "values", Message: "matrix needs 500pt"}
	if _, _, ok := splitRefusedTextWhy(in, 0, other); !ok {
		t.Fatalf("a row-height refusal of a tall matrix must still continue on a second slide")
	}
}
