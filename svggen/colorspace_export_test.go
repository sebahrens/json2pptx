package svggen

import (
	"math"
	"testing"
)

// The root module carries its own sRGB / Lab / HSL maths. These tests pin the
// exported svggen helpers against verbatim copies of those derivations over a
// colour grid, so a caller can swap one for the other.

func refSRGBToLinear(v uint8) float64 {
	f := float64(v) / 255
	if f <= 0.04045 {
		return f / 12.92
	}
	return math.Pow((f+0.055)/1.055, 2.4)
}

// refStatusDistance is cmd/json2pptx statusColorDistance.
func refStatusDistance(a, b Color) float64 {
	lab := func(c Color) [3]float64 {
		r, g, b := refSRGBToLinear(c.R), refSRGBToLinear(c.G), refSRGBToLinear(c.B)
		f := func(t float64) float64 {
			if t > 0.008856 {
				return math.Cbrt(t)
			}
			return 7.787*t + 16.0/116
		}
		x, y, z := f((r*0.4124+g*0.3576+b*0.1805)/0.95047), f(r*0.2126+g*0.7152+b*0.0722), f((r*0.0193+g*0.1192+b*0.9505)/1.08883)
		return [3]float64{116*y - 16, 500 * (x - y), 200 * (y - z)}
	}
	x, y := lab(a), lab(b)
	return math.Sqrt(math.Pow(x[0]-y[0], 2) + math.Pow(x[1]-y[1], 2) + math.Pow(x[2]-y[2], 2))
}

// refToHSL / refFromHSL are internal/patterns toHSL / fromHSL (hue 0-1).
func refToHSL(c Color) (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	maxV := math.Max(r, math.Max(g, b))
	minV := math.Min(r, math.Min(g, b))
	l = (maxV + minV) / 2
	if maxV == minV {
		return 0, 0, l
	}
	d := maxV - minV
	if l > 0.5 {
		s = d / (2 - maxV - minV)
	} else {
		s = d / (maxV + minV)
	}
	switch maxV {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h / 6, s, l
}

func refFromHSL(h, s, l float64) Color {
	if s == 0 {
		v := uint8(math.Round(l * 255))
		return Color{R: v, G: v, B: v, A: 1}
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	conv := func(t float64) uint8 {
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		var v float64
		switch {
		case t < 1.0/6:
			v = p + (q-p)*6*t
		case t < 0.5:
			v = q
		case t < 2.0/3:
			v = p + (q-p)*(2.0/3-t)*6
		default:
			v = p
		}
		return uint8(math.Round(v * 255))
	}
	return Color{R: conv(h + 1.0/3), G: conv(h), B: conv(h - 1.0/3), A: 1}
}

func colorGrid() []Color {
	var out []Color
	for r := 0; r < 256; r += 15 {
		for g := 0; g < 256; g += 15 {
			for b := 0; b < 256; b += 15 {
				out = append(out, Color{R: uint8(r), G: uint8(g), B: uint8(b), A: 1})
			}
		}
	}
	return append(out, Color{R: 255, G: 255, B: 255, A: 1}, Color{R: 10, G: 11, B: 12, A: 1})
}

func TestSRGBToLinearMatchesRootCopies(t *testing.T) {
	for v := 0; v < 256; v++ {
		if got, want := SRGBToLinear(uint8(v)), refSRGBToLinear(uint8(v)); got != want {
			t.Fatalf("SRGBToLinear(%d) = %v, want %v", v, got, want)
		}
	}
}

func TestDeltaE76MatchesStatusColorDistance(t *testing.T) {
	grid := colorGrid()
	for i, a := range grid {
		b := grid[(i*7+3)%len(grid)]
		// math.Pow(x, 2) and x*x differ by at most one ulp, so the root copy is
		// not bit-identical; the difference is far below any threshold in use.
		if got, want := DeltaE76(a, b), refStatusDistance(a, b); math.Abs(got-want) > 1e-12 {
			t.Fatalf("DeltaE76(%v, %v) = %v, want %v", a, b, got, want)
		}
	}
}

func TestHSLMatchesPatternsCopies(t *testing.T) {
	for _, c := range colorGrid() {
		h, s, l := c.HSL()
		rh, rs, rl := refToHSL(c)
		// The hue is scaled by 60 here and divided by 6 there, so it can differ
		// by an ulp; saturation and lightness are the same expressions.
		if s != rs || l != rl || math.Abs(h/360-rh) > 1e-12 {
			t.Fatalf("HSL(%v) = (%v,%v,%v)/360, want (%v,%v,%v)", c, h, s, l, rh*360, rs, rl)
		}
		for _, dl := range []float64{0, 0.1, -0.1, 0.35} {
			l2 := math.Max(0, math.Min(1, l+dl))
			// A one-ulp hue difference can flip a channel that sits on a .5
			// rounding edge, so the colours agree to within one 8-bit step, not
			// always exactly: swapping the patterns copy for ColorFromHSL is
			// therefore not byte-neutral for every input.
			if got, want := ColorFromHSL(h, s, l2), refFromHSL(rh, rs, l2); chanDiff(got.R, want.R) > 1 || chanDiff(got.G, want.G) > 1 || chanDiff(got.B, want.B) > 1 {
				t.Fatalf("ColorFromHSL(%v,%v,%v) = %v, want %v", h, s, l2, got, want)
			}
		}
	}
}

func chanDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
