package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen/fontcache"
)

func resetFontLayers(t *testing.T) {
	t.Helper()
	fontcache.SetConfigAliases(nil)
	fontcache.SetTemplateAliases(nil)
	fontcache.Reset()
	t.Cleanup(func() {
		fontcache.SetConfigAliases(nil)
		fontcache.SetTemplateAliases(nil)
		fontcache.Reset()
	})
}

// go-slide-creator-a5aoi: a face a layout placeholder names is reported like a
// theme face, once, whichever case it is written in; a face with an exact twin
// (Arial) and a theme reference ("+mn-lt") are not reported.
func TestFontSubstitutionCoversLayoutFaces(t *testing.T) {
	resetFontLayers(t)
	theme := types.ThemeInfo{TitleFont: "Arial", BodyFont: "Arial"}
	layouts := []types.LayoutMetadata{{Placeholders: []types.PlaceholderInfo{
		{FontFamily: "Aptos Display"},
		{FontFamily: "aptos display"},
		{FontFamily: "Arial"},
		{FontFamily: "arial"},
		{FontFamily: "+mn-lt"},
	}}}
	got := themeFontSubstitutionWarnings(theme, layouts...)
	if len(got) != 1 || !strings.Contains(got[0], `"Aptos Display"`) {
		t.Fatalf("warnings = %q, want exactly one, for Aptos Display", got)
	}
	if w := themeFontSubstitutionWarnings(theme); len(w) != 0 {
		t.Errorf("Arial theme without layouts warned: %q", w)
	}
}

// go-slide-creator-x5oj9: a template font_map that declares a metric twin makes
// the family exact, so it is no longer reported; the metadata's layer is the one
// analyzeAndInstallFonts installs and clears.
func TestFontSubstitutionHonoursFontMap(t *testing.T) {
	resetFontLayers(t)
	theme := types.ThemeInfo{TitleFont: "Corp Display", BodyFont: "Arial"}
	if w := themeFontSubstitutionWarnings(theme); len(w) != 1 {
		t.Fatalf("an unmapped family must warn once, got %q", w)
	}
	fontcache.SetTemplateAliases(map[string]fontcache.Alias{"corp display": {Family: "Liberation Sans", Exact: true}})
	if w := themeFontSubstitutionWarnings(theme); len(w) != 0 {
		t.Errorf("an exact font_map twin still warned: %q", w)
	}
	fontcache.SetTemplateAliases(map[string]fontcache.Alias{"corp display": {Family: "Liberation Sans"}})
	if w := themeFontSubstitutionWarnings(theme); len(w) != 1 {
		t.Errorf("a near-match font_map entry must still warn once, got %q", w)
	}
}
