package generator

import (
	"fmt"
	"regexp"
	"strings"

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
	capped, broken := capScaleForLongestWord(shape, params, res, cfg)
	if capped.FontScale == res.FontScale && broken == "" {
		return res, false
	}
	if broken != "" && cfg.findings != nil {
		*cfg.findings = append(*cfg.findings, newWordBrokenFinding(cfg.findingPath, broken, params, capped))
	}
	bakeTitleFit(shape, params, textfit.FitResult{FontScale: capped.FontScale})
	return capped, true
}

// newWordBrokenFinding reports a word that does not fit one line of its
// placeholder even at the smallest size the autofit allows.
func newWordBrokenFinding(path, word string, p textfit.Params, res textfit.FitResult) patterns.FitFinding {
	fontPt := float64(p.FontSizeHPt) / 100.0
	minPt := fontPt * float64(res.FontScale) / 100000.0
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
// in which case the runs are set smaller (never below the autofit floor).
func keepPinnedWordsWhole(shape *shapeXML, cfg *autofitConfig) {
	widthEMU, heightEMU := getShapeDimensions(shape)
	texts := collectParagraphTexts(shape.TextBody.Paragraphs)
	if widthEMU <= 0 || heightEMU <= 0 || len(texts) == 0 {
		return
	}
	params := buildTextfitParams(shape, widthEMU, heightEMU, texts, cfg)
	keepBodyWordsWhole(shape, params, textfit.FitResult{}, cfg)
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
