package types

import "strings"

// schemeSlotAlias maps the logical bg/tx slots to the theme slots the identity
// colour map names. A master or layout <p:clrMap> renames them (a dark master
// maps bg1 to dk1 and tx1 to lt1); ThemeColorHex applies that map first.
var schemeSlotAlias = map[string]string{
	"tx1": "dk1",
	"tx2": "dk2",
	"bg1": "lt1",
	"bg2": "lt2",
}

// themeSlotNames are the scheme names ThemeColorHex resolves.
var themeSlotNames = map[string]bool{
	"dk1": true, "dk2": true, "lt1": true, "lt2": true,
	"accent1": true, "accent2": true, "accent3": true,
	"accent4": true, "accent5": true, "accent6": true,
	"hlink": true, "folHlink": true,
}

// ThemeSlotName maps a scheme colour name to the theme slot it renders from:
// through clrMap first (nil is the identity map; names it does not mention
// pass through), then the bg/tx aliases. The result is not checked against the
// theme's slot list.
func ThemeSlotName(name string, clrMap map[string]string) string {
	if mapped := clrMap[name]; mapped != "" {
		name = mapped
	}
	if alias, ok := schemeSlotAlias[name]; ok {
		return alias
	}
	return name
}

// ThemeColorHex resolves a scheme colour name (accent1, dk1, tx1, bg2, ...) to
// "#RRGGBB" against colors, through clrMap (nil = identity). The hex keeps the
// case the theme stores; callers that need upper case apply it. ok is false
// for an unknown scheme name or a slot the theme does not carry.
func ThemeColorHex(name string, colors []ThemeColor, clrMap map[string]string) (string, bool) {
	slot := ThemeSlotName(name, clrMap)
	if !themeSlotNames[slot] {
		return "", false
	}
	for _, c := range colors {
		if c.Name == slot {
			return "#" + strings.TrimPrefix(c.RGB, "#"), true
		}
	}
	return "", false
}

func isHexDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// IsHex6 reports whether s is exactly six hex digits (no '#').
func IsHex6(s string) bool { return len(s) == 6 && isHexDigits(s) }

// IsHexColor reports whether s is a 3- or 6-digit hex colour with an optional
// leading '#'.
func IsHexColor(s string) bool {
	s = strings.TrimPrefix(s, "#")
	return (len(s) == 3 || len(s) == 6) && isHexDigits(s)
}

// IsHexRGB reports whether s is a six-digit hex colour with an optional
// leading '#'.
func IsHexRGB(s string) bool { return IsHex6(strings.TrimPrefix(s, "#")) }

// NormalizeHex returns "#RRGGBB" (upper case) for a six-digit hex colour with
// or without '#', and "" for anything else.
func NormalizeHex(s string) string {
	s = strings.TrimPrefix(s, "#")
	if !IsHex6(s) {
		return ""
	}
	return "#" + strings.ToUpper(s)
}
