package generator

import (
	"regexp"
	"strconv"
	"strings"
)

var lstStyleLevelSizeRe = regexp.MustCompile(`<a:lvl(\d)pPr[^>]*>\s*<a:defRPr[^>]*\bsz="(\d+)"`)

// inheritedBodyKeyOf is the peer key and the size of a populated body box that
// writes no run size and takes its type from its own list style (the template's
// size, kept because the text held at it): every paragraph resolves to one
// size. ok is false for any other box. A peer the fit shrank is smaller than
// such a box, and the two then read at different sizes
// (go-slide-creator-lbr7u).
func inheritedBodyKeyOf(shape *shapeXML) (key siblingBodyKey, size int, ok bool) {
	tb := shape.TextBody
	if tb == nil || tb.BodyProperties == nil || tb.ListStyle == nil || len(tb.Paragraphs) == 0 || strings.Contains(tb.BodyProperties.Inner, "fontScale") {
		return key, 0, false
	}
	byLevel := map[int]int{}
	for _, m := range lstStyleLevelSizeRe.FindAllStringSubmatch(tb.ListStyle.Inner, -1) {
		l, _ := strconv.Atoi(m[1])
		v, _ := strconv.Atoi(m[2])
		byLevel[l-1] = v
	}
	level := 0
	for i, p := range tb.Paragraphs {
		l := 0
		if p.Properties != nil && p.Properties.Level != nil {
			l = *p.Properties.Level
		}
		if i == 0 {
			level = l
		}
		for _, r := range p.Runs {
			if r.RunProperties != nil && r.RunProperties.FontSize != "" {
				return key, 0, false
			}
			v := byLevel[l]
			if v <= 0 || (size != 0 && v != size) {
				return key, 0, false
			}
			size = v
		}
	}
	cx, cy := getShapeDimensions(shape)
	if size == 0 || cx <= 0 || cy <= 0 {
		return key, 0, false
	}
	return siblingBodyKey{cx: cx, cy: cy, source: shape.bodySourceHPt, level: level}, size, true
}
