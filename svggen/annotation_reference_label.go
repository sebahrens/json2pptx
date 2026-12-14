package svggen

import "sort"

// drawReferenceLabel writes a horizontal reference line's label. It prefers
// the line's right end above the line (the usual place), then its left end,
// the gaps between data marks, and the same spots below the line, taking the
// first that stays off every bar, series line and drawn text. When the line
// runs across marks everywhere (every bar taller than the benchmark), the
// label keeps the right end but sits on a page-coloured chip so it stays
// legible instead of printing across a bar (go-slide-creator-m97j8).
func drawReferenceLabel(b *SVGBuilder, label string, plot Rect, y float64, ink Color) {
	style := b.StyleGuide()
	size := style.Typography.SizeSmall
	width, _ := b.MeasureText(label)
	const gap = 4.0
	boxAt := func(x float64, above bool) Rect {
		if above {
			return Rect{X: x, Y: y - gap - size, W: width, H: size + 3}
		}
		return Rect{X: x, Y: y + gap - 1, W: width, H: size + 3}
	}
	xs := []float64{plot.X + plot.W - gap - width, plot.X + gap}
	obstacles := append([]Rect(nil), b.calloutObstacles...)
	sort.Slice(obstacles, func(i, j int) bool { return obstacles[i].X < obstacles[j].X })
	for i := 0; i+1 < len(obstacles); i++ {
		if left, right := obstacles[i].X+obstacles[i].W, obstacles[i+1].X; right-left >= width+2*gap {
			xs = append(xs, left+(right-left-width)/2)
		}
	}
	for _, above := range []bool{true, false} {
		for _, x := range xs {
			if x < plot.X || x+width > plot.X+plot.W {
				continue
			}
			if box := boxAt(x, above); !referenceLabelBlocked(b, box) {
				drawReferenceLabelText(b, label, box, above, y, ink, false)
				return
			}
		}
	}
	// Beside the line's end, outside the plot, when the layout left room.
	if x := plot.X + plot.W + gap; x+width <= b.Width() {
		box := Rect{X: x, Y: y - (size+3)/2, W: width, H: size + 3}
		if !referenceLabelBlocked(b, box) {
			b.Push()
			b.SetTextColor(annotationLabelInk(style, ink))
			b.SetFontSize(size)
			b.DrawText(label, x, y+size/3, TextAlignLeft, TextBaselineAlphabetic)
			b.Pop()
			return
		}
	}
	box := boxAt(plot.X+plot.W-gap-width, true)
	drawReferenceLabelText(b, label, box, true, y, ink, true)
}

func referenceLabelBlocked(b *SVGBuilder, box Rect) bool {
	padded := box.Inset(-2, -2, -2, -2)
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
	for _, existing := range b.textBoxes {
		if padded.Intersects(existing.rect) {
			return true
		}
	}
	return false
}

func drawReferenceLabelText(b *SVGBuilder, label string, box Rect, above bool, y float64, ink Color, chip bool) {
	style := b.StyleGuide()
	size := style.Typography.SizeSmall
	if chip {
		paper := style.Palette.Background
		if paper.A == 0 {
			paper = Color{R: 255, G: 255, B: 255, A: 1}
		}
		paper.A = 0.92
		b.Push()
		b.SetFillColor(paper)
		b.SetStrokeColor(Color{A: 0})
		b.DrawRoundedRect(box.Inset(-2, -1, -2, -1), 2)
		b.Pop()
	}
	b.Push()
	b.SetTextColor(annotationLabelInk(style, ink))
	b.SetFontSize(size)
	baseline := y - 4
	if !above {
		baseline = y + 4 + size
	}
	b.DrawText(label, box.X, baseline, TextAlignLeft, TextBaselineAlphabetic)
	b.Pop()
}

// annotationLabelInk is the colour a reference-line label is written in: the
// line's own colour, darkened or lightened until it reads on the page. Text
// takes its colour from SetTextColor, not from the fill colour the labels used
// to set, which text never read (go-slide-creator-5peeu).
func annotationLabelInk(style *StyleGuide, line Color) Color {
	page := style.Palette.Background.Opaque()
	if style.Palette.Background.A == 0 {
		page = Color{R: 255, G: 255, B: 255, A: 1}
	}
	return EnsureContrast(line.Opaque(), page, diagramInkMinimum)
}
