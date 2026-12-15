package patterns

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

// ---------------------------------------------------------------------------
// exec-summary, layout "cards" (go-slide-creator-hlzxw).
//
// Four or five short points read as a grid of cards, not as a form of rows: a
// 2x2, 3x2 or 3+2 block of tinted cards under an accent rule, the lead in bold
// over its support. The type is the largest step whose rows fit the content
// area, so a short list fills the room by type before it leaves air, and the
// cards of one row share one height so the grid keeps one pitch.
// ---------------------------------------------------------------------------

// Exec-summary layouts: the override "layout".
const (
	execSummaryLayoutRows  = "rows"
	execSummaryLayoutCards = "cards"
)

const (
	execSummaryCardRulePt   = 3.0
	execSummaryCardPadPt    = 9.0  // top / bottom text margin inside a card
	execSummaryCardGapPt    = 14.0 // air between card rows
	execSummaryCardColGapPt = 14.0
	execSummaryCardMinLead  = 16.0
)

// execSummaryCardSteps are the card type steps, lead / support, largest first;
// the lead stays at least 1.25x the support and the support at 14pt or more
// while it fits. A function, not a ladder variable: like execSummaryFeatured the
// steps sit between the type-scale steps, marked as figures.
func execSummaryCardSteps() [][2]float64 {
	return [][2]float64{{24, scaleLeadPt}, {22, execSummarySupportFeaturedPt}, {20, execSummarySupportFeaturedPt}, {scaleLeadPt, scaleSubheadPt}, {execSummaryCardMinLead, scaleBodyPt}}
}

// execSummaryCardColumns is the column count for n cards: two over two for
// four, three across for five (3 + 2), three for three.
func execSummaryCardColumns(n int) int {
	if n == 4 {
		return 2
	}
	return min(n, 3)
}

type execSummaryCardsLayout struct {
	leadSize, supportSize float64
	cols                  int
	textPt                []float64 // per card row: the tallest card text block
	bottomPt, bottomSize  float64
}

func (l execSummaryCardsLayout) natural() float64 {
	t := l.bottomPt
	for _, h := range l.textPt {
		t += h + execSummaryCardRulePt
	}
	return t + execSummaryCardGapPt*float64(len(l.textPt)-1)
}

func execSummaryCardParas(p ExecSummaryPoint, index int, numbered bool, lead, support float64, ink string) []textPara {
	var paras []textPara
	if numbered {
		paras = append(paras, textPara{Content: strconv.Itoa(index + 1), Size: lead, Bold: true, Color: "accent1", Align: "l", Figure: execSummaryLeadFigure(lead)})
	}
	leadPara := textPara{Content: pptx.ConvertMarkdownEmphasis(p.Lead), Size: lead, Bold: true, Color: ink, Align: "l", Figure: execSummaryLeadFigure(lead)}
	if p.Support != "" {
		leadPara.SpaceAfter = execSummaryStackGapPt
	}
	paras = append(paras, leadPara)
	if p.Support != "" {
		paras = append(paras, textPara{Content: pptx.ConvertMarkdownEmphasis(p.Support), Size: support, Color: "dk1", Align: "l", Figure: execSummarySupportFigure(support)})
	}
	return paras
}

func execSummaryCardCell(paras []textPara, fill json.RawMessage) *jsonschema.GridCellInput {
	pad := execSummaryCardPadPt
	text := textBox{Paragraphs: paras, Align: "l", VerticalAlign: "t", InsetTop: &pad, InsetBottom: &pad}.json()
	return &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{
		Geometry:  "rect",
		TypeScale: "compact",
		Fill:      fill,
		Text:      text,
	}}
}

// measureExecSummaryCards measures the card rows at one type step.
func measureExecSummaryCards(ctx ExpandContext, vals *ExecSummaryValues, numbered bool, lead, support, bottomSize float64, emphasis string) execSummaryCardsLayout {
	areaW, _ := sizingAreaPt(ctx)
	n := len(vals.Points)
	cols := execSummaryCardColumns(n)
	colW := (areaW - ctx.Gap(execSummaryCardColGapPt)*float64(cols-1)) / float64(cols)
	lay := execSummaryCardsLayout{leadSize: lead, supportSize: support, cols: cols, bottomSize: bottomSize}
	ink := execSummaryLeadInk(ctx)
	for start := 0; start < n; start += cols {
		tall := 0.0
		for i := start; i < min(start+cols, n); i++ {
			paras := execSummaryCardParas(vals.Points[i], i, numbered, lead, support, ink)
			sized := make([]sizedPara, len(paras))
			for k, p := range paras {
				sized[k] = sizedPara{text: p.Content, sizePt: p.Size, bold: p.Bold, spaceAfterPt: p.SpaceAfter}
			}
			h := sizedBlockHeightPt(ctx, sized, colW) + 2*execSummaryCardPadPt
			w := writtenFitHeightPt(ctx.themeFonts(), execSummaryCardCell(paras, nil).Shape.Text, colW, 0)
			tall = math.Max(tall, math.Max(h, w))
		}
		lay.textPt = append(lay.textPt, math.Ceil(tall))
	}
	if vals.BottomLine != "" {
		lay.bottomPt = TakeawayRowHeightPt(ctx, execSummaryTakeaway(vals.BottomLine, "", emphasis, bottomSize, lead), areaW, 0)
	}
	return lay
}

