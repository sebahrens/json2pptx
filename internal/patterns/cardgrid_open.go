package patterns

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

// The open card grid (go-slide-creator-mot7a).
//
// The default card is open, not a pale grey tile under an accent top rule with
// its heading and body hugging the top-left corner (the web card: six accent
// rules competing on one slide). The open card is the vocabulary the
// open patterns share: a bold heading standing on ONE neutral rule, the
// body beneath it, and whitespace gutters instead of a box per item. A card
// is three grid rows (heading, rule, body), so the headings of a row start on
// one line and stand on one rule however many lines one of them wraps to
// (go-slide-creator-ddwvm). Headings of unequal height are top-anchored to
// start on one line; headings that all take the same height already do, and
// stand on their rule, so a row the engine grows leaves no gap above it.
const (
	cardGridStyleOpen   = "open"
	cardGridStyleFilled = "filled"

	// cardGridOpenRulePt is the rule a heading stands on.
	cardGridOpenRulePt = 1.0
	// cardGridOpenEmphasisRulePt is the rule of a card whose cell_overrides
	// asks for accent_bar: the accent, a little heavier.
	cardGridOpenEmphasisRulePt = 2.0
	// cardGridOpenRuleInkPct is the dk1 coverage of the rule.
	cardGridOpenRuleInkPct = NeutralTint60
	// cardGridOpenColGapPt is the whitespace gutter between two cards.
	cardGridOpenColGapPt = 24.0
	// cardGridOpenRowGapPt separates a heading, its rule and its body.
	cardGridOpenRowGapPt = 2.0
	// cardGridOpenBandGapPt is the whitespace between two rows of cards.
	cardGridOpenBandGapPt = 18.0
	// The text margins of an open card: the heading stands close on its
	// rule and the body starts close under it, so a card is one element and
	// a grid of twelve keeps the height the tiles needed.
	cardGridOpenHeadTopPt    = 2.0
	cardGridOpenHeadBottomPt = 4.0
	cardGridOpenBodyTopPt    = 5.0
	cardGridOpenBodyBottomPt = 2.0
	// cardGridOpenAirMaxPt is the most air a sparse grid adds under each
	// body and between two rows of cards.
	cardGridOpenAirMaxPt = 10.0
	// cardGridOpenIconPt is the icon zone above a heading that carries one.
	cardGridOpenIconPt = 36.0
)

// cardGridTileStyles are the explicit styles that draw a tile per card: their
// motif (motif.go).
var cardGridTileStyles = map[string]Motif{
	cardGridStyleFilled: MotifTiles, "accent-stripe": MotifTiles, "numbered-badge": MotifTiles,
	"icon-card": MotifTiles, "tinted": MotifTiles, "soft-card": MotifTiles,
}

// cardGridStyle is the effective overrides.style. The default is the open
// card; a deck that asks for a card surface (card_fill, a border) or attaches
// a secondary chart to a card is asking for a tile, so those keep the filled
// look of a filled card.
func cardGridStyle(vals *CardGridValues, ovr *CardGridOverrides) string {
	if ovr.Style != "" {
		return ovr.Style
	}
	if ovr.CardFill != "" || ovr.LineColor != "" || ovr.LineWidth > 0 || ovr.Border != "" {
		return cardGridStyleFilled
	}
	for _, cell := range vals.Cells {
		if cell.Secondary != nil {
			return cardGridStyleFilled
		}
	}
	return cardGridStyleOpen
}

// cardGridOpenText is one open text cell: unfilled, left-aligned, with the
// given top and bottom text margins.
func cardGridOpenText(content string, size float64, bold bool, ink, vAlign string, topPt, bottomPt float64) json.RawMessage {
	text := markSparseSteps(simpleText(content, size, bold, ink, "l", vAlign))
	return withTextInsetSides(withTextInsetSides(text, topPt, "inset_top"), bottomPt, "inset_bottom")
}

// cardGridOpenScales is the type an open grid is set in, largest first:
// heading, body. A tile's text was grown into its padding by the renderer
// (18 / 14pt on a sparse grid); an open card has no padding to grow into, so
// the pattern takes the larger step itself whenever the grid holds it.
var cardGridOpenScales = [][2]float64{{scaleLeadPt, scaleSubheadPt}, {sizeHeaderPt, scaleBodyPt}}

