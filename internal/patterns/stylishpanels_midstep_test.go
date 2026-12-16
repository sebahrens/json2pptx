package patterns

import (
	"strings"
	"testing"
)

// The mid step's 16pt bullets must be marked as a figure: unmarked, the render
// snaps them to 14pt while the fit measured 16 (go-slide-creator-9j2tw).
func TestStylishMidStepBodyKeepsItsSize(t *testing.T) {
	got := string(buildStylishBodyText([]string{"one", "two"}, stylishMidBodyPt, 0))
	if !strings.Contains(got, `"figure":true`) {
		t.Fatalf("16pt body not marked figure: %s", got)
	}
	if plain := string(buildStylishBodyText([]string{"one"}, scaleSubheadPt, 0)); strings.Contains(plain, `"figure":true`) {
		t.Fatalf("14pt body marked figure: %s", plain)
	}
}
