package generator

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// keepBodyWordsWhole is the body counterpart of a title's longest-word cap: a
// word is never broken inside ("Cancellatio / ns" in a SWOT circle, "Trac / k"
// on a tab label). The text shrinks until its widest word fits one line, down
// to the autofit floor; a word that still does not fit is reported as
// placeholder_overflow rather than broken silently
// (go-slide-creator-9fgdk). When the size is lowered it is written into the
// runs, because LibreOffice re-shrinks a bare normAutofit by height alone and
// ignores the word; baked reports that, so the caller drops the font scale.
func keepBodyWordsWhole(shape *shapeXML, params textfit.Params, res textfit.FitResult, cfg *autofitConfig) (textfit.FitResult, bool) {
	capped, broken := capScaleForWords(shape, params, res, cfg, true)
	if capped.FontScale == res.FontScale && broken == "" {
		return res, false
	}
	if broken != "" && cfg.findings != nil {
		*cfg.findings = append(*cfg.findings, newWordBrokenFinding(cfg.findingPath, broken, params, capped))
	}
	if capped.FontScale != res.FontScale {
		bakeTitleFit(shape, params, textfit.FitResult{FontScale: capped.FontScale})
		return capped, true
	}
	return capped, false
}

// newWordBrokenFinding reports a word that does not fit one line of its
// placeholder even at the smallest size the autofit allows.
func newWordBrokenFinding(path, word string, p textfit.Params, res textfit.FitResult) patterns.FitFinding {
	fontPt := float64(p.FontSizeHPt) / 100.0
	scale := res.FontScale
	if scale <= 0 {
		scale = 100000 // not shrunk: the word breaks at the size it has
	}
	minPt := fontPt * float64(scale) / 100000.0
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: "placeholder",
			Path:    path,
			Code:    patterns.ErrCodePlaceholderOverflow,
			Message: fmt.Sprintf(
				"the word %q is wider than its %.1f\" placeholder even at %.0fpt and breaks inside; use a shorter word or a wider layout",
				word, float64(p.WidthEMU)/types.EMUPerInch, minPt),
			Fix: &patterns.FixSuggestion{
				Kind:   "reduce_text",
				Params: map[string]any{"word": strings.TrimSpace(word), "min_font_pt": minPt},
			},
		},
		Action:  "shrink_or_split",
		Allowed: &patterns.Extent{WidthEMU: p.WidthEMU, HeightEMU: p.HeightEMU},
	}
}

// keepPinnedWordsWhole applies the same rule to a placeholder the template pins
// with noAutofit: its size stays unless a word of the text would break inside,
// in which case the runs are set smaller, never below the autofit floor or the
// readable floor. It returns the font scale it wrote (100000 when none), so the
// size finding reports what the runs now say.
func keepPinnedWordsWhole(shape *shapeXML, cfg *autofitConfig) int {
	widthEMU, heightEMU := getShapeDimensions(shape)
	texts := collectParagraphTexts(shape.TextBody.Paragraphs)
	if widthEMU <= 0 || heightEMU <= 0 || len(texts) == 0 {
		return 100000
	}
	params := buildTextfitParams(shape, widthEMU, heightEMU, texts, cfg)
	res, baked := keepBodyWordsWhole(shape, params, textfit.FitResult{}, cfg)
	if baked && res.FontScale > 0 {
		return res.FontScale
	}
	return 100000
}

// wordBreakChars are the characters a renderer may wrap after: hyphens, dashes
// and the slash.
const wordBreakChars = "-/\u2010\u2013\u2014"

// wholeWords are the units of a body's text that a renderer never breaks
// inside. Without ws.segments (titles) they are the whitespace-separated
// tokens. With it, a token is cut after each break opportunity the renderers
// share: LibreOffice's ICU line breaker and PowerPoint both wrap after a hyphen
// and after a slash (not before a digit), so "world-energy-outlook" and a URL's
// path segments are several words. A dot or "@" is no opportunity there, so an
// e-mail address without a hyphen stays one word: the conservative reading.
func wholeWords(text string, ws titleWordStyle) []string {
	fields := strings.Fields(text)
	if !ws.segments {
		return fields
	}
	var out []string
	for _, f := range fields {
		runes := []rune(f)
		start := 0
		for i, r := range runes {
			if i+1 >= len(runes) || i == start || !strings.ContainsRune(wordBreakChars, r) {
				continue
			}
			if next := runes[i+1]; (next >= '0' && next <= '9') || strings.ContainsRune(wordBreakChars, next) {
				continue
			}
			out = append(out, string(runes[start:i+1]))
			start = i + 1
		}
		out = append(out, string(runes[start:]))
	}
	// A single glyph cannot break inside: it never overflows by being "too
	// wide", and narrowTextBox (which routes it to a chip it fits) agrees.
	whole := out[:0]
	for _, w := range out {
		if utf8.RuneCountInString(w) > 1 {
			whole = append(whole, w)
		}
	}
	return whole
}

var layoutPrstRegexp = regexp.MustCompile(`prst="(\w+)"`)

// wordFitParams narrows the width a word must fit to the text rectangle of the
// layout's preset geometry: a SWOT circle (ellipse) holds text in the square
// inscribed in it, not in its bounding box ("Cancellatio / ns" in a 2.1" circle).
func wordFitParams(shape *shapeXML, p textfit.Params) textfit.Params {
	if shape.layoutFrame == nil {
		return p
	}
	m := layoutPrstRegexp.FindStringSubmatch(shape.layoutFrame.GeometryXML)
	if m == nil {
		return p
	}
	w, _ := pptx.PresetTextRectSize(m[1], -1, pptx.RectEmu{CX: p.WidthEMU, CY: p.HeightEMU})
	if w > 0 && w < p.WidthEMU {
		p.WidthEMU = w
	}
	return p
}

// paragraphSideMarginsEMU is the widest left and right margin (marL, marR) any
// paragraph of the shape declares itself: a layout that sets a title in from
// both sides leaves a word that much less width.
func paragraphSideMarginsEMU(shape *shapeXML) (left, right int64) {
	for _, para := range shape.TextBody.Paragraphs {
		if para.Properties == nil {
			continue
		}
		if para.Properties.MarL != nil {
			left = max(left, int64(*para.Properties.MarL))
		}
		if para.Properties.MarR != nil {
			right = max(right, int64(*para.Properties.MarR))
		}
	}
	return left, right
}

// marginKeepsWordsWhole reports whether narrowing the measure by margin (EMU)
// still leaves room for the widest word of the title at sizeHPt: a balancing
// margin that squeezes the line below a word makes the renderer break it
// inside ("Frontlin / e crew", go-slide-creator-9fgdk). Words that cannot be
// measured do not veto the margin.
func marginKeepsWordsWhole(shape *shapeXML, p textfit.Params, sizeHPt, margin int, cfg *autofitConfig) bool {
	ws := sectionTitleWordStyleFor(shape, cfg)
	text := strings.Join(p.Paragraphs, " ")
	if ws.caps {
		text = strings.ToUpper(text)
	}
	avail := wordFitParams(shape, p).WidthEMU - titleInsetsEMU(shape.TextBody.BodyProperties) - int64(margin)
	if left, right := paragraphSideMarginsEMU(shape); left+right > 0 {
		avail -= left + right
	}
	return wordBrokenAt(text, sizeHPt, avail, p.FontName, ws) == ""
}
