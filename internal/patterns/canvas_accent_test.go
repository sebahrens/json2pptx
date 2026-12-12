package patterns

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// glasgow-like palette: navy ink and accent1, gold accent2, on a layout whose
// solid background is a dark blue.
func glasgowLikeContext(canvas string) ExpandContext {
	return ExpandContext{
		Theme: types.ThemeInfo{Colors: themeOf(
			"dk1", "#011451", "dk2", "#000000", "lt1", "#FFFFFF", "lt2", "#E8E8E8",
			"accent1", "#011451", "accent2", "#F2D25C", "accent3", "#4DBBC6")},
		CanvasHex: canvas,
	}
}

// On a dark layout the default accent and the dark structural tone are not
// navy on navy: they step to the first theme colour that reads on the page
// (go-slide-creator-3ga7n).
func TestDefaultExhibitColoursReadOnADarkLayout(t *testing.T) {
	dark := glasgowLikeContext("#005398")
	if got := dark.DefaultAccent(); got != "accent2" {
		t.Errorf("default accent on a dark blue layout = %s, want the gold accent2", got)
	}
	if got := structuralDarkTone(dark); got.Color != "accent2" {
		t.Errorf("structural dark tone on a dark blue layout = %+v, want the gold accent2", got)
	}
	if !dark.readsOnCanvas(fillTone{Color: dark.DefaultAccent()}) {
		t.Error("the chosen default accent does not read on its own canvas")
	}

	for _, canvas := range []string{"", "#FFFFFF"} {
		light := glasgowLikeContext(canvas)
		if got := light.DefaultAccent(); got != "accent1" {
			t.Errorf("canvas %q: default accent = %s, want accent1 unchanged", canvas, got)
		}
		if got := structuralDarkTone(light); got.Color == "accent2" {
			t.Errorf("canvas %q: structural tone moved off the paper-safe colour: %+v", canvas, got)
		}
	}
}

// An accent the author names is never replaced, whatever the layout.
func TestAuthoredAccentIsKeptOnADarkLayout(t *testing.T) {
	dark := glasgowLikeContext("#005398")
	if got := dark.ResolveAccent("accent1", ""); got != "accent1" {
		t.Errorf("authored accent1 resolved to %s", got)
	}
}

// A deep, saturated accent does not lighten into a vivid blue the theme does
// not hold (go-slide-creator-saxwr); a duller one keeps its Lighter 50% swatch.
func TestWaterfallDecreaseKeepsADeepAccentsHue(t *testing.T) {
	navy := glasgowLikeContext("")
	got := waterfallDecreaseTone(navy, "accent1")
	if got.Tint == 0 || got.LumMod != 0 || got.LumOff != 0 {
		t.Errorf("navy decrease tone = %+v, want a linear tint, not an HSL lightening", got)
	}
	dull := ExpandContext{Theme: types.ThemeInfo{Colors: themeOf("accent1", "#2F5597")}}
	if got := waterfallDecreaseTone(dull, "accent1"); got.Tint != 0 || got.LumOff == 0 {
		t.Errorf("duller accent decrease tone = %+v, want the Lighter 50%% swatch", got)
	}
}
