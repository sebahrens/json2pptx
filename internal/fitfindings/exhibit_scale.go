package fitfindings

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Exhibit scale (go-slide-creator-5q717, go-slide-creator-rvdsy): the two
// faults an expert sees first and the score used to miss, measured from the
// ink's bounding box against the content frame.
const (
	// exhibitFloatMaxSpan is the tallest share of the frame a floating
	// exhibit's box may span; exhibitFloatMinBand is the least share of the
	// frame's height empty above it and below it.
	// 0.46, not 0.45: a content-sized block has the same height in points on
	// every template while the frame it is a share of runs from 4.0M EMU
	// (harbor-artwork, whose footer line sits at 84% of the slide) to 5.0M
	// (studio-rail). The same three-card strip spans 41.8% of midnight-blue's
	// frame and 45.6% of harbor-artwork's, centred between two bands of 25%
	// and 30%: the 45% limit sat inside that spread and left the shorter
	// frame silent over an empty lower third.
	exhibitFloatMaxSpan = 0.46
	exhibitFloatMinBand = 0.18
	// exhibitTextGrowth is how much larger than it is the room must let the
	// exhibit's text become for it to be reported small.
	exhibitTextGrowth = 1.33
)

// exhibitFrame is the ink's bounding box in the content frame.
type exhibitFrame struct {
	box              pptx.RectEmu
	spanX, spanY     float64
	above, below     float64
	areaShare        float64
	aboveIn, belowIn float64
}

// measureExhibitFrame returns where the ink sits in the frame; false when
// nothing is drawn inside it.
func measureExhibitFrame(ink []pptx.RectEmu, safe pptx.RectEmu) (exhibitFrame, bool) {
	if safe.CX <= 0 || safe.CY <= 0 {
		return exhibitFrame{}, false
	}
	left, top := safe.X+safe.CX, safe.Y+safe.CY
	right, bottom := safe.X, safe.Y
	for _, r := range ink {
		if r = intersectRect(r, safe); r.CX > 0 && r.CY > 0 {
			left, top = min(left, r.X), min(top, r.Y)
			right, bottom = max(right, r.X+r.CX), max(bottom, r.Y+r.CY)
		}
	}
	if right <= left || bottom <= top {
		return exhibitFrame{}, false
	}
	f := exhibitFrame{box: pptx.RectEmu{X: left, Y: top, CX: right - left, CY: bottom - top}}
	f.spanX = float64(f.box.CX) / float64(safe.CX)
	f.spanY = float64(f.box.CY) / float64(safe.CY)
	f.above = float64(top-safe.Y) / float64(safe.CY)
	f.below = float64(safe.Y+safe.CY-bottom) / float64(safe.CY)
	f.areaShare = f.spanX * f.spanY
	f.aboveIn = float64(top-safe.Y) / types.EMUPerInch
	f.belowIn = float64(safe.Y+safe.CY-bottom) / types.EMUPerInch
	return f, true
}

// smallTextByDesign are the patterns whose text is set small on purpose: a
// list of sources is read, not presented.
var smallTextByDesign = map[string]bool{"sources-list": true}

// exhibitJudged reports whether the slide is held to the exhibit-scale rules:
// a drawn grid or pattern that is neither a hero statement, a supporting band
// nor a composed slide (the placement policy sets those on purpose).
func exhibitJudged(slide *SlideInput, patternName string) bool {
	if smallTextByDesign[patternName] || slide == nil || hasBodyPlaceholderContent(slide) || slide.Compose != nil || heroStatementPatterns[patternName] || supportingBandPatterns[patternName] != "" {
		return false
	}
	// A big_statement is one centred sentence: the white space around it is the
	// composition, like a pull-quote's.
	if slide.ShapeGrid != nil && strings.HasPrefix(slide.ShapeGrid.Source, jsonschema.CompilerSourcePrefix+"big_statement") {
		return false
	}
	return true
}