// expandOpen sets the open grid at the largest type step of
// cardGridOpenScales its content area holds; authored sizes stand.
func (c *cardGrid) expandOpen(ctx ExpandContext, vals *CardGridValues, ovr *CardGridOverrides, cellOverrides map[int]any, columns, gridRows, span int, centred bool, baseAccent string, headerSize, bodySize float64) *jsonschema.ShapeGridInput {
	scales := cardGridOpenScales
	if ctx.growsType() && ctx.wide() {
		scales = append([][2]float64{{scaleDisplayPt, scaleLeadPt}}, scales...)
	}
	if ctx.growsType() {
		// Sparse cards step above the lead before they leave the slide half
		// empty (go-slide-creator-m273o): taken only while the grid needs at
		// most cardGridOpenSparseMaxFill of the area.
		scales = append([][2]float64{{sparseHeadPt, sparseBodyMidPt}}, scales...)
	}
	if ovr.HeaderSize > 0 || ovr.BodySize > 0 {
		scales = [][2]float64{{headerSize, bodySize}}
	}
	_, areaH := sizingAreaPt(ctx)
	var (
		grid *jsonschema.ShapeGridInput
		need float64
		at   [2]float64
	)
	for _, sc := range scales {
		at = sc
		grid, need = c.expandOpenAt(ctx, vals, ovr, cellOverrides, columns, gridRows, span, centred, baseAccent, sc[0], sc[1], 0)
		limit := areaH
		if isSparseStepPt(sc[1]) {
			limit = areaH * cardGridOpenSparseMaxFill
		}
		// A step is never taken at the price of a word broken across two
		// lines (go-slide-creator-jc65y).
		// Two or more bands of small type read as islands with air between
		// them, so they take a step with a line near its column edge too:
		// expandOpenAt measures those rows with the wrap slack
		// (go-slide-creator-ddwvm).
		if need <= limit && cardGridWordsFit(ctx, vals, columns, sc[0], sc[1]) &&
			(isSparseStepPt(sc[1]) || gridRows > 1 && ctx.growsType() && need <= areaH*cardGridOpenSparseMaxFill ||
				!c.openLinesTight(ctx, vals, columns, sc[0], sc[1])) {
			break
		}
	}
	if ovr.HeaderSize == 0 && ovr.BodySize == 0 && !cardGridWordsFit(ctx, vals, columns, at[0], at[1]) {
		// A column too narrow for its longest word at the smallest step
		// takes the subhead heading instead of breaking the word.
		at = [2]float64{scaleSubheadPt, scaleBodyPt}
		grid, need = c.expandOpenAt(ctx, vals, ovr, cellOverrides, columns, gridRows, span, centred, baseAccent, at[0], at[1], 0)
	}
	if panels := c.expandOpenPanels(ctx, vals, ovr, cellOverrides, columns, gridRows, centred, baseAccent, at, need, areaH); panels != nil {
		return panels
	}
	// A grid with height to spare takes air under each body and between its
	// rows of cards, up to the padding a tile had: the block keeps the
	// footprint of the tiles it replaces instead of shrinking to a strip.
	if air := math.Min((areaH-need)/float64(2*gridRows), cardGridOpenAirMaxPt); air >= 1 {
		grid, _ = c.expandOpenAt(ctx, vals, ovr, cellOverrides, columns, gridRows, span, centred, baseAccent, at[0], at[1], math.Floor(air))
	}
	return grid
}

// cardGridOpenSparseMaxFill is the share of the content area an open grid may
// need at a sparse step (body over 18pt).
const cardGridOpenSparseMaxFill = 0.85

// cardGridOpenWrapSlack is the share of its width a one-line heading or body
// must leave free: a renderer whose face runs wider wraps a line set closer
// than that and shrinks it, and one row of cards then reads as two sizes
// (the sibling-size finding).
const cardGridOpenWrapSlack = 0.12

