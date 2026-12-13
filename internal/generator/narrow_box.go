package generator

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A decorative chip a template draws beside a picture (gbif "Title 3": a
// 0.39in green tab whose own prompt is a blank) is too narrow for any word at
// the smallest readable size. The renderer breaks the word between letters
// ("0" over "1") and nothing was reported, because a noAutofit box is never
// measured (go-slide-creator-s1f4t). Text that cannot be set whole at the
// policy floor in such a box is not written: the box keeps the layout's own
// drawing and a CONTENT_DROPPED review finding names the box, its width and
// the way out.

// narrowBoxCause is the Fix.Params["cause"] of that CONTENT_DROPPED finding.
const narrowBoxCause = "box_too_narrow"

// narrowBoxEmFactor is how many ems of the readable-floor size the text width
// of a "narrow" box stays under: a box that holds under two average glyphs.
// A wider box with one long word (a URL in a 3in column) is a wrapping
// matter, not a narrow box, and keeps its text.
const narrowBoxEmFactor = 1.2

// textNarrowBox describes a placeholder too narrow for a word of the text.
type textNarrowBox struct {
	word     string
	usablePt float64 // width the text may use, insets taken off
	neededPt float64 // width the word needs at the policy floor
	floorPt  float64
	widthIn  float64 // box width in inches
}

// narrowTextBox reports whether a box widthEMU wide (insets lIns and rIns) is
// narrower than narrowBoxEmFactor ems of floorPt and cannot set a word of
// words whole at floorPt.
func narrowTextBox(widthEMU, lIns, rIns int64, floorPt float64, words []string, fontName string) (textNarrowBox, bool) {
	usable := float64(widthEMU - lIns - rIns)
	if len(words) == 0 || floorPt <= 0 || widthEMU <= 0 || usable >= narrowBoxEmFactor*floorPt*types.EMUPerPoint {
		return textNarrowBox{}, false
	}
	var worst textNarrowBox
	for _, w := range words {
		wEMU, err := textfit.MeasureLineWidth(w, fontName, floorPt)
		if err != nil || float64(wEMU) <= usable {
			continue
		}
		if need := float64(wEMU) / types.EMUPerPoint; need > worst.neededPt {
			worst = textNarrowBox{word: w, neededPt: need}
		}
	}
	if worst.word == "" {
		return textNarrowBox{}, false
	}
	worst.usablePt = max(usable, 0) / types.EMUPerPoint
	worst.floorPt = floorPt
	worst.widthIn = float64(widthEMU) / 914400
	return worst, true
}

// narrowBoxFor is narrowTextBox for a placeholder shape. A box that turns its
// text a quarter turn on its own (vert) lays text along its height, not its
// width, and is left alone.
func (ctx *singlePassContext) narrowBoxFor(shape *shapeXML, words []string, fontName string) (textNarrowBox, bool) {
	if shape == nil || shape.TextBody == nil {
		return textNarrowBox{}, false
	}
	bp := shape.TextBody.BodyProperties
	if bp != nil && bp.Vert != "" && bp.Vert != "horz" {
		return textNarrowBox{}, false
	}
	widthEMU, heightEMU := getShapeDimensions(shape)
	if heightEMU <= 0 {
		return textNarrowBox{}, false
	}
	floorPt := float64(FramedMinReadableHPt(ctx.viewingMode, tokens.TextRoleBody, ctx.slideFrameScale())) / 100
	return narrowTextBox(widthEMU, bodyInsetEMU(bp, true), bodyInsetEMU(bp, false), floorPt, words, fontName)
}

// bodyInsetEMU is the left or right text inset of a body, 7.2pt by default.
func bodyInsetEMU(bp *bodyPropertiesXML, left bool) int64 {
	const def = 91440
	if bp == nil {
		return def
	}
	in := bp.RIns
	if left {
		in = bp.LIns
	}
	if in == nil {
		return def
	}
	return *in
}

// contentItemWords is the words of a plain text or bullet-list item, nil for
// any richer value (those are measured by their own fit).
func contentItemWords(item ContentItem) []string {
	switch v := item.Value.(type) {
	case string:
		return strings.Fields(v)
	case []string:
		var out []string
		for _, s := range v {
			out = append(out, strings.Fields(s)...)
		}
		return out
	}
	return nil
}

// dropTextForNarrowBox keeps a text out of a placeholder too narrow to set it
// and reports why; it returns the warning and true when the text was dropped.
func (ctx *singlePassContext) dropTextForNarrowBox(shape *shapeXML, item ContentItem, layoutID string, slideIndex, j int) (string, bool) {
	if isTitleShape(shape) || item.Type == ContentImage || item.Type == ContentDiagram || item.Type == ContentTable {
		return "", false
	}
	nb, ok := ctx.narrowBoxFor(shape, contentItemWords(item), ctx.themeForLayout(layoutID).bodyFont)
	if !ok {
		return "", false
	}
	locator := fmt.Sprintf("content block %d (%s)", j+1, item.Type)
	reason := fmt.Sprintf("placeholder %q of layout %q is %.2fin wide (%.0fpt of text width): the word %q needs %.0fpt at the %.0fpt readable minimum, so it would break between letters; the box was left as the layout draws it. Put this text in a wider placeholder of the layout, or choose a layout whose box is wide enough",
		item.PlaceholderID, layoutID, nb.widthIn, nb.usablePt, nb.word, nb.neededPt, nb.floorPt)
	f := patterns.ContentDropped(slidepath.ContentIndex(slideIndex, j), locator, reason)
	f.Fix.Params["cause"] = narrowBoxCause
	f.Fix.Params["placeholder_id"] = item.PlaceholderID
	f.Fix.Params["box_width_in"] = nb.widthIn
	f.Fix.Params["usable_width_pt"] = nb.usablePt
	f.Fix.Params["needed_width_pt"] = nb.neededPt
	ctx.emitFitFinding(f)
	return fmt.Sprintf("slide %d: %s dropped: %s", slideIndex+1, locator, reason), true
}
