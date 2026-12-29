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
	// openDividerLineFactor is a line's height over its size.
	openDividerLineFactor = 1.2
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
	// not text a divider has to part.
	visible := *tb
	visible.Paragraphs = nil
	for _, p := range tb.Paragraphs {
		var text strings.Builder
		for _, run := range p.Runs {
			text.WriteString(run.Text)
		}
		if strings.TrimSpace(text.String()) != "" {
			visible.Paragraphs = append(visible.Paragraphs, p)
		}
	}
	paras := scaleParagraphs(&visible, c.ShapeSpec.ThemeFonts)
	if len(paras) == 0 {
		return 0, 0, false, false
	}
	block := blockHeightPt(paras, c.Bounds.CX-insets[0]-insets[2])
	if math.IsInf(block, 1) {
		// A display figure the estimate would break mid-token: the pattern
		// fitted it to its line, so it takes one.
		block = 0
		for _, p := range paras {
			block += p.fontPt*openDividerLineFactor + p.spaceAfter
		}
	}
	h := int64(block * types.EMUPerPoint)
	inner := c.Bounds.CY - insets[1] - insets[3]
	top = c.Bounds.Y + insets[1]
	switch tb.Anchor {
	case "ctr":
		top += (inner - h) / 2
	case "b":
		top += inner - h
	}
	return top, top + h, true, true
}
