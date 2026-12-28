package fitfindings

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Layout-balance and title-quality advisories (go-slide-creator-u9xfy,
// go-slide-creator-d830i). All are review-level and exempt from the gate's
// problem-slide share: they describe how a slide reads, not a broken render.

const (
	// VerticalImbalanceMinGapEMU is the smallest empty band worth reporting.
	VerticalImbalanceMinGapEMU = 1143000 // 1.25in
	// verticalImbalanceSkewFrac is how much larger (as a share of the content
	// zone's height) the empty band on one side must be than on the other.
	verticalImbalanceSkewFrac = 0.30
	// BodyLineToleranceEMU is how far (6pt) below the template's body line a
	// block may start and still count as hung from it.
	BodyLineToleranceEMU = 6 * types.EMUPerPoint
	// hungBlockMaxEmptyFrac is the share of the content zone a block hung
	// from the body line may leave empty beneath it. Native body text that
	// stops two thirds of the way down is an ordinary slide; a row of cards
	// in the top half over an empty bottom half is not, and scored 100
	// (go-slide-creator-wwmod). Measured on the ink, so a block the layout
	// centres or stretches is unaffected whatever its pattern.
	hungBlockMaxEmptyFrac = 0.40

	// sparsePlaceholderMaxFrac: body text filling less than this share of its
	// placeholder's height reads as a few lines stuck to the top of an empty box.
	sparsePlaceholderMaxFrac = 0.25
	// sparsePlaceholderMinBoxFrac: only placeholders that are a real share of
	// the slide qualify; a short caption box is supposed to be short.
	sparsePlaceholderMinBoxFrac = 0.35
	// placeholderImbalanceMaxFrac: body text filling under half of its
	// placeholder (and over the sparse share) is top-heavy, not sparse: it
	// reports VERTICAL_IMBALANCE with an executable centring fix.
	placeholderImbalanceMaxFrac = 0.50
)

// CheckVerticalImbalance reports a grid / pattern slide whose content sits
// against one edge of the content zone and leaves a large empty band on the
// other — an empty band above a roadmap, or a row of cards pinned to the top.
// Centred content with equal margins is balanced and is not reported;
// sparseness as such is SLIDE_UNDERUSED's job.
//
// bodyLine is the template's body line (ContentZone.BodyTop, 0 when
// unknown). A block whose top sits on it hangs from the line native body
// text starts on — the deliberate placement for content-sized blocks
// (go-slide-creator-e17xy) — so the band below it is the slide's normal
// bottom margin, not imbalance, until it reaches hungBlockMaxEmptyFrac of the
// zone: content in the top half only is reported wherever it hangs from.
//
// takeawayReserved says the zone already ends above the slide's takeaway
// band (resolveGridGeometry reserves it); the band below the ink is then
// empty space between the content and the takeaway, and counts.
func CheckVerticalImbalance(ink []pptx.RectEmu, safe pptx.RectEmu, slide *deckinput.SlideInput, si int, PatternName string, bodyLine int64, takeawayReserved ...bool) *patterns.FitFinding {
	if safe.CY <= 0 || len(ink) == 0 || HasBodyPlaceholderContent(slide) {
		return nil
	}
	first, last := safe.Y+safe.CY, safe.Y
	for _, r := range ink {
		r = IntersectRect(r, safe)
		if r.CY <= 0 {
			continue
		}
		first = min(first, r.Y)
		last = max(last, r.Y+r.CY)
	}
	if last <= first {
		return nil
	}
	top, bottom := first-safe.Y, safe.Y+safe.CY-last
	if strings.TrimSpace(slide.Takeaway) != "" && !(len(takeawayReserved) > 0 && takeawayReserved[0]) {
		// The injected takeaway band renders in the bottom of the zone,
		// outside the grid ink; the space below the grid is not empty.
		bottom = 0
	}
	band, side := top, "above"
	if bottom > top {
		band, side = bottom, "below"
	}
	skew := math.Abs(float64(top-bottom)) / float64(safe.CY)
	if band < VerticalImbalanceMinGapEMU || skew < verticalImbalanceSkewFrac {
		// The content reaches both ends of the zone, or sits centred in it.
		// A block at the top and a conclusion band at the bottom with an
		// empty band between them is the same top-heavy slide with its
		// callout moved down (go-slide-creator-wwmod).
		if gap := largestInkGap(ink, safe); float64(gap) >= hungBlockMaxEmptyFrac*float64(safe.CY) && gap >= VerticalImbalanceMinGapEMU {
			return VerticalImbalanceFinding(si, PatternName, gap, "between the content and the band beneath", min(top, bottom), safe)
		}
		return nil
	}
	bandFrac := float64(band) / float64(safe.CY)
	if side == "below" && bodyLine > 0 && first <= max(safe.Y, bodyLine)+BodyLineToleranceEMU && bandFrac < hungBlockMaxEmptyFrac {
		return nil
	}
	return withVerticalAlignFix(VerticalImbalanceFinding(si, PatternName, band, side+" it", min(top, bottom), safe), slide)
}

// withVerticalAlignFix gives the imbalance of a pattern slide the edit that
// removes it: centre the block (set_vertical_align). The advisory stays for a
// slide the edit cannot move — no pattern, or a block already centred or
// stretched — so a finding that carries an executable fix is one repair_slide
// can apply (go-slide-creator-rijnv).
func withVerticalAlignFix(f *patterns.FitFinding, slide *deckinput.SlideInput) *patterns.FitFinding {
	if f == nil || f.Fix == nil || slide == nil || slide.Pattern == nil {
		return f
	}
	switch slide.Pattern.VerticalAlign {
	case "center", "stretch":
		return f
	}
	f.Fix.Kind = "set_vertical_align"
	f.Fix.Params["align"] = "center"
	return f
}

// largestInkGap is the tallest horizontal band inside the content zone that
// no ink rectangle touches, between the first and the last ink.
func largestInkGap(ink []pptx.RectEmu, safe pptx.RectEmu) int64 {
	spans := make([][2]int64, 0, len(ink))
	for _, r := range ink {
		r = IntersectRect(r, safe)
		if r.CY > 0 {
			spans = append(spans, [2]int64{r.Y, r.Y + r.CY})
		}
	}
	slices.SortFunc(spans, func(a, b [2]int64) int { return cmp.Compare(a[0], b[0]) })
	var gap, end int64
	for i, s := range spans {
		if i > 0 && s[0]-end > gap {
			gap = s[0] - end
		}
		end = max(end, s[1])
	}
	return gap
}

func VerticalImbalanceFinding(si int, PatternName string, band int64, where string, other int64, safe pptx.RectEmu) *patterns.FitFinding {
	bandFrac := float64(band) / float64(safe.CY)
	side := strings.Fields(where)[0]
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: PatternName,
			Path:    slidepath.Slide(si),
			Code:    patterns.ErrCodeVerticalImbalance,
			Message: fmt.Sprintf("content leaves a %.1fin empty band %s (%.0f%% of the content area; %.1fin on the other side) — the slide reads top-heavy or bottom-heavy", float64(band)/types.EMUPerInch, where, 100*bandFrac, float64(other)/types.EMUPerInch),
			Fix: &patterns.FixSuggestion{
				Kind: "add_detail_or_resize",
				Params: map[string]any{
					"empty_band_in":   Round1(float64(band) / types.EMUPerInch),
					"empty_band_pct":  math.Round(100 * bandFrac),
					"empty_band_side": side,
					"hint":            "centre or stretch the block (pattern vertical_align / shape_grid vertical_align), add a supporting zone in the empty band, or choose a pattern that fills the area with this amount of content",
				},
			},
		},
		Action: "review",
	}
}

