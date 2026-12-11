package patterns

import (
	"encoding/json"
	"math"
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// inlineMarkupRe strips inline emphasis tags (<b>…</b>) before measuring.
var inlineMarkupRe = regexp.MustCompile(`<[^>]+>`)

// shapeTextHeightPt estimates the rendered height (points) of a pattern text
// object ({"paragraphs":[{content,size,bold}]} or a plain string) wrapped at
// widthPt (insets already removed).
func shapeTextHeightPt(font string, text json.RawMessage, widthPt float64) float64 {
	return shapeTextHeightWith(sizedTextHeightPt, font, text, widthPt)
}

// legacyShapeTextHeightPt is shapeTextHeightPt on legacyTextBlockHeightPt, for
// the callers that stay on the tighter estimator (see there).
func legacyShapeTextHeightPt(font string, text json.RawMessage, widthPt float64) float64 {
	return shapeTextHeightWith(legacyTextBlockHeightPt, font, text, widthPt)
}

// blockHeightFunc measures stacked paragraphs in a box widthPt wide.
type blockHeightFunc func(font string, widthPt float64, paras ...textParagraph) float64

func shapeTextHeightWith(measure blockHeightFunc, font string, text json.RawMessage, widthPt float64) float64 {
	var s string
	if json.Unmarshal(text, &s) == nil {
		return measure(font, widthPt, textParagraph{text: inlineMarkupRe.ReplaceAllString(s, ""), size: scaleSubheadPt})
	}
	var obj struct {
		Paragraphs []struct {
			Content string  `json:"content"`
			Size    float64 `json:"size"`
			Bold    bool    `json:"bold"`
		} `json:"paragraphs"`
	}
	if json.Unmarshal(text, &obj) != nil {
		return 0
	}
	paras := make([]textParagraph, 0, len(obj.Paragraphs))
	for _, p := range obj.Paragraphs {
		size := p.Size
		if size <= 0 {
			size = scaleSubheadPt
		}
		paras = append(paras, textParagraph{text: inlineMarkupRe.ReplaceAllString(p.Content, ""), size: size, bold: p.Bold})
	}
	return measure(font, widthPt, paras...)
}

// withVerticalAlign returns text with its top-level vertical_align replaced.
func withVerticalAlign(text json.RawMessage, vAlign string) json.RawMessage {
	return setTextFields(text, map[string]any{"vertical_align": vAlign})
}

// sparseTextCentreFrac: text filling less than this share of its box is
// vertically centred instead of hanging top-left in an empty card.
const sparseTextCentreFrac = 0.55

// anchorSparseText centres the text of a card whose estimated text height is
// small relative to the card height; denser cards keep their top anchor.
// A bottom anchor is never a pattern default, only an author's
// cell_overrides vertical_align, so it is kept (go-slide-creator-s1uvj.36).
func anchorSparseText(text json.RawMessage, textHPt, boxHPt float64) json.RawMessage {
	if boxHPt <= 0 || textHPt >= boxHPt*sparseTextCentreFrac {
		return text
	}
	var anchor struct {
		VerticalAlign string `json:"vertical_align"`
	}
	if json.Unmarshal(text, &anchor) == nil && anchor.VerticalAlign == "b" {
		return text
	}
	return withVerticalAlign(text, "ctr")
}

// ContentSizedRowGapPt is the column gap the content-sized row helper assumes
// when it derives the card width from the content area.
const contentSizedRowGapPt = 10.0

// contentSizedRow sizes a row of shape cells to the tallest card's own text
// and vertically centres the text in every card that does not fill its share.
//
// A grid row's height is the row's, not the cell's: every card in a row is as
// tall as the tallest one. Without a max_height the row also stretches to fill
// the content area, so a one-line quote next to a four-line quote sat in the
// top fifth of a tall tinted box (go-slide-creator-pr3g). Sizing the row to its
// content shrinks the box, and centring the sparse cards' text fixes what is
// left.
//
// measure is the text-height estimator (shapeTextHeightPt, or legacyShapeTextHeightPt
// for card-grid). Returns the row untouched when any cell is not a plain shape
// (a composite cell carries a chart that needs the flex height).
func contentSizedRow(ctx ExpandContext, cells []*jsonschema.GridCellInput, cols int, measure func(font string, text json.RawMessage, widthPt float64) float64) jsonschema.GridRowInput {
	row := jsonschema.GridRowInput{Cells: cells}
	for _, c := range cells {
		if c == nil || c.Shape == nil || c.Composite != nil {
			return row
		}
	}

	font := ctx.Theme.BodyFont
	contentW, _ := contentAreaPt(ctx)
	cardW := equalColumnWidthPt(contentW, cols, ctx.Gap(contentSizedRowGapPt))
	textW := cardW - 2*defaultShapeInsetLRPt

	textHs := make([]float64, len(cells))
	cardH := 0.0
	for i, c := range cells {
		textHs[i] = measure(font, c.Shape.Text, textW)
		cardH = math.Max(cardH, contentCardHeightPt(textHs[i], cardW, c.Shape.Icon != nil))
	}
	for i, c := range cells {
		if c.Shape.Icon == nil {
			c.Shape.Text = anchorSparseText(c.Shape.Text, textHs[i], cardH-2*defaultShapeInsetTBPt)
		}
	}
	row.MaxHeight = cardH
	return row
}

// headerBandPadPt is extra breathing room inside a header band.
const headerBandPadPt = 12.0

// cardPadPt is the vertical breathing room added to content-sized cards.
const cardPadPt = 20.0

// headerRowPt returns a fixed header-band height: the tallest header's text
// (at sizePt, wrapped at widthPt) plus padding — about 1.2x the line height
// plus insets for a one-line header, instead of a percentage of the slide.
func headerRowPt(font string, headers []string, sizePt, widthPt float64) float64 {
	h := 0.0
	for _, t := range headers {
		h = math.Max(h, sizedTextHeightPt(font, widthPt, textParagraph{text: t, size: sizePt, bold: true}))
	}
	if h == 0 {
		h = sizePt * contentLineHeight
	}
	return math.Round(h + 2*defaultShapeInsetTBPt + headerBandPadPt)
}

// contentCardHeightPt returns the height (points) of a content-sized card
// whose text is textHPt tall, adding insets and padding, and — when the card
// carries a top overlay icon — the icon zone. shapegrid caps a default-scale
// top icon on a landscape card at 40% of the card height, so the card is
// solved for that share; square/portrait cards (rare for content-sized
// cards) reserve a width-derived zone instead.
func contentCardHeightPt(textHPt, cardWPt float64, hasTopIcon bool) float64 {
	h := textHPt + 2*defaultShapeInsetTBPt + cardPadPt
	if !hasTopIcon {
		return math.Round(h)
	}
	withIcon := (h + 6) / (1 - 0.4)
	if cardWPt > withIcon*1.2 {
		return math.Round(withIcon)
	}
	return math.Round(h + 0.6*cardWPt + 6)
}

// floorFlexRowsAtNeeds keeps equal flex rows while every row's share of
// availPt holds its needs[i] (the written fit of its tallest cell); otherwise
// it floors each row at its need and shares the slack in proportion, so a
// crowded row takes height from sparse ones instead of being written shrunk
// below the readability floor (go-slide-creator-k3eb3).
func floorFlexRowsAtNeeds(rows []jsonschema.GridRowInput, needs []float64, availPt float64) {
	share := availPt / float64(max(len(needs), 1))
	equalFits := true
	for _, n := range needs {
		equalFits = equalFits && n <= share
	}
	if !equalFits {
		for i := range rows {
			rows[i].MinHeight = math.Ceil(needs[i])
			rows[i].Flex = math.Ceil(needs[i])
		}
	}
}

// writtenFitHeightPt returns the smallest whole-point shape height, not below
// minPt, at which the shape_grid writer stores no normAutofit shrink for text
// in a shape widthPt wide. Pattern sizing measures with the theme body font;
// the writer measures with its own metrics, so a row sized by the pattern model
// alone can still be written shrunk — value-chain descriptions were written at
// 98%, 11.8pt against the 12pt body floor (go-slide-creator-n1muf). Text the
// writer cannot parse, or that still shrinks after maxGrowPt, returns minPt.
// largestRunPt is the largest declared run size in a text body, in points.
func largestRunPt(tb *pptx.TextBody) float64 {
	largest := 0
	for _, p := range tb.Paragraphs {
		for _, r := range p.Runs {
			if strings.TrimSpace(r.Text) != "" && r.FontSize > largest {
				largest = r.FontSize
			}
		}
	}
	return float64(largest) / 100
}

func writtenFitHeightPt(fonts pptx.ThemeFonts, text json.RawMessage, widthPt, minPt float64) float64 {
	const maxGrowPt = 400
	if len(text) == 0 || widthPt <= 0 {
		return minPt
	}
	tb, err := shapegrid.ResolveTextInput(text)
	if err != nil || tb == nil {
		return minPt
	}
	// Measure in the face the writer measures the generated shape in.
	tb.ThemeFonts = fonts
	w := int64(widthPt * types.EMUPerPoint)
	// Start at one line plus the full vertical margin. Below that the writer
	// clamps the margin of a degenerate shape so one line always "fits"
	// (pptx.EffectiveTextInsets) — a floor for pills and badges, not a height
	// to size a row to; and AutofitScaleFor reports 1 for a box with no text
	// area at all.
	insetsPt := 2 * defaultShapeInsetTBPt
	if tb.Insets != [4]int64{} {
		insetsPt = float64(tb.Insets[1]+tb.Insets[3]) / types.EMUPerPoint
	}
	insetsPt += largestRunPt(tb) * contentLineHeight
	fits := func(h float64) bool {
		return pptx.AutofitFitsFor(tb, pptx.RectEmu{CX: w, CY: int64(h * types.EMUPerPoint)})
	}
	// The fit is monotonic in height: binary-search whole points.
	lo := math.Ceil(math.Max(minPt, insetsPt))
	hi := math.Floor(math.Max(minPt, insetsPt) + maxGrowPt)
	if fits(lo) {
		return lo
	}
	if hi <= lo || !fits(hi) {
		return minPt
	}
	for hi-lo > 1 {
		mid := math.Floor((lo + hi) / 2)
		if fits(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi
}

// rowTextBeyondAreaPt stands in for the need of text taller than any slide.
const rowTextBeyondAreaPt = 1000.0

// rowTextNeedPt is the written-fit height a row needs for text in a shape
// widthPt wide. writtenFitHeightPt returns its minPt (0) for text that still
// shrinks after its longest probe; such text needs more than any content area
// holds, so it reports rowTextBeyondAreaPt instead of nothing.
func rowTextNeedPt(fonts pptx.ThemeFonts, text json.RawMessage, widthPt float64) float64 {
	if len(text) == 0 {
		return 0
	}
	if h := writtenFitHeightPt(fonts, text, widthPt, 0); h > 0 {
		return h
	}
	return rowTextBeyondAreaPt
}

// writtenFitsAt reports whether the writer stores text in a widthPt × heightPt
// shape without a shrink.
func writtenFitsAt(fonts pptx.ThemeFonts, text json.RawMessage, widthPt, heightPt float64) bool {
	tb, err := shapegrid.ResolveTextInput(text)
	if err != nil || tb == nil {
		return true
	}
	tb.ThemeFonts = fonts
	return pptx.AutofitFitsFor(tb, pptx.RectEmu{CX: int64(widthPt * types.EMUPerPoint), CY: int64(heightPt * types.EMUPerPoint)})
}

// withTextInsets sets all four text insets of a {paragraphs} payload.
func withTextInsets(text json.RawMessage, pt float64) json.RawMessage {
	return withTextInsetSides(text, pt, "inset_left", "inset_top", "inset_right", "inset_bottom")
}

// withTextInsetSides sets the named text insets of a {paragraphs} payload.
func withTextInsetSides(text json.RawMessage, pt float64, sides ...string) json.RawMessage {
	fields := make(map[string]any, len(sides))
	for _, k := range sides {
		fields[k] = pt
	}
	return setTextFields(text, fields)
}

// expandContentSize returns the best available estimate of the grid's
// content-area size in EMU: the explicit layout bounds when the caller set
// them, otherwise the shape-grid default bounds for the slide size (the
// generate path expands patterns before the final bounds are known).
func expandContentSize(ctx ExpandContext) (w, h int64) {
	if ctx.LayoutBounds.Width > 0 && ctx.LayoutBounds.Height > 0 {
		return ctx.LayoutBounds.Width, ctx.LayoutBounds.Height
	}
	if ctx.SlideWidth > 0 && ctx.SlideHeight > 0 {
		db := shapegrid.DefaultBounds(ctx.SlideWidth, ctx.SlideHeight)
		return ctx.gridDefaultArea(db.CX, db.CY, ctx.SlideWidth)
	}
	return 0, 0
}
