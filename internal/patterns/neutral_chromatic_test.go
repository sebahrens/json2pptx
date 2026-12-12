package patterns

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A navy dk1 with a black dk2 (glasgow-39) must not turn a 38-60% neutral into
// a saturated bright blue: the tint follows the achromatic dk2
// (go-slide-creator-saxwr).
func TestNeutralToneStaysGreyOnChromaticDk1(t *testing.T) {
	ctx := ExpandContext{Theme: types.ThemeInfo{Colors: []types.ThemeColor{
		{Name: "dk1", RGB: "011451"}, {Name: "lt1", RGB: "FFFFFF"}, {Name: "dk2", RGB: "000000"},
	}}}
	if got := structuralDarkTone(ctx); got != (fillTone{Color: "dk1"}) {
		t.Errorf("structural dark = %+v, want the navy ink itself", got)
	}
	for _, got := range []fillTone{barNeutralToneFor(ctx)} {
		c, ok := effectiveFillColor(ctx, got)
		if !ok || got.Color != "dk2" || c.R != c.G || c.G != c.B {
			t.Errorf("tone %+v resolves to %s, want a grey of dk2", got, c.Hex())
		}
	}
	// No achromatic dark at all: dk1 stays, as before.
	navy := ExpandContext{Theme: types.ThemeInfo{Colors: []types.ThemeColor{
		{Name: "dk1", RGB: "011451"}, {Name: "lt1", RGB: "FFFFFF"}, {Name: "dk2", RGB: "1B2A4A"},
	}}}
	if got := barNeutralToneFor(navy); got != barNeutralTone {
		t.Errorf("no achromatic dark: tone = %+v, want dk1 38%%", got)
	}
}
