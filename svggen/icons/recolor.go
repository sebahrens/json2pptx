package icons

import (
	"html"
	"regexp"
	"strings"
)

// NormalizeHex validates a "#RGB" / "#RRGGBB" / "#RRGGBBAA" string (or the
// bare-hex equivalent) and returns it as "#RRGGBB" (alpha dropped). It returns
// "" for anything that is not a hex colour.
func NormalizeHex(s string) string {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(h) {
	case 3:
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	case 6:
	case 8:
		h = h[:6]
	default:
		return ""
	}
	for _, c := range h {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return ""
		}
	}
	return "#" + strings.ToUpper(h)
}

// Office "Convert to shape" exports carry classes such as
// MsftOfcThm_Text1_Fill_v2 that PowerPoint theme-binds, overriding any inline
// paint. Recolor renames the prefix so they stay inert.
const (
	officeThemeClassPrefix = "MsftOfcThm_"
	neutralClassPrefix     = "Recolored_"
)

var (
	// paintAttrRe matches a fill= / stroke= attribute (either quote style).
	paintAttrRe = regexp.MustCompile(`(\s)(fill|stroke)=("([^"]*)"|'([^']*)')`)
	// paintDeclRe matches a fill: / stroke: CSS declaration and its value.
	paintDeclRe = regexp.MustCompile(`(?i)(^|[\s;{"'])(fill|stroke)(\s*:\s*)([^;}"'<]+)`)
)

// isConcretePaint reports whether v is a concrete colour (hex, rgb(), named)
// rather than none, currentColor, inherit, a paint-server reference, etc.
func isConcretePaint(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "", "none", "currentcolor", "inherit", "transparent", "context-fill", "context-stroke", "initial", "unset", "revert":
		return false
	}
	return !strings.HasPrefix(v, "url(") && !strings.HasPrefix(v, "var(")
}

// Recolor recolours an SVG icon to the hex colour fill.
//
//   - On the root <svg> tag stroke="currentColor" / fill="currentColor" become
//     the colour; with neither present an existing root fill is replaced, or a
//     root fill is inserted (fill="none" outline icons stay unfilled).
//   - Descendant fill / stroke attributes and fill: / stroke: CSS declarations
//     carrying a concrete colour (never none, currentColor or url(#...)) are
//     rewritten to the colour.
//   - Office theme classes (MsftOfcThm_*) are renamed to a neutral prefix on
//     selectors and class attributes.
//
// fill must be a hex colour (see NormalizeHex); anything else returns the
// input unchanged, as does input with no <svg> tag.
func Recolor(svg []byte, fill string) []byte {
	fill = NormalizeHex(fill)
	if fill == "" {
		return svg
	}
	s := string(svg)
	svgStart := strings.Index(s, "<svg")
	if svgStart < 0 {
		return svg
	}
	closeIdx := strings.Index(s[svgStart:], ">")
	if closeIdx < 0 {
		return svg
	}
	tagEnd := svgStart + closeIdx
	esc := html.EscapeString(fill)
	tag := recolorRootTag(s[svgStart:tagEnd], esc)
	rest := recolorDescendants(s[tagEnd:], esc)
	return []byte(s[:svgStart] + tag + rest)
}

func recolorRootTag(tag, esc string) string {
	modified := false
	if i := strings.Index(tag, ` stroke="currentColor"`); i >= 0 {
		tag = tag[:i] + ` stroke="` + esc + `"` + tag[i+len(` stroke="currentColor"`):]
		modified = true
	}
	if i := strings.Index(tag, ` fill="currentColor"`); i >= 0 {
		tag = tag[:i] + ` fill="` + esc + `"` + tag[i+len(` fill="currentColor"`):]
		modified = true
	}
	if modified {
		return tag
	}
	if i := strings.Index(tag, ` fill="`); i >= 0 {
		if end := strings.Index(tag[i+7:], `"`); end >= 0 {
			return tag[:i] + ` fill="` + esc + `"` + tag[i+7+end+1:]
		}
		return tag
	}
	return tag + ` fill="` + esc + `"`
}

func recolorDescendants(s, esc string) string {
	s = strings.ReplaceAll(s, officeThemeClassPrefix, neutralClassPrefix)
	s = paintAttrRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := paintAttrRe.FindStringSubmatch(m)
		val := sub[4]
		if sub[3][0] == '\'' {
			val = sub[5]
		}
		if !isConcretePaint(val) {
			return m
		}
		return sub[1] + sub[2] + `="` + esc + `"`
	})
	return paintDeclRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := paintDeclRe.FindStringSubmatch(m)
		if !isConcretePaint(sub[4]) {
			return m
		}
		return sub[1] + sub[2] + sub[3] + esc
	})
}
