package patterns

import (
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

func cardGridHeight(grid *jsonschema.ShapeGridInput) float64 {
	if grid == nil {
		return math.Inf(1)
	}
	height := float64(max(0, len(grid.Rows)-1)) * grid.RowGap
	for _, row := range grid.Rows {
		height += max(row.MinHeight, row.MaxHeight)
	}
	return height
}

// chooseShape tries the small legal arrangement set through the real expander.
// Explicit dimensions are never reconsidered. The dominant cost is overflow
// at the written type size; aspect and last-row balance break fitting ties.
func (c *cardGrid) chooseShape(ctx ExpandContext, vals *CardGridValues, ovr *CardGridOverrides, overrides map[int]any, defaultCols, defaultRows int) (int, int) {
	w, h := sizingAreaPt(ctx)
	if w <= 0 || h <= 0 {
		return defaultCols, defaultRows
	}
	bestCols, bestRows, best := defaultCols, defaultRows, math.Inf(1)
	for columns := 1; columns <= cardGridMaxColumns; columns++ {
		rows := (len(vals.Cells) + columns - 1) / columns
		if rows > cardGridMaxRows || columns > len(vals.Cells) {
			continue
		}
		probe := *vals
		probe.Columns = columns
		grid, err := c.Expand(ctx, &probe, ovr, overrides)
		if err != nil {
			continue
		}
		height := cardGridHeight(grid)
		score := 100*math.Max(0, height/h-1) + 0.05*math.Abs(math.Log((float64(columns)/float64(rows))/(w/h)))
		// A fitting but shallow strip wastes a full slide. Prefer the fuller
		// fitting arrangement; overflow remains the dominant cost in short bands.
		score += 0.25 * math.Max(0, 0.65-height/h)
		score += 0.10 * float64(columns*rows-len(vals.Cells)) / float64(len(vals.Cells))
		if !cardGridWordsFit(ctx, vals, columns, scaleSubheadPt, scaleBodyPt) {
			// Among shapes that fit, one that breaks a word even at the
			// smallest step loses (go-slide-creator-jc65y); overflow still
			// dominates.
			score++
		}
		if columns != defaultCols {
			score += 0.025
		}
		if columns == len(vals.Cells) && cardGridOneRowWanted(len(vals.Cells)) && c.headsHoldInOneRow(ctx, vals, columns, cardGridHeadLines(height/h)) {
			// Five items read as one row of five equal columns, not as a
			// three-over-two grid whose second row is a different width
			// (go-slide-creator-pctbc); taken only when it fits.
			score -= 0.5
		}
		if score < best {
			best, bestCols, bestRows = score, columns, rows
		}
	}
	return bestCols, bestRows
}

// cardGridOneRowWanted reports whether n cards are drawn in a single row when
// the width allows: five items, the count a 3+2 grid splits unevenly.
func cardGridOneRowWanted(n int) bool { return n == 5 }

// cardGridRowHeadMaxLines is the most lines a heading may wrap to in a
// one-row grid; a longer heading sends the cards to a balanced grid. A row
// that needs under cardGridRowFilledFrac of the area holds them to
// cardGridRowShallowHeadLines: five columns of three-line headings over a
// line or two of body are a shallow strip above a blank lower third
// (go-slide-creator-lyura).
const (
	cardGridRowHeadMaxLines     = 3
	cardGridRowShallowHeadLines = 2
	cardGridRowFilledFrac       = 0.5
)

func cardGridHeadLines(fill float64) int {
	if fill < cardGridRowFilledFrac {
		return cardGridRowShallowHeadLines
	}
	return cardGridRowHeadMaxLines
}

// headsHoldInOneRow reports whether every heading wraps to at most
// maxLines at the lead step (the middle of the open heading steps) in a column of the
// content width, and no word is wider than the column (it would break
// mid-word).
func (c *cardGrid) headsHoldInOneRow(ctx ExpandContext, vals *CardGridValues, columns, maxLines int) bool {
	contentW, _ := contentAreaPt(ctx)
	textW := (equalColumnWidthPt(contentW, columns, ctx.Gap(cardGridOpenColGapPt)) - 2*defaultShapeInsetLRPt) * (1 - cardGridOpenWrapSlack)
	for _, cell := range vals.Cells {
		if measuredLines(cell.Header, ctx.Theme.BodyFont, true, scaleLeadPt, textW) > maxLines {
			return false
		}
		for _, word := range strings.FieldsFunc(cell.Header, func(r rune) bool { return r == ' ' || r == '-' }) {
			if measuredLines(word, ctx.Theme.BodyFont, true, scaleLeadPt, textW) > 1 {
				return false
			}
		}
	}
	return true
}
