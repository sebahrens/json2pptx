package patterns

import "testing"

// The exported doors the generator uses (the takeaway band's accent, the
// native diagrams' neutral surfaces) give the same answer as the pattern rules
// (go-slide-creator-olhno).
func TestGeneratorDoorsFollowThePatternRules(t *testing.T) {
	colors := glasgowLikeContext("").Theme.Colors
	if got := PrimaryFillOnCanvas(colors, "#005398"); got != "accent2" {
		t.Errorf("primary fill on a dark blue layout = %s, want accent2", got)
	}
	for _, canvas := range []string{"", "#FFFFFF"} {
		if got := PrimaryFillOnCanvas(colors, canvas); got != "accent1" {
			t.Errorf("canvas %q: primary fill = %s, want accent1 unchanged", canvas, got)
		}
	}
	// A navy dk1 with a black dk2: the tint follows dk2.
	if role, _, ok := NeutralInkTint(colors, 16000, 84000); !ok || role != "dk2" {
		t.Errorf("NeutralInkTint on a navy ink = %q ok=%v, want dk2", role, ok)
	}
	black := themeOf("dk1", "#000000", "dk2", "#1B1B1B", "lt1", "#FFFFFF")
	if _, _, ok := NeutralInkTint(black, 16000, 84000); ok {
		t.Error("NeutralInkTint rewrote the tint of a black ink")
	}
}
