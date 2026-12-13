package template

import (
	"slices"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Picture-filled art scattered over a page (cut-out figures, brush strokes,
// photographs in the corners) leaves no side stripe or footer block the frame
// reserves, so content sat on it whenever no plain layout existed
// (go-slide-creator-hnp68). artFreeContent finds the largest rectangle of the
// content frame that no art covers; a layout that keeps most of the frame in
// one such rectangle uses it as the content frame, any other keeps the frame
// and the deck-level CONTENT_OVER_CHROME finding.

const (
	// artFreeMinSharePct is the share of the content frame the art-free
	// rectangle must keep.
	artFreeMinSharePct = 55
	// artFreeMinAspect and artFreeMaxAspect (width / height, in hundredths)
	// bound the rectangle's shape: a sliver is not a content frame.
	artFreeMinAspect = 80
	artFreeMaxAspect = 600
	// artFreeMaxObstacles bounds the search.
	artFreeMaxObstacles = 40
)

// artFreeContent returns the largest art-free rectangle inside content, and
// whether it qualifies (at least artFreeMinSharePct of the frame, a sane
// aspect). A frame no picture art touches does not qualify: whatever makes
// the layout busy is not art this can step around.
func artFreeContent(content ChromeRect, art []types.DecorRegion, slideW, slideH int64) (ChromeRect, bool) {
	if content.CX <= 0 || content.CY <= 0 {
		return content, false
	}
	var obstacles []ChromeRect
	for _, a := range art {
		if a.Width <= 0 || a.Height <= 0 {
			continue
		}
		x0, y0 := max(a.X, content.X), max(a.Y, content.Y)
		x1, y1 := min(a.X+a.Width, content.X+content.CX), min(a.Y+a.Height, content.Bottom())
		if x1 > x0 && y1 > y0 && a.Width*a.Height*2 > slideW*slideH {
			return content, false // a photograph behind the whole page: no free rectangle
		}
		if x1 > x0 && y1 > y0 {
			obstacles = append(obstacles, ChromeRect{X: x0, Y: y0, CX: x1 - x0, CY: y1 - y0})
		}
	}
	if len(obstacles) == 0 {
		return content, false // nothing to carve: the layout is busy for another reason
	}
	if len(obstacles) > artFreeMaxObstacles {
		return content, false
	}
	best := largestFreeRect(content, obstacles)
	if best.CX <= 0 || best.CY <= 0 || best.CX*best.CY*100 < content.CX*content.CY*artFreeMinSharePct {
		return content, false
	}
	if aspect := best.CX * 100 / best.CY; aspect < artFreeMinAspect || aspect > artFreeMaxAspect {
		return content, false
	}
	return best, true
}

// largestFreeRect is the largest rectangle inside content that none of the
// obstacles (already clipped to content) overlaps: for every column between two
// obstacle edges, the tallest gap between the obstacles crossing it.
func largestFreeRect(content ChromeRect, obstacles []ChromeRect) ChromeRect {
	xs := []int64{content.X, content.X + content.CX}
	for _, o := range obstacles {
		xs = append(xs, o.X, o.X+o.CX)
	}
	slices.Sort(xs)
	xs = slices.Compact(xs)
	best := ChromeRect{}
	for i := 0; i < len(xs); i++ {
		for j := i + 1; j < len(xs); j++ {
			if r := tallestGap(content, obstacles, xs[i], xs[j]); r.CX*r.CY > best.CX*best.CY {
				best = r
			}
		}
	}
	return best
}

// tallestGap is the largest rectangle of the column [x0, x1] of content that
// the obstacles crossing the column leave free.
func tallestGap(content ChromeRect, obstacles []ChromeRect, x0, x1 int64) ChromeRect {
	type band struct{ y0, y1 int64 }
	var blocked []band
	for _, o := range obstacles {
		if o.X < x1 && o.X+o.CX > x0 {
			blocked = append(blocked, band{o.Y, o.Y + o.CY})
		}
	}
	slices.SortFunc(blocked, func(a, b band) int { return int(a.y0 - b.y0) })
	best := ChromeRect{}
	consider := func(y0, y1 int64) {
		if y1 > y0 && (y1-y0) > best.CY {
			best = ChromeRect{X: x0, Y: y0, CX: x1 - x0, CY: y1 - y0}
		}
	}
	cursor := content.Y
	for _, b := range blocked {
		consider(cursor, b.y0)
		cursor = max(cursor, b.y1)
	}
	consider(cursor, content.Bottom())
	return best
}
