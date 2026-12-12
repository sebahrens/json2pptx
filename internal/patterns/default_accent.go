package patterns

import (
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// The default accent a pattern paints with when the author names none is the
// template's primary fill, the same slot list_templates reports as
// color_roles.primary_fill (go-slide-creator-2mia4). On templates whose
// accent1 carries white text it is accent1 and nothing changes; on templates
// where white fails on accent1 (warm-coral, business-template,
// blue-corporate) patterns default to the first slot that can carry it.

// PrimaryFillCandidates lists the theme slots that can carry white text, best
// first: accents passing 4.5:1 against white, then accents passing 3:1, then
// dk2 / dk1 when they pass 3:1. It is the single source of
// color_roles.primary_fill / secondary_fill and of DefaultAccent.
func PrimaryFillCandidates(colors []types.ThemeColor) []string {
	white := svggen.MustParseColor("#FFFFFF")
	ratio := func(name string) (float64, bool) {
		for _, c := range colors {
			if c.Name != name {
				continue
			}
			parsed, err := svggen.ParseColor(c.RGB)
			if err != nil {
				return 0, false
			}
			return parsed.ContrastWith(white), true
		}
		return 0, false
	}
	var body, large []string
	for slot := 1; slot <= NumAccentSlots; slot++ {
		name := accentSlotName(slot)
		r, ok := ratio(name)
		if !ok {
			continue
		}
		if r >= svggen.WCAGAANormal {
			body = append(body, name)
		} else if r >= svggen.WCAGAALarge {
			large = append(large, name)
		}
	}
	candidates := append(body, large...)
	for _, name := range []string{"dk2", "dk1"} {
		if r, ok := ratio(name); ok && r >= svggen.WCAGAALarge && !slices.Contains(candidates, name) {
			candidates = append(candidates, name)
		}
	}
	return promoteBrandAccent(colors, candidates)
}

// Brand salience (go-slide-creator-saxwr). A template whose first accent that
// carries white text is a grey (iowa: gold accent1, grey accent2) would paint
// every exhibit grey. When the head of the list is achromatic and an earlier
// accent slot is clearly chromatic, that accent leads instead: the brand
// colour carries the exhibit and the ink on it is chosen by contrast (the
// contrast pass flips white text to dark on a light fill).
const (
	greyChroma  = 24 // channel spread at or under which a colour reads grey
	brandChroma = 40 // channel spread from which an accent is a brand colour
)

func chroma(c svggen.Color) int {
	hi := max(c.R, c.G, c.B)
	lo := min(c.R, c.G, c.B)
	return int(hi) - int(lo)
}

func promoteBrandAccent(colors []types.ThemeColor, candidates []string) []string {
	if len(candidates) == 0 || !strings.HasPrefix(candidates[0], "accent") {
		return candidates
	}
	spread := func(name string) (int, bool) {
		for _, c := range colors {
			if c.Name == name {
				parsed, err := svggen.ParseColor(c.RGB)
				if err != nil {
					return 0, false
				}
				return chroma(parsed), true
			}
		}
		return 0, false
	}
	if s, ok := spread(candidates[0]); !ok || s > greyChroma {
		return candidates
	}
	for slot := 1; slot <= NumAccentSlots; slot++ {
		name := accentSlotName(slot)
		if name == candidates[0] {
			break
		}
		if s, ok := spread(name); ok && s >= brandChroma {
			out := []string{name}
			for _, c := range candidates {
				if c != name {
					out = append(out, c)
				}
			}
			return out
		}
	}
	return candidates
}

// PrimaryFill is the template's primary fill: the first PrimaryFillCandidates
// slot, or accent1 when the theme is unknown or no slot qualifies.
func PrimaryFill(colors []types.ThemeColor) string {
	if c := PrimaryFillCandidates(colors); len(c) > 0 {
		return c[0]
	}
	return "accent1"
}

// PrimaryFillOnCanvas is PrimaryFill judged against the solid background of the
// layout the slide is drawn on ("#RRGGBB", "" when unknown): the primary fill
// when it reads there, else the first theme colour that does, as DefaultAccent
// does for a pattern (go-slide-creator-olhno).
func PrimaryFillOnCanvas(colors []types.ThemeColor, canvasHex string) string {
	return ExpandContext{Theme: types.ThemeInfo{Colors: colors}, CanvasHex: canvasHex}.DefaultAccent()
}

// DefaultAccent is the accent a pattern uses when neither an explicit accent,
// a semantic_accent nor a rotating / section-keyed strategy chooses one: the
// template's primary fill (accent1 when the theme is unknown).
func (c ExpandContext) DefaultAccent() string {
	return c.onCanvasAccent(PrimaryFill(c.Theme.Colors))
}

func accentSlotName(slot int) string {
	return "accent" + string(rune('0'+slot))
}
