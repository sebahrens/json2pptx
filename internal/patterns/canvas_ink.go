package patterns

import (
	"encoding/json"
	"github.com/sebahrens/json2pptx/internal/types"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/svggen"
)

// Exhibit surfaces and ink on a dark page (go-slide-creator-0q0io).
//
// Patterns are authored for paper: their ink is dk1 / dk2 and their neutral
// surfaces are pale tints of dk1 or lt1. On a template whose page is dark
// (its master maps bg1 to dk1 and tx1 to lt1, or its solid background is
// measured dark) dk1 is the colour of the page itself, so text drawn straight
// on the slide vanishes and every pale panel is an off-brand slab. After the
// pattern has expanded this pass re-resolves both against the canvas:
//
//   - a pale neutral or tonal-tint surface becomes a lighter step of the
//     canvas (or a deep shade of its own accent), never white;
//   - every text colour drawn on the bare page, or on a surface this pass
//     replaced, that misses WCAG AA there steps to the first theme ink that
//     reads: lt1 for the neutral inks, the next theme accent for a brand
//     accent that does not;
//   - a dk1 / dk2 stroke becomes lt1.
//
// A page that is not dark is never touched, so every light template renders
// byte for byte as before. Fills the author named (a solid accent) are kept.

// canvasDarkLuminance is the relative luminance under which a measured page
// counts as dark: white ink on it clears 4.5:1 (luminance 0.183).
const canvasDarkLuminance = 0.18

// paperSurfaceLuminance is the relative luminance from which a derived fill
// counts as a paper-coloured panel.
const paperSurfaceLuminance = 0.35

// paleSurfaceLightness is the HSL lightness from which an accent-hued fill is
// a pastel tint rather than a brand colour.
const paleSurfaceLightness = 0.78

// darkCanvas returns the page colour the exhibit sits on and whether that page
// is dark. A measured solid background decides; when the background is a
// gradient or a picture (unmeasured), the master's colour map does: a master
// that maps bg1 to a dark slot is a dark template and its dk1 stands for the
// page.
func (c ExpandContext) darkCanvas() (svggen.Color, bool) {
	if !DarkPageRulesEnabled() {
		return svggen.Color{}, false
	}
	if tone, ok := c.canvasTone(); ok {
		if col, ok := resolveThemeColor(c, tone.Color); ok {
			return col, col.Luminance() < canvasDarkLuminance
		}
		return svggen.Color{}, false
	}
	slot := c.Theme.ColorMap["bg1"]
	if slot != "dk1" && slot != "dk2" {
		return svggen.Color{}, false
	}
	y0, y1 := c.contentSpan()
	if col, ok := bandsPage(c.CanvasBands, y0, y1); ok {
		// Measured tones of the gradient / picture: the page is the lightest
		// tone under the content, the hardest one for light ink.
		return col, true
	}
	col, ok := resolveThemeColor(c, slot)
	if !ok {
		return svggen.Color{}, false
	}
	return col, col.Luminance() < canvasDarkLuminance
}

// ApplyCanvasColours re-resolves a pattern's neutral surfaces and its ink
// against a dark page. It is a no-op on a light or unknown page.
func ApplyCanvasColours(ctx ExpandContext, grid *jsonschema.ShapeGridInput) {
	if grid == nil || len(ctx.Theme.Colors) == 0 {
		return
	}
	page, dark := ctx.darkCanvas()
	if !dark {
		return
	}
	walkCanvasGrid(ctx, page, grid)
}

func walkCanvasGrid(ctx ExpandContext, page svggen.Color, grid *jsonschema.ShapeGridInput) {
	for ri := range grid.Rows {
		if band := grid.Rows[ri].Band; len(band) > 0 {
			if tone, ok := opaqueFillTone(band); ok {
				if eff, eok := effectiveFillColor(ctx, tone); eok {
					if repl, replaced := darkReplacement(ctx, page, tone, eff); replaced {
						grid.Rows[ri].Band = repl.fillJSON()
					}
				}
			}
		}
		for ci := range grid.Rows[ri].Cells {
			cell := grid.Rows[ri].Cells[ci]
			if cell == nil {
				continue
			}
			if cell.Grid != nil {
				walkCanvasGrid(ctx, page, cell.Grid)
			}
			if cell.Shape != nil {
				canvasShape(ctx, page, cell.Shape)
			}
			for _, layer := range cell.Layers {
				if layer.Shape != nil {
					canvasShape(ctx, page, layer.Shape)
				}
			}
		}
	}
}

