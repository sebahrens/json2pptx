package fitfindings

import (
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// NarrowWrapFitLines is the line count the suggested word budget fits.
const NarrowWrapFitLines = 4

// RowBoxes describes the boxes of the grid row a cell sits in: how many there
// are, the width they span and the gap between two of them.
type RowBoxes struct {
	N             int
	SpanPt, GapPt float64
}

// RowBoxesOf measures the row of cell among the grid's resolved shape cells.
func RowBoxesOf(cells []shapegrid.ResolvedCell, cell shapegrid.ResolvedCell) RowBoxes {
	var left, right, widths int64
	n := 0
	for _, c := range cells {
		if c.RowIdx != cell.RowIdx || c.Kind != shapegrid.CellKindShape || c.ShapeSpec == nil || len(c.ShapeSpec.Text) == 0 || c.Bounds.CX <= 0 {
			continue
		}
		if n == 0 || c.Bounds.X < left {
			left = c.Bounds.X
		}
		if n == 0 || c.Bounds.X+c.Bounds.CX > right {
			right = c.Bounds.X + c.Bounds.CX
		}
		widths += c.Bounds.CX
		n++
	}
	rb := RowBoxes{N: n, SpanPt: float64(right-left) / types.EMUPerPoint}
	if n > 1 {
		rb.GapPt = math.Max(float64(right-left-widths)/types.EMUPerPoint/float64(n-1), 0)
	}
	return rb
}

// WidthForLines is the narrowest text width (whole points) at which p wraps to
// at most maxLines lines.
func (m *GeomMeasurer) WidthForLines(p GeomParagraph, fromPt float64, maxLines int) float64 {
	lo, hi := math.Floor(fromPt), math.Floor(fromPt)
	for range 12 {
		hi *= 2
		if lines, _ := m.ParagraphLines(p, hi); lines <= maxLines {
			break
		}
	}
	for hi-lo > 1 {
		mid := math.Floor((lo + hi) / 2)
		if lines, _ := m.ParagraphLines(p, mid); lines <= maxLines {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi
}

// MaxBoxesFor is how many boxes the row holds once each is wide enough for p
// to wrap to NarrowWrapFitLines lines: the row's span, shared between boxes
// that keep their text margin (boxPt - availPt) and the gap between them.
func (m *GeomMeasurer) MaxBoxesFor(p GeomParagraph, availPt, boxPt float64, row RowBoxes) int {
	if row.N < 2 || row.SpanPt <= 0 || boxPt <= 0 {
		return 0
	}
	need := m.WidthForLines(p, availPt, NarrowWrapFitLines) + math.Max(boxPt-availPt, 0)
	boxes := int(math.Floor((row.SpanPt + row.GapPt) / (need + row.GapPt)))
	return min(max(boxes, 1), row.N-1)
}

// ParagraphLines greedily wraps one paragraph at availPt and returns its line
// count and word count, with the font metrics textBlockPt uses.
func (m *GeomMeasurer) ParagraphLines(p GeomParagraph, availPt float64) (lines, words int) {
	space := m.WidthPt(" ", p.SizePt, p.Bold)
	lines, lineW := 1, 0.0
	for _, w := range strings.Fields(p.Text) {
		words++
		ww := m.WidthPt(w, p.SizePt, p.Bold)
		switch {
		case lineW == 0:
			lineW = ww
		case lineW+space+ww <= availPt:
			lineW += space + ww
		default:
			lines++
			lineW = ww
		}
	}
	return lines, words
}

// WordsFittingLines is the longest word prefix of p that wraps to at most
// maxLines at availPt.
func (m *GeomMeasurer) WordsFittingLines(p GeomParagraph, availPt float64, maxLines int) int {
	fields := strings.Fields(p.Text)
	for n := len(fields); n > 0; n-- {
		q := p
		q.Text = strings.Join(fields[:n], " ")
		if lines, _ := m.ParagraphLines(q, availPt); lines <= maxLines {
			return n
		}
	}
	return 0
}
