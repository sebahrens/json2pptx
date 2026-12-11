package generator

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Slide backgrounds (go-slide-creator-uy5s).
//
// A slide could only set a background IMAGE. The standard "one dark slide in a
// light deck" — a statement, a section break, a pull quote — had to be faked
// with a full-bleed shape_grid cell, which then fought the layout's own title
// placeholder for the same space. And an image background had no scrim, so a
// hero photo rendered the template's dark title text over whatever the photo
// happened to be: the contrast auto-fixer reads a layout's solid fill, and an
// image has no colour to read.

// defaultOverlayColor is the scrim colour when the author names none. dk1 is
// the template's own ink colour, so the scrim sits in the template's palette
// rather than introducing a foreign black.
const defaultOverlayColor = "dk1"

// defaultOverlayAlpha is the scrim opacity when the author gives none. 0.45
// darkens a photo enough for white text to clear WCAG AA on most images
// without hiding the picture.
const defaultOverlayAlpha = 0.45

// backgroundSolidFillXML renders a <p:bg> solid fill for a slide background
// colour. The colour is a scheme name (emitted as <a:schemeClr> so it follows
// the template's theme) or a hex value.
func backgroundSolidFillXML(color string) string {
	if color == "" {
		return ""
	}
	trimmed := strings.TrimPrefix(color, "#")
	if pptx.SchemeColorNames[trimmed] {
		return `<p:bg><p:bgPr><a:solidFill><a:schemeClr val="` + trimmed + `"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>`
	}
	return `<p:bg><p:bgPr><a:solidFill><a:srgbClr val="` + strings.ToUpper(trimmed) + `"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>`
}

// insertBackgroundColor injects a solid-fill <p:bg> before <p:spTree>, the same
// slot insertBackgroundImage uses. A slide that sets both gets the image, which
// paints over the fill anyway.
func insertBackgroundColor(slideData []byte, color string) []byte {
	bgXML := backgroundSolidFillXML(color)
	if bgXML == "" {
		return slideData
	}
	return insertBeforeSpTree(slideData, bgXML)
}

// insertBeforeSpTree splits the slide at <p:spTree> and injects xml ahead of it.
func insertBeforeSpTree(slideData []byte, xmlFragment string) []byte {
	for _, marker := range [][]byte{[]byte("<p:spTree>"), []byte("<p:spTree ")} {
		if pos := bytes.Index(slideData, marker); pos != -1 {
			result := make([]byte, 0, len(slideData)+len(xmlFragment))
			result = append(result, slideData[:pos]...)
			result = append(result, xmlFragment...)
			result = append(result, slideData[pos:]...)
			return result
		}
	}
	return slideData
}

// backgroundScrimXML renders the full-bleed scrim rectangle for a background
// overlay. It is a normal shape, inserted at the START of the shape tree so it
// paints above the background (which lives in <p:bg>, outside the tree) and
// below every placeholder, grid cell and picture on the slide.
func backgroundScrimXML(overlay *BackgroundOverlay, slideWidth, slideHeight int64, id uint32) ([]byte, error) {
	if overlay == nil {
		return nil, nil
	}
	color := overlay.Color
	if color == "" {
		color = defaultOverlayColor
	}
	alpha := overlay.Alpha
	if alpha <= 0 {
		alpha = defaultOverlayAlpha
	}
	xml, err := shapegrid.GenerateImageOverlayXML(
		&shapegrid.OverlaySpec{Color: color, Alpha: alpha},
		id,
		pptx.RectEmu{X: 0, Y: 0, CX: slideWidth, CY: slideHeight},
	)
	if err != nil {
		return nil, fmt.Errorf("background overlay: %w", err)
	}
	return xml, nil
}

// effectiveSlideBackgroundHex returns the colour text contrast should be judged
// against for a slide: its own background colour when it sets one, otherwise
// the scrim colour when it dims a photo, otherwise "" so the caller falls back
// to the layout's fill. A scheme name is resolved through the theme, because
// the contrast check compares luminance, not names.
func effectiveSlideBackgroundHex(bg *BackgroundImage, themeColors []types.ThemeColor) string {
	if bg == nil {
		return ""
	}
	// An opaque-enough scrim decides what the text sits on, not the photo.
	if bg.Overlay != nil {
		alpha := bg.Overlay.Alpha
		if alpha <= 0 {
			alpha = defaultOverlayAlpha
		}
		if alpha >= scrimOpaqueEnough {
			if hex := resolveBackgroundHex(bg.Overlay.Color, themeColors); hex != "" {
				return hex
			}
			return resolveBackgroundHex(defaultOverlayColor, themeColors)
		}
	}
	// A photo with no scrim (or a barely-there one) has no single colour: the
	// caller reports TEXT_OVER_IMAGE_UNVERIFIED rather than guessing one.
	if bg.Path != "" && bg.Overlay == nil {
		return ""
	}
	return resolveBackgroundHex(bg.Color, themeColors)
}

