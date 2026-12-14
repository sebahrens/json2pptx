package textfit

import (
	"strings"

	"github.com/sebahrens/json2pptx/svggen/fontcache"
)

// AtomicTokenWidthPct is the share of an available width a token that must
// never break — a KPI value such as "$4.2M", a single label word such as
// "PRODUCTION" — may occupy when its measured face is a stand-in for the
// template font. A substitute's metrics are a guess: modern-yellow's "Segoe
// UI" measures as Arial here, while LibreOffice draws it with a face ~20%
// wider, so a token measured to fit edge-to-edge renders as "$4.2" / "M" or
// "PRODUCTI" / "ON" (go-slide-creator-b7qqg.14 / .15).
const AtomicTokenWidthPct = 80

// FontSubstituted reports whether the measurer lacks the named face and would
// measure it with a stand-in. An unnamed face is not a stand-in; a family with
// an exact metric twin (Arial -> Liberation Sans, Calibri -> Carlito, in any
// case) is measured exactly, so neither is substituted (go-slide-creator-98hz8).
func FontSubstituted(name string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	_, _, substituted := fontcache.Resolve(name, "")
	return substituted
}

// StandInMarginPct is the share (percent) of a title's width a measurement in a
// stand-in face withholds: the substitute's metrics are a guess, and a guess a
// few percent narrow puts the text on a second line. 10 for a sans family,
// more for a monospace one, or the family's margin_pct (font_map).
func StandInMarginPct(fontName string) int { return fontcache.StandInMarginPct(fontName) }

// StandInTokenWidthPct is TokenWidthPct for a caller that has already decided
// the face is a stand-in (it gates on fontcache.HostIndependent, whatever the
// host happens to have installed).
func StandInTokenWidthPct(fontName string) int {
	return 100 - 2*fontcache.StandInMarginPct(fontName)
}

// TokenWidthPct is the share (percent) of an available width a must-not-break
// token may occupy when measured in fontName: 100 for an exact face, else the
// default AtomicTokenWidthPct narrowed or widened by the family's margin (twice
// the width reserve a stand-in keeps; a monospace or margin_pct family keeps
// more, go-slide-creator-a5aoi).
func TokenWidthPct(fontName string) int {
	if !FontSubstituted(fontName) {
		return 100
	}
	return StandInTokenWidthPct(fontName)
}

// AtomicTokenWidthPt returns the width (points) a must-not-break token may be
// measured against: widthPt itself for an available face, TokenWidthPct of it
// for a substituted one.
func AtomicTokenWidthPt(fontName string, widthPt float64) float64 {
	return widthPt * float64(TokenWidthPct(fontName)) / 100
}