// layoutExecSummaryCards is the largest card step that fits the content area,
// or the smallest step when none does.
func layoutExecSummaryCards(ctx ExpandContext, vals *ExecSummaryValues, ovr *ExecSummaryOverrides) execSummaryCardsLayout {
	_, areaH := sizingAreaPt(ctx)
	numbered := execSummaryNumbered(ovr)
	steps := execSummaryCardSteps()
	if ovr.HeaderSize > 0 || ovr.BodySize > 0 {
		steps = [][2]float64{{ResolveSize(ovr.HeaderSize, steps[0][0]), ResolveSize(ovr.BodySize, steps[0][1])}}
	}
	var lay execSummaryCardsLayout
	for _, st := range steps {
		lay = measureExecSummaryCards(ctx, vals, numbered, st[0], st[1], execSummaryBottomPt, ovr.TakeawayEmphasis)
		if lay.natural() <= areaH {
			return lay
		}
	}
	return lay
}

func execSummaryNumbered(ovr *ExecSummaryOverrides) bool {
	return ovr.Marker != execSummaryMarkerDot && (ovr.Numbered == nil || *ovr.Numbered)
}

// expandExecSummaryCards draws the cards layout.
func expandExecSummaryCards(ctx ExpandContext, vals *ExecSummaryValues, ovr *ExecSummaryOverrides, cellOverrides map[int]any) *jsonschema.ShapeGridInput {
	n := len(vals.Points)
	lay := layoutExecSummaryCards(ctx, vals, ovr)
	cols := lay.cols
	areaW, _ := sizingAreaPt(ctx)
	baseAccent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	ink := execSummaryLeadInk(ctx)
	numbered := execSummaryNumbered(ovr)
	tint := fillTone{Color: "dk1", Alpha: 6}.fillJSON()

	var rows []jsonschema.GridRowInput
	var growable []int
	for r, start := 0, 0; start < n; r, start = r+1, start+cols {
		if r > 0 {
			rows = append(rows, jsonschema.GridRowInput{MinHeight: execSummaryCardGapPt, MaxHeight: execSummaryCardGapPt, Cells: []*jsonschema.GridCellInput{{ColSpan: cols}}})
		}
		rule := make([]*jsonschema.GridCellInput, cols)
		text := make([]*jsonschema.GridCellInput, cols)
		for c := 0; c < cols; c++ {
			i := start + c
			if i >= n {
				rule[c], text[c] = &jsonschema.GridCellInput{}, &jsonschema.GridCellInput{}
				continue
			}
			accent := ctx.ResolveCellAccent(baseAccent, i, ovr.CellAccentMode)
			rule[c] = &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: fillTone{Color: accent}.fillJSON()}}
			text[c] = execSummaryCardCell(execSummaryCardParas(vals.Points[i], i, numbered, lay.leadSize, lay.supportSize, ink), tint)
			applyCellOverride(text[c], cellOverrides, i, accent, "left", 4)
		}
		rows = append(rows, jsonschema.GridRowInput{MinHeight: execSummaryCardRulePt, MaxHeight: execSummaryCardRulePt, Cells: rule})
		growable = append(growable, len(rows))
		rows = append(rows, jsonschema.GridRowInput{MinHeight: lay.textPt[r], MaxHeight: lay.textPt[r], Cells: text})
	}
	if lay.bottomPt > 0 {
		rows = append(rows, TakeawayRows(ctx, execSummaryTakeaway(vals.BottomLine, baseAccent, ovr.TakeawayEmphasis, lay.bottomSize, lay.leadSize), cols, areaW, 0)...)
	}
	percent := make([]float64, cols)
	for i := range percent {
		percent[i] = 100 / float64(cols)
	}
	colsJSON, _ := json.Marshal(percent)
	grid := &jsonschema.ShapeGridInput{Columns: colsJSON, VerticalAlign: "top", ColGap: ctx.Gap(execSummaryCardColGapPt), Rows: rows}
	grow := map[int]bool{}
	for _, i := range growable {
		grow[i] = true
	}
	elasticCappedRows(grid, execSummaryMinFillPct/100, func(i int) bool { return grow[i] })
	return grid
}

// execSummaryCardsWarnings reports a card grid whose rows need more than the
// content area at the smallest card step.
func execSummaryCardsWarnings(ctx ExpandContext, vals *ExecSummaryValues, ovr *ExecSummaryOverrides) []string {
	_, areaH := sizingAreaPt(ctx)
	lay := layoutExecSummaryCards(ctx, vals, ovr)
	if lay.natural() <= areaH+1 {
		return nil
	}
	return []string{fmt.Sprintf("%s: exec-summary cards need %.0fpt at the smallest readable type scale but the content area holds about %.0fpt — shorten the leads and supporting sentences, shorten the bottom line, or use fewer points", ErrCodeBodyTooLong, lay.natural(), areaH)}
}
