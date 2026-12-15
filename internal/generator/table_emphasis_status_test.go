package generator

import (
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// go-slide-creator-gdc01: good / bad / neutral emphasis reads as green / red /
// grey on every shipped template, with legible text, whatever the template's
// own positive / negative accents are.
func TestTableEmphasisReadsAsStatusOnEveryTemplate(t *testing.T) {
	paths := testutil.TestTemplatePaths()
	if len(paths) == 0 {
		t.Skip("no templates")
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			reader, err := template.OpenTemplate(path)
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			theme := template.ParseTheme(reader)
			for _, tc := range []struct {
				emphasis string
				hueOK    func(h, s float64) bool
			}{
				{"good", func(h, s float64) bool { return h >= 80 && h <= 165 && s > 0.05 }},
				{"bad", func(h, s float64) bool { return (h <= 15 || h >= 345) && s > 0.05 }},
				{"neutral", func(h, s float64) bool { return s < 0.12 }},
			} {
				tint := emphasisTintHex(tc.emphasis, &theme)
				c, err := svggen.ParseColor(tint)
				if err != nil {
					t.Fatalf("%s: tint %q: %v", tc.emphasis, tint, err)
				}
				h, s, _ := rgbToHSL(c)
				if !tc.hueOK(h, s) {
					t.Errorf("%s tint %s has hue %.0f sat %.2f: does not read as its meaning", tc.emphasis, tint, h, s)
				}
				ink := emphasisInk(tint, &theme)
				inkColor, ok := themeColorRGB(ink, &theme)
				if !ok {
					t.Fatalf("%s: ink %q does not resolve", tc.emphasis, ink)
				}
				if ratio := c.ContrastWith(inkColor); ratio < 4.5 {
					t.Errorf("%s: ink %s on tint %s contrasts %.2f, want >= 4.5", tc.emphasis, ink, tint, ratio)
				}
			}
		})
	}
}

// A template whose positive accent is a real green keeps it (theme identity);
// one whose positive accent is pink falls back to the status green.
func TestTableEmphasisUsesThemeAccentOnlyWhenItsHueFits(t *testing.T) {
	theme := &types.ThemeInfo{
		Colors: []types.ThemeColor{
			{Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk1", RGB: "#000000"},
			{Name: "accent1", RGB: "#1B8A3A"}, {Name: "accent2", RGB: "#F4A6C0"},
		},
		SemanticAccents: map[string]string{"positive": "accent1", "negative": "accent2"},
	}
	green := emphasisTintHex("good", theme)
	if want := rgbHex(tintToward(svggen.Color{R: 0x1B, G: 0x8A, B: 0x3A, A: 1}, emphasisTintRatio, paperColor(theme))); green != want {
		t.Errorf("good = %s, want the theme green tint %s", green, want)
	}
	pinkBad := emphasisTintHex("bad", theme)
	if pinkBad == rgbHex(tintToward(svggen.Color{R: 0xF4, G: 0xA6, B: 0xC0, A: 1}, emphasisTintRatio, paperColor(theme))) {
		t.Errorf("bad kept the pink accent %s; want the status red tint", pinkBad)
	}
}

// go-slide-creator-9hpii: white header text on a tan accent (purdue-56's
// Medium Style 2) is replaced by dark ink; a style that already contrasts is
// left to the template.
func TestTemplateHeaderTextOverrideOnLowContrast(t *testing.T) {
	theme := &types.ThemeInfo{Colors: []types.ThemeColor{
		{Name: "lt1", RGB: "#FEFFFF"}, {Name: "dk1", RGB: "#000000"},
		{Name: "accent1", RGB: "#CFB891"}, {Name: "accent2", RGB: "#1F3A5F"},
	}}
	cfg := TableRenderConfig{Theme: theme, styleHeaderFill: "accent1", styleHeaderText: "lt1"}
	if got := templateHeaderTextOverride(cfg); got != `<a:solidFill><a:schemeClr val="tx1"/></a:solidFill>` {
		t.Errorf("white on tan: override = %q, want dark ink", got)
	}
	cfg.styleHeaderFill = "accent2"
	if got := templateHeaderTextOverride(cfg); got != "" {
		t.Errorf("white on navy already contrasts: override = %q, want none", got)
	}
}

// go-slide-creator-0t19l: a repaired style ink is reported as a contrast
// autofix once per role, and a literal-colour fill is judged like a scheme one.
func TestTemplateStyleInkSwapIsRecordedOnce(t *testing.T) {
	theme := &types.ThemeInfo{Colors: []types.ThemeColor{
		{Name: "lt1", RGB: "#B9DC0C"}, {Name: "dk1", RGB: "#2A2A2A"}, {Name: "accent3", RGB: "#E47452"},
	}}
	cfg := TableRenderConfig{Theme: theme, styleHeaderFill: "#E47452", styleHeaderText: "lt1", contrastSink: &tableContrastSink{}}
	for range 3 {
		if got := templateHeaderTextOverride(cfg); got == "" {
			t.Fatal("lime on coral must be replaced")
		}
	}
	if n := len(cfg.contrastSink.swaps); n != 1 {
		t.Fatalf("recorded %d swaps for one role, want 1", n)
	}
	sw := cfg.contrastSink.swaps[0]
	if sw.OriginalColor != "#B9DC0C" || sw.BackgroundColor != "#E47452" || sw.RatioAfter < 4.5 || sw.RatioBefore >= 3 {
		t.Errorf("swap = %+v", sw)
	}
}
