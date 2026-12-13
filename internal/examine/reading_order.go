package examine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Reading order and role hints for a layout's boxes (go-slide-creator-bf54o).
//
// A template names its boxes in the order its author drew them (body is the
// bottom-left caption, body_2 the top-left one), so an agent filling boxes in
// id order reads a page scrambled, and anonymous boxes say nothing of their
// role. SlotHint orders the boxes top to bottom, left to right and gives each a
// terse hint: its row and column, the picture a caption sits under, the
// figure of a big-number layout. Portable ids are not touched.

const (
	rowTolEMU       = 182880 // 0.2 in: tops within it share a row
	colTolEMU       = 274320 // 0.3 in: lefts within it share a column
	captionGapEMU   = 548640 // 0.6 in: a caption sits this close under its picture
	figureMinPt     = 36.0
	figureOverOther = 1.5
)

// SlotHint is one box's place in a layout's reading order.
type SlotHint struct {
	// Index is the box's position in the layout's placeholder list.
	Index int
	// Pos is "r<row>c<column>", 1-based, among all boxes ("r<row>" for a box
	// spanning the columns); "" for page chrome.
	Pos string
	// Role is "figure" for the big-number box of a stat layout, "caption of <id>"
	// for a text box under a picture box, "" otherwise.
	Role string
}

// String is the hint as listed beside a box: "r2c1 figure".
func (h SlotHint) String() string {
	return strings.TrimSpace(h.Pos + " " + h.Role)
}

// ReadingOrder returns one hint per placeholder, in reading order (rows top to
// bottom, boxes of a row left to right); page chrome (date, footer, slide
// number) follows with no position.
func ReadingOrder(phs []types.PlaceholderInfo) []SlotHint {
	var placed, chrome []int
	for i := range phs {
		if types.IsAutoFilledPlaceholder(phs[i].ID) || phs[i].Type == types.PlaceholderOther {
			chrome = append(chrome, i)
		} else {
			placed = append(placed, i)
		}
	}
	rows := clusterEMU(placed, rowTolEMU, func(i int) int64 { return phs[i].Bounds.Y })
	spans := spanning(phs, placed)
	var inCols []int
	for _, i := range placed {
		if !spans[i] {
			inCols = append(inCols, i)
		}
	}
	cols := clusterEMU(inCols, colTolEMU, func(i int) int64 { return phs[i].Bounds.X })
	slices.SortStableFunc(placed, func(a, b int) int {
		if rows[a] != rows[b] {
			return rows[a] - rows[b]
		}
		return int(phs[a].Bounds.X - phs[b].Bounds.X)
	})
	roles := slotRoles(phs, placed)
	out := make([]SlotHint, 0, len(phs))
	for _, i := range placed {
		pos := fmt.Sprintf("r%d", rows[i])
		if !spans[i] {
			pos += fmt.Sprintf("c%d", cols[i])
		}
		out = append(out, SlotHint{Index: i, Pos: pos, Role: roles[i]})
	}
	for _, i := range chrome {
		out = append(out, SlotHint{Index: i})
	}
	return out
}

// spanning marks the boxes much wider than the layout's usual box (a title or
// a strip over the columns): they sit in a row but in no column.
func spanning(phs []types.PlaceholderInfo, placed []int) map[int]bool {
	widths := make([]int64, len(placed))
	for k, i := range placed {
		widths[k] = phs[i].Bounds.Width
	}
	slices.Sort(widths)
	out := map[int]bool{}
	if len(widths) == 0 {
		return out
	}
	median := widths[len(widths)/2]
	for _, i := range placed {
		out[i] = 2*phs[i].Bounds.Width > 3*median
	}
	return out
}

// clusterEMU numbers (from 1) the groups the items fall in by one coordinate:
// a value within tol of its group's first joins it.
func clusterEMU(items []int, tol int64, coord func(int) int64) map[int]int {
	sorted := slices.Clone(items)
	slices.SortStableFunc(sorted, func(a, b int) int { return int(coord(a) - coord(b)) })
	out := make(map[int]int, len(items))
	n, anchor := 0, int64(0)
	for k, i := range sorted {
		if k == 0 || coord(i)-anchor > tol {
			n++
			anchor = coord(i)
		}
		out[i] = n
	}
	return out
}

// slotRoles finds the figure box of a big-number layout and the pictures'
// captions.
func slotRoles(phs []types.PlaceholderInfo, placed []int) map[int]string {
	roles := map[int]string{}
	var text []int
	for _, i := range placed {
		switch phs[i].Type {
		case types.PlaceholderBody, types.PlaceholderContent:
			text = append(text, i)
		}
	}
	markFigures(phs, text, roles)
	for _, i := range text {
		if pic := captionedPicture(phs, placed, i); pic >= 0 {
			roles[i] = "caption of " + phs[pic].ID
		}
	}
	return roles
}

// markFigures marks the text boxes set far larger than every other text box:
// the number of a stat layout, whose smaller boxes are its label and unit.
func markFigures(phs []types.PlaceholderInfo, text []int, roles map[int]string) {
	top, next := 0, 0
	for _, i := range text {
		switch fs := phs[i].FontSize; {
		case fs > top:
			next, top = top, fs
		case fs < top && fs > next:
			next = fs
		}
	}
	if next == 0 || float64(top)/100 < figureMinPt || float64(top) < figureOverOther*float64(next) {
		return
	}
	for _, i := range text {
		if phs[i].FontSize == top {
			roles[i] = "figure"
		}
	}
}

// captionedPicture is the picture box a text box sits directly under, or -1.
func captionedPicture(phs []types.PlaceholderInfo, placed []int, text int) int {
	t := phs[text].Bounds
	best, bestGap := -1, int64(captionGapEMU)+1
	for _, p := range placed {
		pb := phs[p].Bounds
		if phs[p].Type != types.PlaceholderImage || p == text {
			continue
		}
		gap := t.Y - (pb.Y + pb.Height)
		if gap < -91440 || gap > captionGapEMU || !overlapsHalf(t, pb) {
			continue
		}
		if gap < bestGap {
			best, bestGap = p, gap
		}
	}
	return best
}

// overlapsHalf reports whether the boxes share at least half the narrower one's width.
func overlapsHalf(a, b types.BoundingBox) bool {
	lo, hi := max(a.X, b.X), min(a.X+a.Width, b.X+b.Width)
	return hi-lo > 0 && 2*(hi-lo) >= min(a.Width, b.Width)
}
