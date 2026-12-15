package template

import (
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Inherited placeholder text colour (go-slide-creator-j4364)
//
// A layout that leaves its placeholder colour to the slide master's txStyles
// produced an empty PlaceholderInfo.FontColor, so the contrast preflight —
// which pairs FontColor with the slide's own background — skipped the
// placeholder entirely. The render-time pass
// (internal/generator/inherited_text_contrast.go) resolves the same colour and
// swaps it, so those slides got a contrast_autofixed at generate time and
// silence at validate time.
//
// The resolution has to go through the layout's <p:clrMapOvr>, not just the
// theme: a Section Divider that maps tx1 -> lt1 (atlas-multimaster's Section Dark Override), so a master colour
// of tx1 renders LIGHT there. Resolving it against the theme alone would
// predict the exact opposite of what renders.

var (
	overrideClrMappingRe = regexp.MustCompile(`(?s)<a:overrideClrMapping\s+([^/>]*)/?>`)
	clrMapAttrRe         = regexp.MustCompile(`([a-zA-Z0-9]+)\s*=\s*"([^"]*)"`)
)

// ParseLayoutColorMapOverride returns a layout's clrMapOvr mapping — the
// scheme-slot renaming the layout applies on top of the master's map. Returns
// nil when the layout inherits the master mapping, which is the common case.
// Preflight and the generator's render pass share this one parser.
func ParseLayoutColorMapOverride(layoutXML []byte) map[string]string {
	m := overrideClrMappingRe.FindSubmatch(layoutXML)
	if m == nil {
		return nil
	}
	out := map[string]string{}
	for _, kv := range clrMapAttrRe.FindAllStringSubmatch(string(m[1]), -1) {
		out[kv[1]] = kv[2]
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ApplyColorMapOverride maps a scheme colour name through a layout's override.
// Names the override does not mention pass through unchanged.
func ApplyColorMapOverride(scheme string, override map[string]string) string {
	if mapped, ok := override[scheme]; ok && mapped != "" {
		return mapped
	}
	return scheme
}

// inheritedPlaceholderColor is the colour a placeholder renders at when its
// layout declares none: the master style's colour, mapped through the layout's
// override.
//
// A literal "#RRGGBB" from the master is returned as-is — a colour map renames
// scheme SLOTS and has nothing to say about a hard-coded value. A scheme name
// is returned as a scheme name, mapped: the contrast preflight accepts either
// form and resolves scheme names against the same theme the renderer uses, so
// resolving to hex here would duplicate that and could disagree with it.
func inheritedPlaceholderColor(masterColor string, override map[string]string) string {
	masterColor = strings.TrimSpace(masterColor)
	if masterColor == "" || strings.HasPrefix(masterColor, "#") {
		return masterColor
	}
	return ApplyColorMapOverride(masterColor, override)
}

// applyInheritedLevelStyles fills a placeholder's inherited text colour from
// the resolved per-level style (resolved_level_style.go), the one resolution
// the render pass reads too.
//
// InheritedFontColor describes list level 1 of a title, body, content or
// subtitle placeholder: the layout's own lstStyle colour if it states one, else
// the master's titleStyle (title) or bodyStyle (everything else), mapped
// through the layout's colour map. LevelText carries the deeper levels.
func applyInheritedLevelStyles(info *types.PlaceholderInfo, ph *placeholderXML, nth int, styles *InheritedTextStyles, clrMapOvr map[string]string) {
	if styles == nil {
		return
	}
	info.LevelStyles = styles.OwnLevels(ph.Type, ph.Index, nth)
	switch info.Type {
	case types.PlaceholderTitle, types.PlaceholderBody, types.PlaceholderContent, types.PlaceholderSubtitle:
		master := masterBodyStyle
		if info.Type == types.PlaceholderTitle {
			master = masterTitleStyle
		}
		first := styles.ownLevelWithMaster(ph.Type, ph.Index, nth, 1, master)
		info.InheritedFontColor = inheritedPlaceholderColor(first.ColorRef, clrMapOvr)
		info.InheritedFontColorMods = first.ColorMods
		info.InheritedFontColorFromMaster = info.InheritedFontColor != "" && first.ColorSource != types.StyleSourceLayout
	}
	info.LevelText = placeholderLevelText(info.LevelStyles, clrMapOvr)
}
