package pptx

import (
	"regexp"
	"strconv"

	"github.com/sebahrens/json2pptx/internal/tokens"
)

// fontSizeAttrRe matches the font size of a run, default-run or end-paragraph
// properties element, and a point-sized bullet.
var fontSizeAttrRe = regexp.MustCompile(`(<a:(?:rPr|defRPr|endParaRPr)\b[^>]*?\ssz="|<a:buSzPts val=")(\d+)(")`)

// FloorFontSizes rounds every font size written in an OOXML fragment down to a
// whole point (go-slide-creator-s1w7q). Sizes are computed whole at their
// source; this is the last check before a part is written, and it only ever
// shrinks, so measured text still fits.
func FloorFontSizes(xml []byte) []byte {
	return fontSizeAttrRe.ReplaceAllFunc(xml, func(m []byte) []byte {
		g := fontSizeAttrRe.FindSubmatch(m)
		v, err := strconv.Atoi(string(g[2]))
		if err != nil || v%100 == 0 {
			return m
		}
		return concat(g[1], []byte(strconv.Itoa(tokens.WholeHPt(v))), g[3])
	})
}