const (
	// horizontalImbalanceMinBandFrac is the share of the content zone's width
	// an empty band beside the content must reach to be reported, and
	// horizontalImbalanceSkewFrac how much wider it must be than the band on
	// the other side: rows of short text that end mid-slide fill the left
	// half only (go-slide-creator-wwmod).
	horizontalImbalanceMinBandFrac = 0.40
	horizontalImbalanceSkewFrac    = 0.30
)

// CheckHorizontalImbalance reports a grid / pattern slide whose visible
// content sits against one side of the content zone. It is measured on the
// ink — a text block counts at its measured width, a filled shape at its
// bounds — so a row layout whose text reaches across the slide is balanced
// and the same layout with one short phrase per row is not.
func CheckHorizontalImbalance(ink []pptx.RectEmu, safe pptx.RectEmu, slide *deckinput.SlideInput, si int, PatternName string) *patterns.FitFinding {
	if safe.CX <= 0 || len(ink) == 0 || HasBodyPlaceholderContent(slide) {
		return nil
	}
	first, last := safe.X+safe.CX, safe.X
	for _, r := range ink {
		r = IntersectRect(r, safe)
		if r.CX <= 0 {
			continue
		}
		first = min(first, r.X)
		last = max(last, r.X+r.CX)
	}
	if last <= first {
		return nil
	}
	left, right := first-safe.X, safe.X+safe.CX-last
	band, side := left, "left of"
	if right > left {
		band, side = right, "right of"
	}
	bandFrac := float64(band) / float64(safe.CX)
	skew := math.Abs(float64(left-right)) / float64(safe.CX)
	if bandFrac < horizontalImbalanceMinBandFrac || skew < horizontalImbalanceSkewFrac {
		return nil
	}
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: PatternName,
			Path:    slidepath.Slide(si),
			Code:    patterns.ErrCodeHorizontalImbalance,
			Message: fmt.Sprintf("content leaves a %.1fin empty band %s it (%.0f%% of the content width) — the slide fills one side only", float64(band)/types.EMUPerInch, side, 100*bandFrac),
			Fix: &patterns.FixSuggestion{
				Kind: "add_detail_or_resize",
				Params: map[string]any{
					"empty_band_in":   Round1(float64(band) / types.EMUPerInch),
					"empty_band_pct":  math.Round(100 * bandFrac),
					"empty_band_side": strings.TrimSuffix(side, " of"),
					"hint":            "use the empty side (evidence, a chart, an image or a so-what column via compose), choose a pattern that spreads this content across the width, or write each row as a full sentence",
				},
			},
		},
		Action: "review",
	}
}

