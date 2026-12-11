package template

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

var (
	layoutBackgroundBlock = regexp.MustCompile(`(?s)<p:bg\b[^>]*>(.*?)(?:</p:bg>|\z)`)
	layoutBackgroundSolid = regexp.MustCompile(`(?s)^\s*<p:bgPr\b[^>]*>\s*<a:solidFill\b[^>]*>(.*?)</a:solidFill>`)
	layoutBackgroundRefEl = regexp.MustCompile(`(?s)^\s*<p:bgRef\b([^>]*)>(.*?)</p:bgRef>`)
	layoutBgRefIdx        = regexp.MustCompile(`idx="(\d+)"`)
	layoutColorSrgb       = regexp.MustCompile(`<a:srgbClr\s+val="([0-9A-Fa-f]{6})"`)
	layoutColorScheme     = regexp.MustCompile(`<a:schemeClr\s+val="([^"]+)"`)
	layoutBackgroundMod   = regexp.MustCompile(`<a:(lumMod|lumOff|tint|shade|alpha)\s+val="(\d+)"`)
	masterClrMapRe        = regexp.MustCompile(`<p:clrMap\s+([^/>]*)/?>`)
)

// BackgroundDeclaration says what a layout or master XML declares as its own
// background.
type BackgroundDeclaration int

const (
	// BackgroundNone: no <p:bg>; the background is inherited.
	BackgroundNone BackgroundDeclaration = iota
	// BackgroundSolid: a solid colour that resolves to one hex.
	BackgroundSolid
	// BackgroundUnknown: declared but not one measurable colour (gradient,
	// picture, pattern, or a bgRef into a non-solid theme fill style). It must
	// never fall through to the master's colour.
	BackgroundUnknown
)

// parseBackground classifies the <p:bg> block and returns the colour element
// XML (with its modifiers) when it is a solid. A <p:bgRef idx="1001"> names the
// first theme background fill style, which is a solid placeholder colour in
// every shipped and Office-default theme; later styles are treated as unknown.
func parseBackground(xml []byte) (BackgroundDeclaration, []byte) {
	block := layoutBackgroundBlock.FindSubmatch(xml)
	if block == nil {
		return BackgroundNone, nil
	}
	if m := layoutBackgroundSolid.FindSubmatch(block[1]); m != nil {
		return BackgroundSolid, m[1]
	}
	if m := layoutBackgroundRefEl.FindSubmatch(block[1]); m != nil {
		if idx := layoutBgRefIdx.FindSubmatch(m[1]); idx != nil && string(idx[1]) == "1001" {
			return BackgroundSolid, m[2]
		}
	}
	return BackgroundUnknown, nil
}

// LayoutBackgroundDeclaration reports what the XML itself declares.
func LayoutBackgroundDeclaration(xml []byte) BackgroundDeclaration {
	kind, _ := parseBackground(xml)
	return kind
}

// ResolveLayoutBackgroundHex resolves a layout or master solid background
// against the theme. A layout's clrMapOvr is applied when that layout XML is
// passed. Unknown, gradient, and image backgrounds return an empty string.
func ResolveLayoutBackgroundHex(layoutXML []byte, colors []types.ThemeColor) string {
	return ResolveBackgroundRefHexWithMods(ResolveLayoutBackgroundRef(layoutXML), ResolveLayoutBackgroundModifiers(layoutXML), colors)
}

// ResolveLayoutBackgroundModifiers reads only the background's solid fill,
// never similarly named transforms on text or shapes later in the layout.
func ResolveLayoutBackgroundModifiers(layoutXML []byte) types.BackgroundColorModifiers {
	if kind, fill := parseBackground(layoutXML); kind == BackgroundSolid {
		return parseColorModifiers(fill)
	}
	return types.BackgroundColorModifiers{}
}

func colorModifiersFromSolidFill(fill *solidFillXML) types.BackgroundColorModifiers {
	if fill == nil {
		return types.BackgroundColorModifiers{}
	}
	return parseColorModifiers(fill.InnerXML)
}

func parseColorModifiers(xml []byte) types.BackgroundColorModifiers {
	var mods types.BackgroundColorModifiers
	for _, match := range layoutBackgroundMod.FindAllSubmatch(xml, -1) {
		value, err := strconv.Atoi(string(match[2]))
		if err != nil {
			continue
		}
		switch string(match[1]) {
		case "lumMod":
			mods.LumMod, mods.HasLumMod = value, true
		case "lumOff":
			mods.LumOff = value
		case "tint":
			mods.Tint = value
		case "shade":
			mods.Shade = value
		case "alpha":
			mods.Alpha, mods.HasAlpha = value, true
		}
	}
	return mods
}

// ResolveLayoutBackgroundRef retains a literal hex or a mapped scheme slot so
// callers can re-resolve it after a deck theme_override changes the palette.
func ResolveLayoutBackgroundRef(layoutXML []byte) string {
	return ResolveBackgroundRefMapped(layoutXML, ParseLayoutColorMapOverride(layoutXML))
}

// ResolveBackgroundRefMapped is ResolveLayoutBackgroundRef with an explicit
// colour map, so a master's background can be read through the layout's
// clrMapOvr (or the master's own clrMap) instead of its own.
func ResolveBackgroundRefMapped(xml []byte, clrMap map[string]string) string {
	kind, fill := parseBackground(xml)
	if kind != BackgroundSolid {
		return ""
	}
	return refFromFillXML(fill, clrMap)
}

