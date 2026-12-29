package generator

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

const (
	// chromeDefaultScheme is the scheme color footer and page-number runs are
	// emitted in when nothing overrides them.
	chromeDefaultScheme = "tx1"
	// chromeSwapSource labels contrast swaps made on deck chrome, so a
	// contrast_autofixed finding says which surface moved.
	chromeSwapSource = "chrome"
)

// chromeSwapPath is the JSON pointer a chrome contrast swap is reported at.
func chromeSwapPath(slideIndex int) string {
	return slidepath.SlideField(slideIndex, "chrome")
}

// Chrome contrast (go-slide-creator-hln7).
//
// Deck chrome — the footer line and the page number — is injected as literal
// <a:schemeClr val="tx1"/>, which is wrong for a layout that inverts its color
// map: a designer template's section divider paints its background with tx1 under
// <a:overrideClrMapping tx1="lt1" .../>, so background and chrome would both
// resolve to lt1. The layout's override is therefore applied wherever a scheme
// color is resolved, and the chrome color is chosen (and contrast-checked)
// against the background the slide will actually show.

// resolveSchemeColorMapped resolves a scheme color to hex the way the renderer
// will: through the layout's color map override first, then the theme.
func resolveSchemeColorMapped(scheme string, override map[string]string, themeColors []types.ThemeColor) string {
	hex, _ := types.ThemeColorHex(scheme, themeColors, override)
	return hex
}

// chromeVerdict is what the contrast check concluded for one layout's chrome.
type chromeVerdict struct {
	// hex is the color to pin chrome to; empty means leave it inheriting
	// schemeClr tx1.
	hex string
	// swap is the contrast_autofixed record for the change, nil when nothing
	// changed.
	swap *ContrastSwap
	// unfixable reports that the default is unreadable and nothing in the
	// template's palette reads better. Surfaced as a warning rather than a swap:
	// claiming an auto-fix that did not happen is worse than saying so.
	unfixable bool
	// ratio and bgHex describe the unreadable combination, for that warning.
	ratio float64
	bgHex string
}

// chromeTextColor picks the color deck chrome should be drawn in on a layout.
//
// The verdict is empty when the default (schemeClr tx1) already clears WCAG AA
// against the layout background — the overwhelmingly common case, left untouched
// so chrome keeps inheriting the template's palette.
//
// The background is the canvas the layout shows — a full-bleed rectangle, the
// layout's <p:bg>, then the master's — resolved by template.ResolveCanvas like
// the contrast pass; a canvas that is a gradient, photo or otherwise unknown
// makes no verdict (go-slide-creator-6td35).
func chromeTextColor(layoutXML, masterXML []byte, themeColors []types.ThemeColor, slideW, slideH int64, slideIndex int) chromeVerdict {
	return chromeTextColorInks(layoutXML, masterXML, themeColors, slideW, slideH, slideIndex, nil)
}

// chromeTextColorInks is chromeTextColor for a layout whose footer placeholders
// declare their own text colours (go-slide-creator-ruub9): the colours the
// chrome will be drawn in are the ones checked, not the default tx1. The first
// declared ink that fails decides; no declared ink checks the default.
func chromeTextColorInks(layoutXML, masterXML []byte, themeColors []types.ThemeColor, slideW, slideH int64, slideIndex int, inks []footerInk) chromeVerdict {
	return chromeTextColorOver(layoutXML, masterXML, themeColors, slideW, slideH, slideIndex, inks, nil)
}

// chromeBackgroundHex is the colour the footer slot sits on: the band or shape
// the layout or master draws behind its frame when there is one (a black
// footer strip on a white page), else the page canvas. "" when unknown.
func chromeBackgroundHex(layoutXML, masterXML []byte, themeColors []types.ThemeColor, slideW, slideH int64, slot *transformXML) string {
	if slot == nil || slot.Extent.CX <= 0 {
		return inheritedTemplateBackgroundHex(layoutXML, masterXML, themeColors, slideW, slideH)
	}
	canvas := template.ResolveCanvasUnder(layoutXML, masterXML, slideW, slideH, slot.Offset.X, slot.Offset.Y, slot.Extent.CX, slot.Extent.CY)
	if canvas.Kind == template.BackgroundSolid {
		return template.ResolveBackgroundRefHexWithMods(canvas.Ref, canvas.Mods, themeColors)
	}
	return ""
}