// CollectSparsePlaceholderFindings flags a bullet / text body whose measured
// height fills only a small share of a large body placeholder: four short
// bullets in the top quarter of an otherwise empty slide produced no finding
// at all (go-slide-creator-u9xfy).
func CollectSparsePlaceholderFindings(input *deckinput.PresentationInput, layouts []types.LayoutMetadata, slideHeight int64) []patterns.FitFinding {
	if input == nil || len(layouts) == 0 {
		return nil
	}
	if slideHeight <= 0 {
		slideHeight = shapegrid.DefaultSlideHeightEMU
	}
	predicted := PredictSlideLayouts(input, layouts)
	var out []patterns.FitFinding
	for si := range input.Slides {
		slide := &input.Slides[si]
		if slide.ShapeGrid != nil || slide.Pattern != nil || slide.Compose != nil || !SlideCarriesArgument(*slide, layouts...) {
			continue
		}
		ci, item := soleBodyItem(slide)
		if item == nil || si >= len(predicted) || predicted[si] == nil {
			continue
		}
		ph := slideinfer.FindPlaceholderByID(item.PlaceholderID, predicted[si].Placeholders)
		if ph == nil || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
			continue
		}
		if float64(ph.Bounds.Height) < sparsePlaceholderMinBoxFrac*float64(slideHeight) {
			continue
		}
		paras := ExtractContentParagraphs(item)
		if len(paras) == 0 {
			continue
		}
		params, centred := sparseBodyParams(ph, item, paras, input.TypeScale)
		if centred {
			continue
		}
		h, err := textfit.MeasureHeight(params)
		if err != nil || h <= 0 {
			continue
		}
		frac := float64(h) / float64(ph.Bounds.Height)
		// An author's vertical_align is the placement decision.
		if item.VerticalAlign != "" {
			continue
		}
		if frac >= sparsePlaceholderMaxFrac {
			if frac < placeholderImbalanceMaxFrac {
				out = append(out, *placeholderImbalanceFinding(si, ci, item.PlaceholderID, ph.Bounds.Height, frac))
			}
			continue
		}
		out = append(out, sparsePlaceholderFinding(si, ci, item.PlaceholderID, len(paras), ph.Bounds.Height, frac))
	}
	return out
}

