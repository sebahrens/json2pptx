package pptx

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Generated boxes follow the template's corner style (go-slide-creator-rvb5m):
// a sharp template gets rect, a rounded one roundRect with the template's
// radius. Only rectangle-family presets are touched; chevrons, ellipses,
// arrows and every other geometry are written as they are.

const (
	// cornerMinSideEMU is the shortest side (0.3in) of a plain rect that a
	// rounded template rounds: rules, accent bars and hairlines stay square.
	cornerMinSideEMU = int64(274320)
	// cornerJoinTolEMU (1.5pt) is how close two boxes must be to form a joint.
	cornerJoinTolEMU = int64(19050)
)

var (
	cornerShapeRe  = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)
	cornerXfrmRe   = regexp.MustCompile(`<a:off x="(-?\d+)" y="(-?\d+)"\s*(?:/>|></a:off>)\s*<a:ext cx="(\d+)" cy="(\d+)"`)
	cornerGeomRe   = regexp.MustCompile(`(?s)<a:prstGeom prst="(rect|roundRect|round2SameRect)">.*?</a:prstGeom>`)
	cornerAdjValRe = regexp.MustCompile(`<a:gd name="adj" fmla="val (\d+)"`)
)

type cornerBox struct {
	part, start, end int // the geometry element within parts[part]
	x, y, cx, cy     int64
	prst             string
	adj              int64 // authored roundRect adj, 0 when none
	visible          bool
	fixed            bool // rotated: left as written
}

// ApplyCornerStyle rewrites, in place, the rectangle geometry of the shapes in
// parts (XML fragments holding <p:sp> elements that share one coordinate
// space) to the template's corner style. radius is the rounded template's
// corner radius in EMU.
//
// Sharp: every rounded rectangle becomes rect. Rounded: a filled or outlined
// box at least 0.3in on its short side becomes roundRect; a corner where
// another box continues the outline (a header over its body) stays square
// (round2SameRect for a top or bottom half, rect otherwise). A roundRect the
// engine already gave a radius of its own (a pill) keeps it.
func ApplyCornerStyle(parts [][]byte, rounded bool, radius int64) {
	boxes := cornerBoxes(parts)
	// Back to front, so an earlier element's offsets stay valid.
	for i := len(boxes) - 1; i >= 0; i-- {
		b := boxes[i]
		geom := cornerGeometry(boxes, i, rounded, radius)
		if geom == "" || b.fixed {
			continue
		}
		p := parts[b.part]
		out := make([]byte, 0, len(p)+len(geom))
		out = append(out, p[:b.start]...)
		out = append(out, geom...)
		parts[b.part] = append(out, p[b.end:]...)
	}
}

// CornerAdj is the adj value that gives a cx x cy box a corner of radius EMU.
func CornerAdj(radius, cx, cy int64) int64 {
	short := min(cx, cy)
	if short <= 0 || radius <= 0 {
		return 0
	}
	return min(radius*100000/short, 50000)
}

func cornerBoxes(parts [][]byte) []cornerBox {
	var boxes []cornerBox
	for pi, part := range parts {
		for _, loc := range cornerShapeRe.FindAllIndex(part, -1) {
			sp := part[loc[0]:loc[1]]
			if i := bytes.Index(sp, []byte("</p:spPr>")); i >= 0 {
				sp = sp[:i]
			}
			xfrm := cornerXfrmRe.FindSubmatch(sp)
			g := cornerGeomRe.FindSubmatchIndex(sp)
			if xfrm == nil || g == nil {
				continue
			}
			num := func(i int) int64 { n, _ := strconv.ParseInt(string(xfrm[i]), 10, 64); return n }
			b := cornerBox{
				part: pi, start: loc[0] + g[0], end: loc[0] + g[1],
				x: num(1), y: num(2), cx: num(3), cy: num(4),
				prst:  string(sp[g[2]:g[3]]),
				fixed: bytes.Contains(sp, []byte(`<a:xfrm rot=`)),
			}
			if m := cornerAdjValRe.FindSubmatch(sp[g[0]:g[1]]); m != nil && b.prst == "roundRect" {
				b.adj, _ = strconv.ParseInt(string(m[1]), 10, 64)
			}
			paint := string(sp[g[1]:])
			b.visible = strings.Contains(paint, "<a:solidFill") || strings.Contains(paint, "<a:gradFill") ||
				strings.Contains(paint, "<a:blipFill") || strings.Contains(paint, "<a:pattFill")
			boxes = append(boxes, b)
		}
	}
	return boxes
}

// cornerGeometry is the prstGeom element box i should carry, "" to keep it.
func cornerGeometry(boxes []cornerBox, i int, rounded bool, radius int64) string {
	b := boxes[i]
	const rect = "<a:prstGeom prst=\"rect\">\n<a:avLst/>\n</a:prstGeom>"
	if !rounded {
		if b.prst == "rect" {
			return ""
		}
		return rect
	}
	if !b.visible || b.adj > 0 {
		return ""
	}
	if min(b.cx, b.cy) < cornerMinSideEMU && b.prst == "rect" {
		return ""
	}
	adj := CornerAdj(radius, b.cx, b.cy)
	tl, tr := !cornerJoined(boxes, i, -1, -1), !cornerJoined(boxes, i, 1, -1)
	bl, br := !cornerJoined(boxes, i, -1, 1), !cornerJoined(boxes, i, 1, 1)
	switch {
	case tl && tr && bl && br:
		return fmt.Sprintf("<a:prstGeom prst=\"roundRect\">\n<a:avLst>\n<a:gd name=\"adj\" fmla=\"val %d\"/>\n</a:avLst>\n</a:prstGeom>", adj)
	case tl && tr && !bl && !br:
		return round2Same(adj, 0)
	case bl && br && !tl && !tr:
		return round2Same(0, adj)
	default:
		return rect
	}
}

func round2Same(top, bottom int64) string {
	return fmt.Sprintf("<a:prstGeom prst=\"round2SameRect\">\n<a:avLst>\n<a:gd name=\"adj1\" fmla=\"val %d\"/>\n<a:gd name=\"adj2\" fmla=\"val %d\"/>\n</a:avLst>\n</a:prstGeom>", top, bottom)
}

// cornerJoined reports whether another visible box continues the outline
// through the corner of box i on side (dx, dy): the corner lies on that box's
// edge and the box reaches beyond it.
func cornerJoined(boxes []cornerBox, i int, dx, dy int) bool {
	b := boxes[i]
	px, py := b.x, b.y
	if dx > 0 {
		px += b.cx
	}
	if dy > 0 {
		py += b.cy
	}
	const tol = cornerJoinTolEMU
	near := func(a, c int64) bool { return a-c <= tol && c-a <= tol }
	for j, o := range boxes {
		if j == i || !o.visible {
			continue
		}
		left, right, top, bottom := o.x, o.x+o.cx, o.y, o.y+o.cy
		if px < left-tol || px > right+tol || py < top-tol || py > bottom+tol {
			continue
		}
		if !near(px, left) && !near(px, right) && !near(py, top) && !near(py, bottom) {
			continue // inset inside a panel: its own corner
		}
		beyondX := (dx < 0 && left < px-tol) || (dx > 0 && right > px+tol)
		beyondY := (dy < 0 && top < py-tol) || (dy > 0 && bottom > py+tol)
		if beyondX || beyondY {
			return true
		}
	}
	return false
}
