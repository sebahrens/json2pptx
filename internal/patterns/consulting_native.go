package patterns

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"

	validator "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// consultingPattern shares the native shape canvas and strict schema gate of
// the bounded consulting visuals. Each visual supplies its own closed contract
// and geometry; text is measured at its written size before any shape is emitted.
type consultingPattern struct {
	name, description string
	valuesSchema      *Schema
	example           map[string]any
	draw              func(*consultingCanvas, map[string]any) error
	check             func(map[string]any) error
	// useWhen is the agent-facing selection guidance, category the taxonomy
	// category, exemplar an optional complete exhibit (nil: the short example
	// is the exemplar), and keywords / rationale the recommend rule.
	useWhen, category string
	exemplar          func() map[string]any
	keywords          []string
	rationale         string
	once              sync.Once
	compiled          *validator.Schema
	schemaErr         error
}

func (p *consultingPattern) Name() string        { return p.name }
func (p *consultingPattern) Description() string { return p.description }
func (p *consultingPattern) UseWhen() string     { return p.useWhen }
func (p *consultingPattern) NotWhen() string {
	return "Content does not match this visual's closed contract, or measured text cannot fit at the readable size; split the slide."
}
func (p *consultingPattern) Version() int         { return 1 }
func (p *consultingPattern) CellsHint() string    { return "bounded native shapes" }
func (p *consultingPattern) NewValues() any       { return &map[string]any{} }
func (p *consultingPattern) NewOverrides() any    { return &map[string]any{} }
func (p *consultingPattern) NewCellOverride() any { return nil }

// exemplarExample returns the complete exhibit when the pattern carries one,
// else its short example.
func (p *consultingPattern) exemplarExample() map[string]any {
	if p.exemplar != nil {
		return p.exemplar()
	}
	return p.example
}
func (p *consultingPattern) ExemplarValues() any {
	raw, err := json.Marshal(p.exemplarExample())
	if err != nil {
		panic(err)
	}
	values := p.NewValues()
	if err := json.Unmarshal(raw, values); err != nil {
		panic(err)
	}
	return values
}
func (p *consultingPattern) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{Category: p.category, NarrativeRole: []string{"frame", "evidence"}, PairsWith: []string{"exec-summary", "chart-insights-split"}, DensityClass: "medium", AccentWeight: "subtle"}
}
func (p *consultingPattern) Schema() *Schema {
	return ObjectSchema(map[string]*Schema{"values": p.valuesSchema, "overrides": RefSchema("overrides")}, []string{"values"}).WithAdditionalProperties(false).AsRoot().WithDefs(map[string]*Schema{"overrides": ObjectSchema(nil, nil).WithAdditionalProperties(false)})
}
func (p *consultingPattern) Validate(values, overrides any, cellOverrides map[int]any) error {
	v := asPtr[map[string]any](values)
	if v == nil {
		return fmt.Errorf("%s: values must be an object", p.name)
	}
	if len(cellOverrides) > 0 {
		return fmt.Errorf("%s: cell_overrides are not supported", p.name)
	}
	p.once.Do(func() {
		raw, _ := json.Marshal(p.Schema())
		var doc any
		p.schemaErr = json.Unmarshal(raw, &doc)
		if p.schemaErr != nil {
			return
		}
		c := validator.NewCompiler()
		p.schemaErr = c.AddResource("https://json2pptx.local/"+p.name, doc)
		if p.schemaErr == nil {
			p.compiled, p.schemaErr = c.Compile("https://json2pptx.local/" + p.name)
		}
	})
	if p.schemaErr != nil {
		return p.schemaErr
	}
	obj := map[string]any{"values": *v}
	if overrides != nil {
		obj["overrides"] = overrides
	}
	raw, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	var normalized any
	if err = json.Unmarshal(raw, &normalized); err != nil {
		return err
	}
	if err = p.compiled.Validate(normalized); err != nil {
		return &ValidationError{Pattern: p.name, Path: "values", Code: ErrCodeInvalidShape, Message: err.Error()}
	}
	if p.check != nil {
		return p.check(*v)
	}
	return nil
}
func (p *consultingPattern) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	if err := p.Validate(values, overrides, cellOverrides); err != nil {
		return nil, err
	}
	w, h := contentAreaPt(ctx)
	c := &consultingCanvas{ctx: ctx, name: p.name, w: w, h: h}
	typed := asPtr[map[string]any](values)
	if typed == nil {
		return nil, fmt.Errorf("%s: values must be an object", p.name)
	}
	if err := p.draw(c, *typed); err != nil {
		return nil, err
	}
	if c.diagram != nil {
		return &jsonschema.ShapeGridInput{Columns: json.RawMessage(`[100]`), Rows: []jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{{Diagram: c.diagram}}}}}, nil
	}
	if c.table != nil {
		return c.tableGrid()
	}
	return &jsonschema.ShapeGridInput{Columns: json.RawMessage(`[100]`), VerticalAlign: "top", Rows: []jsonschema.GridRowInput{{MinHeight: h, MaxHeight: h, Cells: []*jsonschema.GridCellInput{{Layers: c.layers, Image: c.image}}}}}, nil
}

