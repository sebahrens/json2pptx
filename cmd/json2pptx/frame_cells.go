package main

import (
	"math"
	"regexp"
	"strconv"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// Frame scale of a written cell (go-slide-creator-8gvch). A grid resolved in
// the reference frame (shapegrid.Grid.FrameScale) hands the writer cells in
// the slide's own frame. A shape's text, line and insets arrive already scaled;
// a table or a native diagram is written by code with point constants of its
// own, so the writer renders it in the reference frame (its cell mapped back by
// 1/k) and multiplies the XML it produced by k. An svggen diagram renders at
// the reference size too and is placed at the real one: it is one picture, so
// its text scales with it.

// cellFrameScale is the frame scale a resolved cell was written at; 1 for the
// reference frame.
func cellFrameScale(cell shapegrid.ResolvedCell) float64 {
	if cell.FrameScale > 0 {
		return cell.FrameScale
	}
	return 1
}

// referenceCell returns cell mapped back to the reference frame.
func referenceCell(cell shapegrid.ResolvedCell) shapegrid.ResolvedCell {
	k := cellFrameScale(cell)
	if k == 1 {
		return cell
	}
	cell.Bounds = shapegrid.FrameRectEMU(cell.Bounds, 1/k)
	cell.CellBounds = shapegrid.FrameRectEMU(cell.CellBounds, 1/k)
	cell.IconBounds = shapegrid.FrameRectEMU(cell.IconBounds, 1/k)
	return cell
}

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

// scaleXMLLengths multiplies every length in an OOXML fragment of tables or
// shapes by k (custom geometry paths excepted).
func scaleXMLLengths(xml []byte, k float64) []byte {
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
	return append(out, scaleSegment(xml[last:], attrs, vals)...)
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

// scaleIconInserts multiplies the placement of inserts written in the
// reference frame by k.
func scaleIconInserts(icons []generator.IconInsert, k float64) {
	if k == 1 {
		return
	}
	for i := range icons {
		icons[i].OffsetX = shapegrid.FrameLengthEMU(icons[i].OffsetX, k)
		icons[i].OffsetY = shapegrid.FrameLengthEMU(icons[i].OffsetY, k)
		icons[i].ExtentCX = shapegrid.FrameLengthEMU(icons[i].ExtentCX, k)
		icons[i].ExtentCY = shapegrid.FrameLengthEMU(icons[i].ExtentCY, k)
	}
}