// cardGridWordsFit reports whether the longest word of every heading and body
// fits one line of its column at these sizes, with half the wrap slack to
// spare for a renderer whose face runs wider. A word wider than its column is
// broken inside itself ("managemen / t").
func cardGridWordsFit(ctx ExpandContext, vals *CardGridValues, columns int, headerSize, bodySize float64) bool {
	font := ctx.Theme.BodyFont
	contentW, _ := contentAreaPt(ctx)
	textW := (equalColumnWidthPt(contentW, columns, ctx.Gap(cardGridOpenColGapPt)) - 2*defaultShapeInsetLRPt) * (1 - cardGridOpenWrapSlack/2)
	fits := func(text string, bold bool, size float64) bool {
		for _, word := range strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || r == '-' }) {
			if measuredLines(word, font, bold, size, textW) > 1 {
				return false
			}
		}
		return true
	}
	for _, cell := range vals.Cells {
		if !fits(inlineMarkupRe.ReplaceAllString(cell.Header, ""), true, headerSize) || !fits(inlineMarkupRe.ReplaceAllString(cell.Body, ""), false, bodySize) {
			return false
		}
	}
	return true
}

// openLinesTight reports whether any card's heading or body would be a single
// line within cardGridOpenWrapSlack of its column at these sizes: the larger
// type step is not taken at that price.
func (c *cardGrid) openLinesTight(ctx ExpandContext, vals *CardGridValues, columns int, headerSize, bodySize float64) bool {
	font := ctx.Theme.BodyFont
	contentW, _ := contentAreaPt(ctx)
	textW := equalColumnWidthPt(contentW, columns, ctx.Gap(cardGridOpenColGapPt)) - 2*defaultShapeInsetLRPt
	tight := func(text string, bold bool, size float64) bool {
		return measuredLines(text, font, bold, size, textW) == 1 &&
			measuredLines(text, font, bold, size, textW*(1-cardGridOpenWrapSlack)) > 1
	}
	for _, cell := range vals.Cells {
		if tight(cell.Header, true, headerSize) || tight(inlineMarkupRe.ReplaceAllString(cell.Body, ""), false, bodySize) {
			return true
		}
	}
	return false
}

