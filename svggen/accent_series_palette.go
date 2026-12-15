package svggen

import "math"

// SeriesPaletteLen is the number of colours AccentSeriesPalette returns.
const SeriesPaletteLen = 6

// MinSeriesFillContrast is the least contrast (WCAG non-text, 3:1) a series
// fill derived from a theme accent may have against the plot background
// (go-slide-creator-tpv23).
const MinSeriesFillContrast = 3.0

// AccentSeriesPalette returns SeriesPaletteLen series colours built from a
// theme's accents, in theme order, for a chart drawn on bg
// (go-slide-creator-tpv23, go-slide-creator-6eakk):
//
//   - an accent that fails MinSeriesFillContrast against bg is shaded (its
//     lightness moved, hue and saturation kept) until it passes; an accent
//     that is the background itself (white, off-white) is dropped;
//   - an accent within MinSeriesDeltaE of one already chosen is not used as
//     is: near-monochrome themes (beige / gold / grey, navy / grey) hand out
//     several slots a reader cannot tell apart;
//   - the slots left over are filled with shades of the accents (rotating
//     through them in theme order), each the variant furthest from every
//     colour already in the palette.
//
// The palette never falls back to a neutral grey ramp while the theme has an
// accent: every colour is an accent or a tint / shade of one. It returns nil
// when no accent is usable.
func AccentSeriesPalette(accents []Color, bg Color) []Color {
	bg = bg.Opaque()
	var fitted []Color
	for _, a := range accents {
		a = a.BlendOver(bg)
		if DeltaE76(a, bg) < MinSeriesDeltaE/2 {
			continue // the canvas colour: invisible, not a series
		}
		if a.ContrastWith(bg) < MinSeriesFillContrast {
			a = accentAtContrast(a, bg, MinSeriesFillContrast)
		}
		fitted = append(fitted, a)
	}
	if len(fitted) == 0 {
		return nil
	}
	minDist := func(c Color, chosen []Color) float64 {
		d := math.Inf(1)
		for _, o := range chosen {
			d = math.Min(d, DeltaE76(c, o))
		}
		return d
	}
	furthestVariant := func(base Color, chosen []Color, floor float64) (Color, float64) {
		best, bestDist := Color{}, -1.0
		for target := floor; target <= 12; target *= 1.1 {
			c := accentAtContrast(base, bg, target)
			if d := minDist(c, chosen); d > bestDist {
				best, bestDist = c, d
			}
		}
		return best, bestDist
	}

	out := make([]Color, 0, SeriesPaletteLen)
	for _, a := range fitted {
		if len(out) < SeriesPaletteLen && minDist(a, out) >= MinSeriesDeltaE {
			out = append(out, a)
		}
	}
	// Shades of the accents in theme order; the second pass lets a variant
	// read a little fainter than the fill floor.
	for _, floor := range []float64{MinSeriesFillContrast, 2.1} {
		for round := 0; len(out) < SeriesPaletteLen && round < 4*len(fitted); round++ {
			if c, d := furthestVariant(fitted[round%len(fitted)], out, floor); d >= MinSeriesDeltaE {
				out = append(out, c)
			}
		}
	}
	// Still short (a single accent, say): the furthest variant of any
	// accent, however close.
	for len(out) < SeriesPaletteLen {
		best, bestDist := out[len(out)-1].Shade(0.8), -1.0
		for _, base := range fitted {
			if c, d := furthestVariant(base, out, MinSeriesFillContrast); d > bestDist {
				best, bestDist = c, d
			}
		}
		out = append(out, best)
	}
	return out
}