// saturatedChroma is the RGB channel spread from which a theme dark is a vivid
// colour (poi-key02's #0070C0) and not a page tone a panel can be built from.
const saturatedChroma = 96

// darkSurface is a lighter step of the page: step is the fraction of white
// mixed into it, so a panel is tone-on-tone with the ground it sits on. With a
// measured page (a solid background, or the tones of a gradient / picture) it
// is a step of that colour, in hex. Otherwise it is the slot the master's bg2
// (else bg1) maps to, named directly (dk2 / dk1) because the writer and the
// contrast pass resolve a slot name without the colour map, with the step as a
// luminance offset. A saturated bg2 is not a surface: there the panel is a
// translucent white, which steps whatever ground is under it without adding a
// colour (go-slide-creator-2dy9q).
func (c ExpandContext) darkSurface(page svggen.Color, step float64) fillTone {
	_, measured := c.canvasTone()
	if !measured {
		y0, y1 := c.contentSpan()
		_, measured = bandsPage(c.CanvasBands, y0, y1)
	}
	if measured {
		return fillTone{Color: applyLinearMix(page, 1-step, svggen.Color{R: 255, G: 255, B: 255, A: 1}).Hex()}
	}
	slot := c.Theme.ColorMap["bg1"]
	if bg2 := c.Theme.ColorMap["bg2"]; bg2 != "" {
		if col, ok := resolveThemeColor(c, bg2); ok && col.Luminance() < canvasDarkLuminance {
			if chroma(col) > saturatedChroma {
				return fillTone{Color: "lt1", Alpha: math.Round(step * 100)}
			}
			slot = bg2
		}
	}
	off := int(step * 100000)
	return fillTone{Color: slot, LumMod: 100000 - off, LumOff: off}
}

var neutralBases = map[string]bool{"dk1": true, "tx1": true, "dk2": true, "tx2": true, "lt1": true, "bg1": true, "lt2": true, "bg2": true}

func canvasShape(ctx ExpandContext, page svggen.Color, shape *jsonschema.ShapeSpecInput) {
	surface := page
	if tone, ok := opaqueFillTone(shape.Fill); ok {
		eff, eok := effectiveFillColor(ctx, tone)
		if !eok {
			return
		}
		repl, replaced := darkReplacement(ctx, page, tone, eff)
		if !replaced && len(shape.Text) > 0 {
			repl, replaced = quietStructure(ctx, page, tone)
		}
		if !replaced && len(shape.Text) == 0 && inkFill(tone) {
			// A rule or marker drawn in the page's own ink.
			tone.Color = "lt1"
			shape.Fill = tone.fillJSON()
		}
		if !replaced {
			// A fill the pattern or author kept carries its own ink fix.
			recolourLine(shape)
			return
		}
		shape.Fill = repl.fillJSON()
		if e, ok := pageFillColor(ctx, page, repl); ok {
			eff = e
		} else if c, ok := resolveThemeColor(ctx, repl.Color); ok {
			eff = c
		}
		surface = eff
	}
	recolourLine(shape)
	if len(shape.Text) == 0 {
		return
	}
	var text any
	if err := json.Unmarshal(shape.Text, &text); err != nil {
		return
	}
	if _, plain := text.(string); plain {
		return
	}
	size, bold := 0.0, false
	if m, ok := text.(map[string]any); ok {
		size, _ = m["size"].(float64)
		bold, _ = m["bold"].(bool)
	}
	if recolourText(ctx, text, surface, TextContrastThreshold(size, bold)) {
		if data, err := json.Marshal(text); err == nil {
			shape.Text = data
		}
	}
}

