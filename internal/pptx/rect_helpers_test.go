package pptx

import "github.com/sebahrens/json2pptx/internal/types"

// RectFromInches builds a RectEmu from inch values; a test convenience.
func RectFromInches(x, y, width, height float64) RectEmu {
	return RectEmu{
		X:  types.FromInches(x).Int64(),
		Y:  types.FromInches(y).Int64(),
		CX: types.FromInches(width).Int64(),
		CY: types.FromInches(height).Int64(),
	}
}