// sparseBodyParams are the text-fit parameters of a body item in its
// placeholder. With no explicit size it judges the fill the engine will
// produce: the body at the template size for the density, grown while a short
// list fits, centring one that still fills under half of the placeholder
// (generator.SparseBodyPlan). centred reports a slide the engine centres,
// which is not top-heavy (go-slide-creator-a527w).
func sparseBodyParams(ph *types.PlaceholderInfo, item *deckinput.ContentInput, paras []string, typeScale string) (params textfit.Params, centred bool) {
	size := ph.FontSize
	explicit := item.FontSize != nil && *item.FontSize > 0
	if explicit {
		size = tokens.WholeHPt(int(*item.FontSize * 100))
	}
	if size <= 0 {
		size = 1800
	}
	params = textfit.Params{
		WidthEMU:    ph.Bounds.Width,
		HeightEMU:   ph.Bounds.Height,
		FontSizeHPt: size,
		FontName:    ph.FontFamily,
		Paragraphs:  paras,
	}
	if !explicit && ph.FontSize > 0 && ph.FontSize <= 4000 {
		base, policy := generator.BodySizeForScale(ph.FontSize, len(paras), typeScale)
		ceiling := generator.SparseBodyCeilingHPt(ph.FontSize, policy, typeScale)
		planned, _, centred := generator.SparseBodyPlan(base, ceiling, params)
		if centred && (ph.Anchor == "" || ph.Anchor == "t") && item.VerticalAlign == "" {
			return params, true
		}
		params.FontSizeHPt = planned
	}
	return params, false
}

// sparsePlaceholderFinding is SPARSE_PLACEHOLDER for a body of nParas
// paragraphs filling frac of its placeholder.
func sparsePlaceholderFinding(si, ci int, placeholderID string, nParas int, boxEMU int64, frac float64) patterns.FitFinding {
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path: slidepath.ContentIndex(si, ci),
			Code: patterns.ErrCodeSparsePlaceholder,
			Message: fmt.Sprintf("%d paragraph(s) fill about %.0f%% of the %.1fin-tall %s placeholder — the text sits at the top of a mostly empty slide",
				nParas, 100*frac, float64(boxEMU)/types.EMUPerInch, placeholderID),
			Fix: &patterns.FixSuggestion{
				Kind: "add_detail_or_resize",
				Params: map[string]any{
					"text_height_pct": math.Round(100 * frac),
					"threshold_pct":   math.Round(100 * sparsePlaceholderMaxFrac),
					// A text slide's content zone is its body placeholder.
					"content_area_pct": math.Round(100 * frac),
					"hint":             "turn the points into a pattern (card-grid, icon-row, labeled-rows), add evidence or a takeaway, or merge the slide with its neighbour",
				},
			},
		},
		Action: "review",
	}
}

// placeholderImbalanceFinding is VERTICAL_IMBALANCE for a bullet / text body
// that fills under placeholderImbalanceMaxFrac of its placeholder and sits at
// the top (or wherever the template anchors it): the placeholder's own anchor
// decides the placement, so the fix is the author's explicit vertical_align on
// the item, which repair_slide applies (set_vertical_align).
func placeholderImbalanceFinding(si, ci int, placeholderID string, boxEMU int64, frac float64) *patterns.FitFinding {
	band := int64(float64(boxEMU) * (1 - frac))
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path: slidepath.Slide(si),
			Code: patterns.ErrCodeVerticalImbalance,
			Message: fmt.Sprintf("the %s text fills %.0f%% of its %.1fin-tall placeholder, leaving a %.1fin empty band — the slide reads top-heavy",
				placeholderID, 100*frac, float64(boxEMU)/types.EMUPerInch, float64(band)/types.EMUPerInch),
			Fix: &patterns.FixSuggestion{
				Kind: "set_vertical_align",
				Params: map[string]any{
					"align":           "center",
					"content":         ci,
					"placeholder_id":  placeholderID,
					"text_height_pct": math.Round(100 * frac),
					"empty_band_in":   Round1(float64(band) / types.EMUPerInch),
					"empty_band_side": "below",
					"hint":            "centres the text in the placeholder; a template whose body anchor is already centred needs more content or a pattern instead",
				},
			},
		},
		Action: "review",
	}
}

