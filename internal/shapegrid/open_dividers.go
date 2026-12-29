package shapegrid

import (
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Open-strip dividers (go-slide-creator-223p7).
//
// A KPI row on open ground is unpainted cells parted by hairline bars. A bar
// spans its cell, and the cell is grown to carry the slide, so the hairlines
// ran about three times as tall as the figure and caption they part. They are
// cut to the text of the row, with a modest overshoot; the cells keep their
// bounds.
const (
	// openDividerMaxPt is the widest left bar read as a divider; a wider one
	// is an emphasis bar and keeps its cell's height.
	openDividerMaxPt = 1.0
	// openDividerPadPt is how far a divider runs past the row's text.
	openDividerPadPt = 12.0
	// openDividerMeasureMargin is the side margin (7.2pt) the text measurer
	// removes from the width it is given.
	openDividerMeasureMargin = 91440
	// openDividerInkTop and openDividerInkBottom are the shares of a line's
	// size that are empty above its capitals and figures and below its
	// baseline, across the shipped faces.
	openDividerInkTop    = 0.3
	openDividerInkBottom = 0.2
)

// trimTreeDividers trims the dividers of every grid of the tree.
func trimTreeDividers(n *FitNode) {
	trimOpenDividers(n.Res)
	for _, i := range sortedChildKeys(n.Children) {
		trimTreeDividers(n.Children[i])
	}
}

// trimOpenDividers cuts the hairline bars of each open row of res to the
// height of the row's text. A row holding anything but unpainted shapes keeps
// its bars.
func trimOpenDividers(res *ResolveResult) {
	if res == nil || len(res.AccentBars) == 0 {
		return
	}
	for i := range res.AccentBars {
		bar := &res.AccentBars[i]
		if !isDivider(bar) {
			continue
		}
		top, bottom, ok := openRowTextSpan(res.Cells, bar.Bounds.Y, bar.Bounds.CY)
		if !ok {
			continue
		}
		pad := int64(openDividerPadPt * types.EMUPerPoint)
		top = max(top-pad, bar.Bounds.Y)
		bottom = min(bottom+pad, bar.Bounds.Y+bar.Bounds.CY)
		if bottom > top {
			bar.Bounds.Y, bar.Bounds.CY = top, bottom-top
		}
	}
}

func isDivider(bar *ResolvedAccentBar) bool {
	if bar.Spec == nil || bar.Decorative || bar.Spec.Width <= 0 || bar.Spec.Width > openDividerMaxPt {
		return false
	}
	return (bar.Spec.Position == "" || bar.Spec.Position == "left") && bar.Bounds.CY > bar.Bounds.CX
}

// openRowTextSpan is the vertical extent of the text of the cells standing at
// y with height cy.
func openRowTextSpan(cells []ResolvedCell, y, cy int64) (top, bottom int64, ok bool) {
	top, bottom = math.MaxInt64, math.MinInt64
	for _, c := range cells {
		at := c.CellBounds
		if at == (pptx.RectEmu{}) {
			at = c.Bounds
		}
		if c.Layer || at.Y != y || at.CY != cy {
			continue
		}
		t, b, isText, open := openCellTextSpan(c)
		if !open {
			return 0, 0, false
		}
		if isText {
			top, bottom = min(top, t), max(bottom, b)
		}
	}
	return top, bottom, bottom > top
}

// openCellTextSpan places the text block of one cell. open is false for a cell
// that is not an unpainted shape; isText is false for one without text.
func openCellTextSpan(c ResolvedCell) (top, bottom int64, isText, open bool) {
	if c.Kind != CellKindShape || c.ShapeSpec == nil || c.IconSpec != nil || isPaintedFill(c.ShapeSpec.Fill) {
		return 0, 0, false, false
	}
	if !hasNonEmptyText(c.ShapeSpec.Text) {
		return 0, 0, false, true
	}
	tb, err := ResolveTextInput(c.ShapeSpec.Text)
	if err != nil || tb == nil {
		return 0, 0, false, false
	}
	body := *tb
	for i := range body.Insets {
		body.Insets[i] += c.TextInsets[i]
	}
	insets := pptx.EffectiveTextInsets(&body, c.Bounds)
	// The reserved blank lines of a row (a missing delta or comparator) are
	// not text a divider has to part, but they are set: a centred or bottom
	// anchored block is placed with them in it (go-slide-creator-ldgb9).
	// The measurer takes a box width and removes the default side margins
	// itself; adding them back keeps a fitted figure on its one line.
	width := c.Bounds.CX - insets[0] - insets[2] + 2*openDividerMeasureMargin
	total, first, last := 0.0, -1.0, 0.0
	firstPt, lastPt := 0.0, 0.0
	for _, p := range tb.Paragraphs {
		height, fontPt, visible := openParagraphHeight(tb, p, width, c.ShapeSpec.ThemeFonts)
		if visible {
			if first < 0 {
				first, firstPt = total, fontPt
			}
			last, lastPt = total+height, fontPt
		}
		total += height
	}
	if first < 0 {
		return 0, 0, false, false
	}
	h := int64(total * types.EMUPerPoint)
	inner := c.Bounds.CY - insets[1] - insets[3]
	top = c.Bounds.Y + insets[1]
	switch tb.Anchor {
	case "ctr":
		top += (inner - h) / 2
	case "b":
		top += inner - h
	}
	// What the eye centres on is the ink: from the first line's cap height to
	// the last line's baseline, both inside their line boxes.
	first += firstPt * openDividerInkTop
	last -= lastPt * openDividerInkBottom
	return top + int64(first*types.EMUPerPoint), top + int64(last*types.EMUPerPoint), true, true
}

// openParagraphHeight is the height one paragraph sets in a box of width, its
// font size, and whether it shows any text.
func openParagraphHeight(tb *pptx.TextBody, p pptx.Paragraph, width int64, fonts pptx.ThemeFonts) (float64, float64, bool) {
	one := *tb
	one.Paragraphs = []pptx.Paragraph{p}
	paras := scaleParagraphs(&one, fonts)
	if len(paras) == 0 {
		size := 0
		for _, run := range p.Runs {
			size = max(size, run.FontSize)
		}
		pt := float64(size) / 100
		return pt*textLineHeightFactor + float64(p.SpaceAfter)/100, pt, false
	}
	block := blockHeightPt(paras, width)
	// A display figure the estimate would break mid-token: the pattern fitted
	// it to its line, so it takes one.
	if math.IsInf(block, 1) || len(strings.Fields(paras[0].text)) == 1 {
		block = paras[0].fontPt*textLineHeightFactor + paras[0].spaceAfter
	}
	return block, paras[0].fontPt, true
}
