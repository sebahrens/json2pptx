package pptx

import (
	"math"
	"regexp"
	"strconv"
)

// Frame scale of written shapes (go-slide-creator-8gvch). A table or a native
// diagram is built by code with point constants of its own, so it is written in
// the reference frame and the XML it produced is multiplied by the frame scale.

// frameLengthAttr names the OOXML attributes that hold a length or a size in
// EMU or hundredths of a point: a shape or table written in the reference
// frame has them all multiplied by the frame scale.
var frameLengthAttr = regexp.MustCompile(`(\s)(x|y|cx|cy|w|h|sz|spc|marL|marR|marT|marB|lIns|tIns|rIns|bIns|indent|spcCol|blurRad|dist|rad)="(-?\d+)"`)

// frameLengthVal names the elements whose val is a length in hundredths of a
// point.
var frameLengthVal = regexp.MustCompile(`(<a:(?:spcPts|buSzPts) val=")(\d+)(")`)

// frameCustGeom is a custom geometry: its path coordinates are in the path's
// own space, which the shape's scaled extent already scales.
var frameCustGeom = regexp.MustCompile(`(?s)<a:custGeom>.*?</a:custGeom>`)

// ScaleXMLLengths multiplies every length in an OOXML fragment of tables or
// shapes by k (custom geometry paths excepted).
func ScaleXMLLengths(xml []byte, k float64) []byte {
	if k == 1 {
		return xml
	}
	scale := func(v []byte) []byte {
		n, err := strconv.ParseInt(string(v), 10, 64)
		if err != nil {
			return v
		}
		return []byte(strconv.FormatInt(int64(math.Round(float64(n)*k)), 10))
	}
	attrs := func(b []byte) []byte {
		m := frameLengthAttr.FindSubmatch(b)
		return concat(m[1], m[2], []byte(`="`), scale(m[3]), []byte(`"`))
	}
	vals := func(b []byte) []byte {
		m := frameLengthVal.FindSubmatch(b)
		return concat(m[1], scale(m[2]), m[3])
	}
	var out []byte
	last := 0
	for _, loc := range frameCustGeom.FindAllIndex(xml, -1) {
		out = append(out, scaleSegment(xml[last:loc[0]], attrs, vals)...)
		out = append(out, xml[loc[0]:loc[1]]...)
		last = loc[1]
	}
	return FloorFontSizes(append(out, scaleSegment(xml[last:], attrs, vals)...))
}

func scaleSegment(seg []byte, attrs, vals func([]byte) []byte) []byte {
	return frameLengthVal.ReplaceAllFunc(frameLengthAttr.ReplaceAllFunc(seg, attrs), vals)
}

func concat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}