// expandOpenAt lays the cards out as open items: per row of cards a heading
// row, a rule row and a body row, and a band of whitespace between two rows
// of cards, with airPt of extra room under each body and between two rows of
// cards. It also returns the height the grid needs at these sizes.
func (c *cardGrid) expandOpenAt(ctx ExpandContext, vals *CardGridValues, ovr *CardGridOverrides, cellOverrides map[int]any, columns, gridRows, span int, centred bool, baseAccent string, headerSize, bodySize, airPt float64) (*jsonschema.ShapeGridInput, float64) {
	none := noFill
	colGap := ctx.Gap(cardGridOpenColGapPt)
	font := ctx.Theme.BodyFont
	fonts := ctx.themeFonts()
	contentW, _ := contentAreaPt(ctx)
	cardW := equalColumnWidthPt(contentW, columns, colGap)
	// A sparse step is not refused for a line that sits near the column edge:
	// its rows are measured with the wrap slack instead, so a renderer whose
	// face runs wider wraps into room the row already has.
	if isSparseStepPt(bodySize) || gridRows > 1 && ctx.growsType() && c.openLinesTight(ctx, vals, columns, headerSize, bodySize) {
		cardW *= 1 - cardGridOpenWrapSlack
	}
	textW := cardW - 2*defaultShapeInsetLRPt
	ruleFill := neutralFillJSON(cardGridOpenRuleInkPct)

	var rows []jsonschema.GridRowInput
	// The heading rows are one height across the grid, so every card has the
	// same gap to its rule (go-slide-creator-56991).
	var (
		gridHeads                                    []*jsonschema.GridCellInput
		headRows                                     []int
		gridHeadH                                    float64
		anyIcon                                      bool
		headMin, headMax, headTightMin, headTightMax float64
	)
	idx := 0
	for r := 0; r < gridRows; r++ {
		inRow := min(columns, len(vals.Cells)-idx)
		heads := make([]*jsonschema.GridCellInput, inRow)
		rules := make([]*jsonschema.GridCellInput, inRow)
		bodies := make([]*jsonschema.GridCellInput, inRow)
		bodyH := 0.0
		for col := 0; col < inRow; col++ {
			cell := vals.Cells[idx]
			accent := ctx.ResolveCellAccent(baseAccent, idx, ovr.CellAccentMode)
			head := &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{
				Geometry: "rect", Fill: none, Line: noLine,
				Text: cardGridOpenText(cell.Header, headerSize, true, "dk1", "t", cardGridOpenHeadTopPt, cardGridOpenHeadBottomPt),
			}}
			if cell.Icon != nil {
				head.Shape.Icon = cell.Icon.Resolve(accentInkOnLight(ctx, accent, 3.0), "top")
				anyIcon = true
			}
			rule := &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: ruleFill, Line: noLine}}
			body := &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{
				Geometry: "rect", Fill: none, Line: noLine,
				Text: cardGridOpenText(pptx.ConvertMarkdownEmphasis(cell.Body), bodySize, false, "dk1", "t", cardGridOpenBodyTopPt, cardGridOpenBodyBottomPt),
			}}
			if co, ok := cellOverrides[idx].(*CellOverride); ok {
				applyCellTextOverride(head, co)
				applyCellTextOverride(body, co)
				// The heading's anchor is the row's, whatever anchor the body
				// takes.
				head.Shape.Text = withVerticalAlign(head.Shape.Text, "t")
				if co.AccentBar {
					rule.Shape.Fill = accentFillJSON(accent)
					rule.BleedTop = cardGridOpenEmphasisRulePt - cardGridOpenRulePt
				}
			}
			// Never under the written fit: the theme-font model alone can
			// hand the writer a row it stores with an autofit shrink.
			gridHeadH = math.Max(gridHeadH, math.Max(shapeTextHeightPt(font, head.Shape.Text, textW)+cardGridOpenHeadTopPt+cardGridOpenHeadBottomPt,
				writtenFitHeightPt(fonts, head.Shape.Text, cardW, 0)))
			bodyH = math.Max(bodyH, math.Max(shapeTextHeightPt(font, body.Shape.Text, textW)+cardGridOpenBodyTopPt+cardGridOpenBodyBottomPt,
				writtenFitHeightPt(fonts, body.Shape.Text, cardW, 0)))
			heads[col], rules[col], bodies[col] = head, rule, body
			// Compared at the column width and with the wrap slack, so a
			// renderer whose face runs wider cannot break the alignment.
			wide := shapeTextHeightPt(font, head.Shape.Text, textW)
			tight := shapeTextHeightPt(font, head.Shape.Text, textW*(1-cardGridOpenWrapSlack))
			if idx == 0 {
				headMin, headMax, headTightMin, headTightMax = wide, wide, tight, tight
			} else {
				headMin, headMax = math.Min(headMin, wide), math.Max(headMax, wide)
				headTightMin, headTightMax = math.Min(headTightMin, tight), math.Max(headTightMax, tight)
			}
			idx++
		}
		gridHeads = append(gridHeads, heads...)
		bodyPt := math.Ceil(bodyH) + airPt
		if r > 0 {
			band := ctx.Gap(cardGridOpenBandGapPt) + airPt
			rows = append(rows, jsonschema.GridRowInput{
				Cells:     []*jsonschema.GridCellInput{{ColSpan: columns * span}},
				MinHeight: band, MaxHeight: band,
			})
		}
		headRows = append(headRows, len(rows))
		rows = append(rows,
			jsonschema.GridRowInput{Cells: cardGridPlaceRow(heads, columns, span, centred)},
			jsonschema.GridRowInput{Cells: cardGridPlaceRow(rules, columns, span, centred), MinHeight: cardGridOpenRulePt, MaxHeight: cardGridOpenRulePt},
			jsonschema.GridRowInput{Cells: cardGridPlaceRow(bodies, columns, span, centred), MaxHeight: bodyPt},
		)
	}
	if headMin == headMax && headTightMin == headTightMax && headMax == headTightMax {
		for _, head := range gridHeads {
			head.Shape.Text = withVerticalAlign(head.Shape.Text, "b")
		}
	}
	headPt := math.Ceil(gridHeadH)
	if anyIcon {
		headPt += cardGridOpenIconPt
	}
	for _, r := range headRows {
		rows[r].MinHeight, rows[r].MaxHeight = headPt, headPt
	}
	need := float64(len(rows)-1) * cardGridOpenRowGapPt
	for _, row := range rows {
		need += row.MaxHeight
	}
	return &jsonschema.ShapeGridInput{
		Columns:       json.RawMessage(fmt.Sprintf(`%d`, columns*span)),
		ColGap:        colGap,
		RowGap:        cardGridOpenRowGapPt,
		Rows:          rows,
		VerticalAlign: GridVerticalAlignDefault,
	}, need
}