// effectiveGridSlideBackgroundHex resolves what a transparent shape-grid cell
// actually sits on. A photograph without a sufficiently opaque scrim has no
// single measurable color, so the contrast pass must leave it unguessed.
func effectiveGridSlideBackgroundHex(bg *BackgroundImage, layoutXML, masterXML []byte, themeColors []types.ThemeColor) string {
	inherited, unknown := inheritedTemplateBackground(layoutXML, masterXML, themeColors)
	return EffectiveGridBackgroundHexKnown(bg, inherited, unknown, themeColors)
}

// inheritedTemplateBackgroundHex resolves a layout's solid background or, when
// absent, its master's. Text and transparent grid cells must measure against
// the same visible canvas.
func inheritedTemplateBackgroundHex(layoutXML, masterXML []byte, themeColors []types.ThemeColor) string {
	hex, _ := inheritedTemplateBackground(layoutXML, masterXML, themeColors)
	return hex
}

// inheritedTemplateBackground is inheritedTemplateBackgroundHex plus whether the
// canvas is unknown: the layout (or, when it declares none, its master) paints a
// gradient, photo or other non-solid fill. An unknown canvas yields "" and must
// not fall through to the master's colour. The master's background is read
// through the colour map the slide renders with (the layout's clrMapOvr, else
// the master's own clrMap).
func inheritedTemplateBackground(layoutXML, masterXML []byte, themeColors []types.ThemeColor) (string, bool) {
	clrMap := template.EffectiveColorMap(layoutXML, masterXML)
	for _, xml := range [][]byte{layoutXML, masterXML} {
		switch template.LayoutBackgroundDeclaration(xml) {
		case template.BackgroundUnknown:
			return "", true
		case template.BackgroundSolid:
			ref := template.ResolveBackgroundRefMapped(xml, clrMap)
			return template.ResolveBackgroundRefHexWithMods(ref, template.ResolveLayoutBackgroundModifiers(xml), themeColors), false
		}
	}
	return "", false
}

// EffectiveGridBackgroundHex is shared by generate and validate for
// transparent shape-grid cells. inheritedHex is the selected layout/master
// background when known; a weakly scrimmed photo remains indeterminate.
func EffectiveGridBackgroundHex(bg *BackgroundImage, inheritedHex string, themeColors []types.ThemeColor) string {
	return EffectiveGridBackgroundHexKnown(bg, inheritedHex, false, themeColors)
}

// EffectiveGridBackgroundHexKnown is EffectiveGridBackgroundHex with the
// layout's unknown-canvas flag: a gradient or photo layout leaves the grid
// background indeterminate ("") instead of assuming the theme's lt1.
func EffectiveGridBackgroundHexKnown(bg *BackgroundImage, inheritedHex string, inheritedUnknown bool, themeColors []types.ThemeColor) string {
	if bg != nil && bg.Path != "" {
		if bg.Overlay == nil {
			return ""
		}
		alpha := bg.Overlay.Alpha
		if alpha <= 0 {
			alpha = defaultOverlayAlpha
		}
		if alpha < scrimOpaqueEnough {
			return ""
		}
	}
	if hex := effectiveSlideBackgroundHex(bg, themeColors); hex != "" {
		return hex
	}
	if inheritedUnknown {
		return ""
	}
	if inheritedHex != "" {
		return inheritedHex
	}
	if hex := resolveSchemeColorToHex("lt1", themeColors); hex != "" {
		return hex
	}
	return "#FFFFFF"
}

// scrimOpaqueEnough is the alpha above which the scrim, not the image, decides
// the text's background. Below it the photo still shows through enough that a
// contrast verdict computed from the scrim colour would be a guess.
const scrimOpaqueEnough = 0.35

// resolveBackgroundHex turns a background colour — a scheme name or a hex
// value, with or without a leading "#" — into the "#RRGGBB" form the contrast
// checker parses. Returns "" when the value is empty or unresolvable.
func resolveBackgroundHex(color string, themeColors []types.ThemeColor) string {
	trimmed := strings.TrimPrefix(strings.TrimSpace(color), "#")
	if trimmed == "" {
		return ""
	}
	if pptx.SchemeColorNames[trimmed] {
		return resolveSchemeColorToHex(trimmed, themeColors)
	}
	if len(trimmed) == 6 && isHexDigits(trimmed) {
		return "#" + strings.ToUpper(trimmed)
	}
	return ""
}

// isHexDigits reports whether s is all hexadecimal digits.
func isHexDigits(s string) bool {
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f', r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return true
}

// EffectiveSlideBackgroundHex exposes the rule above to preflight callers. A
// contrast prediction made against a different background than the renderer
// uses is worse than none, so validate resolves the colour with this function
// rather than re-deriving it (go-slide-creator-s7wmh). An empty result means
// the slide sets no background of its own and the layout's fill decides.
func EffectiveSlideBackgroundHex(bg *BackgroundImage, themeColors []types.ThemeColor) string {
	return effectiveSlideBackgroundHex(bg, themeColors)
}