// soleBodyItem returns the slide's single text-bearing body item when every
// other content item is a title / subtitle. Slides that also carry a chart,
// table, image or a second body are laid out by that content, not this text.
func soleBodyItem(slide *deckinput.SlideInput) (int, *deckinput.ContentInput) {
	idx := -1
	for i := range slide.Content {
		c := &slide.Content[i]
		if slideinfer.IsHeadlinePlaceholderID(c.PlaceholderID) || c.PlaceholderID == "subtitle" {
			continue
		}
		switch c.Type {
		case "text", "bullets", "body_and_bullets", "bullet_groups":
		default:
			return -1, nil
		}
		if idx >= 0 {
			return -1, nil
		}
		idx = i
	}
	if idx < 0 {
		return -1, nil
	}
	return idx, &slide.Content[idx]
}

// titleTopicExempt are navigation titles that are topics by design.
var titleTopicExempt = map[string]bool{
	"agenda": true, "contents": true, "table of contents": true, "appendix": true,
	"q&a": true, "questions": true, "thank you": true, "thanks": true,
	"contact": true, "contacts": true, "references": true, "sources": true,
	"glossary": true, "disclaimer": true, "backup": true,
}

// titleVerbs is a small lexicon of verbs common in consulting action titles.
// Suffix -s forms are matched by stripping the "s"; -ed forms by suffix.
var titleVerbs = map[string]bool{
	"is": true, "are": true, "was": true, "were": true, "be": true, "been": true,
	"has": true, "have": true, "had": true, "will": true, "can": true, "must": true,
	"should": true, "need": true, "drive": true, "grow": true, "fall": true,
	"rise": true, "lead": true, "win": true, "beat": true, "cut": true, "save": true,
	"lift": true, "double": true, "triple": true, "halve": true, "outperform": true,
	"deliver": true, "enable": true, "unlock": true, "require": true, "reduce": true,
	"increase": true, "improve": true, "accelerate": true, "expand": true,
	"shift": true, "make": true, "take": true, "keep": true, "stay": true,
	"remain": true, "become": true, "pay": true, "work": true, "matter": true,
	"lag": true, "trail": true, "dominate": true, "stall": true, "decline": true,
	"slow": true, "outpace": true, "exceed": true, "miss": true, "hit": true,
	"close": true, "open": true, "add": true, "lose": true, "gain": true,
	"fund": true, "build": true, "launch": true, "scale": true, "shrink": true,
}

func isTitleVerb(word string) bool {
	w := strings.ToLower(strings.TrimFunc(word, func(r rune) bool { return !unicode.IsLetter(r) }))
	if w == "" {
		return false
	}
	if titleVerbs[w] || (strings.HasSuffix(w, "s") && titleVerbs[strings.TrimSuffix(w, "s")]) ||
		(strings.HasSuffix(w, "es") && titleVerbs[strings.TrimSuffix(w, "es")]) {
		return true
	}
	return len(w) > 4 && strings.HasSuffix(w, "ed")
}

// titleActionMinBoxChars is what a title box must hold for an action headline
// of about eight words (about six characters a word with its space).
const titleActionMinBoxChars = 48

// titleBoxTooSmallForAction reports that the title placeholder the slide
// resolves to holds fewer than about eight words, so a topic title is all
// the layout allows (go-slide-creator-qqaeu).
func titleBoxTooSmallForAction(predicted []*types.LayoutMetadata, si int, phID string) bool {
	if si >= len(predicted) || predicted[si] == nil {
		return false
	}
	if phID == "" {
		phID = "title"
	}
	ph := TitlePlaceholderIn(predicted[si], phID)
	if ph == nil {
		return false
	}
	n := TitleBudgetChars(ph)
	return n > 0 && n < titleActionMinBoxChars
}

