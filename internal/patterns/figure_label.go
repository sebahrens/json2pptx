package patterns

import (
	"encoding/json"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// A figure label is a short label that carries a number and a space ("2023
// EBITDA", "Q3 2027", "9.5 h"). Broken across two lines it reads as two
// fragments, so a pattern that sets one gives it the width it needs (or a
// smaller step) before it lets it wrap. The same predicate pptx.WrappedFigures
// reports on.

// figureLabelMaxRunes is the longest label counted as a figure label.
const figureLabelMaxRunes = 16

// figureLabelInsetPt is the side text margin of a cell that holds a figure label
// in a column too narrow for it at the uniform margin.
const figureLabelInsetPt = 2.0

// isFigureLabel reports whether s is a short label of a digit and a space.
func isFigureLabel(s string) bool {
	t := strings.TrimSpace(s)
	return len([]rune(t)) <= figureLabelMaxRunes && strings.ContainsFunc(t, unicode.IsDigit) && strings.ContainsFunc(t, unicode.IsSpace)
}

// figureHoldsLine reports whether text, set with insetPt side margins in a
// shape widthPt wide, stays on one line with shapegrid.RenderFaceSlack to spare.
func figureHoldsLine(fonts pptx.ThemeFonts, text json.RawMessage, widthPt, insetPt float64) bool {
	inner := widthPt - 2*insetPt
	if inner <= 0 {
		return false
	}
	return rowTextNeedPt(fonts, text, inner/shapegrid.RenderFaceSlack+2*insetPt) <= rowTextNeedPt(fonts, text, labelUnwrappedWidthPt)
}

// holdFigureOnLine returns the label cell's text with its side margins cut to
// figureLabelInsetPt when label is a figure label that would not hold one line
// in a cell widthPt wide at the uniform margin.
func holdFigureOnLine(fonts pptx.ThemeFonts, label string, text json.RawMessage, widthPt float64) json.RawMessage {
	if widthPt <= 0 || !isFigureLabel(label) || labelHoldsLine(fonts, text, widthPt) {
		return text
	}
	return withTextInsetSides(text, figureLabelInsetPt, "inset_left", "inset_right")
}

// figureLabels returns the figure labels among labels.
func figureLabels(labels []string) []string {
	var out []string
	for _, l := range labels {
		if isFigureLabel(l) {
			out = append(out, l)
		}
	}
	return out
}
