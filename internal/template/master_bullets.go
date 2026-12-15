package template

import (
	"regexp"
	"strconv"
	"strings"
)

// MasterBulletLevel is what a slide master's bodyStyle gives one list level
// that draws a bullet: its marker markup (colour, size, font and glyph, in
// schema order) and its hanging margins.
type MasterBulletLevel struct {
	Markers string
	MarL    *int
	Indent  *int
}

var (
	masterLevelOpenRe  = regexp.MustCompile(`(?s)<a:lvl([1-9])pPr\b([^>]*?)(?:/>|>(.*?)</a:lvl[1-9]pPr>)`)
	masterBulletMarkRe = regexp.MustCompile(`(?s)<a:buClr\b.*?</a:buClr>|<a:buClrTx\s*/>|<a:buSzPct\b[^>]*/>|<a:buSzPts\b[^>]*/>|<a:buSzTx\s*/>|<a:buFont\b[^>]*/>|<a:buFontTx\s*/>|<a:buChar\b[^>]*/>|<a:buAutoNum\b[^>]*/>|<a:buBlip\b.*?</a:buBlip>`)
	masterMarLRe       = regexp.MustCompile(`\bmarL="(-?\d+)"`)
	masterIndentRe     = regexp.MustCompile(`\bindent="(-?\d+)"`)
)

// MasterBulletLevels returns the bodyStyle levels (0-based) that draw a bullet
// glyph, so a list slot on a layout that switched its own first level to
// buNone can still carry the template's own glyph rather than none or an
// engine glyph. Unmarked levels and levels with buNone are absent.
func MasterBulletLevels(masterXML []byte) map[int]MasterBulletLevel {
	m := masterBodyStyleRe.FindSubmatch(masterXML)
	if m == nil {
		return nil
	}
	out := map[int]MasterBulletLevel{}
	for _, lvl := range masterLevelOpenRe.FindAllSubmatch(m[1], -1) {
		inner := string(lvl[3])
		if strings.Contains(inner, "<a:buNone") {
			continue
		}
		marks := strings.Join(masterBulletMarkRe.FindAllString(inner, -1), "")
		if !strings.Contains(marks, "<a:buChar") && !strings.Contains(marks, "<a:buAutoNum") && !strings.Contains(marks, "<a:buBlip") {
			continue
		}
		level := MasterBulletLevel{Markers: marks}
		attrs := string(lvl[2])
		if v := masterMarLRe.FindStringSubmatch(attrs); v != nil {
			n, _ := strconv.Atoi(v[1])
			level.MarL = &n
		}
		if v := masterIndentRe.FindStringSubmatch(attrs); v != nil {
			n, _ := strconv.Atoi(v[1])
			level.Indent = &n
		}
		out[int(lvl[1][0]-'1')] = level
	}
	return out
}
