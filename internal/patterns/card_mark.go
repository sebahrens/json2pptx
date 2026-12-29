package patterns

import (
	"encoding/json"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/svggen"
)

// No card or panel carries a thin coloured strip along one edge: it reads as
// machine-made (go-slide-creator-cpqzp). A card is told apart by its tonal
// fill, the accent ink of its heading or, where the author asks for emphasis
// (cell_overrides accent_bar, a highlighted row), a whole outline in the
// accent.

// markOutlinePt is the weight of the accent outline of an emphasised cell.
const markOutlinePt = 1.5

// markOutline draws the whole outline of cell's shape in color. A cell without
// a shape (a picture, a chart, a nested grid) is left as it is.
func markOutline(cell *jsonschema.GridCellInput, color string) {
	if cell == nil {
		return
	}
	shape := cell.Shape
	if shape == nil && cell.Composite != nil {
		shape = cell.Composite.Text
	}
	if shape == nil {
		return
	}
	width := markOutlinePt
	if outline := outlineColorOf(shape.Line); outline != "" {
		width = 2 * markOutlinePt // the card is already outlined: emphasis is heavier
	}
	line, err := json.Marshal(struct {
		Color string  `json:"color"`
		Width float64 `json:"width"`
	}{color, width})
	if err == nil {
		shape.Line = line
	}
}

// accentHeading sets the bold first paragraph of a tonal card in the accent
// (or its minimal in-hue darken that reads on the card), so the card keeps the
// brand colour without a painted edge. Text that is not a bold heading keeps
// its ink.
func accentHeading(ctx ExpandContext, cell *jsonschema.GridCellInput, accent string) {
	if cell == nil || cell.Shape == nil {
		return
	}
	surface, ok := parseFillTone(cell.Shape.Fill)
	if !ok {
		return
	}
	ink, ok := accentInkOn(ctx, accent, surface, svggen.WCAGAANormal)
	if !ok {
		return
	}
	var text map[string]any
	if err := json.Unmarshal(cell.Shape.Text, &text); err != nil {
		return
	}
	heading := text
	if paras, _ := text["paragraphs"].([]any); len(paras) > 0 {
		heading, _ = paras[0].(map[string]any)
	}
	if bold, _ := heading["bold"].(bool); !bold {
		return
	}
	if size, _ := heading["size"].(float64); size >= kpiDisplayFigurePt {
		return
	}
	heading["color"] = ink
	if data, err := json.Marshal(text); err == nil {
		cell.Shape.Text = data
	}
}

// outlineColorOf is the colour of a markOutlinePt outline already on line.
func outlineColorOf(line json.RawMessage) string {
	var l struct {
		Color string  `json:"color"`
		Width float64 `json:"width"`
	}
	if json.Unmarshal(line, &l) != nil || l.Width != markOutlinePt {
		return ""
	}
	return l.Color
}