type consultingCanvas struct {
	ctx         ExpandContext
	name        string
	w, h        float64
	layers      []jsonschema.LayerInput
	diagram     *types.DiagramSpec
	image       *jsonschema.GridImageInput
	table       *jsonschema.TableInput
	tableLegend string
	// tablePreferPt asks tableGrid for a larger body size than the 12pt floor
	// when the measured rows still fit the frame.
	tablePreferPt float64
}

func (c *consultingCanvas) refuse(message string) error {
	return c.refuseError(message)
}

func (c *consultingCanvas) refuseError(message string) *ValidationError {
	return &ValidationError{Pattern: c.name, Path: "values", Code: ErrCodeBodyTooLong, Message: message + "; split the content or enlarge the frame; text is never clipped or reduced below its written readable size", Fix: &FixSuggestion{Kind: "shorten_or_restructure"}}
}

// refusePath is refuse naming the field that caused it.
func (c *consultingCanvas) refusePath(path, message string) error {
	err := c.refuseError(message)
	err.Path = "values" + path
	return err
}
func (c *consultingCanvas) shape(x, y, w, h float64, geometry, fill string, text json.RawMessage) error {
	return c.shapeFill(x, y, w, h, geometry, visualRaw(fill), text)
}

// shapeFill is shape with a fill already in its JSON form (a scheme colour
// with modifiers is an object, not a string).
func (c *consultingCanvas) shapeFill(x, y, w, h float64, geometry string, fill, text json.RawMessage) error {
	if w <= 0 || h <= 0 || x < -0.01 || y < -0.01 || x+w > c.w+.01 || y+h > c.h+.01 {
		return c.refuse("native geometry does not fit the content frame")
	}
	c.layers = append(c.layers, jsonschema.LayerInput{Name: fmt.Sprintf("%s-%d", c.name, len(c.layers)), Frame: jsonschema.LayerFrameInput{X: x / c.w, Y: y / c.h, W: w / c.w, H: h / c.h}, Shape: &jsonschema.ShapeSpecInput{Geometry: geometry, Fill: fill, Text: text}})
	return nil
}
func (c *consultingCanvas) text(x, y, w, h float64, lines []textPara) error {
	return c.textAnchored(x, y, w, h, "ctr", "l", lines)
}

// textAligned is text with the given horizontal alignment.
func (c *consultingCanvas) textAligned(x, y, w, h float64, align string, lines []textPara) error {
	return c.textAnchored(x, y, w, h, "ctr", align, lines)
}

// textAnchored is text with an explicit vertical anchor and alignment.
func (c *consultingCanvas) textAnchored(x, y, w, h float64, anchor, align string, lines []textPara) error {
	raw := textOf(align, anchor, lines...)
	need := shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, w-2*defaultShapeInsetLRPt) + 2*defaultShapeInsetTBPt
	if need > h+.1 {
		return c.refuse(fmt.Sprintf("text needs %.0fpt at its written readable size but only %.0fpt is allocated", need, h))
	}
	return c.shape(x, y, w, h, "rect", "none", raw)
}

// heatmapTextInsetPt is the top and bottom margin of a heatmap label or value:
// a cell's text is one or two lines in a row 30-45pt high, so the 14pt default
// inset (0.2in each side) would refuse a row by a point where the text itself
// needs 15-29pt (go-slide-creator-1ubis).
const heatmapTextInsetPt = 3.6

