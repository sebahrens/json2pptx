package generator

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// contentFitColumnWidths sizes the columns of a table that is not a pure
// financial grid from measured text: each column gets at least the width of
// its longest word (a word is never broken) and, room permitting, the width of
// its longest cell on one line. Spare width goes to the wrapping text columns;
// a table of short columns only spreads it evenly. When the single-line widths
// do not fit, the shortfall is taken from the columns in proportion to how far
// they exceed their minimum, so the widest prose column wraps first
// (go-slide-creator-bc3xs). ok is false when the text cannot be measured or
// the minimums alone exceed the width: the caller keeps its proportional rule.
func contentFitColumnWidths(numCols int, availableWidth int64, headers []string, rows [][]types.TableCell, fontSize int, fonts ...string) ([]int64, bool) {
	if numCols < 2 || availableWidth <= int64(numCols) {
		return nil, false
	}
	natural, minimum, numeric, ok := measureTableColumns(numCols, headers, rows, fontSize, tableMeasureFont(fonts))
	if !ok {
		return nil, false
	}
	var sumMin, sumNat int64
	for i := range natural {
		// Slack over the measured text keeps a renderer with slightly
		// different metrics from wrapping the widest word or cell.
		minimum[i] = max(minimum[i]*106/100, 4*cellMargin, min(7*types.EMUPerInch/10, availableWidth/int64(numCols)/2))
		natural[i] = natural[i] * 106 / 100
		if numeric[i] {
			// A number column breathes: a figure set flush to a cell edge
			// reads as a grid line, not a value.
			natural[i] = max(natural[i]*125/100, 8*types.EMUPerInch/10)
		}
		natural[i] = max(natural[i], minimum[i])
		sumMin += minimum[i]
		sumNat += natural[i]
	}
	if sumMin > availableWidth {
		return nil, false
	}
	if sumNat <= availableWidth {
		return spreadSpareWidth(natural, numeric, availableWidth-sumNat), true
	}
	return shrinkToWidth(natural, minimum, availableWidth-sumMin), true
}

// measureTableColumns measures each column's longest cell on one line
// (natural), its longest word (minimum) and whether every cell is numeric. ok
// is false when the text cannot be measured.
func measureTableColumns(numCols int, headers []string, rows [][]types.TableCell, fontSize int, font string) (natural, minimum []int64, numeric []bool, ok bool) {
	measure := func(text string, size int, bold bool) (int64, bool) {
		w, err := textfit.MeasureLineWidth(text, font, float64(size)/100)
		if bold {
			w = w * 108 / 100
		}
		return w, err == nil
	}
	headerSize := fontSize * engineDefaultHeaderFontSize / engineDefaultRowFontSize
	natural = make([]int64, numCols)
	minimum = make([]int64, numCols)
	numeric = make([]bool, numCols)
	for i := range numeric {
		numeric[i] = true
	}
	take := func(col int, text string, size int, bold bool) bool {
		text = strings.TrimSpace(text)
		if text == "" {
			return true
		}
		line, ok := measure(text, size, bold)
		if !ok {
			return false
		}
		natural[col] = max(natural[col], line+2*cellMargin)
		for _, word := range strings.Fields(text) {
			w, ok := measure(word, size, bold)
			if !ok {
				return false
			}
			minimum[col] = max(minimum[col], w+2*cellMargin)
		}
		return true
	}
	for i, h := range headers {
		if i < numCols && !take(i, h, headerSize, true) {
			return nil, nil, nil, false
		}
	}
	for _, row := range rows {
		for i, cell := range row {
			if i >= numCols || cell.IsMerged {
				continue
			}
			if !take(i, cell.Content, fontSize, i == 0) {
				return nil, nil, nil, false
			}
			if strings.TrimSpace(cell.Content) != "" && !numericTableCell(cell.Content) {
				numeric[i] = false
			}
		}
	}
	return natural, minimum, numeric, true
}

// spreadSpareWidth gives each column its single-line width plus a share of the
// spare: wrapping text columns take it in proportion to their width; with
// none, every column shares it evenly.
func spreadSpareWidth(natural []int64, numeric []bool, spare int64) []int64 {
	numCols := len(natural)
	widths := make([]int64, numCols)
	var textWeight int64
	for i := range natural {
		if !numeric[i] {
			textWeight += natural[i]
		}
	}
	var given int64
	for i := range widths {
		widths[i] = natural[i]
		var share int64
		switch {
		case textWeight > 0 && !numeric[i]:
			share = spare * natural[i] / textWeight
		case textWeight == 0:
			share = spare / int64(numCols)
		}
		widths[i] += share
		given += share
	}
	widths[0] += spare - given
	return widths
}

// shrinkToWidth starts every column at its minimum and shares room in
// proportion to how far its single-line width exceeds that minimum.
func shrinkToWidth(natural, minimum []int64, room int64) []int64 {
	widths := make([]int64, len(natural))
	var want int64
	for i := range natural {
		want += natural[i] - minimum[i]
	}
	var given int64
	for i := range widths {
		share := room * (natural[i] - minimum[i]) / want
		widths[i] = minimum[i] + share
		given += share
	}
	widest := 0
	for i := range widths {
		if widths[i] > widths[widest] {
			widest = i
		}
	}
	widths[widest] += room - given
	return widths
}