// chromeTextColorOver is chromeTextColorInks judged against what the slot sits
// on (a band behind the footer), not the page behind it.
func chromeTextColorOver(layoutXML, masterXML []byte, themeColors []types.ThemeColor, slideW, slideH int64, slideIndex int, inks []footerInk, slot *transformXML) chromeVerdict {
	bgHex := chromeBackgroundHex(layoutXML, masterXML, themeColors, slideW, slideH, slot)
	if bgHex == "" && slot != nil {
		ground := template.NewGround(layoutXML, masterXML, "", "", nil, themeColors, slideW, slideH)
		if tone, ok := ground.Under(slot.Offset.X, slot.Offset.Y, slot.Extent.CX, slot.Extent.CY); ok {
			bgHex = tone.Color.Hex()
		}
	}
	override := template.ParseLayoutColorMapOverride(layoutXML)
	if len(inks) == 0 {
		inks = []footerInk{{}}
	}
	var verdict chromeVerdict
	for _, ink := range inks {
		verdict = chromeColorVerdict(bgHex, inkHex(ink, override, themeColors), themeColors, slideIndex)
		if verdict.hex != "" || verdict.unfixable {
			return verdict
		}
	}
	return verdict
}

// inkHex resolves a footer ink to hex through the layout's colour map; the
// zero ink is the default chrome scheme colour.
func inkHex(ink footerInk, override map[string]string, themeColors []types.ThemeColor) string {
	switch {
	case ink.hex != "":
		return "#" + ink.hex
	case ink.scheme != "":
		return resolveSchemeColorMapped(ink.scheme, override, themeColors)
	}
	return resolveSchemeColorMapped(chromeDefaultScheme, override, themeColors)
}

// footerInksOf lists the distinct text colours a layout's footer slots declare,
// in dt, ftr, sldNum order.
func footerInksOf(positions map[string]*transformXML) []footerInk {
	var inks []footerInk
	for _, key := range []string{"type:dt", "type:ftr", "type:sldNum"} {
		pos := positions[key]
		if pos == nil || pos.ink == (footerInk{}) || slices.Contains(inks, pos.ink) {
			continue
		}
		inks = append(inks, pos.ink)
	}
	return inks
}

// PredictChromeContrast exposes the renderer's exact chrome decision to
// preflight. Empty backgrounds or unresolved colors make no prediction.
func PredictChromeContrast(backgroundHex, defaultHex string, themeColors []types.ThemeColor, slideIndex int) *ContrastSwap {
	return chromeColorVerdict(backgroundHex, defaultHex, themeColors, slideIndex).swap
}

// PredictLayoutChromeContrast is PredictChromeContrast for a layout of a
// readable template file, decided the way generation decides it: the colour
// is judged against what the footer slot sits on (a band behind it, else the
// page, as template.ResolveCanvasUnder resolves it), in the inks the layout's
// own footer placeholders declare. A layout whose footer is its own
// placeholders, or none, gets no engine chrome and so no prediction. ok is
// false when the file cannot be read, and the caller keeps the page-level
// PredictChromeContrast. The swap is reported for slide 0.
func PredictLayoutChromeContrast(layout *types.LayoutMetadata, themeColors []types.ThemeColor) (swap *ContrastSwap, ok bool) {
	if layout == nil || layout.TemplatePath == "" || layout.ID == "" {
		return nil, false
	}
	probe, closeProbe := openFooterProbe(layout.TemplatePath, layout.SlideWidth, layout.SlideHeight)
	defer closeProbe()
	if !probe.holdsLayout(layout.ID) {
		return nil, false
	}
	if probe.footerOwnsPlaceholders(layout.ID) {
		return nil, true
	}
	layoutData, err := probe.readLayoutFile(layout.ID)
	if err != nil {
		return nil, false
	}
	positions := probe.getFooterPositionsForLayout(layout.ID)
	verdict := chromeTextColorOver(layoutData, probe.masterXMLForLayout(layout.ID), themeColors, layout.SlideWidth, layout.SlideHeight, 0, footerInksOf(positions), footerSlotOf(positions))
	return verdict.swap, true
}

