package generator

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// An unreadable-text refusal names the box it measured and the way out in the
// same response: the box size, the size the text renders at, how many
// characters the box holds at the readable minimum, and a bigger placeholder
// of the layout (or the box size to look for in another layout). A refusal
// that said only "renders at 9.9pt" left an agent to guess, and to guess again
// after each of the other boxes it did not name (go-slide-creator-7hskf).

// Fix.Params keys the refusal's box measurement travels in.
const (
	paramBoxWidthIn  = "box_w_in"
	paramBoxHeightIn = "box_h_in"
	paramTextChars   = "text_chars"
	paramFitsChars   = "fits_chars"
	paramNeedHeight  = "need_h_in"
	paramBoxName     = "box_name"
)

const emuPerInch = 914400.0

// addRefusalBoxParams records on f the measurement refusalAdvice words: the
// box, the text length and the characters of that text that read in the box.
func addRefusalBoxParams(f *patterns.FitFinding, shape *shapeXML, params textfit.Params, floorHPt int) {
	if f == nil || f.Fix == nil || params.WidthEMU <= 0 || params.HeightEMU <= 0 {
		return
	}
	p := f.Fix.Params
	p[paramBoxWidthIn] = float64(params.WidthEMU) / emuPerInch
	p[paramBoxHeightIn] = float64(params.HeightEMU) / emuPerInch
	if shape != nil {
		if name := shape.NonVisualProperties.ConnectionNonVisual.Name; name != "" {
			p[paramBoxName] = name
		}
	}
	total := 0
	for _, para := range params.Paragraphs {
		total += utf8.RuneCountInString(para)
	}
	p[paramTextChars] = total
	p[paramFitsChars] = charsReadableInBox(params, floorHPt)
	if need := heightReadableIn(params, floorHPt); need > 0 {
		p[paramNeedHeight] = need
	}
}

// readsAtFloor reports whether params' text, set as given, reads at or above
// floorHPt: it fits the box and the autofit leaves it at the floor or more.
func readsAtFloor(params textfit.Params, floorHPt int) bool {
	res, err := textfit.Calculate(params)
	if err != nil || res.Overflow {
		return false
	}
	scaled := params.FontSizeHPt
	if res.FontScale > 0 {
		scaled = params.FontSizeHPt * res.FontScale / 100000
	}
	return scaled >= floorHPt
}

// withFloorSize is params at the size the density policy raises a box whose
// inherited size is under the minimum to.
func withFloorSize(params textfit.Params, floorHPt int) textfit.Params {
	if params.FontSizeHPt <= 0 {
		params.FontSizeHPt = tokens.BodyDefaultHPt
	}
	params.FontSizeHPt = max(params.FontSizeHPt, floorHPt)
	return params
}

// prefixParams is params cut to its first n runes, counted over all paragraphs
// in order: the paragraphs after the cut go, with their spacings and indents,
// so the measure keeps the structure the fit that refused had.
func prefixParams(params textfit.Params, n int) textfit.Params {
	p := params
	p.Paragraphs = nil
	for _, para := range params.Paragraphs {
		if n <= 0 {
			break
		}
		r := []rune(para)
		if len(r) > n {
			r = r[:n]
		}
		n -= len(r)
		p.Paragraphs = append(p.Paragraphs, strings.TrimSpace(string(r)))
	}
	p.ExtraSpacingsPt = headOf(params.ExtraSpacingsPt, len(p.Paragraphs))
	p.LeftMarginsPt = headOf(params.LeftMarginsPt, len(p.Paragraphs))
	return p
}

// evenParams is params with every paragraph cut to the same share, n of the
// total runes, keeping all paragraphs and their spacings: the measure of a text
// shortened bullet by bullet.
func evenParams(params textfit.Params, n, total int) textfit.Params {
	p := params
	p.Paragraphs = make([]string, len(params.Paragraphs))
	for i, para := range params.Paragraphs {
		r := []rune(para)
		if keep := len(r) * n / max(total, 1); keep < len(r) {
			r = r[:keep]
		}
		p.Paragraphs[i] = strings.TrimSpace(string(r))
	}
	return p
}