// textTight is text with heatmapTextInsetPt top and bottom margins, measured
// and written with them.
func (c *consultingCanvas) textTight(x, y, w, h float64, lines []textPara) error {
	raw := withTextInsetSides(textOf("l", "ctr", lines...), heatmapTextInsetPt, "inset_top", "inset_bottom")
	need := shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, w-2*defaultShapeInsetLRPt) + 2*heatmapTextInsetPt
	if need > h+.1 {
		return c.refuse(fmt.Sprintf("text needs %.0fpt at its written readable size but only %.0fpt is allocated", need, h))
	}
	return c.shape(x, y, w, h, "rect", "none", raw)
}
func (c *consultingCanvas) rule(x, y, w, h float64, fill string) error {
	return c.shape(x, y, math.Max(.5, w), math.Max(.5, h), "rect", fill, nil)
}

func visualP(text string, size float64, bold bool) textPara {
	// Inline **bold** and *italic* are markup on every text surface; the
	// shape renderer reads the resulting tags (REPROTEXT).
	return textPara{Content: pptx.ConvertMarkdownEmphasis(text), Size: size, Bold: bold, Color: "dk1"}
}
func visualRaw(s string) json.RawMessage { b, _ := json.Marshal(s); return b }
func visualStr(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}
func visualNum(m map[string]any, key string) float64 {
	switch n := m[key].(type) {
	case float64:
		return n
	case int:
		return float64(n)
	}
	return 0
}
func visualItems(m map[string]any, key string) []any { v, _ := m[key].([]any); return v }
func visualObj(v any) map[string]any                 { m, _ := v.(map[string]any); return m }
func visualStrings(m map[string]any, key string) []string {
	var out []string
	for _, v := range visualItems(m, key) {
		s, _ := v.(string)
		out = append(out, s)
	}
	return out
}
func visualObject(props map[string]*Schema, required ...string) *Schema {
	return ObjectSchema(props, required).WithAdditionalProperties(false)
}
func visualString(max int) *Schema                   { s := StringSchema(max); s.raw.MinLength = intPtr(1); return s }
func visualArray(item *Schema, min, max int) *Schema { return ArraySchema(item, min, max) }

// legendHeight is the row the legend takes under a table: 44pt, or, for the
// responsibility matrix when 44pt would not leave the table its rows, one 10pt
// line (28pt) if the text fits the frame width.
func (c *consultingCanvas) legendHeight(need float64) float64 {
	if c.name != "raci-matrix" || need+44+c.ctx.Gap(8) <= c.h {
		return 44
	}
	if m, err := textfit.MeasureRun(c.tableLegend, c.ctx.Theme.BodyFont, 10, int64(c.w*types.EMUPerPoint)-91440, 0); err == nil && m.Lines <= 1 {
		return 28
	}
	return 44
}

// tableRowFlex is the flex weight of a growing table row against its legend
// row (weight 1), so the table's share of the frame starts above its minimum.
const tableRowFlex = 8

// tableGrowFill is the share of the frame a grown responsibility or status
// table (rows, legend and gap) may take at the next body step.
const tableGrowFill = 0.8

// tableGrowFloorFill is the share of the frame the 14pt step may take.
const tableGrowFloorFill = 0.95

// growsTableType reports whether the table of this pattern may take a larger
// body step than the 12pt floor when its rows leave room.
func (c *consultingCanvas) growsTableType() bool {
	return (c.name == "raci-matrix" || c.name == "status-board") && c.ctx.growsType()
}

// raciTypeSteps is the body steps a raci table may take, largest first.
func (c *consultingCanvas) raciTypeSteps() []float64 {
	if !c.ctx.growsType() {
		return []float64{scaleBodyPt}
	}
	ceiling := math.Max(float64(tokens.TableGrowCeilingHPt(c.ctx.typeScaleMode(), c.ctx.TemplateBodyPt()))/100, scaleBodyPt)
	var steps []float64
	if ceiling > scaleLeadPt {
		steps = append(steps, ceiling)
	}
	for _, f := range []float64{scaleLeadPt, scaleSubheadPt, scaleBodyPt} {
		if f <= ceiling {
			steps = append(steps, f)
		}
	}
	return steps
}

// raciWordWidth is the column width (EMU) a word needs at pt: its measure,
// the renderer's width allowance and both cell margins.
func (c *consultingCanvas) raciWordWidth(word string, pt float64, bold bool) float64 {
	m, err := textfit.MeasureStyledLineWidth(word, c.ctx.Theme.BodyFont, pt, bold)
	if err != nil {
		return 0
	}
	return float64(m)*1.08 + 2*91440
}

