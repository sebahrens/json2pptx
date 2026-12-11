package patterns

import (
	"math"
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ---------------------------------------------------------------------------
// Content sizing helpers for patterns that size their own rows from the text
// they carry (table-highlight, exec-summary, image-text-split,
// chart-insights-split). Expand stays pure: measurement uses the embedded
// font metrics of internal/textfit (deterministic across platforms) and the
// content-area estimate from the expand context — no I/O.
// ---------------------------------------------------------------------------

const (
	// measureRunInsetPt is the side inset textfit.MeasureRun removes from the
	// width it is handed (the OOXML 0.1in default).
	measureRunInsetPt = 7.2
	sizingSafetyPt    = 4.0  // slack so rounding never pushes text into autofit
	sizingBoldWidth   = 0.94 // bold glyphs run ~6% wider than the regular face
)

// sizedPara is one paragraph measured for height estimation.
type sizedPara struct {
	text         string
	sizePt       float64
	bold         bool
	spaceAfterPt float64
	// bullet marks a real bulleted paragraph. Its text starts after the
	// hanging indent (shapegrid.BulletHangPt, 0.65em), which is about the
	// advance of a "• " prefix, so it is measured with that prefix: sizing
	// stays identical to the typed-glyph form it replaced.
	bullet bool
}

var sizingTagRe = regexp.MustCompile(`<[^>]+>`)

// paragraphLines returns how many lines p wraps to in a text frame widthPt
// wide (the frame width including the shape's left/right insets).
func paragraphLines(ctx ExpandContext, p sizedPara, widthPt float64) int {
	return paragraphLinesIn(ctx.Theme.BodyFont, p, widthPt)
}

// paragraphLinesIn is paragraphLines for a caller that holds the theme body
// font rather than the expand context.
func paragraphLinesIn(bodyFont string, p sizedPara, widthPt float64) int {
	text := strings.TrimSpace(sizingTagRe.ReplaceAllString(p.text, ""))
	if text == "" {
		return 0
	}
	if p.bullet {
		text = "• " + text // the hanging indent's width (see sizedPara.bullet)
	}
	textW := math.Max(widthPt-2*defaultShapeInsetLRPt, 1)
	if p.bold {
		textW *= sizingBoldWidth
	}
	// MeasureRun removes its own 7.2pt sides from the width it is handed.
	w := textW + 2*measureRunInsetPt
	font := strings.TrimSpace(bodyFont)
	if font == "" {
		font = "Arial"
	}
	lines := 0
	m, err := textfit.MeasureRun(text, font, p.sizePt, int64(w*types.EMUPerPoint), 0)
	if err != nil || m.Lines <= 0 {
		// Font cache unavailable: fall back to the average-advance estimate
		// (the frame width excludes the default insets).
		lines = estimateWrappedLines(text, p.sizePt, textW)
	} else {
		lines = m.Lines
	}
	// The fit report's character-capacity model (internal/textcapacity)
	// budgets lines × "n"-width characters and flags cells above 110% of
	// that budget (counting inline markup such as <b> tags). Reserve enough
	// lines to stay inside it too, so a pattern sized here never ships a
	// fit_overflow on its own content.
	cpl := math.Floor((widthPt - 2*defaultShapeInsetLRPt) / (sizingCapacityEm * p.sizePt))
	if cpl >= 1 {
		capLines := int(math.Ceil(float64(len([]rune(strings.TrimSpace(p.text)))) / (cpl * sizingCapacitySlack)))
		if capLines > lines {
			lines = capLines
		}
	}
	return lines
}

const (
	sizingCapacityEm    = 0.556 // advance of "n" in Liberation Sans (the capacity model's probe glyph)
	sizingCapacitySlack = 1.08  // stay a little inside the 110% overflow band
)

// sizedBlockHeightPt estimates the rendered height (points) of paras inside a
// text frame widthPt wide, including the default top/bottom insets and a small
// safety margin.
func sizedBlockHeightPt(ctx ExpandContext, paras []sizedPara, widthPt float64) float64 {
	return sizedBlockHeightIn(ctx.Theme.BodyFont, paras, widthPt)
}

// sizedBlockHeightIn is sizedBlockHeightPt for a caller that holds the theme
// body font rather than the expand context.
func sizedBlockHeightIn(bodyFont string, paras []sizedPara, widthPt float64) float64 {
	total := 0.0
	for i, p := range paras {
		lines := paragraphLinesIn(bodyFont, p, widthPt)
		if lines == 0 {
			continue
		}
		total += float64(lines) * p.sizePt * contentLineHeight
		if i < len(paras)-1 {
			total += p.spaceAfterPt
		}
	}
	return total + 2*defaultShapeInsetTBPt + sizingSafetyPt
}

// sizedTextHeightPt is the text-only counterpart of sizedBlockHeightPt for
// callers that hold the width inside the shape insets (textW) and add the
// insets and padding themselves: the height of paras stacked in textW, without
// the top / bottom insets and the safety slack. It sizes with the same line
// model as every other row-sizing caller (bold width, capacity-model lines).
func sizedTextHeightPt(bodyFont string, textW float64, paras ...textParagraph) float64 {
	sized := make([]sizedPara, 0, len(paras))
	for _, p := range paras {
		sized = append(sized, sizedPara{text: p.text, sizePt: shapegrid.EffectiveTextSizePt(p.size), bold: p.bold})
	}
	return sizedBlockHeightIn(bodyFont, sized, textW+2*defaultShapeInsetLRPt) - 2*defaultShapeInsetTBPt - sizingSafetyPt
}

// Generation expands patterns before the layout's content zone is resolved,
// so without explicit layout bounds the shape-grid default bounds overstate
// the real zone (bundled templates: 824-828pt × 333-360pt vs the 864 × 389pt
// default). Sizing against a conservatively shrunk default means rows can
// only gain slack when the real zone is larger — never lose it.
const (
	sizingDefaultWidthFrac  = 0.955
	sizingDefaultHeightFrac = 0.855
)

// sizingAreaPt returns the pattern's content-area size in points for the
// row-sizing stack (paragraphLines / sizedBlockHeightPt): the
// caller's layout bounds when known, else a conservative estimate derived from
// the shape-grid default bounds for the slide (16:9 when the context carries
// no slide size).
func sizingAreaPt(ctx ExpandContext) (w, h float64) {
	if ctx.LayoutBounds.Width > 0 && ctx.LayoutBounds.Height > 0 {
		return float64(ctx.LayoutBounds.Width) / types.EMUPerPoint, float64(ctx.LayoutBounds.Height) / types.EMUPerPoint
	}
	sw, sh := ctx.SlideWidth, ctx.SlideHeight
	if sw <= 0 || sh <= 0 {
		sw, sh = 12192000, 6858000
	}
	db := shapegrid.DefaultBounds(sw, sh)
	w, h = float64(db.CX)*sizingDefaultWidthFrac/types.EMUPerPoint, float64(db.CY)*sizingDefaultHeightFrac/types.EMUPerPoint
	// A template grid narrows the estimate the way it narrows the real zone
	// (margin_pct, title_gap_pt); without one the estimate is unchanged.
	if ctx.TemplateGrid() != nil {
		gw, gh := ctx.gridDefaultArea(int64(w*types.EMUPerPoint), int64(h*types.EMUPerPoint), sw)
		w, h = min(w, float64(gw)/types.EMUPerPoint), min(h, float64(gh)/types.EMUPerPoint)
	}
	return w, h
}

// pctOf converts a point extent into a percentage of total (rounded to 0.1).
func pctOf(pt, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return math.Round(pt/total*1000) / 10
}

// schemeContrast returns the WCAG contrast ratio between two colours (scheme
// names or hex) resolved against the expand context's theme; ok is false when
// either colour cannot be resolved.
func schemeContrast(ctx ExpandContext, fg, bg string) (float64, bool) {
	f, fok := resolveThemeColor(ctx, fg)
	b, bok := resolveThemeColor(ctx, bg)
	if !fok || !bok {
		return 0, false
	}
	return f.ContrastWith(b), true
}

// inkOnLight returns preferred when it reads against the lt1 background at
// minRatio or better, otherwise dk1. Without a theme it trusts preferred.
// readableDimAlpha returns the text opacity (percent) to dim ink on the lt1
// surface: want when it keeps minRatio, else the next 5% step that does, else
// 0 (opaque). Without a theme it trusts want. It lets a "50% dk1" design
// intent survive the WCAG contrast pass instead of being swapped for another
// ink wholesale (go-slide-creator-r3gsw).
func readableDimAlpha(ctx ExpandContext, ink string, want, minRatio float64) float64 {
	c, ok := resolveThemeColor(ctx, ink)
	bg, bgOK := resolveThemeColor(ctx, "lt1")
	if !ok || !bgOK {
		return want
	}
	for a := want; a < 100; a += 5 {
		if EffectiveColorMods(c, ColorMods{Alpha: a / 100}, bg).ContrastWith(bg) >= minRatio {
			return a
		}
	}
	return 0
}

// accentInkOnLight returns accent when it reads on lt1 at minRatio, else dk2,
// else dk1 — the accent family first, so numerals keep the template's
// colour where they can.
func accentInkOnLight(ctx ExpandContext, accent string, minRatio float64) string {
	for _, ink := range []string{accent, "dk2"} {
		if ratio, ok := schemeContrast(ctx, ink, "lt1"); !ok || ratio >= minRatio {
			return ink
		}
	}
	return "dk1"
}

func inkOnLight(ctx ExpandContext, preferred string, minRatio float64) string {
	ratio, ok := schemeContrast(ctx, preferred, "lt1")
	if !ok || ratio >= minRatio {
		return preferred
	}
	return "dk1"
}
