package patterns

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

// Panels: one row of a few short cards alone on a slide.
const (
	// cardGridPanelMaxCards is the most cards a sparse single row sets as
	// panels: wider, each panel is too narrow for the display heading.
	cardGridPanelMaxCards = 4
	// cardGridPanelSparseFrac is the share of the content area the open
	// grid may need for it to be set as panels instead.
	cardGridPanelSparseFrac = 0.40
	// cardGridPanelHeightFrac is the share of the content area a panel row
	// takes: 55-65% reads as the slide's exhibit, taller as an empty box
	// (go-slide-creator-wntyw).
	cardGridPanelHeightFrac = 0.58
	// cardGridPanelMinFill is the share of a panel's inner height its text
	// must fill: a panel around a line or two is a tall pale slab, so a set
	// whose text fills less stays an open grid (a light exhibit, no tiles).
	cardGridPanelMinFill = 0.5
	// cardGridPanelPadPt is the text padding inside a panel.
	cardGridPanelPadPt = 18.0
	// cardGridPanelBarPt is the accent bar on a panel's left edge.
	cardGridPanelBarPt = 4.0
)

// expandOpenPanels sets a sparse single row of short cards (the open grid
// would need under cardGridPanelSparseFrac of the area, at the type ceiling)
// as neutral panels under the slide's title: the heading and body keep their
// open sizes, sit top-aligned inside generous padding, and the row takes
// cardGridPanelHeightFrac of the area, centred by the composition policy. nil
// when the grid is not that case (a second row, an icon, an authored style or
// size, a ragged row, a card without a body) and the open grid stands.
func (c *cardGrid) expandOpenPanels(ctx ExpandContext, vals *CardGridValues, ovr *CardGridOverrides, cellOverrides map[int]any, columns, gridRows int, centred bool, baseAccent string, at [2]float64, need, areaH float64) *jsonschema.ShapeGridInput {
	if gridRows != 1 || centred || len(vals.Cells) < 2 || len(vals.Cells) > cardGridPanelMaxCards || !ctx.growsType() ||
		ovr.Style != "" || ovr.HeaderSize > 0 || ovr.BodySize > 0 || need > cardGridPanelSparseFrac*areaH {
		return nil
	}
	for _, cell := range vals.Cells {
		if cell.Body == "" || cell.Icon != nil || cell.Secondary != nil {
			return nil
		}
	}
	colGap := ctx.Gap(cardGridOpenColGapPt)
	font := ctx.Theme.BodyFont
	fonts := ctx.themeFonts()
	contentW, _ := contentAreaPt(ctx)
	cardW := equalColumnWidthPt(contentW, columns, colGap)
	textW := cardW - cardGridPanelPadPt - defaultShapeInsetLRPt
	cells := make([]*jsonschema.GridCellInput, len(vals.Cells))
	rowPt := math.Round(areaH * cardGridPanelHeightFrac)
	tallestPt := 0.0
	for i, cell := range vals.Cells {
		accent := ctx.ResolveCellAccent(baseAccent, i, ovr.CellAccentMode)
		text := textOf("l", "t",
			textPara{Content: cell.Header, Size: at[0], Bold: true, Color: "dk1", Align: "l"},
			textPara{Content: pptx.ConvertMarkdownEmphasis(cell.Body), Size: at[1], Color: "dk1", Align: "l"})
		text = withTextInsetSides(withTextInsetSides(text, cardGridPanelPadPt, "inset_top", "inset_bottom"), cardGridPanelPadPt, "inset_left")
		gc := &jsonschema.GridCellInput{
			Shape:     &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: neutralFillJSON(NeutralTint4), Line: noLine, Text: text},
			AccentBar: &jsonschema.AccentBarInput{Position: "left", Color: accent, Width: cardGridPanelBarPt},
		}
		applyCellOverride(gc, cellOverrides, i, accent, "top", 4)
		cells[i] = gc
		// Never under the written fit: a panel whose text does not fit its
		// height would be stored with an autofit shrink.
		textPt := math.Max(shapeTextHeightPt(font, text, textW), writtenFitHeightPt(fonts, text, cardW, 0))
		rowPt = math.Max(rowPt, math.Ceil(textPt)+cardGridPanelPadPt)
		tallestPt = math.Max(tallestPt, shapeTextHeightPt(font, text, textW))
	}
	if tallestPt < cardGridPanelMinFill*(rowPt-2*cardGridPanelPadPt) {
		return nil
	}
	if rowPt > areaH {
		return nil
	}
	return &jsonschema.ShapeGridInput{
		Columns:       json.RawMessage(fmt.Sprintf(`%d`, columns)),
		Gap:           colGap,
		Rows:          []jsonschema.GridRowInput{{Cells: cells, MinHeight: rowPt, MaxHeight: rowPt}},
		VerticalAlign: GridVerticalAlignDefault,
	}
}