// refFromFillXML reads the colour element of a solid fill (literal hex or a
// scheme slot mapped through clrMap).
func refFromFillXML(fill []byte, clrMap map[string]string) string {
	if match := layoutColorSrgb.FindSubmatch(fill); len(match) == 2 {
		return "#" + strings.ToUpper(string(match[1]))
	}
	match := layoutColorScheme.FindSubmatch(fill)
	if len(match) != 2 {
		return ""
	}
	return ApplyColorMapOverride(string(match[1]), clrMap)
}

// ParseMasterColorMap returns the slide master's <p:clrMap> renaming of the
// bg1/tx1/bg2/tx2 slots, or nil when it is the identity map (bg1=lt1, tx1=dk1,
// bg2=lt2, tx2=dk2). A dark master maps bg1 to dk1 and tx1 to lt1.
func ParseMasterColorMap(masterXML []byte) map[string]string {
	m := masterClrMapRe.FindSubmatch(masterXML)
	if m == nil {
		return nil
	}
	canonical := map[string]string{"bg1": "lt1", "tx1": "dk1", "bg2": "lt2", "tx2": "dk2"}
	out := map[string]string{}
	identity := true
	for _, kv := range clrMapAttrRe.FindAllStringSubmatch(string(m[1]), -1) {
		out[kv[1]] = kv[2]
		if want, ok := canonical[kv[1]]; ok && kv[2] != want {
			identity = false
		}
	}
	if identity || len(out) == 0 {
		return nil
	}
	return out
}

// EffectiveColorMap is the scheme-slot map a slide on this layout renders
// with: the layout's overrideClrMapping when it has one, otherwise the
// master's clrMap. Nil means the identity mapping.
func EffectiveColorMap(layoutXML, masterXML []byte) map[string]string {
	if ovr := ParseLayoutColorMapOverride(layoutXML); ovr != nil {
		return ovr
	}
	return ParseMasterColorMap(masterXML)
}

// ResolveBackgroundRefHex resolves a retained layout/master background source
// against the *effective* deck theme, including theme_override.
func ResolveBackgroundRefHex(ref string, colors []types.ThemeColor) string {
	if strings.HasPrefix(ref, "#") {
		return strings.ToUpper(ref)
	}
	hex, _ := types.ThemeColorHex(ref, colors, nil)
	return strings.ToUpper(hex)
}

// ResolveBackgroundRefHexWithMods resolves the visible background after OOXML
// luminance, tint, shade, and alpha transforms. Keeping the ref and modifiers
// separate lets theme_override re-resolve both at preflight time. When the
// caller supplies a canvas, translucent fills composite over that canvas;
// an empty canvas means the visible backdrop cannot be measured.
func ResolveBackgroundRefHexWithMods(ref string, mods types.BackgroundColorModifiers, colors []types.ThemeColor) string {
	return resolveBackgroundRefHex(ref, mods, colors, "", false)
}

// ResolveBackgroundRefHexOverCanvas is ResolveBackgroundRefHexWithMods with an
// explicit canvas: translucent fills composite over it, and an empty canvas
// means the visible backdrop cannot be measured.
func ResolveBackgroundRefHexOverCanvas(ref string, mods types.BackgroundColorModifiers, colors []types.ThemeColor, canvas string) string {
	return resolveBackgroundRefHex(ref, mods, colors, canvas, true)
}

func resolveBackgroundRefHex(ref string, mods types.BackgroundColorModifiers, colors []types.ThemeColor, canvasHex string, hasCanvas bool) string {
	baseHex := ResolveBackgroundRefHex(ref, colors)
	if baseHex == "" {
		return ""
	}
	base, err := svggen.ParseColor(baseHex)
	if err != nil {
		return ""
	}
	background := svggen.MustParseColor("#FFFFFF")
	if hex := ResolveBackgroundRefHex("lt1", colors); hex != "" {
		if color, parseErr := svggen.ParseColor(hex); parseErr == nil {
			background = color
		}
	}
	if hasCanvas {
		if canvasHex == "" && mods.HasAlpha && mods.Alpha < 100000 {
			return "" // Transparent fill over a photo has no one measurable color.
		}
		if canvasHex != "" {
			color, parseErr := svggen.ParseColor(canvasHex)
			if parseErr != nil && mods.HasAlpha && mods.Alpha < 100000 {
				return ""
			}
			if parseErr == nil {
				background = color
			}
		}
	}
	if mods.HasLumMod && mods.LumMod == 0 && mods.LumOff == 0 {
		base = svggen.MustParseColor("#000000")
	}
	if mods.HasAlpha && mods.Alpha == 0 {
		return strings.ToUpper(background.Hex())
	}
	alpha := 1.0
	if mods.HasAlpha {
		alpha = float64(mods.Alpha) / 100000
	}
	return strings.ToUpper(patterns.EffectiveColorMods(base, patterns.ColorMods{
		LumMod: mods.LumMod, LumOff: mods.LumOff, Tint: mods.Tint, Shade: mods.Shade, Alpha: alpha,
	}, background).Hex())
}
