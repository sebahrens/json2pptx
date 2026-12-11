package patterns

import "math"

// pentagonTabPointPt is the depth of the point of a pentagon label tab: the
// one value labeled-rows, framework-grid, scqa-summary, arch-stack and the
// matrix-2x2 axis bars share.
const pentagonTabPointPt = 12.0

// pointAdj is a pentagon's "adj" for a point pointPt deep on a shape w x h:
// the preset states it as a share (x100000) of the shorter side.
func pointAdj(pointPt, w, h float64) int64 {
	short := math.Min(w, h)
	if short <= 0 {
		return 0
	}
	return int64(math.Round(math.Min(pointPt/short, 0.5) * 100000))
}
