package svggen

import (
	"fmt"
	"math"
)

// searchCalloutLabel keeps a readable callout inside the plot and clear of
// existing value, axis and annotation text — and, with clearOfMarks, of the
// chart's bars and series lines. Nearby upper-right placement wins;
// successive rows search above and below the target before refusing the layout.
func searchCalloutLabel(b *SVGBuilder, plot Rect, target Point, width, height float64, clearOfMarks bool) (Rect, bool) {
	const gap = 4.0
	area := plot.Inset(gap, gap, gap, gap)
	if width <= 0 || height <= 0 || width > area.W || height > area.H {
		return Rect{}, false
	}
	right := clampF(target.X+30, area.X, area.X+area.W-width)
	left := clampF(target.X-30-width, area.X, area.X+area.W-width)
	for step := 0; step <= int(math.Ceil(area.H/(height+gap))); step++ {
		distance := 30 + float64(step)*(height+gap)
		for _, y := range []float64{target.Y - distance - height, target.Y + distance} {
			for _, x := range []float64{right, left} {
				box := Rect{X: x, Y: y, W: width, H: height}
				if calloutLabelFits(b, box, area, target) && !(clearOfMarks && coversMarks(b, box)) {
					return box, true
				}
			}
		}
	}
	// At the plot edges, clamping the last two rows covers free space nearer
	// the target than the preferred 30pt offset.
	for _, y := range []float64{area.Y, area.Y + area.H - height} {
		for _, x := range []float64{right, left} {
			box := Rect{X: x, Y: y, W: width, H: height}
			if calloutLabelFits(b, box, area, target) && !(clearOfMarks && coversMarks(b, box)) {
				return box, true
			}
		}
	}
	if clearOfMarks {
		return searchCalloutLabelWide(b, area, target, width, height)
	}
	return Rect{}, false
}

// searchCalloutLabelWide sweeps the whole plot for the free position nearest
// the target, when nothing near it is clear of the bars, lines and reference
// rules: a callout set in the gap above a shorter bar beats text written
// across the data (go-slide-creator-m97j8).
func searchCalloutLabelWide(b *SVGBuilder, area Rect, target Point, width, height float64) (Rect, bool) {
	const stepX, stepY = 8.0, 4.0
	best, bestDist, found := Rect{}, math.Inf(1), false
	for y := area.Y; y+height <= area.Y+area.H; y += stepY {
		for x := area.X; x+width <= area.X+area.W; x += stepX {
			box := Rect{X: x, Y: y, W: width, H: height}
			if !calloutLabelFits(b, box, area, target) || coversMarks(b, box) {
				continue
			}
			dx, dy := x+width/2-target.X, y+height/2-target.Y
			if d := dx*dx + dy*dy; d < bestDist {
				best, bestDist, found = box, d, true
			}
		}
	}
	return best, found
}

// calloutLabelClearance is the gap between a bar's value label and the end
// of a callout leader aimed at that bar.
const calloutLabelClearance = 7.0

// valueLabelAbove finds the value label drawn directly above a data point:
// text centred on the point's x whose bottom edge is within a line of it.
func valueLabelAbove(b *SVGBuilder, point Point) (Rect, bool) {
	for _, existing := range b.textBoxes {
		r := existing.rect
		if point.X >= r.X-2 && point.X <= r.X+r.W+2 && r.Y+r.H <= point.Y+2 && r.Y+r.H >= point.Y-16 {
			return r, true
		}
	}
	return Rect{}, false
}

// coversMarks reports whether a callout box would sit on a bar or across a
// series line.
func coversMarks(b *SVGBuilder, box Rect) bool {
	padded := box.Inset(-3, -3, -3, -3)
	for _, o := range b.calloutObstacles {
		if padded.Intersects(o) {
			return true
		}
	}
	for _, seg := range b.calloutSegments {
		if calloutLeaderCrossesText(seg[0], seg[1], padded) {
			return true
		}
	}
	return coversRules(b, box)
}

// coversRules reports whether a callout box is struck through by an authored
// reference line.
func coversRules(b *SVGBuilder, box Rect) bool {
	padded := box.Inset(-3, -3, -3, -3)
	for _, seg := range b.calloutRules {
		if calloutLeaderCrossesText(seg[0], seg[1], padded) {
			return true
		}
	}
	return false
}

func calloutLabelFits(b *SVGBuilder, box, area Rect, target Point) bool {
	if box.X < area.X || box.Y < area.Y || box.X+box.W > area.X+area.W || box.Y+box.H > area.Y+area.H {
		return false
	}
	anchor := calloutLeaderStart(box, target)
	for _, existing := range b.textBoxes {
		if box.Inset(-3, -3, -3, -3).Intersects(existing.rect) || calloutLeaderCrossesText(anchor, target, existing.rect.Inset(-2, -2, -2, -2)) {
			return false
		}
	}
	return true
}

func calloutGeometryError(b *SVGBuilder, text string, plot Rect) error {
	message := fmt.Sprintf("callout %q cannot fit clear of chart labels at a readable size in the %.0f×%.0fpt plot; shorten the callout, use fewer annotations or series, or increase the chart frame", text, plot.W, plot.H)
	b.AddFinding(Finding{Field: "data.annotations", Code: FindingDiagramRegionOverflow, Message: message, Severity: "refuse", Fix: &FixSuggestion{Kind: FixKindReduceItems, Params: map[string]any{"alternatives": []string{"shorter callout", "fewer annotations or series", "larger chart frame"}}}})
	return &ValidationError{Field: "data.annotations", Code: FindingDiagramRegionOverflow, Message: message}
}

func calloutLeaderStart(box Rect, target Point) Point {
	return Point{X: clampF(target.X, box.X, box.X+box.W), Y: clampF(target.Y, box.Y, box.Y+box.H)}
}

// calloutLeaderCrossesText clips a segment against the font rectangle, so
// moving a caption cannot fix its box by running its leader through a value.
func calloutLeaderCrossesText(start, end Point, box Rect) bool {
	enter, leave := 0.0, 1.0
	for _, axis := range [][4]float64{{start.X, end.X, box.X, box.X + box.W}, {start.Y, end.Y, box.Y, box.Y + box.H}} {
		delta := axis[1] - axis[0]
		if math.Abs(delta) < 1e-9 {
			if axis[0] < axis[2] || axis[0] > axis[3] {
				return false
			}
			continue
		}
		a, c := (axis[2]-axis[0])/delta, (axis[3]-axis[0])/delta
		enter = math.Max(enter, math.Min(a, c))
		leave = math.Min(leave, math.Max(a, c))
		if enter > leave {
			return false
		}
	}
	return true
}
