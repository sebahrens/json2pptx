package patterns

import (
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// The generator draws native diagrams (frameworks, panels, nine-box, value
// chains, tables) as OOXML without a shape grid. DarkCanvas is the door those
// writers use to apply the same dark-page rules ApplyCanvasColours applies to
// a pattern, so one deck follows one rule (go-slide-creator-0q0io).

// SurfaceTone is a solid fill as the OOXML writer states it: a scheme name or
// hex and the colour modifiers (thousandths of a percent).
type SurfaceTone struct {
	Color                       string
	LumMod, LumOff, Tint, Shade int
	// Alpha is the opacity in percent; 0 is opaque.
	Alpha float64
}

func (t SurfaceTone) tone() fillTone {
	return fillTone{Color: t.Color, LumMod: t.LumMod, LumOff: t.LumOff, Tint: t.Tint, Shade: t.Shade, Alpha: t.Alpha}
}

// DarkCanvas re-resolves surfaces and ink for a page that is dark.
type DarkCanvas struct {
	ctx  ExpandContext
	page svggen.Color
}

// NewDarkCanvas returns the dark-page rules for a layout with the given theme,
// colour map and solid background ("" when the background is a gradient or a
// picture). ok is false when the page is not dark, so a caller leaves every
// light template untouched.
func NewDarkCanvas(colors []types.ThemeColor, colorMap map[string]string, canvasHex string, bands ...types.BackgroundBand) (*DarkCanvas, bool) {
	ctx := ExpandContext{Theme: types.ThemeInfo{Colors: colors, ColorMap: colorMap}, CanvasHex: canvasHex, CanvasBands: bands}
	if len(colors) == 0 {
		return nil, false
	}
	page, dark := ctx.darkCanvas()
	if !dark {
		return nil, false
	}
	return &DarkCanvas{ctx: ctx, page: page}, true
}

// Page is the colour of the page.
func (d *DarkCanvas) Page() svggen.Color { return d.page }

// Resolve returns the colour a viewer sees for t.
func (d *DarkCanvas) Resolve(t SurfaceTone) (svggen.Color, bool) {
	return pageFillColor(d.ctx, d.page, t.tone())
}

// Surface returns the dark counterpart of a paper-coloured surface, or t and
// false when t is not one (a dark tone, a saturated brand accent). A rule
// drawn in the page's own ink (no text, dk1 / dk2) turns lt1.
func (d *DarkCanvas) Surface(t SurfaceTone, hasText bool) (SurfaceTone, bool) {
	eff, ok := d.Resolve(t)
	if !ok {
		return t, false
	}
	if repl, replaced := darkReplacement(d.ctx, d.page, t.tone(), eff); replaced {
		return SurfaceTone{Color: repl.Color, LumMod: repl.LumMod, LumOff: repl.LumOff, Tint: repl.Tint, Shade: repl.Shade, Alpha: repl.Alpha}, true
	}
	if hasText {
		if repl, replaced := quietStructure(d.ctx, d.page, t.tone()); replaced {
			return SurfaceTone{Color: repl.Color, LumMod: repl.LumMod, LumOff: repl.LumOff, Alpha: repl.Alpha}, true
		}
	}
	if !hasText && inkFill(t.tone()) {
		return SurfaceTone{Color: "lt1"}, true
	}
	return t, false
}

// InkOn returns the ink that replaces c on surface, or "" when c already
// reads there (pt is the text size, bold its weight).
func (d *DarkCanvas) InkOn(c string, surface svggen.Color, pt float64, bold bool) string {
	min := TextContrastThreshold(pt, bold)
	ink, ok := resolveThemeColor(d.ctx, c)
	if !ok || ink.ContrastWith(surface) >= min {
		return ""
	}
	if repl := inkOnSurface(d.ctx, c, surface, min); repl != c {
		return repl
	}
	return ""
}

// ResolveInk returns the colour a viewer sees for a scheme name or hex.
func (d *DarkCanvas) ResolveInk(c string) (svggen.Color, bool) { return resolveThemeColor(d.ctx, c) }

// DarkCanvasApplies reports whether ctx describes a dark page, so a caller can
// skip copying a grid the rules would leave alone.
func DarkCanvasApplies(ctx ExpandContext) bool {
	if len(ctx.Theme.Colors) == 0 {
		return false
	}
	_, dark := ctx.darkCanvas()
	return dark
}
