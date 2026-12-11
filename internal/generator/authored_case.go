package generator

import (
	"bytes"
	"regexp"
)

// rPrOpenRegexp matches the opening tag of a run's <a:rPr>. defRPr and
// endParaRPr have different names and never match.
var rPrOpenRegexp = regexp.MustCompile(`<a:rPr((?:\s[^>]*?)?)(/?)>`)

// defRPrCapRegexp matches cap="all"/"small" on a list-style or paragraph
// defRPr carried by a slide shape.
var defRPrCapRegexp = regexp.MustCompile(`(<a:defRPr\b[^>]*?)\s+cap="(?:all|small)"`)

// pinAuthoredCase gives every text run of a serialized slide that declares no
// capitalisation of its own an explicit cap="none". Master and layout styles
// (titleStyle, bodyStyle, otherStyle, lstStyle) that set cap="all" or
// cap="small" would otherwise upper-case text in any role the generator did not
// style itself: body, closing, footer, free text boxes, grid shapes and table
// cells (go-slide-creator-rq3c7). Runs that already state a cap are untouched.
func pinAuthoredCase(slide []byte) []byte {
	slide = defRPrCapRegexp.ReplaceAll(slide, []byte("${1}"))
	if !bytes.Contains(slide, []byte("<a:r>")) {
		return slide
	}
	slide = rPrOpenRegexp.ReplaceAllFunc(slide, func(tag []byte) []byte {
		if bytes.Contains(tag, []byte(` cap="`)) {
			return tag
		}
		const head = len("<a:rPr")
		out := make([]byte, 0, len(tag)+11)
		out = append(out, tag[:head]...)
		out = append(out, ` cap="none"`...)
		return append(out, tag[head:]...)
	})
	// A run with no properties at all inherits the style chain too.
	return bytes.ReplaceAll(slide, []byte("<a:r><a:t>"), []byte(`<a:r><a:rPr cap="none"/><a:t>`))
}
