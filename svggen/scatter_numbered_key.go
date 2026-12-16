package svggen

import (
	"fmt"
	"math"
)

// scatterKeyMaxEntries is the most numbered labels a chart lists in its key;
// past it the key is a table of its own and the labels stay reported only.
const scatterKeyMaxEntries = 12

// numberSkipped gives each point whose label found no spot a number, drawn on
// the bubble or beside the point, and lists "n  label" in a key placed in a
// free corner of the plot (go-slide-creator-en5go). It returns how many labels
// it numbered: 0, with nothing drawn, when the key finds no free room.
func (p *scatterLabelPlacer) numberSkipped(idx []int) int {
	if len(idx) == 0 || len(idx) > scatterKeyMaxEntries {
		return 0
	}
	b := p.b
	rows := make([]string, len(idx))
	keyW := 0.0
	maxText := math.Max(p.area.W*0.3, p.font*12)
	for k, i := range idx {
		text := b.TruncateToWidth(p.labels[i].text, maxText)
		rows[k] = fmt.Sprintf("%d  %s", k+1, text)
		w, _ := b.MeasureText(rows[k])
		keyW = math.Max(keyW, w*1.1)
	}
	keyH := p.labelH * float64(len(rows))
	keyRect, ok := p.freeBlock(keyW, keyH)
	if !ok {
		return 0
	}
	p.placed = append(p.placed, keyRect)

	numbered := make([]int, 0, len(idx))
	for k, i := range idx {
		lab := p.labels[i]
		num := []string{fmt.Sprintf("%d", k+1)}
		w, _ := b.MeasureText(num[0])
		if p.placeInside(lab, num, w*1.1) {
			numbered = append(numbered, k)
			continue
		}
		placed, _ := p.placeBeside(i, lab, num, w*1.1, math.Max(lab.radius, 2)+2)
		if !placed {
			placed = p.placeNumberOnPoint(lab, num[0], w*1.1)
		}
		if placed {
			numbered = append(numbered, k)
		}
	}
	if len(numbered) == 0 {
		return 0
	}
	// The key lists only the labels that were numbered, one row each.
	b.Push()
	defer b.Pop()
	b.SetFontSize(p.font)
	b.SetTextColor(b.StyleGuide().Palette.TextPrimary)
	for row, k := range numbered {
		cell := Rect{X: keyRect.X, Y: keyRect.Y + float64(row)*p.labelH, W: keyRect.W, H: p.labelH}
		p.drawLines([]string{rows[k]}, keyRect.X, TextAlignLeft, cell)
	}
	return len(numbered)
}

// freeBlock finds a w x h rectangle in the label area clear of placed labels
// and markers: the four corners first, then a scan of the area.
func (p *scatterLabelPlacer) freeBlock(w, h float64) (Rect, bool) {
	a := p.area
	if a.W < w || a.H < h {
		return Rect{}, false
	}
	const edge = 4.0
	corners := []Rect{
		{X: a.X + a.W - w - edge, Y: a.Y + edge, W: w, H: h},
		{X: a.X + a.W - w - edge, Y: a.Y + a.H - h - edge, W: w, H: h},
		{X: a.X + edge, Y: a.Y + edge, W: w, H: h},
		{X: a.X + edge, Y: a.Y + a.H - h - edge, W: w, H: h},
	}
	for _, r := range corners {
		if p.free(r, -1) {
			return r, true
		}
	}
	step := math.Max(p.labelH, 8)
	for y := a.Y + edge; y+h <= a.Y+a.H; y += step {
		for x := a.X + a.W - w - edge; x >= a.X; x -= step {
			if r := (Rect{X: x, Y: y, W: w, H: h}); p.free(r, -1) {
				return r, true
			}
		}
	}
	return Rect{}, false
}

// placeNumberOnPoint writes a number on its own bubble, at the centre or on a
// ring inside the bubble's edge, clear of the other numbers and the key. In a
// cluster of overlapping bubbles no clear spot lies beside the point, but the
// number still names the bubble it sits on.
func (p *scatterLabelPlacer) placeNumberOnPoint(lab scatterLabel, num string, w float64) bool {
	h := p.labelH
	reach := math.Max(lab.radius-h/2, 0)
	type spot struct{ dx, dy float64 }
	spots := []spot{{0, 0}}
	for _, f := range []float64{0.5, 1} {
		for k := 0; k < 8; k++ {
			a := float64(k) * math.Pi / 4
			spots = append(spots, spot{math.Cos(a) * reach * f, math.Sin(a) * reach * f})
		}
	}
	for _, sp := range spots {
		cx, cy := lab.x+sp.dx, lab.y+sp.dy
		r := cornerRect(cx-w/2, cy-h/2, cx+w/2, cy+h/2)
		if !p.inArea(r) || p.overlaps(r) {
			continue
		}
		p.b.Push()
		p.b.SetTextColor(lab.fill.TextColorFor())
		p.drawLines([]string{num}, cx, TextAlignCenter, r)
		p.b.Pop()
		p.placed = append(p.placed, r)
		return true
	}
	return false
}