// footerSlotOf is the footer slot chrome contrast is judged at: the footer
// text box, else the date, else the slide number.
func footerSlotOf(positions map[string]*transformXML) *transformXML {
	for _, key := range []string{"type:ftr", "type:dt", "type:sldNum"} {
		if slot := positions[key]; slot != nil {
			return slot
		}
	}
	return nil
}

func chromeColorVerdict(bgHex, defaultHex string, themeColors []types.ThemeColor, slideIndex int) chromeVerdict {
	if bgHex == "" {
		return chromeVerdict{} // unknown background: leave chrome alone rather than guess
	}
	bg, err := svggen.ParseColor(bgHex)
	if err != nil {
		return chromeVerdict{}
	}

	if defaultHex == "" {
		return chromeVerdict{}
	}
	current, err := svggen.ParseColor(defaultHex)
	if err != nil {
		return chromeVerdict{}
	}

	before := current.ContrastWith(bg)
	if before >= svggen.WCAGAANormal {
		return chromeVerdict{}
	}

	pick := pickThemeTextColor(bg, themeColors, svggen.WCAGAANormal)
	after := pick.Color.ContrastWith(bg)
	if after <= before {
		return chromeVerdict{unfixable: true, ratio: before, bgHex: strings.ToUpper(bg.Hex())}
	}
	return chromeVerdict{
		hex: pick.Hex,
		swap: &ContrastSwap{
			OriginalColor:   strings.ToUpper(current.Hex()),
			ReplacedColor:   pick.Hex,
			BackgroundColor: strings.ToUpper(bg.Hex()),
			RatioBefore:     before,
			RatioAfter:      after,
			SlideIndex:      slideIndex,
			Path:            chromeSwapPath(slideIndex),
			Source:          chromeSwapSource,
		},
	}
}

// chromeTextColorForLayout resolves the chrome color for one slide's layout,
// recording a contrast swap when the default would be unreadable. Layouts are
// resolved repeatedly across a deck, so the answer is memoized per layout.
//
// Returns "" to mean "leave chrome inheriting schemeClr tx1".
func (ctx *singlePassContext) chromeTextColorForLayout(layoutID string, slideIndex int) string {
	if layoutID == "" {
		return ""
	}
	verdict := ctx.chromeVerdictForLayout(layoutID, slideIndex)
	switch {
	case verdict.swap != nil:
		// Every slide that shows the chrome gets its own finding: the decision is
		// per-layout but the evidence an agent reads is per-slide.
		swap := *verdict.swap
		swap.SlideIndex = slideIndex
		swap.Path = chromeSwapPath(slideIndex)
		ctx.contrastSwaps = append(ctx.contrastSwaps, swap)
	case verdict.unfixable:
		ctx.warnings = append(ctx.warnings, fmt.Sprintf(
			"slide %d: footer/page-number chrome is unreadable on layout %q (ratio %.1f against %s) and no template color reads better; set chrome text explicitly or use a different layout",
			slideIndex+1, layoutID, verdict.ratio, verdict.bgHex))
	}
	return verdict.hex
}

// chromeVerdictForLayout is the memoized chrome-contrast verdict of a layout,
// without recording anything.
func (ctx *singlePassContext) chromeVerdictForLayout(layoutID string, slideIndex int) chromeVerdict {
	if layoutID == "" {
		return chromeVerdict{}
	}
	if ctx.chromeColorCache == nil {
		ctx.chromeColorCache = map[string]chromeVerdict{}
	}
	verdict, ok := ctx.chromeColorCache[layoutID]
	if !ok {
		layoutData, err := ctx.readLayoutFile(layoutID)
		if err != nil {
			ctx.chromeColorCache[layoutID] = chromeVerdict{}
			return chromeVerdict{}
		}
		positions := ctx.getFooterPositionsForLayout(layoutID)
		verdict = chromeTextColorOver(layoutData, ctx.masterXMLForLayout(layoutID), ctx.themeForLayout(layoutID).colors, ctx.slideWidth, ctx.slideHeight, slideIndex, footerInksOf(positions), footerSlotOf(positions))
		ctx.chromeColorCache[layoutID] = verdict
	}
	return verdict
}