// darkReplacement returns the dark counterpart of a paper-coloured derived
// surface. replaced is false for a fill that is not one (a solid accent, a
// dark tone) or whose replacement cannot be resolved.
func darkReplacement(ctx ExpandContext, page svggen.Color, tone fillTone, eff svggen.Color) (fillTone, bool) {
	if (tone.Color == "bg1" || tone.Color == "bg2") && tone.LumMod == 0 && tone.LumOff == 0 && tone.Tint == 0 && tone.Shade == 0 {
		return ctx.darkSurface(page, 0.08), true // the page colour as a card
	}
	if eff.Luminance() < paperSurfaceLuminance {
		return tone, false
	}
	_, _, lightness := toHSL(eff)
	modified := tone.LumMod != 0 || tone.LumOff != 0 || tone.Tint != 0 || tone.Shade != 0
	base, bok := resolveThemeColor(ctx, tone.Color)
	if !bok {
		return tone, false
	}
	if neutralBases[tone.Color] || chroma(base) <= nearBlackChroma {
		step := 0.12
		if eff.Luminance() >= 0.85 {
			step = 0.08
		}
		return ctx.darkSurface(page, step), true
	}
	if !modified && lightness < paleSurfaceLightness {
		return tone, false // a light brand accent at full strength is the author's
	}
	// A tonal tint of an accent: its deep shade keeps the hue.
	for _, mod := range []int{40000, 55000, 70000} {
		deep := fillTone{Color: tone.Color, LumMod: mod}
		if isHexColor(tone.Color) {
			deep = fillTone{Color: applyLumModOff(base, mod, 0).Hex()}
		}
		c, ok := effectiveFillColor(ctx, deep)
		if !ok {
			c = applyLumModOff(base, mod, 0)
		}
		if c.ContrastWith(page) >= 1.3 || mod == 70000 {
			return deep, true
		}
	}
	return tone, false
}

// pageFillColor is effectiveFillColor for a surface on a dark page: a
// translucent panel composites over the page, not over white paper.
func pageFillColor(ctx ExpandContext, page svggen.Color, tone fillTone) (svggen.Color, bool) {
	if tone.Alpha > 0 && tone.Alpha < 100 {
		c, ok := resolveThemeColor(ctx, tone.Color)
		if !ok {
			return svggen.Color{}, false
		}
		// Alpha composites in sRGB, as the renderers do it.
		a := tone.Alpha / 100
		mix := func(under, over uint8) uint8 { return uint8(math.Round(float64(under)*(1-a) + float64(over)*a)) }
		return svggen.Color{R: mix(page.R, c.R), G: mix(page.G, c.G), B: mix(page.B, c.B), A: 1}, true
	}
	return effectiveFillColor(ctx, tone)
}

// quietStructure replaces a structural dk2 / lt2 panel that carries text when
// that theme slot is a saturated colour: on a dark page it is a slab of an
// accent the exhibit does not mean, so it becomes a stronger step of the page
// (go-slide-creator-2dy9q). Accent fills and quiet dark slots are kept.
func quietStructure(ctx ExpandContext, page svggen.Color, tone fillTone) (fillTone, bool) {
	switch tone.Color {
	case "dk2", "tx2", "lt2", "bg2":
	default:
		return tone, false
	}
	base, ok := resolveThemeColor(ctx, tone.Color)
	if !ok || chroma(base) <= saturatedChroma {
		return tone, false
	}
	return ctx.darkSurface(page, 0.16), true
}

// inkFill reports whether tone is the dark ink (dk1 / dk2) itself, unmodified
// but for alpha: a rule or marker, not a surface.
func inkFill(tone fillTone) bool {
	switch tone.Color {
	case "dk1", "tx1", "dk2", "tx2":
		return tone.LumMod == 0 && tone.LumOff == 0 && tone.Tint == 0 && tone.Shade == 0
	}
	return false
}

