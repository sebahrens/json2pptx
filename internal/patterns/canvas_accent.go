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
		if c.readsOnCanvas(fillTone{Color: name}) {
			return name
		}
	}
	return accent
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
