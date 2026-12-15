package semantic

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Cover-family slides (title, section, closing) on a named layout.
//
// A cover's words go into the layout's own title (and subtitle) placeholders;
// nothing is drawn over a content zone. The checks a drawn exhibit needs (a
// content zone of a size, no picture placeholder to cover) do not apply: a
// cover layout is built from a title, a line or two of text and artwork, and
// its zone is the strip the text sits in. What decides is whether the layout
// has a title to carry the headline and whether the headline fits it, measured
// in the layout's inherited type (go-slide-creator-86moj).

// coverFamily reports the kinds whose words sit in a layout's own title
// placeholders: the opening, the dividers and the closing.
func coverFamily(kind SlideKind) bool {
	return kind == KindTitle || kind == KindSection || kind == KindClosing
}

// coverHostable reports whether a cover-family slide can sit on the layout, and
// why not when it cannot: no title placeholder, a chart or table in the way, or
// a headline that does not fit the title frame at the layout's own size and its
// autofit floor. Picture placeholders are not in the way: the slide does not
// emit the ones it leaves empty (the layout's artwork stays).
func coverHostable(lm *types.LayoutMetadata, analysis *types.TemplateAnalysis, sl *deckinput.SlideInput) (bool, string) {
	s := shapeOf(lm)
	switch {
	case s.title == 0 && s.image+s.chart+s.table+s.other+len(s.bodies)+s.badges == 0:
		return false, coverageReason(lm, s)
	case s.title == 0:
		return false, "the layout has no title placeholder to carry the headline"
	case s.title > 1:
		return false, coverageReason(lm, s)
	case s.chart+s.table > 0:
		return false, "the layout holds a chart or table placeholder, which a cover does not fill"
	}
	ph := titlePlaceholder(lm)
	if ph == nil || hiddenTitle(lm) {
		return false, "the layout hides its title placeholder"
	}
	if why := headlineMisfit(ph, slideTitleText(sl)); why != "" {
		return false, why
	}
	return true, ""
}

// slideTitleText is the headline a compiled slide puts in its title placeholder.
func slideTitleText(sl *deckinput.SlideInput) string {
	for _, c := range sl.Content {
		if c.PlaceholderID == "title" && c.TextValue != nil {
			return strings.TrimSpace(*c.TextValue)
		}
	}
	return ""
}

// headlineMisfit says why a headline does not fit a title placeholder even
// after the render's fit pass: measured in the placeholder's own frame, type
// size and face. A headline that wraps or shrinks fits; one that overflows at
// the smallest size does not.
func headlineMisfit(ph *types.PlaceholderInfo, title string) string {
	if title == "" || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 || ph.FontSize <= 0 {
		return ""
	}
	res, err := generator.MeasureTitleFit(generator.TitleFitInputForPlaceholder(title, ph))
	if err != nil || !res.Overflow {
		return ""
	}
	return fmt.Sprintf("the headline (%d chars) does not fit the layout's %.1fin wide title placeholder even at its smallest size", len([]rune(title)), float64(ph.Bounds.Width)/types.EMUPerInch)
}