// raciWidestHeaderWord is the widest role-header word at bodyPt, with the
// word and its role index. The generator sets the header at the table's size
// (the pattern's minimum font size is the body step), so a word is measured
// at the step itself.
func (c *consultingCanvas) raciWidestHeaderWord(bodyPt float64) (float64, string, int) {
	widest, word, role := 0.0, "", 0
	for i, h := range c.table.Headers[1:] {
		for _, w := range strings.Fields(h) {
			if x := c.raciWordWidth(w, bodyPt, true); x > widest {
				widest, word, role = x, w, i
			}
		}
	}
	return widest, word, role
}

// raciWidestActivityWord is the widest activity-label word at bodyPt: a label
// wraps at spaces, so its column only has to hold its longest word.
func (c *consultingCanvas) raciWidestActivityWord(bodyPt float64) float64 {
	widest := 0.0
	for _, row := range c.table.Rows {
		for _, w := range strings.Fields(row[0].Content) {
			widest = math.Max(widest, c.raciWordWidth(w, bodyPt, false))
		}
	}
	return widest
}

// fitRACIHeaders sizes the role columns to their longest header word and caps
// the table's growth at the largest body step whose header still holds every
// word whole beside an activity column that holds its longest label word (1.5
// weights when that costs no step, never under 1): a header never breaks
// inside a word (go-slide-creator-9wd7b, go-slide-creator-bi7mi). It returns that step, and a
// refusal naming the role and the length that fits when no step holds the
// words even at 12pt.
func (c *consultingCanvas) fitRACIHeaders() (float64, error) {
	n := len(c.table.Headers) - 1
	if n < 1 || len(c.table.ColumnWidths) == 0 {
		return 0, nil
	}
	steps := c.raciTypeSteps()
	total := c.w * types.EMUPerPoint
	need, activityWord := c.raciWidestHeaderWord, c.raciWidestActivityWord
	const minActivity = 1.5
	// pick is the largest step whose header holds every word beside an
	// activity column of at least floor weights (floor 0: the label's longest
	// word at that step, and one role column).
	pick := func(floor float64) (float64, float64) {
		for _, f := range steps {
			w, _, _ := need(f)
			room := total/math.Max(w, 1) - float64(n)
			need := floor
			if need == 0 {
				need = math.Max(1, activityWord(f)/math.Max(w, 1))
			}
			if room >= need {
				return f, room
			}
		}
		return 0, 0
	}
	f, room := pick(minActivity)
	if relaxed, r := pick(0); relaxed > f {
		f, room = relaxed, r
	}
	if f > 0 {
		c.table.ColumnWidths[0] = math.Min(c.table.ColumnWidths[0], room)
		c.table.MaxFontSize = int(f * 100)
		return f, nil
	}
	w, word, role := need(scaleBodyPt)
	fits := total/(1+float64(n)) - 2*91440
	maxChars := max(int(float64(runeLen(word))*fits/math.Max(w-2*91440, 1)), 3)
	err := c.refuseError(fmt.Sprintf("role header word %q does not fit its column at 12pt with %d roles (max %d characters for it, yours %d: shorten or abbreviate the role)", word, n, maxChars, runeLen(word)))
	err.Path = fmt.Sprintf("values.roles[%d]", role)
	err.Fix = ReduceTextFix(err.Path, maxChars)
	return 0, err
}

// tableRowRoundingSlackPt is the headroom a table row keeps above its measured
// height so EMU truncation never costs the last row.
const tableRowRoundingSlackPt = 0.5

// measureTableRows is the height (pt) the table rows need at pt, each row as
// tall as its tallest wrapped cell.
func (c *consultingCanvas) measureTableRows(rows [][]string, widths []int64, pt float64) (float64, error) {
	need := 0.0
	for _, row := range rows {
		rowHeight := (pt*12 + 72) / 10 // generator.compactRowHeight: 1.2 line height plus both cell margins
		for i, text := range row {
			if text == "" {
				// An empty cell renders at the renderer's 18pt default, not at the table size.
				rowHeight = max(rowHeight, (18*12+72)/10)
			}
			m, err := textfit.MeasureRun(text, c.ctx.Theme.BodyFont, pt, widths[i]-91440, 0)
			if err != nil {
				return 0, err
			}
			rowHeight = max(rowHeight, float64(m.RequiredEMU)/types.EMUPerPoint+3.6)
		}
		need += rowHeight
	}
	return need, nil
}