// exhibitFloatingFinding reports an exhibit that floats between two empty
// bands: no more than exhibitFloatMaxSpan of the frame's height tall, with
// exhibitFloatMinBand of it empty above and below.
func exhibitFloatingFinding(ink []pptx.RectEmu, safe pptx.RectEmu, slide *SlideInput, si int, patternName string) *patterns.FitFinding {
	if !exhibitJudged(slide, patternName) {
		return nil
	}
	f, ok := measureExhibitFrame(ink, safe)
	if !ok || f.spanY > exhibitFloatMaxSpan || f.above < exhibitFloatMinBand || f.below < exhibitFloatMinBand {
		return nil
	}
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: patternName,
			Path:    slidepath.Slide(si),
			Code:    patterns.ErrCodeExhibitFloating,
			Message: fmt.Sprintf("the exhibit takes %.0f%% of the content frame (%.0f%% of its height) and floats between %.1fin empty above and %.1fin below — choose an exhibit that fills the frame at this item count, merge the slide with its neighbour, or set the exhibit beside the content it supports",
				100*f.areaShare, 100*f.spanY, f.aboveIn, f.belowIn),
			Fix: &patterns.FixSuggestion{
				Kind: "add_detail_or_resize",
				Params: map[string]any{
					"content_share_pct":  math.Round(100 * f.areaShare),
					"content_height_pct": math.Round(100 * f.spanY),
					"empty_above_in":     round1(f.aboveIn),
					"empty_below_in":     round1(f.belowIn),
					"max_height_pct":     math.Round(100 * exhibitFloatMaxSpan),
					"hint":               "use the frame: pick a pattern or kind that fills it at this item count (recommend_visual), merge with a related slide, or set the exhibit beside the content that argues from it (compose / the regions kind); do not pad it with filler",
				},
			},
		},
		Action: "review",
	}
}

// typicalTextPt is the median text size of the drawn shapes, weighted by
// characters; 0 when no text is drawn.
func typicalTextPt(sizes []textSize) float64 {
	var total int
	for _, s := range sizes {
		total += s.chars
	}
	if total == 0 {
		return 0
	}
	sorted := slices.Clone(sizes)
	slices.SortFunc(sorted, func(a, b textSize) int { return cmp.Compare(a.pt, b.pt) })
	cum := 0
	for _, s := range sorted {
		cum += s.chars
		if 2*cum >= total {
			return s.pt
		}
	}
	return sorted[len(sorted)-1].pt
}

// exhibitTextSmallFinding reports an exhibit whose text is far smaller than
// the frame would carry: scaled by the room around the drawing, capped at the
// deck's type ceiling, it would be exhibitTextGrowth times its size or more.
func exhibitTextSmallFinding(acc *GeomAccumulator, safe pptx.RectEmu, slide *SlideInput, si int, patternName, typeScale string, bodyPt float64) *patterns.FitFinding {
	if !exhibitJudged(slide, patternName) {
		return nil
	}
	f, ok := measureExhibitFrame(acc.Ink, safe)
	if !ok {
		return nil
	}
	text := typicalTextPt(acc.textSizes)
	if text <= 0 {
		return nil
	}
	room := min(1/f.spanX, 1/f.spanY)
	// The sizes are reference-frame points (noteTextSizes); the ceiling is
	// judged at the same frame.
	k := max(acc.frame, 1)
	ceiling := tokens.GrowBodyCeilingPt(typeScale, float64(safe.CX)/k >= wideCeilingEMU, bodyPt/k)
	could := min(text*room, ceiling)
	if could < text*exhibitTextGrowth {
		return nil
	}
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: patternName,
			Path:    slidepath.Slide(si),
			Code:    patterns.ErrCodeExhibitTextSmall,
			Message: fmt.Sprintf("the exhibit's text is %.0fpt in a drawing that takes %.0f%% of the content frame — the room carries about %.0fpt (type ceiling %.0fpt): use fewer or shorter items so the boxes grow, or choose an exhibit built to span the frame",
				text, 100*f.areaShare, math.Floor(could), ceiling),
			Fix: &patterns.FixSuggestion{
				Kind: "add_detail_or_resize",
				Params: map[string]any{
					"text_pt":           round1(text),
					"could_be_pt":       math.Floor(could),
					"content_share_pct": math.Round(100 * f.areaShare),
					"type_ceiling_pt":   ceiling,
					"hint":              "use fewer or shorter items so the exhibit's boxes grow into the frame, or choose an exhibit built for this content that spans it (recommend_visual)",
				},
			},
		},
		Action: "review",
	}
}