func headOf(s []float64, n int) []float64 {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// charsReadableInBox is the number of characters, over all paragraphs, that
// the box holds at or above floorHPt, measured with the refused fit's own
// paragraphs, spacings, indents and insets. The text is shortened either way
// an author would: trailing paragraphs dropped, or every paragraph cut by the
// same share; the budget is the smaller of the two, so following it by either
// route is not refused. 0 when even one word does not read.
func charsReadableInBox(params textfit.Params, floorHPt int) int {
	params = withFloorSize(params, floorHPt)
	total := 0
	for _, para := range params.Paragraphs {
		total += utf8.RuneCountInString(para)
	}
	bisect := func(shape func(int) textfit.Params) int {
		lo, hi := 0, total
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if readsAtFloor(shape(mid), floorHPt) {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		return lo
	}
	prefix := bisect(func(n int) textfit.Params { return prefixParams(params, n) })
	even := bisect(func(n int) textfit.Params { return evenParams(params, n, total) })
	return min(prefix, even)
}

// heightReadableIn is the smallest box height, in inches and above the refused
// box's own, at which the whole text reads at floorHPt in the box's width; 0
// when no height up to four times the box holds it (the text, not the box, is
// the problem then).
func heightReadableIn(params textfit.Params, floorHPt int) float64 {
	params = withFloorSize(params, floorHPt)
	reads := func(h int64) bool {
		p := params
		p.HeightEMU = h
		return readsAtFloor(p, floorHPt)
	}
	lo, hi := params.HeightEMU, params.HeightEMU*4
	if !reads(hi) {
		return 0
	}
	for hi-lo > 9144 { // 0.01in
		mid := (lo + hi) / 2
		if reads(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return float64(hi) / emuPerInch
}

// refusalAdvice is the sentence appended to a TEXT_BELOW_READABLE_MIN refusal:
// box, rendered size, character budget and where to put the text instead. It
// is "" for a refusal that carries no box measurement (a grid cell).
func (ctx *singlePassContext) refusalAdvice(f patterns.FitFinding, slides []SlideSpec) string {
	if f.Fix == nil {
		return ""
	}
	p := f.Fix.Params
	w, _ := p[paramBoxWidthIn].(float64)
	h, _ := p[paramBoxHeightIn].(float64)
	if w <= 0 || h <= 0 {
		return ""
	}
	actual, _ := p["actual_pt"].(float64)
	min, _ := p["min_pt"].(float64)
	chars, _ := p[paramTextChars].(int)
	fits, _ := p[paramFitsChars].(int)
	need, _ := p[paramNeedHeight].(float64)
	var b strings.Builder
	fmt.Fprintf(&b, " [box %.2f x %.2fin", w, h)
	if name, _ := p[paramBoxName].(string); name != "" {
		fmt.Fprintf(&b, " (%s)", name)
	}
	fmt.Fprintf(&b, ", %d characters render at %.1fpt, minimum %.0fpt; ", chars, actual, min)
	// A refusal whose repair keeps every word (a split) states the budget as a
	// fact about the box: it must not tell the author to cut source.
	keepsSource := strings.HasPrefix(f.Fix.Kind, "split") || strings.Contains(f.Message, "preserve all source")
	switch {
	case fits > 0 && fits < chars && keepsSource:
		fmt.Fprintf(&b, "one slide of this box reads at most %d characters", fits)
	case fits > 0 && fits < chars:
		fmt.Fprintf(&b, "shorten the text to at most %d characters", fits)
	case fits > 0 && keepsSource:
		b.WriteString("split the text over more slides")
	case fits > 0:
		b.WriteString("shorten the text")
	default:
		b.WriteString("this box cannot hold readable text of any length at its own size")
	}
	if alt := ctx.roomierPlaceholder(f.Path, slides, w*h); alt != "" {
		fmt.Fprintf(&b, ", or put it in %s", alt)
	} else if need > 0 {
		// Rounded up, so the box named is never smaller than the one refused.
		fmt.Fprintf(&b, ", or choose a layout with a text box at least %.1f x %.1fin", math.Ceil(w*10)/10, math.Ceil(need*10)/10)
	} else if fits > 0 {
		b.WriteString("; no taller box of this width holds the whole text at the minimum")
	}
	b.WriteString("]")
	return b.String()
}

// roomierPlaceholder names the largest text placeholder of the slide's layout
// that no content block of the slide fills and that is clearly bigger than the
// refused box (area in square inches), or "" when the layout has none.
func (ctx *singlePassContext) roomierPlaceholder(path string, slides []SlideSpec, areaIn2 float64) string {
	idx := slidepath.SlideIndex(path)
	if ctx.profile == nil || idx < 0 || idx >= len(slides) {
		return ""
	}
	layout := ctx.profile.Layout(slides[idx].LayoutID)
	if layout == nil {
		return ""
	}
	used := map[string]bool{}
	for _, c := range slides[idx].Content {
		used[c.PlaceholderID] = true
	}
	var best *types.PlaceholderInfo
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		if ph.Type != types.PlaceholderBody && ph.Type != types.PlaceholderContent || used[ph.ID] {
			continue
		}
		if a := float64(ph.Bounds.Width) * float64(ph.Bounds.Height) / (emuPerInch * emuPerInch); a < areaIn2*1.5 {
			continue
		}
		if best == nil || ph.Bounds.Width*ph.Bounds.Height > best.Bounds.Width*best.Bounds.Height {
			best = ph
		}
	}
	if best == nil {
		return ""
	}
	return fmt.Sprintf("the unused placeholder %q (%.2f x %.2fin)", best.ID, float64(best.Bounds.Width)/emuPerInch, float64(best.Bounds.Height)/emuPerInch)
}