func (c *consultingCanvas) tableGrid() (*jsonschema.ShapeGridInput, error) {
	c.table.MinimumFontSize = 1200
	growCap := 0.0
	if c.name == "raci-matrix" {
		var err error
		if growCap, err = c.fitRACIHeaders(); err != nil {
			return nil, err
		}
	}
	widths := types.ResolveTableColumnWidths(c.table.ColumnWidths, len(c.table.Headers), int64(c.w*types.EMUPerPoint))
	if widths == nil {
		return nil, c.refuse("matrix column weights are invalid")
	}
	rows := [][]string{c.table.Headers}
	for _, row := range c.table.Rows {
		var texts []string
		for _, cell := range row {
			texts = append(texts, cell.Content)
		}
		rows = append(rows, texts)
	}
	measure := func(pt float64) (float64, error) { return c.measureTableRows(rows, widths, pt) }
	pt := 12.0
	need, err := measure(pt)
	if err != nil {
		return nil, err
	}
	if c.tablePreferPt > pt {
		if bigger, err := measure(c.tablePreferPt); err == nil && bigger+44+c.ctx.Gap(8) <= c.h {
			pt, need = c.tablePreferPt, bigger
			c.table.MinimumFontSize = int(pt * 100)
		}
	}
	// A responsibility or status table that is short for the frame takes the
	// largest body step its rows still fill tableGrowFill of the frame at,
	// rather than sitting at 12pt in the middle third (go-slide-creator-yuw4b).
	if c.growsTableType() {
		for _, step := range []float64{scaleLeadPt, scaleSubheadPt} {
			if step <= pt {
				break
			}
			if growCap > 0 && step > growCap {
				continue
			}
			// The 14pt step is the readability target of the type pass (Wave 20,
			// go-slide-creator-1hdn1): taken while the rows fit the frame with
			// air to spare, the 18pt step only when they fill 80% of it.
			limit := tableGrowFill
			if step == scaleSubheadPt {
				limit = tableGrowFloorFill
			}
			if bigger, err := measure(step); err == nil && bigger+44+c.ctx.Gap(8) <= limit*c.h {
				pt, need = step, bigger
				c.table.MinimumFontSize = int(pt * 100)
				break
			}
		}
	}
	// The grid turns a row height into EMU through a percentage and truncates,
	// and the generator counts the rows that fit as whole compact pitches: a
	// frame exactly as tall as the rows came back a few EMU short and lost the
	// last row (go-slide-creator-qe595). Half a point of headroom keeps them.
	if c.name == "status-board" {
		need += tableRowRoundingSlackPt
	}
	legendH := c.legendHeight(need)
	gap := c.ctx.Gap(8)
	if need+legendH+gap > c.h {
		return nil, c.refuse(fmt.Sprintf("matrix needs %.0fpt at 12pt but the frame holds %.0fpt", need+legendH+gap, c.h))
	}
	legend := textOf("", "ctr", visualP(c.tableLegend, 10, false))
	// The table row may take the frame the legend leaves (go-slide-creator-yuw4b):
	// the table then grows its type and row pitch to the deck's type scale
	// (generator.TableGrowCeiling) instead of sitting at 12pt in a third of the
	// slide. Compact keeps the written height.
	tableMax := need
	if (c.name == "raci-matrix" || c.name == "status-board") && c.ctx.growsType() {
		tableMax = max(need, c.h-legendH-gap)
		// The generator grows type first and row pitch only while type has
		// room; a matrix already at its ceiling still spends the frame on
		// row pitch (go-slide-creator-py3pu).
		c.table.GrowRowPitch = true
	}
	tableFlex := 0.0
	if tableMax > need {
		// Both rows flex at 1: the grid then pins the table at its minimum whenever
		// that exceeds half the frame, and never grows it (go-slide-creator-py3pu).
		tableFlex = tableRowFlex
	}
	return &jsonschema.ShapeGridInput{Gap: gap, Source: "pattern:" + c.name, VerifiedMatrixPattern: c.name, Columns: json.RawMessage(`[100]`), VerticalAlign: "ctr", Rows: []jsonschema.GridRowInput{{Flex: tableFlex, MinHeight: need, MaxHeight: tableMax, Cells: []*jsonschema.GridCellInput{{Table: c.table}}}, {MinHeight: legendH, MaxHeight: legendH, Cells: []*jsonschema.GridCellInput{{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: visualRaw("none"), Text: legend}}}}}}, nil
}
