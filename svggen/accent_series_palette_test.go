package svggen

import "testing"

// Near-monochrome theme accents (a beige / gold / grey set and a navy / grey
// set) used to give a chart a grey ramp, or series nobody could tell apart
// (go-slide-creator-tpv23).
func TestAccentSeriesPalette_MonochromeThemesStaySeparated(t *testing.T) {
	white := MustParseColor("#FFFFFF")
	themes := map[string][]string{
		"beige-gold-grey": {"#CFB891", "#555960", "#8D6F3D", "#FFFFFF", "#DAAA00", "#9D9694"},
		"navy-grey":       {"#012F66", "#0B3A75", "#6D7480", "#7A828E", "#1A2F55", "#9AA0A8"},
		"gold-grey":       {"#FFCD00", "#616669", "#BBBCBC", "#00A9E0", "#00AF66", "#FF8200"},
	}
	for name, hexes := range themes {
		var accents []Color
		for _, h := range hexes {
			accents = append(accents, MustParseColor(h))
		}
		pal := AccentSeriesPalette(accents, white)
		if len(pal) != SeriesPaletteLen {
			t.Fatalf("%s: %d colours, want %d", name, len(pal), SeriesPaletteLen)
		}
		for i, c := range pal {
			if cr := c.ContrastWith(white); cr < 1.95 {
				t.Errorf("%s: colour %d %s reads %.2f:1 on the plot background", name, i, c.Hex(), cr)
			}
			for j := 0; j < i; j++ {
				if d := DeltaE76(c, pal[j]); d < MinSeriesDeltaE*0.8 {
					t.Errorf("%s: colours %d (%s) and %d (%s) differ by only %.1f", name, j, pal[j].Hex(), i, c.Hex(), d)
				}
			}
		}
	}
}

// The first colours are the theme's own accents in theme order (shaded only
// as far as the fill contrast needs); a slot never turns into a grey while
// the theme has chromatic accents.
func TestAccentSeriesPalette_KeepsAccentOrderAndHue(t *testing.T) {
	white := MustParseColor("#FFFFFF")
	accents := []Color{MustParseColor("#0B5CAD"), MustParseColor("#E4572E"), MustParseColor("#2A9D8F")}
	pal := AccentSeriesPalette(accents, white)
	for i := range accents {
		if pal[i] != accents[i] {
			t.Errorf("slot %d = %s, want accent %s unchanged (it passes 3:1 and is distinct)", i, pal[i].Hex(), accents[i].Hex())
		}
	}
	for i, c := range pal {
		if _, s, _ := rgbToHSL(c.R, c.G, c.B); s < 0.25 {
			t.Errorf("slot %d = %s is a grey (saturation %.2f) on a chromatic theme", i, c.Hex(), s)
		}
	}
	// A pale accent is shaded, keeping its hue.
	gold := AccentSeriesPalette([]Color{MustParseColor("#FFCD00")}, white)[0]
	h0, _, _ := rgbToHSL(0xFF, 0xCD, 0x00)
	h1, _, _ := rgbToHSL(gold.R, gold.G, gold.B)
	if gold.ContrastWith(white) < MinSeriesFillContrast-0.05 || h1-h0 > 3 || h0-h1 > 3 {
		t.Errorf("pale gold became %s (%.2f:1, hue %.0f vs %.0f)", gold.Hex(), gold.ContrastWith(white), h1, h0)
	}
}
