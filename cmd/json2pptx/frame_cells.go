package main

import (
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/pptx"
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

// scaleXMLLengths multiplies every length in an OOXML fragment of tables or
// shapes by k (custom geometry paths excepted).
func scaleXMLLengths(xml []byte, k float64) []byte { return pptx.ScaleXMLLengths(xml, k) }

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