// recolourLine turns a dk1 / dk2 stroke into lt1 on a dark page.
func recolourLine(shape *jsonschema.ShapeSpecInput) {
	if len(shape.Line) == 0 {
		return
	}
	var line map[string]any
	if json.Unmarshal(shape.Line, &line) != nil {
		return
	}
	c, _ := line["color"].(string)
	switch strings.ToLower(c) {
	case "dk1", "tx1", "dk2", "tx2":
		line["color"] = "lt1"
		if data, err := json.Marshal(line); err == nil {
			shape.Line = data
		}
	}
}

// recolourText rewrites every "color" in a text object that misses minContrast
// on surface.
func recolourText(ctx ExpandContext, node any, surface svggen.Color, minContrast float64) bool {
	changed := false
	switch v := node.(type) {
	case map[string]any:
		// A run with no colour of its own is written in the grid's default ink
		// (dk1), which the page can swallow as well as any named one.
		_, hasContent := v["content"].(string)
		if c, ok := v["color"].(string); ok || (hasContent && v["color"] == nil) {
			if !ok {
				c = "dk1"
			}
			changed = recolourInk(ctx, v, c, surface, minContrast)
		} else if m, ok := v["color"].(map[string]any); ok {
			if c, ok := m["color"].(string); ok {
				changed = recolourInk(ctx, m, c, surface, minContrast)
			}
		}
		for k, child := range v {
			if k != "color" && recolourText(ctx, child, surface, minContrast) {
				changed = true
			}
		}
	case []any:
		for _, child := range v {
			if recolourText(ctx, child, surface, minContrast) {
				changed = true
			}
		}
	}
	return changed
}

// recolourInk sets holder's "color" to the ink that reads on surface when the
// theme colour c misses minContrast there, and reports whether it did.
func recolourInk(ctx ExpandContext, holder map[string]any, c string, surface svggen.Color, minContrast float64) bool {
	ink, ok := resolveThemeColor(ctx, c)
	if !ok || ink.ContrastWith(surface) >= minContrast {
		return false
	}
	repl := inkOnSurface(ctx, c, surface, minContrast)
	if repl == c {
		return false
	}
	holder["color"] = repl
	return true
}

// inkOnSurface is the replacement for ink c on surface: a brand accent steps to
// the next theme accent that reads, any other colour to the first theme ink
// that does, and failing both the better of lt1 / dk1.
func inkOnSurface(ctx ExpandContext, c string, surface svggen.Color, minContrast float64) string {
	if strings.HasPrefix(strings.ToLower(c), "accent") {
		for _, name := range canvasPool {
			if !strings.HasPrefix(name, "accent") || name == c {
				continue
			}
			if col, ok := resolveThemeColor(ctx, name); ok && col.ContrastWith(surface) >= minContrast {
				return name
			}
		}
	}
	best, bestRatio := c, 0.0
	for _, name := range []string{"lt1", "dk1"} {
		col, ok := resolveThemeColor(ctx, name)
		if !ok {
			continue
		}
		ratio := col.ContrastWith(surface)
		if ratio >= minContrast {
			return name
		}
		if ratio > bestRatio {
			best, bestRatio = name, ratio
		}
	}
	return best
}

// contentSpan is the vertical extent of the slide's content frame as fractions
// of the slide height, 0..1 when unknown.
func (c ExpandContext) contentSpan() (float64, float64) {
	z := c.ContentZone
	if z == nil || c.SlideHeight <= 0 || z.FooterTop <= z.ContentTop {
		return 0, 1
	}
	return float64(z.ContentTop) / float64(c.SlideHeight), float64(z.FooterTop) / float64(c.SlideHeight)
}

// bandsPage is the lightest tone of the bands that overlap [y0, y1].
func bandsPage(bands []types.BackgroundBand, y0, y1 float64) (svggen.Color, bool) {
	var page svggen.Color
	found := false
	for _, b := range bands {
		if b.Y1 <= y0 || b.Y0 >= y1 {
			continue
		}
		col, err := svggen.ParseColor(b.Light)
		if err != nil {
			continue
		}
		if !found || col.Luminance() > page.Luminance() {
			page, found = col, true
		}
	}
	return page, found
}
