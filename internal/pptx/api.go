// Package pptx provides PPTX file manipulation primitives.
package pptx

import (
	"github.com/sebahrens/json2pptx/internal/types"
)

// RectEmu defines a rectangle in English Metric Units (EMUs).
//
// EMU is the standard unit used in OOXML documents. There are 914400 EMUs
// per inch, allowing for precise sub-pixel positioning.
//
// The rectangle is defined by an origin (X, Y) and extent (CX, CY):
//   - X:  Horizontal offset from the left edge of the slide
//   - Y:  Vertical offset from the top edge of the slide
//   - CX: Width (extent in the X direction)
//   - CY: Height (extent in the Y direction)
//
// Common conversions:
//   - 914400 EMU = 1 inch
//   - 12700 EMU = 1 point
//   - 360000 EMU = 1 cm
//   - 9525 EMU = 1 pixel (at 96 DPI)
//
// Example for a 5" x 3" rectangle starting 1" from top-left:
//
//	RectEmu{
//	    X:  914400,   // 1 inch from left
//	    Y:  914400,   // 1 inch from top
//	    CX: 4572000,  // 5 inches wide
//	    CY: 2743200,  // 3 inches tall
//	}
type RectEmu struct {
	X  int64 // Horizontal offset from slide left edge (EMU)
	Y  int64 // Vertical offset from slide top edge (EMU)
	CX int64 // Width (EMU)
	CY int64 // Height (EMU)
}

// Re-export EMU constants from types package for backward compatibility.
// New code should import types.EMUPerInch, etc. directly.
const (
	EMUPerInch  = int64(types.EMUPerInch)
	EMUPerPoint = int64(types.EMUPerPoint)
	EMUPerCM    = int64(types.EMUPerCM)
	EMUPerPixel = int64(types.EMUPerPixel)
)

// ToInches converts the rectangle to inch values.
func (r RectEmu) ToInches() (x, y, width, height float64) {
	return types.EMU(r.X).Inches(),
		types.EMU(r.Y).Inches(),
		types.EMU(r.CX).Inches(),
		types.EMU(r.CY).Inches()
}

// ToCM converts the rectangle to centimeter values.
func (r RectEmu) ToCM() (x, y, width, height float64) {
	return types.EMU(r.X).CM(),
		types.EMU(r.Y).CM(),
		types.EMU(r.CX).CM(),
		types.EMU(r.CY).CM()
}

// ToPixels converts the rectangle to pixel values at 96 DPI.
func (r RectEmu) ToPixels() (x, y, width, height int) {
	return types.EMU(r.X).Pixels(),
		types.EMU(r.Y).Pixels(),
		types.EMU(r.CX).Pixels(),
		types.EMU(r.CY).Pixels()
}

// IsZero returns true if the rectangle has zero area.
func (r RectEmu) IsZero() bool {
	return r.CX == 0 || r.CY == 0
}

// Contains returns true if point (px, py) is inside the rectangle.
func (r RectEmu) Contains(px, py int64) bool {
	return px >= r.X && px < r.X+r.CX && py >= r.Y && py < r.Y+r.CY
}

// Intersects returns true if this rectangle overlaps with another.
func (r RectEmu) Intersects(other RectEmu) bool {
	return r.X < other.X+other.CX &&
		r.X+r.CX > other.X &&
		r.Y < other.Y+other.CY &&
		r.Y+r.CY > other.Y
}