// CollectTitleNotActionFindings flags content-slide titles that are not action
// titles: longer than 15 words, a stock label, or a topic with no verb and no
// number (go-slide-creator-d830i, go-slide-creator-kuurd). Review-weighted:
// at info it cost nothing and a deck of topic titles scored 99 and passed.
func CollectTitleNotActionFindings(input *deckinput.PresentationInput, layouts []types.LayoutMetadata) []patterns.FitFinding {
	if input == nil {
		return nil
	}
	var out []patterns.FitFinding
	predicted := PredictSlideLayouts(input, layouts)
	for si := range input.Slides {
		slide := input.Slides[si]
		if !SlideQualifiesForDuplicateTitleCheck(slide) || !SlideCarriesArgument(slide, layouts...) {
			continue
		}
		phID, text, ci := slideinfer.ExtractTitleTextAt(slide)
		if text == "" || titleExemptFromAction(input, si, text) {
			continue
		}
		if titleBoxTooSmallForAction(predicted, si, phID) {
			// The title box cannot hold an action headline: a topic title is
			// the most the layout lets the author write.
			if r := TitleNotActionReason(text, strings.TrimSpace(slide.Takeaway) != ""); r == "no_verb_or_number" || r == "topic_label" {
				continue
			}
		}
		// A slide that states its point in a takeaway may title the topic —
		// the DeckSpec convention (title + takeaway) — but not with a stock
		// label or a 20-word headline.
		reason := TitleNotActionReason(text, strings.TrimSpace(slide.Takeaway) != "")
		if reason == "" {
			continue
		}
		if phID == "" {
			phID = "title"
		}
		words := len(strings.Fields(text))
		msg, hint := titleNotActionMessage(si, text, reason, words)
		out = append(out, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    slidepath.ContentIndex(si, ci),
				Code:    patterns.ErrCodeTitleNotAction,
				Message: msg,
				Fix: &patterns.FixSuggestion{
					Kind: "review",
					Params: map[string]any{
						"placeholder_id": phID,
						"current_words":  words,
						"max_words":      titleActionMaxWords,
						"reason":         reason,
						"hint":           hint,
					},
				},
			},
			Action: "review",
		})
	}
	return out
}

// TitleTooLongFinding reports a content-slide title that renders on more than
// two lines at the size generation writes (go-slide-creator-d830i). It returns
// nil when the title fits in two lines or cannot be measured.
func TitleTooLongFinding(path, title, fontName string, caps bool, sizeHPt int, widthEMU int64) *patterns.FitFinding {
	if title == "" || sizeHPt <= 0 || widthEMU <= 0 {
		return nil
	}
	measureText := title
	if caps {
		measureText = strings.ToUpper(title)
	}
	fontPt := float64(sizeHPt) / 100
	m, err := textfit.MeasureRun(measureText, fontName, fontPt, widthEMU, 0)
	if err != nil || m.Lines <= 2 {
		return nil
	}
	budget := 0
	words := strings.Fields(measureText)
	for n := len(words) - 1; n > 0; n-- {
		prefix := strings.Join(words[:n], " ")
		if pm, err := textfit.MeasureRun(prefix, fontName, fontPt, widthEMU, 0); err == nil && pm.Lines <= 2 {
			budget = len([]rune(prefix))
			break
		}
	}
	params := map[string]any{"current_chars": len([]rune(title)), "rendered_lines": m.Lines, "max_lines": 2}
	if budget > 0 {
		params["max_chars"] = budget
	}
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: "placeholder",
			Path:    path,
			Code:    patterns.ErrCodeTitleTooLong,
			Message: fmt.Sprintf("title renders on %d lines at %.0fpt — a headline over two lines stops reading as one claim; tighten it or move detail into the body", m.Lines, fontPt),
			Fix:     &patterns.FixSuggestion{Kind: "shorten_title", Params: params},
		},
		Action: "review",
	}
}
