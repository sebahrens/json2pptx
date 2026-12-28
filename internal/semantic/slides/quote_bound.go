package slides

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

// Pull-quote treatment on a template's own quote layout
// (go-slide-creator-f3kp9): the quotation is set in typographic quotes at a
// display size, the attribution on its own line in a smaller secondary style.

// quoteDisplayPts are the display sizes tried, largest first, above the
// placeholder's own size.
var quoteDisplayPts = []float64{36, 32}

// attributionLead opens an attribution line folded under its quote.
const attributionLead = "\u2014 "

// typographicQuotes wraps text in curly quotes unless it already opens with a
// quotation mark.
func typographicQuotes(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsAny(string([]rune(text)[:1]), "\"'\u201c\u2018\u201e\u00ab\u2039\u300c\u300e") {
		return text
	}
	return "\u201c" + text + "\u201d"
}

// styleBoundQuote raises a bound quotation to the largest display size its
// frame holds and marks a folded attribution line for the secondary style.
func styleBoundQuote(item *deckinput.ContentInput, f slotField, box SlotBox) {
	item.PullQuote = strings.Contains(f.Text, "\n"+attributionLead)
	// A short quotation sits in the middle of its frame, whatever its size.
	item.VerticalAlign = "center"
	// A size that keeps the quotation on one line beats a larger one that
	// leaves a word or two on a second.
	quote, _, _ := strings.Cut(f.Text, "\n")
	var fit float64
	for _, pt := range quoteDisplayPts {
		if pt <= box.Pt {
			break
		}
		try := box
		try.Pt, try.NoShrink, try.MinFill, try.MinInk, try.DensityPt = pt, true, 0, 0, false
		if ok, _ := try.Fits(fieldParagraphs(f)); !ok {
			continue
		}
		if m, err := textfit.MeasureRun(quote, box.Font, pt, box.measure(), 0); err == nil && m.Lines == 1 {
			fit = pt
			break
		}
		if fit == 0 {
			fit = pt
		}
	}
	if fit > 0 {
		item.FontSize = &fit
	}
}
