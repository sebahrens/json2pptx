package generator

import (
	"regexp"
	"strconv"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// Drawn exhibits are one object (go-slide-creator-x6csu): the shapes a pattern
// or shape_grid draws are wrapped in a single named group, so a person who
// opens the deck selects, moves and resizes the exhibit as one thing instead
// of dragging forty loose shapes. The group's child space equals its slide
// space, so no child moves and the render is the same.

// exhibitGroupMinShapes is the fewest shapes worth a group.
const exhibitGroupMinShapes = 3

// exhibitGroupName is the name of the group a drawn exhibit is wrapped in.
const exhibitGroupName = "Exhibit"

var shapeFrameRegex = regexp.MustCompile(`<a:off x="(-?\d+)" y="(-?\d+)"\s*/>\s*<a:ext cx="(\d+)" cy="(\d+)"\s*/>`)

// wrapExhibitGroup wraps the raw shape fragments in one p:grpSp. It returns
// the fragments unchanged when there are too few, when one carries no frame
// the bounds could be read from, or when the slide also draws pictures or icons
// (they are inserted beside the fragments and would stay behind when the group
// moves).
func wrapExhibitGroup(slideData []byte, shapes [][]byte, hasPictures bool) [][]byte {
	if len(shapes) < exhibitGroupMinShapes || hasPictures {
		return shapes
	}
	var minX, minY, maxX, maxY int64
	for i, s := range shapes {
		m := shapeFrameRegex.FindSubmatch(s)
		if m == nil {
			return shapes
		}
		x, _ := strconv.ParseInt(string(m[1]), 10, 64)
		y, _ := strconv.ParseInt(string(m[2]), 10, 64)
		cx, _ := strconv.ParseInt(string(m[3]), 10, 64)
		cy, _ := strconv.ParseInt(string(m[4]), 10, 64)
		if i == 0 || x < minX {
			minX = x
		}
		if i == 0 || y < minY {
			minY = y
		}
		if i == 0 || x+cx > maxX {
			maxX = x + cx
		}
		if i == 0 || y+cy > maxY {
			maxY = y + cy
		}
	}
	if maxX <= minX || maxY <= minY {
		return shapes
	}
	alloc := pptx.NewShapeIDAllocator(slideData)
	for _, s := range shapes {
		alloc.ScanXML(s)
	}
	group, err := pptx.GenerateGroup(pptx.GroupOptions{
		ID:       alloc.Alloc(),
		Name:     exhibitGroupName,
		Bounds:   pptx.RectEmu{X: minX, Y: minY, CX: maxX - minX, CY: maxY - minY},
		Children: shapes,
	})
	if err != nil {
		return shapes
	}
	return [][]byte{group}
}
