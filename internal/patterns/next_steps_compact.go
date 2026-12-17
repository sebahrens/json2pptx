package patterns

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

// compactNextSteps pairs one decision with its immediate action. Using the
// full width keeps the owner and date readable without a single-row table.
// Explicit zone overrides and larger payloads use the regular row builders.
func compactNextSteps(ctx ExpandContext, vals *NextStepsValues, ovr *NextStepsOverrides, cellOverrides map[int]any) *jsonschema.ShapeGridInput {
	if !ovr.decisionLed() || ovr.Zones != "" || len(vals.Actions) != 1 || len(vals.Decisions) != 1 {
		return nil
	}
	decisions := nextStepsDecisions(vals)
	if len(decisions) != 1 {
		return nil
	}
	d, a := decisions[0], vals.Actions[0]
	fill, ink := fillTone{Color: "dk1", Alpha: nextStepsCardTint}.fillJSON(), "dk1"
	if ovr.TakeawayEmphasis == TakeawayEmphasisBand {
		fill, ink = TakeawayBandTone(ctx)
	}
	decisionPt, actionPt, metaPt := float64(scaleDisplayPt), float64(scaleLeadPt), float64(scaleSubheadPt)
	if !ctx.growsType() {
		decisionPt, actionPt, metaPt = scaleLeadPt, scaleSubheadPt, scaleBodyPt
	}
	if ovr.ActionSize > 0 {
		decisionPt, actionPt, metaPt = ovr.ActionSize, ovr.ActionSize, math.Max(scaleBodyPt, ovr.ActionSize-2)
	}
	label := func(text, color string) textPara {
		return textPara{Content: text, Size: scaleBodyPt, Bold: true, Color: color, SpaceAfter: 6}
	}
	decision := []textPara{
		label(nextStepsLabelOf(vals.DecisionsLabel, "Decision requested"), ink),
		{Content: pptx.ConvertMarkdownEmphasis(d.title), Size: decisionPt, Bold: true, Color: ink},
	}
	if d.detail != "" {
		decision[1].SpaceAfter = 4
		decision = append(decision, textPara{Content: pptx.ConvertMarkdownEmphasis(d.detail), Size: metaPt, Color: ink})
	}
	action := []textPara{
		label(nextStepsLabelOf(vals.ActionsLabel, "Next action"), "dk1"),
		{Content: pptx.ConvertMarkdownEmphasis(a.Action), Size: actionPt, Bold: true, Color: "dk1"},
	}
	if meta := strings.Join(nonEmptyStrings([]string{a.Owner, a.Date}), " · "); meta != "" {
		action[1].SpaceAfter = 4
		action = append(action, textPara{Content: meta, Size: metaPt, Color: "dk1"})
	}

	decisionCell := compactNextStepsCell(decision)
	decisionCell.Shape.Fill = fill
	applyCellOverride(decisionCell, cellOverrides, 0, ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent), "left", 4)
	actionCell := compactNextStepsCell(action)
	areaW, areaH := sizingAreaPt(ctx)
	gap := ctx.Gap(14)
	decisionH := math.Ceil(writtenFitHeightPt(ctx.themeFonts(), decisionCell.Shape.Text, areaW, 0))
	actionH := math.Ceil(writtenFitHeightPt(ctx.themeFonts(), actionCell.Shape.Text, areaW, 0))
	if decisionH+gap+actionH > areaH {
		return nil
	}
	// Keep room around short copy without pulling either block away from the other.
	extra := math.Max(0, areaH*0.64-gap-decisionH-actionH)
	decisionH += math.Floor(extra * 0.6)
	actionH += math.Floor(extra * 0.4)
	return &jsonschema.ShapeGridInput{
		Columns: json.RawMessage(`1`), RowGap: gap, VerticalAlign: GridVerticalAlignDefault,
		Rows: []jsonschema.GridRowInput{
			{MinHeight: decisionH, MaxHeight: decisionH, Cells: []*jsonschema.GridCellInput{decisionCell}},
			{MinHeight: actionH, MaxHeight: actionH, Cells: []*jsonschema.GridCellInput{actionCell}},
		},
	}
}

func compactNextStepsCell(paragraphs []textPara) *jsonschema.GridCellInput {
	if paragraphs[0].Content == "" {
		paragraphs = paragraphs[1:]
	}
	return nextStepsTextCell("ctr", 0, paragraphs...)
}
