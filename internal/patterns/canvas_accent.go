package patterns

import "strings"

// Exhibit colours against the slide's own background (go-slide-creator-3ga7n).
//
// The primary fill is chosen for white text on it (PrimaryFillCandidates), a
// test that knows the theme but not the layout the slide is drawn on. On a
// dark layout the navy accent, and the dark structural tone, are then navy on
// navy: delta bars and ribbons that vanish. When the layout's solid
// background is known (ExpandContext.CanvasHex) a default fill that does not
// stand off it by canvasMinContrast gives way to the first theme colour that
// does; the contrast pass already flips the ink on it. An accent the author
// names is never replaced.

// canvasMinContrast is the contrast a solid exhibit fill needs against the
// page to read as a shape (WCAG 1.4.11 non-text contrast).
const canvasMinContrast = 3.0

// canvasLightLuminance is the relative luminance from which the page counts as
// paper: fills on it are never swapped for want of contrast with it.
const canvasLightLuminance = 0.4

// canvasPool is the order a replacement is looked for: the template's accents
// in slot order, then the light and dark scheme colours.
var canvasPool = []string{"accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "lt1", "dk1"}

// canvasTone is the slide background as a tone, false when it is unknown.
func (c ExpandContext) canvasTone() (fillTone, bool) {
	hex := strings.TrimSpace(c.CanvasHex)
	if hex == "" {
		return fillTone{}, false
	}
	if !strings.HasPrefix(hex, "#") {
		hex = "#" + hex
	}
	return fillTone{Color: hex}, true
}

// readsOnCanvas reports whether tone stands off the slide background. It is
// true when the background, or the tone, cannot be measured.
func (c ExpandContext) readsOnCanvas(tone fillTone) bool {
	canvas, ok := c.canvasTone()
	if !ok {
		return true
	}
	// On paper a light brand fill is still the brand: gold on white is 1.5:1
	// and is what the template's own accents look like on it. Only a dark
	// page makes a fill vanish into it (go-slide-creator-saxwr, iowa-32).
	if bg, ok := resolveThemeColor(c, canvas.Color); ok && bg.Luminance() >= canvasLightLuminance {
		return true
	}
	ratio, ok := fillContrast(c, tone, canvas)
	return !ok || ratio >= canvasMinContrast
}

// onCanvasAccent returns accent, or the first theme colour that reads on the
// slide background when accent does not.
func (c ExpandContext) onCanvasAccent(accent string) string {
	if c.readsOnCanvas(fillTone{Color: accent}) {
		return accent
	}
	for _, name := range canvasPool {
		// A default colour never steps onto a semantic one: a figure in the
		// template's "negative" accent reads as bad news, one in "positive" as
		// a gain nobody claimed (go-slide-creator-ujjgn).
		if !c.isSemanticAccent(name) && c.readsOnCanvas(fillTone{Color: name}) {
			return name
		}
	}
	return accent
}

// isSemanticAccent reports a colour the template declares as its negative or
// positive accent.
func (c ExpandContext) isSemanticAccent(name string) bool {
	for _, role := range []string{"negative", "positive"} {
		if (c.Metadata != nil && c.Metadata.SemanticAccents[role] == name) || c.Theme.SemanticAccents[role] == name {
			return true
		}
	}
	return false
}

// onCanvas is onCanvasAccent for a tone with modifiers: a tone that already
// reads is kept as it is.
func (c ExpandContext) onCanvas(tone fillTone) fillTone {
	if c.readsOnCanvas(tone) {
		return tone
	}
	if name := c.onCanvasAccent(tone.Color); name != tone.Color {
		return fillTone{Color: name}
	}
	return tone
}

// symbolInkOn is the ink of a Harvey ball drawn on tone: preferred, or the
// first theme ink that reads on it. A "none" tone is the slide's own
// background, so on a dark layout the ball is drawn in a light ink instead of
// black on navy (go-slide-creator-saxwr). Without a known background the
// preferred ink is kept.
func (c ExpandContext) symbolInkOn(tone fillTone, preferred string) string {
	surface := tone
	if tone.Color == "" || tone.Color == "none" {
		var ok bool
		if surface, ok = c.canvasTone(); !ok {
			return preferred
		}
	}
	for _, cand := range []string{preferred, "dk2", "dk1", "lt1"} {
		ratio, ok := fillContrast(c, fillTone{Color: cand}, surface)
		if !ok {
			return preferred
		}
		if ratio >= 4.5 {
			return cand
		}
	}
	return preferred
}
