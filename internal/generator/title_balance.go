package generator

import (
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

// Title line balancing (go-slide-creator-58dhw).
//
// A title that wraps with one word alone on its last line reads as an
// accident. After the measured fit is baked, a single-paragraph title with
// such a widow gets a right margin (marR) that narrows its measure until the
// lines even out; the line count and the fitted size never change
// (textfit.BalancedMarginEMU). Centred titles split the margin across both
// sides so they stay centred. Titles whose alignment cannot be resolved, or
// that are right-aligned or justified, are left alone.

// balanceTitleLines applies the balancing margin to a fitted title.
func balanceTitleLines(shape *shapeXML, params textfit.Params, result textfit.FitResult, cfg *autofitConfig) {
	if result.Overflow || shape.TextBody == nil || len(params.Paragraphs) != 1 || len(shape.TextBody.Paragraphs) != 1 {
		return
	}
	para := &shape.TextBody.Paragraphs[0]
	align := ""
	if para.Properties != nil {
		align = para.Properties.Algn
	}
	if align == "" {
		if cfg.inherited == nil {
			return // alignment unknown: a one-sided margin could shift a centred title
		}
		align = cfg.inherited.Align
	}
	if align != "" && align != "l" && align != "ctr" {
		return
	}
	sizeHPt := params.FontSizeHPt
	if result.FontScale > 0 {
		sizeHPt = scaleHPt(sizeHPt, result.FontScale)
	}
	if sizeHPt <= 0 {
		return
	}
	lines := func(s string, width int64) int {
		m, err := textfit.MeasureRun(s, params.FontName, float64(sizeHPt)/100, width, 0)
		if err != nil || (m.FontSubstituted && !arialMetric(params.FontName)) {
			return -1 // without the title's own metrics a margin could add a line
		}
		return m.Lines
	}
	margin := int(textfit.BalancedMarginEMU(lines, params.Paragraphs[0], params.WidthEMU))
	if margin <= 0 || !marginKeepsWordsWhole(shape, params, sizeHPt, margin, cfg) {
		return
	}
	props := paragraphPropertiesXML{}
	if para.Properties != nil {
		props = *para.Properties // copy: pPr pointers may be shared
	}
	right := margin
	if align == "ctr" {
		left := margin / 2
		if props.MarL != nil {
			left += *props.MarL
		}
		props.MarL = &left
		right = margin - margin/2
	}
	props.MarR = &right
	para.Properties = &props
}

// arialMetric reports fonts the Liberation Sans fallback measures faithfully.
func arialMetric(font string) bool {
	switch strings.ToLower(strings.TrimSpace(font)) {
	case "arial", "helvetica", "liberation sans", "arimo":
		return true
	}
	return false
}

var layoutTitlePhRegexp = regexp.MustCompile(`<p:ph\b[^>]*\btype="(?:title|ctrTitle)"`)

// layoutTitleAlign returns the level-1 alignment the layout's title
// placeholder declares in its own lstStyle, or "" when it declares none.
func (ctx *singlePassContext) layoutTitleAlign(layoutID string) string {
	data, err := ctx.readFileWithSyntheticFallback(LayoutPath(layoutID))
	if err != nil {
		return ""
	}
	for _, sp := range pptx.ShapeElementRE.FindAllString(string(data), -1) {
		if !layoutTitlePhRegexp.MatchString(sp) {
			continue
		}
		if m := pptx.ListStyleRE.FindStringSubmatch(sp); m != nil {
			return template.ListStyleLvl1Align(m[1])
		}
		return ""
	}
	return ""
}

// PredictTitleWidow reports, for a title measured as in with fit result res,
// whether it wraps with one word alone on its last line (widow) and whether
// generation's balanceTitleLines would repair that with a right margin
// (balanced). It runs the generator's own line counter at the generator's own
// width and scaled size, so validate predicts the title that is written
// rather than re-measuring it against a different measure. ok is false when
// the title cannot be measured with its own metrics (a substituted font
// measures a different face than the renderer shows), so a caller keeps its
// coarser verdict then.
func PredictTitleWidow(in TitleFitInput, res textfit.FitResult) (widow, balanced, ok bool) {
	params := titleFitParams(in)
	if res.Overflow || len(params.Paragraphs) != 1 {
		return false, false, false
	}
	sizeHPt := params.FontSizeHPt
	if res.FontScale > 0 {
		sizeHPt = scaleHPt(sizeHPt, res.FontScale)
	}
	if sizeHPt <= 0 || params.WidthEMU <= 0 {
		return false, false, false
	}
	lines := func(s string, width int64) int {
		m, err := textfit.MeasureRun(s, params.FontName, float64(sizeHPt)/100, width, 0)
		if err != nil || (m.FontSubstituted && !arialMetric(params.FontName)) {
			return -1
		}
		return m.Lines
	}
	text := strings.Join(strings.Fields(params.Paragraphs[0]), " ")
	n := lines(text, params.WidthEMU)
	if n < 0 {
		return false, false, false
	}
	cut := strings.LastIndex(text, " ")
	if cut < 0 || n < 2 || lines(text[:cut], params.WidthEMU) != n-1 {
		return false, false, true
	}
	return true, textfit.BalancedMarginEMU(lines, text, params.WidthEMU) > 0, true
}
