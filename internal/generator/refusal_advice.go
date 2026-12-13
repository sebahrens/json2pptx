package generator

import (
	"fmt"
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
	if need := heightAtFloorIn(params, floorHPt); need > 0 {
		p[paramNeedHeight] = need
	}
}

// charsReadableInBox is the longest prefix, in characters, of params' text that
// the box holds at or above floorHPt; 0 when even one word does not read.
func charsReadableInBox(params textfit.Params, floorHPt int) int {
	text := strings.Join(params.Paragraphs, " ")
	runes := []rune(text)
	if params.FontSizeHPt <= 0 {
		params.FontSizeHPt = tokens.BodyDefaultHPt
	}
	// A box whose inherited size is under the minimum still holds text set at
	// the minimum (the density policy raises it there): measure from that size.
	params.FontSizeHPt = max(params.FontSizeHPt, floorHPt)
	reads := func(n int) bool {
		p := params
		p.Paragraphs = []string{strings.TrimSpace(string(runes[:n]))}
		p.ExtraSpacingsPt, p.LeftMarginsPt = nil, nil
		res, err := textfit.Calculate(p)
		if err != nil || res.Overflow {
			return false
		}
		scaled := p.FontSizeHPt
		if res.FontScale > 0 {
			scaled = p.FontSizeHPt * res.FontScale / 100000
		}
		return scaled >= floorHPt
	}
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if reads(mid) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// heightAtFloorIn is the box height, in inches, the whole text needs at
// floorHPt in the box's width (0 when it cannot be measured).
func heightAtFloorIn(params textfit.Params, floorHPt int) float64 {
	p := params
	p.FontSizeHPt = floorHPt
	h, err := textfit.MeasureHeight(p)
	if err != nil || h <= 0 {
		return 0
	}
	return float64(h)/emuPerInch + 0.1 // the box's own insets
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
	switch {
	case fits > 0 && fits < chars:
		fmt.Fprintf(&b, "shorten the text to at most %d characters", fits)
	case fits > 0:
		b.WriteString("shorten the text")
	default:
		b.WriteString("this box cannot hold readable text of any length at its own size")
	}
	if alt := ctx.roomierPlaceholder(f.Path, slides, w*h); alt != "" {
		fmt.Fprintf(&b, ", or put it in %s", alt)
	} else if need > 0 {
		fmt.Fprintf(&b, ", or choose a layout with a text box at least %.1f x %.1fin", w, need)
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
