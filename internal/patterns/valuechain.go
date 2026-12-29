package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ---------------------------------------------------------------------------
// value-chain pattern — horizontal sequence of 4-10 steps with label + description
// ---------------------------------------------------------------------------

func init() {
	Default().Register(&valueChain{})
}

type valueChain struct{}

func (vc *valueChain) Name() string { return "value-chain" }
func (vc *valueChain) Description() string {
	return "Horizontal value chain: equal-width step columns each with a label box on top and a description below; supports per-step highlight"
}
func (vc *valueChain) UseWhen() string {
	return "Porter-style value chain or supply/operations sequence of 4-10 steps where each step needs a short label and a 1-3 line description; prefer process-flow for 3-8 action steps without descriptions, timeline-horizontal when stops are date-based"
}
func (vc *valueChain) NotWhen() string {
	return "Steps have no description beyond the label (use process-flow), stops are calendar milestones (use timeline-horizontal), steps belong to different actors (use swimlane), or chain has fewer than 4 / more than 10 steps"
}
func (vc *valueChain) Version() int      { return 1 }
func (vc *valueChain) CellsHint() string { return "4-10" }
func (vc *valueChain) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:           "structural",
		NarrativeRole:      []string{"frame", "evidence"},
		PairsWith:          []string{"kpi-3up", "card-grid", "stylish-panels"},
		DensityClass:       "medium",
		AccentWeight:       "normal",
		SparseThresholdPct: 15,
	}
}
func (vc *valueChain) SupportsCallout() bool        { return true }
func (vc *valueChain) SupportsInlineMarkdown() bool { return true }

func (vc *valueChain) ExemplarValues() any {
	return &ValueChainValues{
		Steps: []ValueChainStep{
			{Label: "Extraction", Description: "Mining raw materials and managing EPC contracts."},
			{Label: "Processing", Description: "Refining ore into intermediate inputs."},
			{Label: "Manufacturing", Description: "Converting inputs into finished goods.", Highlight: true},
			{Label: "Distribution", Description: "Moving product through wholesale channels."},
			{Label: "Retail", Description: "Reaching end customers via partner stores."},
		},
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// ValueChainStep is a single step in the chain: a short label and a 1-3 line
// description, with an optional highlight flag.
type ValueChainStep struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Highlight   bool   `json:"highlight,omitempty"`
}

// ValueChainValues holds the ordered steps for the value chain (4-10 items)
// plus an optional highlight color (defaults to accent2).
type ValueChainValues struct {
	Steps          []ValueChainStep `json:"steps"`
	HighlightColor string           `json:"highlight_color,omitempty"`
}

// ValueChainOverrides is the standard text overrides plus the step style.
type ValueChainOverrides struct {
	TextOverrides
	// Style is "arrows" (default: the label row is a pentagon followed by
	// interlocking chevrons) or "boxes" (rectangular labels joined by small
	// connector arrows — the look before go-slide-creator-gm4q9).
	Style string `json:"style,omitempty"`
}

// The accepted overrides.style values.
const (
	valueChainStyleArrows = "arrows"
	valueChainStyleBoxes  = "boxes"
)

var valueChainStyles = []string{valueChainStyleArrows, valueChainStyleBoxes}

// valueChainOverridesSchema is the text overrides plus the step style.
func valueChainOverridesSchema() *Schema {
	s := textOverridesSchema()
	s.raw.Properties["style"] = EnumSchema(valueChainStyles...).WithDescription("arrows (default): step labels are interlocking arrows — a pentagon, then chevrons whose tails tuck under the point before them; labels wrap at spaces inside the arrow and no word breaks: the step with a long word borrows width from the shorter ones, and only a word that still cannot fit is reported as TEXT_EXCEEDS_SHAPE. boxes: rectangular one-line labels joined by small connector arrows (the earlier look)").WithDefault(valueChainStyleArrows)
	return s
}

// ---------------------------------------------------------------------------
// Interface methods
// ---------------------------------------------------------------------------

func (vc *valueChain) NewValues() any       { return &ValueChainValues{} }
func (vc *valueChain) NewOverrides() any    { return &ValueChainOverrides{} }
func (vc *valueChain) NewCellOverride() any { return &CellOverride{} }

func (vc *valueChain) Schema() *Schema {
	stepSchema := ObjectSchema(
		map[string]*Schema{
			"label":       StringSchema(40).WithDescription("Short step label (1-3 words)"),
			"description": StringSchema(180).WithDescription("1-3 line description rendered below the label; at 7/8/9/10 steps about 152/141/140/72 characters, and keep unbroken runs near 167/142/123/108/72 characters at 6/7/8/9/10 steps or add word breaks"),
			"highlight":   BooleanSchema().WithDescription("When true, the label row uses the highlight color (default: the first accent that stands out from the neutral step fill, normally accent1) instead of the neutral dk1 16% tint"),
		},
		[]string{"label"},
	).WithAdditionalProperties(false)

	valuesSchema := ObjectSchema(
		map[string]*Schema{
			"steps":           ArraySchema(stepSchema, 4, 10).WithDescription("Value-chain steps left-to-right (4-10)"),
			"highlight_color": StringSchema(0).WithDescription("Scheme color used to fill highlighted label rows. Omit it: the default is chosen by measured contrast against the step fill for this template (the first accent clearing 1.6:1), because a fixed slot is invisible on some palettes. An authored colour is honoured, and reported as LOW_CONTRAST_HIGHLIGHT when it does not read as a highlight"),
		},
		[]string{"steps"},
	).WithAdditionalProperties(false)

	return ObjectSchema(
		map[string]*Schema{
			"values":         valuesSchema,
			"overrides":      valueChainOverridesSchema(),
			"cell_overrides": CellOverridesSchema("cellOverride"),
		},
		[]string{"values"},
	).AsRoot().WithDefs(map[string]*Schema{
		"cellOverride": CellOverrideDefSchema(),
	}).WithDescription("Horizontal value chain of 4-10 equal-width step columns, each with an interlocking arrow label and a description, with per-step highlight support")
}

func (vc *valueChain) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(vc, overrides, vc.validate(values, overrides, cellOverrides))
}

func (vc *valueChain) validate(values, overrides any, cellOverrides map[int]any) error {
	vals, err := valuesAs[ValueChainValues]("value-chain", values)
	if err != nil {
		return err
	}

	const name = "value-chain"
	var errs []error

	if overrides != nil {
		if ovr, ok := overrides.(*ValueChainOverrides); ok {
			if err := ValidateCellAccentMode(name, ovr.CellAccentMode); err != nil {
				errs = append(errs, err)
			}
			if ovr.Style != "" && !slices.Contains(valueChainStyles, ovr.Style) {
				errs = append(errs, errInvalidEnum(name, "overrides.style", ovr.Style, valueChainStyles))
			}
		}
	}

	checkItemRange(&errs, name, "steps", len(vals.Steps), 4, 10, "(hint: use process-flow for 3-8 action steps without descriptions)", "(hint: split the chain across two slides)")

	for i, step := range vals.Steps {
		labelPath := fmt.Sprintf("steps[%d].label", i)
		checkText(&errs, name, labelPath, step.Label, 40, textRequiredTrimmed)
		checkText(&errs, name, fmt.Sprintf("steps[%d].description", i), step.Description, 180, textOptional)
	}

	if coErr := validateCellOverrideKeys(name, cellOverrides, len(vals.Steps), ""); coErr != nil {
		errs = append(errs, coErr)
	}

	return errors.Join(errs...)
}

func (vc *valueChain) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	vals, ovr, err := expandTyped[ValueChainValues, ValueChainOverrides]("value-chain", values, overrides)
	if err != nil {
		return nil, err
	}
	bodyPt := ResolveSize(ovr.BodySize, sizeDenseCaptionPt)
	headerPt := ResolveSize(ovr.HeaderSize, scaleSubheadPt)
	_, areaH := sizingAreaPt(ctx)
	// Short descriptions take larger whole-point type, largest first, while
	// the chain needs at most valueChainGrowFillFrac of the area and no
	// description breaks into fragments (go-slide-creator-9j2tw, v6uh9).
	if ovr.BodySize == 0 && ovr.HeaderSize == 0 && ctx.growsType() {
		for _, size := range valueChainGrowSizes {
			grown := vc.expandAt(ctx, vals, ovr, cellOverrides, size, math.Max(headerPt, size))
			if len(grown.Rows) != 2 {
				continue
			}
			need := grown.Rows[0].MaxHeight + grown.RowGap + grown.Rows[1].MaxHeight
			if need <= areaH*valueChainGrowFillFrac && valueChainDescHolds(ctx, grown) {
				return valueChainFilled(grown, areaH), nil
			}
		}
	}
	return valueChainFilled(vc.expandAt(ctx, vals, ovr, cellOverrides, bodyPt, headerPt), areaH), nil
}

// valueChainFilled deepens the description panels until the chain stands
// valueChainFillFrac of the content area tall, enough to clear the lower third
// (go-slide-creator-v6uh9) and no deeper, so a sentence does not hang at the
// top of a mostly empty panel. The spare depth is split above and below the
// tallest description; the shared top margin keeps the first lines level
// (go-slide-creator-7wv21). A chain without descriptions, or one whose text
// already needs that depth, is left as it is.
func valueChainFilled(grid *jsonschema.ShapeGridInput, areaH float64) *jsonschema.ShapeGridInput {
	if len(grid.Rows) != 2 || grid.Rows[1].MaxHeight <= 0 {
		return grid
	}
	need := grid.Rows[1].MaxHeight
	panelH := math.Floor(areaH*valueChainFillFrac - grid.Rows[0].MaxHeight - grid.RowGap)
	if panelH <= need {
		return grid
	}
	grid.Rows[1].MinHeight, grid.Rows[1].MaxHeight = panelH, panelH
	top := valueChainPanelPadPt + math.Floor((panelH-need)/2)
	for _, c := range grid.Rows[1].Cells {
		if c != nil && c.Shape != nil && len(c.Shape.Text) > 0 {
			c.Shape.Text = withTextInsetSides(c.Shape.Text, top, "inset_top")
		}
	}
	return grid
}

// valueChainGrowSizes are the description sizes tried before the default.
var valueChainGrowSizes = []float64{scaleLeadPt, scaleSubheadPt}

const (
	// valueChainGrowFillFrac is the share of the content area the chain may
	// need at a grown description size.
	valueChainGrowFillFrac = 0.8
	// valueChainGrowMaxLines is the most lines a grown description wraps to.
	valueChainGrowMaxLines = 7
	// valueChainGrowMinWordsPerLine keeps a grown description from breaking
	// into a word or two a line (TEXT_WRAPS_NARROW).
	valueChainGrowMinWordsPerLine = 1.2
	// valueChainFillFrac is the share of the content area the chain fills at
	// least: just past the two thirds that leave the lower third clear.
	valueChainFillFrac = 0.7
	// valueChainLabelRowFrac and valueChainLabelRowMaxPt size the step row
	// from the area: arrows tall enough to carry a full-height chain.
	valueChainLabelRowFrac  = 0.24
	valueChainLabelRowMaxPt = 96.0
	// valueChainPanelInsetPt pads the description text left and right of its
	// panel, narrow so a long word stays whole in an eight-step column;
	// valueChainPanelPadPt holds it off the panel's top and bottom.
	valueChainPanelInsetPt = 4.0
	valueChainPanelPadPt   = 10.0
)

// valueChainDescHolds reports whether every description of the grid sets in
// at most valueChainGrowMaxLines lines in its column and averages at least
// valueChainGrowMinWordsPerLine words on a line: a column of fragments is not
// the larger step's.
func valueChainDescHolds(ctx ExpandContext, grid *jsonschema.ShapeGridInput) bool {
	contentW, _ := contentAreaPt(ctx)
	colW := equalColumnWidthPt(contentW, len(grid.Rows[1].Cells), grid.Gap) - 2*valueChainPanelInsetPt
	for _, c := range grid.Rows[1].Cells {
		if c == nil || c.Shape == nil || len(c.Shape.Text) == 0 {
			continue
		}
		var box textBox
		if json.Unmarshal(c.Shape.Text, &box) != nil || len(box.Paragraphs) == 0 || box.Paragraphs[0].Size <= 0 {
			continue
		}
		para := box.Paragraphs[0]
		lines := measuredLines(para.Content, ctx.Theme.BodyFont, para.Bold, para.Size, math.Max(colW, 1))
		if lines > valueChainGrowMaxLines || float64(len(strings.Fields(para.Content))) < valueChainGrowMinWordsPerLine*float64(lines) {
			return false
		}
	}
	return true
}

// expandAt is Expand with the descriptions set at descSize and the step
// labels fitted from headerSize.
func (vc *valueChain) expandAt(ctx ExpandContext, vals *ValueChainValues, ovr *ValueChainOverrides, cellOverrides map[int]any, descSize, headerSize float64) *jsonschema.ShapeGridInput {
	baseAccent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	arrows := ovr.Style != valueChainStyleBoxes
	var arrowFit valueChainArrowFit
	var labelSize float64
	if arrows {
		arrowFit = fitValueChainArrows(ctx, vals.Steps, headerSize)
		labelSize = arrowFit.labelPt
	} else {
		labelSize, _ = fitValueChainLabels(ctx, vals.Steps, headerSize)
	}
	cellAccentMode := ovr.CellAccentMode

	highlightColor := resolveValueChainHighlight(ctx, vals.HighlightColor, baseAccent)

	n := len(vals.Steps)
	described := slices.ContainsFunc(vals.Steps, func(s ValueChainStep) bool { return strings.TrimSpace(s.Description) != "" })
	_, areaH := sizingAreaPt(ctx)
	// The step row's height when it has descriptions under it to carry.
	tallRowPt := 0.0
	if described {
		tallRowPt = math.Floor(math.Min(areaH*valueChainLabelRowFrac, valueChainLabelRowMaxPt))
	}

	labelCells := make([]*jsonschema.GridCellInput, n)
	descCells := make([]*jsonschema.GridCellInput, n)
	for i, step := range vals.Steps {
		tone := valueChainStepTone(ctx, baseAccent)
		if step.Highlight {
			tone = fillTone{Color: highlightColor}
		}
		// Resolved accent governs the connector and per-cell override accent bar,
		// but does NOT override the label fill — that semantic is reserved for
		// highlight vs. neutral-step contrast per the layout spec.
		accent := ctx.ResolveCellAccent(baseAccent, i, cellAccentMode)

		// Ink by measured contrast at the label's own size: lt1 when it clears
		// WCAG AA (3:1 for large bold labels), else the theme's dark ink.
		// A highlight accent lt1 misses is shaded until it reads rather than
		// taking black type (go-slide-creator-v9tup).
		ink := tonalInk(ctx, tone)
		if step.Highlight {
			tone, ink = accentFillAndInk(ctx, tone, TextContrastThreshold(labelSize, true))
		}
		labelText := boldCtrText(pptx.ConvertMarkdownEmphasis(step.Label), labelSize, ink)
		labelCell := &jsonschema.GridCellInput{
			Shape: &jsonschema.ShapeSpecInput{
				Geometry: "rect",
				Fill:     tone.fillJSON(),
				Text:     labelText,
			},
		}
		if arrows {
			// A pentagon opens the chain and every later step is a chevron
			// whose tail tucks under the point before it. The preset's text
			// rectangle already stops short of the point and the notch, so
			// the label keeps only a small margin inside it.
			labelCell.Shape.Geometry = arrowFit.geometry(i)
			labelCell.Shape.Text = withTextInsets(labelText, valueChainArrowInsetPt)
			labelCell.BleedLeft = arrowFit.bleedPt(i)
		}

		// Each description sits on a panel spanning its step's width; a chain
		// with no descriptions at all draws none.
		descFill := json.RawMessage(`"bg1"`)
		if described {
			descFill = tonalPanel(ctx, baseAccent).fillJSON()
		}
		descShape := &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: descFill}
		if descContent := strings.TrimSpace(step.Description); descContent != "" {
			descShape.Text = withTextInsets(simpleText(pptx.ConvertMarkdownEmphasis(descContent), descSize, false, tonalInk(ctx, tonalPanel(ctx, baseAccent)), "ctr", "t"), valueChainPanelInsetPt)
			descShape.Text = withTextInsetSides(descShape.Text, valueChainPanelPadPt, "inset_top", "inset_bottom")
		}
		descCell := &jsonschema.GridCellInput{Shape: descShape}

		applyCellOverride(labelCell, cellOverrides, i, accent, "left", 4)

		labelCells[i] = labelCell
		descCells[i] = descCell
	}

	colsJSON, _ := json.Marshal(n)
	var colWs []float64

	gap := ctx.Gap(valueChainGapPt)
	boxRowPt := math.Max(tallRowPt, valueChainArrowMinHPt)
	labelRow := jsonschema.GridRowInput{
		MinHeight: boxRowPt,
		MaxHeight: boxRowPt,
		Cells:     labelCells,
		Connector: &jsonschema.ConnectorSpecInput{Style: "arrow", Color: baseAccent, Width: 1.5},
	}
	if arrows {
		// The arrows say "next" themselves, so no connector is drawn, and the
		// row is as tall as its tallest label needs — not a quarter of the
		// slide (go-slide-creator-gm4q9).
		gap = arrowFit.gap()
		colsJSON = arrowFit.columnsJSON(n)
		colWs = arrowFit.colWs
		rowH := arrowFit.rowHeightPt(ctx.themeFonts(), labelCells)
		// Never taller than the step is wide, so the arrow stays an arrow.
		rowH = math.Max(rowH, math.Floor(math.Min(tallRowPt, arrowFit.colWPt)))
		for i, c := range labelCells {
			c.Shape.Adjustments = map[string]int64{"adj": arrowFit.adj(i, rowH)}
		}
		labelRow = jsonschema.GridRowInput{MinHeight: rowH, MaxHeight: rowH, Cells: labelCells}
	}

	grid := &jsonschema.ShapeGridInput{
		Columns: json.RawMessage(colsJSON),
		Gap:     gap,
		RowGap:  ctx.Gap(8),
		Rows: []jsonschema.GridRowInput{
			labelRow,
			{
				// Size the description row to its own text. Uncapped it took
				// the remaining 75% of the content area and centred the
				// descriptions inside it, so a full-width empty stripe ran
				// between the step boxes and their descriptions and the bottom
				// third of the slide was blank (go-slide-creator-pr3g).
				MaxHeight: valueChainDescRowHeightPt(ctx, descCells, n, gap, colWs),
				Cells:     descCells,
			},
		},
		VerticalAlign: GridVerticalAlignDefault,
	}
	// The panels under the arrows stand as framed columns.
	if arrows && described {
		grid.Rows[1].Rule = shapegrid.RowRuleSides
	}

	return grid
}

// valueChainDescriptionMax is the schema maximum for a step description.
const valueChainDescriptionMax = 180

// valueChainDescriptionBudgets returns the worded and unbroken-word
// description budgets for a step count.
func valueChainDescriptionBudgets(steps int) (words, wide int) {
	switch {
	case steps <= 5:
		return valueChainDescriptionMax, valueChainDescriptionMax
	case steps == 6:
		return valueChainDescriptionMax, 167
	case steps == 7:
		return 152, 142
	case steps == 8:
		return 141, 123
	case steps == 9:
		return 140, 108
	default:
		return 72, 72
	}
}

// valueChainGapPt is the gap between step columns.
const valueChainGapPt = 8.0

// valueChainMinLabelPt is the floor a step label may shrink to. It is the
// renderer's own floor, not a taste judgement: the shape_grid renderer raises
// any authored size below shapegrid.MinTextSizePt back to 12pt, so a fit that
// promised 9pt would be silently overridden and the label would break anyway —
// which is exactly what a first cut at this did (go-slide-creator-vo0j1).
const valueChainMinLabelPt = shapegrid.MinTextSizePt

// fitValueChainLabels shrinks the step-label size until every label fits its
// own column on one line, and reports the labels that still cannot.
//
// The size was fixed at 12pt regardless of the step count, so a ten-step chain
// rendered "Manufactur / ing" and "Decommissi / oning end- / of-life" — the
// bundled examples/value-chain.json shipped it. One shared size keeps the row
// even; the floor is where the pattern stops and the author has to act
// (go-slide-creator-vo0j1).
func fitValueChainLabels(ctx ExpandContext, steps []ValueChainStep, labelPt float64) (float64, []string) {
	contentW, _ := contentAreaPt(ctx)
	textW := equalColumnWidthPt(contentW, len(steps), ctx.Gap(valueChainGapPt)) - 2*defaultShapeInsetLRPt
	if textW <= 0 || len(steps) == 0 {
		return labelPt, nil
	}
	font := ctx.Theme.BodyFont

	size := labelPt
	for _, step := range steps {
		if s := fitSingleLineSize(step.Label, font, size, valueChainMinLabelPt, textW); s < size {
			size = s
		}
	}
	var unfit []string
	for _, step := range steps {
		if strings.TrimSpace(step.Label) == "" {
			continue
		}
		if measuredLines(step.Label, font, true, size, textW) > 1 {
			unfit = append(unfit, step.Label)
		}
	}
	return size, unfit
}

// Arrow-style geometry (go-slide-creator-gm4q9).
const (
	// valueChainArrowGapPt is the column gap of the arrow style, and the
	// width of the slanted gap between one arrow's point and the next arrow's
	// notch. It is a hairline between interlocking shapes, so it is not
	// scaled with the template gutter.
	valueChainArrowGapPt = 4.0
	// valueChainArrowInsetPt is the label margin inside the arrow's own text
	// rectangle, which already excludes the point and the notch.
	valueChainArrowInsetPt = 4.0
	// valueChainArrowAspect, MinHPt and MaxHPt size the arrow row from the
	// step width: a wide step gets a taller arrow, a ten-step chain a
	// shallower one, and a label that wraps grows the row past the cap.
	valueChainArrowAspect = 0.33
	valueChainArrowMinHPt = 36.0
	valueChainArrowMaxHPt = 66.0
	// valueChainNotchFrac is the deepest point / notch as a share of the
	// arrow height; valueChainMinNotchPt is the shallowest the fit goes to
	// before the label shrinks. Below it the shape reads as a box.
	valueChainNotchFrac  = 0.32
	valueChainMinNotchPt = 6.0
)

// valueChainArrowFit is the geometry the arrow row renders at: one point
// depth and one label size for the whole chain.
type valueChainArrowFit struct {
	colWPt  float64 // step column width (the equal share)
	rowHPt  float64 // arrow height before any label needs more
	notchPt float64 // depth of every point and notch
	labelPt float64 // label size
	// framed marks a fit made in a scaled frame (poster, oversize canvas): a
	// word needs 25% more room than measured, since the renderer may set the
	// template face wider and a step label must never break mid-word
	// (go-slide-creator-8gvch).
	framed bool
	unfit  []string // labels with a word no arrow can hold on one line
	// gapPt is the slanted gap between one arrow's point and the next arrow's
	// notch; zero means valueChainArrowGapPt.
	gapPt float64
	// colWs, when set, are the per-step column widths of a chain whose
	// longest label borrows width from the shorter ones (go-slide-creator-2vjjp);
	// nil means every step is colWPt wide.
	colWs []float64
}

// gap is the column gap the fit settled on.
func (f valueChainArrowFit) gap() float64 {
	if f.gapPt > 0 {
		return f.gapPt
	}
	return valueChainArrowGapPt
}

// colW is step i's column width.
func (f valueChainArrowFit) colW(i int) float64 {
	if i >= 0 && i < len(f.colWs) {
		return f.colWs[i]
	}
	return f.colWPt
}

// columnsJSON is the grid's columns value: the step count, or the width of
// each step as a percentage when the steps are not equally wide.
func (f valueChainArrowFit) columnsJSON(n int) json.RawMessage {
	if len(f.colWs) != n || n == 0 {
		data, _ := json.Marshal(n)
		return data
	}
	total := 0.0
	for _, w := range f.colWs {
		total += w
	}
	pcts := make([]float64, n)
	for i, w := range f.colWs {
		pcts[i] = math.Round(w/total*100000) / 1000
	}
	data, _ := json.Marshal(pcts)
	return data
}

// geometry is step i's preset: a pentagon first, chevrons after it.
func (f valueChainArrowFit) geometry(i int) string {
	if i == 0 {
		return "homePlate"
	}
	return "chevron"
}

// bleedPt is how far step i's shape reaches left of its column: far enough
// for its notch to sit valueChainArrowGapPt off the point before it.
func (f valueChainArrowFit) bleedPt(i int) float64 {
	if i == 0 {
		return 0
	}
	return f.notchPt
}

// textRectPt is the width of step i's preset text rectangle
// (pptx.PresetTextRectSize): a pentagon gives up half its point, a chevron
// its point and its notch.
func (f valueChainArrowFit) textRectPt(i int) float64 {
	if i == 0 {
		return f.colW(i) - f.notchPt/2
	}
	return f.colW(i) + f.bleedPt(i) - 2*f.notchPt
}

// adj is step i's preset adjustment for a row rowHPt tall: the point depth
// as a share (x100000) of the shape's shorter side.
func (f valueChainArrowFit) adj(i int, rowHPt float64) int64 {
	short := math.Min(f.colW(i)+f.bleedPt(i), rowHPt)
	if short <= 0 {
		return 0
	}
	return int64(math.Round(f.notchPt / short * 100000))
}

// rowHeightPt is the arrow row's height: the base height, or the written fit
// of the tallest label inside its own text rectangle when a label wraps.
func (f valueChainArrowFit) rowHeightPt(fonts pptx.ThemeFonts, cells []*jsonschema.GridCellInput) float64 {
	h := f.rowHPt
	for i, c := range cells {
		if c == nil || c.Shape == nil {
			continue
		}
		h = math.Max(h, writtenFitHeightPt(fonts, c.Shape.Text, f.textRectPt(i), 0))
	}
	return math.Ceil(h)
}

// labelNeedPt is the width label's widest word needs on one line at the fit's
// label size, measured as the writer measures it (pptx.WordLineNeedEMU): the
// writer gives a word the label margin back before it lets it break
// (pptx.EffectiveTextInsets), so the need is held against the bare text
// rectangle. A single glyph cannot break and needs nothing.
func (f valueChainArrowFit) labelNeedPt(label, font string) float64 {
	need := 0.0
	for _, word := range strings.Fields(label) {
		if utf8.RuneCountInString(word) < 2 {
			continue
		}
		emu, ok := pptx.WordLineNeedEMU(word, font, f.labelPt, true, 0)
		if !ok {
			// No metrics for the face: the line model answers fits / does
			// not fit at a width, so search it for the narrowest that fits.
			lo, hi := 0.0, 4*f.colWPt
			for hi-lo > 0.5 {
				mid := (lo + hi) / 2
				if measuredLines(word, font, true, f.labelPt, mid) <= 1 {
					hi = mid
				} else {
					lo = mid
				}
			}
			need = math.Max(need, hi)
			continue
		}
		need = math.Max(need, float64(emu)/types.EMUPerPoint)
	}
	if f.framed {
		need *= 1.25
	}
	return need
}

// unfitLabels returns the labels with a word wider than their arrow's text
// rectangle at the fit's point depth, column widths and label size — the
// words a renderer breaks mid-word.
func (f valueChainArrowFit) unfitLabels(steps []ValueChainStep, font string) []string {
	var unfit []string
	for i, step := range steps {
		if f.labelNeedPt(step.Label, font) > f.textRectPt(i) {
			unfit = append(unfit, step.Label)
		}
	}
	return unfit
}

// valueChainArrowGaps are the column gaps the fit tries, widest first: the
// designed hairline, then tighter ones that still read as a seam.
var valueChainArrowGaps = []float64{valueChainArrowGapPt, 3, 2}

// valueChainMinColFrac is the narrowest a step may get, as a share of the
// equal step width, when a long label borrows width from its neighbours.
const valueChainMinColFrac = 0.8

// fitValueChainArrows finds the geometry at which every label word stays
// whole inside its arrow, and reports the labels that cannot. No word may
// break (go-slide-creator-2vjjp), so the chain gives way in this order:
//
//  1. the point gets shallower — the arrow reads the same a little blunter;
//  2. the seam between the arrows tightens (4 -> 2pt);
//  3. the label steps down to the readable floor (12pt);
//  4. the step with the long label borrows width from the shorter ones, none
//     of which gets narrower than its own label needs or than
//     valueChainMinColFrac of the equal width;
//
// and only a label that still does not fit is reported, by name.
func fitValueChainArrows(ctx ExpandContext, steps []ValueChainStep, labelPt float64) valueChainArrowFit {
	contentW, _ := contentAreaPt(ctx)
	n := len(steps)
	colW := equalColumnWidthPt(contentW, n, valueChainArrowGapPt)
	rowH := clampPt(math.Round(colW*valueChainArrowAspect), valueChainArrowMinHPt, valueChainArrowMaxHPt)
	fit := valueChainArrowFit{colWPt: colW, rowHPt: rowH, labelPt: labelPt, framed: ctx.framed}
	font := ctx.Theme.BodyFont

	deepest := math.Max(math.Round(rowH*valueChainNotchFrac), valueChainMinNotchPt)
	floor := math.Min(labelPt, valueChainMinLabelPt)
	for size := labelPt; size >= floor; size-- {
		fit.labelPt = size
		for _, gap := range valueChainArrowGaps {
			fit.gapPt = gap
			fit.colWPt = equalColumnWidthPt(contentW, n, gap)
			for d := deepest; d >= valueChainMinNotchPt; d-- {
				fit.notchPt = d
				if len(fit.unfitLabels(steps, font)) == 0 {
					return fit
				}
			}
		}
	}
	// Equal steps cannot hold the longest word at the floor: let it borrow.
	fit.notchPt = valueChainMinNotchPt
	for _, gap := range valueChainArrowGaps {
		fit.gapPt = gap
		fit.colWPt = equalColumnWidthPt(contentW, n, gap)
		if widths, ok := fit.borrowedWidths(steps, font); ok {
			fit.colWs = widths
			return fit
		}
	}
	fit.gapPt = 0
	fit.colWPt = colW
	fit.unfit = fit.unfitLabels(steps, font)
	return fit
}

// borrowedWidths returns per-step column widths, summing to the equal
// widths' total, at which every label's widest word fits: each step is as
// wide as a shared level or as its own label needs, whichever is more
// (water-filling), so the steps that give width up stay equal to one another.
// ok is false when the labels need more than the row has or the level would
// drop under valueChainMinColFrac of the equal width.
func (f valueChainArrowFit) borrowedWidths(steps []ValueChainStep, font string) ([]float64, bool) {
	n := len(steps)
	if n == 0 {
		return nil, false
	}
	total := f.colWPt * float64(n)
	equal := valueChainArrowFit{colWPt: f.colWPt, notchPt: f.notchPt}
	needs := make([]float64, n)
	for i, step := range steps {
		// The column a label needs: its word, what the arrow's own shape
		// takes from the column (textRectPt), and a point of rounding room.
		needs[i] = f.labelNeedPt(step.Label, font) + (f.colWPt - equal.textRectPt(i)) + 1
	}
	sorted := slices.Clone(needs)
	slices.Sort(sorted)
	// Find the level L with sum(max(L, need)) == total: walk the needs from
	// the widest down, fixing the ones above the level.
	rest, level := total, 0.0
	for k := n; k > 0; k-- {
		level = rest / float64(k)
		if sorted[k-1] <= level {
			break
		}
		rest -= sorted[k-1]
		if k == 1 || rest <= 0 {
			return nil, false
		}
	}
	if level < f.colWPt*valueChainMinColFrac {
		return nil, false
	}
	widths := make([]float64, n)
	for i := range widths {
		widths[i] = math.Max(level, needs[i])
	}
	return widths, true
}

// valueChainDescRowHeightPt is the height the description row needs for its
// tallest description at the step column width.
func valueChainDescRowHeightPt(ctx ExpandContext, cells []*jsonschema.GridCellInput, cols int, gapPt float64, colWs []float64) float64 {
	contentW, _ := contentAreaPt(ctx)
	equalW := equalColumnWidthPt(contentW, cols, gapPt)
	// colW is column i's width: the equal share, or its own width in a chain
	// whose long label borrowed from the others.
	colW := func(i int) float64 {
		if i < len(colWs) {
			return colWs[i]
		}
		return equalW
	}
	if equalW-2*valueChainPanelInsetPt <= 0 {
		return 0
	}
	font := ctx.Theme.BodyFont
	h := 0.0
	for i, c := range cells {
		if c == nil || c.Shape == nil {
			continue
		}
		h = math.Max(h, shapeTextHeightPt(font, c.Shape.Text, math.Max(colW(i)-2*valueChainPanelInsetPt, 1)))
	}
	if h == 0 {
		return 0
	}
	// The row shares one autofit shrink, so every description must fit
	// unscaled by the writer's own measure, not only the theme-font model.
	h = math.Round(h + 2*valueChainPanelPadPt)
	for i, c := range cells {
		if c != nil && c.Shape != nil {
			h = math.Max(h, writtenFitHeightPt(ctx.themeFonts(), c.Shape.Text, colW(i), h))
		}
	}
	return h
}

// ---------------------------------------------------------------------------
// Text builders
// ---------------------------------------------------------------------------

// valueChainHighlightCandidates is the order the default highlight is chosen
// in: the brand accent first, so the highlighted step reads as "this one" in
// the template's own primary colour, and the rest only as the measurement
// forces it. dk2 is the last resort — a dark step is always distinct from the
// light neutral chain and is still in palette.
var valueChainHighlightCandidates = []string{"accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "dk2"}

// valueChainDefaultHighlight is the default for a context with no theme to
// measure against (unit tests, a pattern expanded without a template): the
// primary accent, the slide's one emphasised element (go-slide-creator-8xsj3).
const valueChainDefaultHighlight = "accent1"

// resolveValueChainHighlight picks the fill for a highlighted step. An authored
// highlight_color is always honoured — the author may know something the
// measurement does not — but the DEFAULT is chosen by measured contrast against
// the chain's own fill, because a fixed slot is only as visible as the gap
// between two slots in whatever template the deck lands on: accent2 on dk2 is
// 3.21 on midnight-blue and 1.48 on warm-coral, where the highlight vanished
// (go-slide-creator-ah5s).
func resolveValueChainHighlight(ctx ExpandContext, authored, baseAccent string) string {
	if authored != "" {
		return authored
	}
	// The template's primary fill leads, so the highlight is the same slot
	// every other pattern defaults to (go-slide-creator-2mia4).
	candidates := append([]string{ctx.DefaultAccent()}, valueChainHighlightCandidates...)
	// The base accent leads: the steps are its tint.
	step := valueChainStepTone(ctx, baseAccent)
	candidates = append([]string{baseAccent}, candidates...)
	if pick, ok := pickDistinctFill(ctx, step, valueChainHighlightMin, candidates...); ok {
		return pick
	}
	return valueChainDefaultHighlight
}

// PostExpandWarnings reports an authored highlight_color that does not read as
// a highlight against the chain's own fill. The step still renders — the author
// asked for that colour — but nothing else would say that the slide's one
// semantic signal is invisible.
func (vc *valueChain) PostExpandWarnings(ctx ExpandContext, values, overrides any) []string {
	v := asPtr[ValueChainValues](values)
	if v == nil {
		return nil
	}
	var out []string

	// A label the chain cannot fit at its readable floor WILL break mid-word.
	// The strip measured it, so the finding blocks rather than advises
	// (go-slide-creator-vo0j1, go-slide-creator-rxkt).
	ovr := overridesOrZero[ValueChainOverrides](overrides)
	if ovr.Style != valueChainStyleBoxes {
		if fit := fitValueChainArrows(ctx, v.Steps, ResolveSize(ovr.HeaderSize, scaleSubheadPt)); len(fit.unfit) > 0 {
			noun, verb, pronoun := "label", "has", "it"
			if len(fit.unfit) > 1 {
				noun, verb, pronoun = "labels", "have", "them"
			}
			out = append(out, fmt.Sprintf(
				"%s: value-chain step %s %s %s a word wider than the step arrow at %d steps even at %.0fpt — the renderer breaks %s mid-word; shorten %s or use fewer steps",
				ErrCodeTextExceedsShape, noun, listFirstN(fit.unfit), verb, len(v.Steps), fit.labelPt, pronoun, pronoun))
		}
	} else if size, unfit := fitValueChainLabels(ctx, v.Steps, ResolveSize(ovr.HeaderSize, scaleSubheadPt)); len(unfit) > 0 {
		noun, verb, pronoun := "label", "does", "it"
		if len(unfit) > 1 {
			noun, verb, pronoun = "labels", "do", "them"
		}
		out = append(out, fmt.Sprintf(
			"%s: value-chain step %s %s %s not fit on one line at %d steps even at %.0fpt — the renderer breaks %s mid-word; shorten %s or use fewer steps",
			ErrCodeTextExceedsShape, noun, listFirstN(unfit), verb, len(v.Steps), size, pronoun, pronoun))
	}
	// Measured against the written size (no run stored below its role floor)
	// on every shipped template (go-slide-creator-n1muf): worded descriptions
	// and unbroken words each have a per-step-count budget.
	if words, wide := valueChainDescriptionBudgets(len(v.Steps)); words < valueChainDescriptionMax {
		for i, step := range v.Steps {
			longest := 0
			for _, word := range strings.Fields(step.Description) {
				longest = max(longest, runeLen(word))
			}
			switch {
			case longest > wide:
				out = append(out, fmt.Sprintf("%s: value-chain steps[%d].description contains a %d-character unbroken word; %d steps hold about %d wide characters per description — add a word break, shorten the copy, or use fewer steps", ErrCodeBodyTooLong, i, longest, len(v.Steps), wide))
			case runeLen(step.Description) > words:
				out = append(out, fmt.Sprintf("%s: value-chain steps[%d].description is %d characters; %d steps hold about %d readable characters per description — shorten the copy or use fewer steps", ErrCodeBodyTooLong, i, runeLen(step.Description), len(v.Steps), words))
			}
		}
	}

	if v.HighlightColor == "" {
		return out
	}
	highlighted := false
	for _, step := range v.Steps {
		if step.Highlight {
			highlighted = true
			break
		}
	}
	if !highlighted {
		return out
	}
	// Measured against the fill the steps are drawn in: the tint of the
	// accent the overrides resolve to.
	baseAccent := ctx.DefaultAccent()
	if ovr := asPtr[ValueChainOverrides](overrides); ovr != nil {
		baseAccent = ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	}
	ratio, ok := fillContrast(ctx, valueChainStepTone(ctx, baseAccent), fillTone{Color: v.HighlightColor})
	if !ok || ratio >= valueChainHighlightMin {
		return out
	}
	return append(out, fmt.Sprintf(
		"%s: value-chain highlight_color %q reads at %.2f:1 against the step fill (%s) — below %.1f:1 the highlighted step is not distinguishable from its neighbours; omit highlight_color to let the engine pick an accent that clears the bar",
		ErrCodeLowContrastHighlight, v.HighlightColor, ratio, valueChainStepFillName(ctx, baseAccent), valueChainHighlightMin))
}

// valueChainStepTone is the default (non-highlighted) step fill: the content
// swatch of the tonal system, the accent's Lighter 80% (tonalContent). The
// steps ARE the content, so they take the accent's family rather than a row
// of mid-grey boxes (go-slide-creator-x5m8f); the one highlighted step is the
// solid accent.
func valueChainStepTone(ctx ExpandContext, accent string) fillTone {
	return tonalContent(ctx, accent)
}

// valueChainLabelFillName names valueChainStepTone in findings.
const valueChainLabelFillName = "the accent's Lighter 80% swatch"

// valueChainStepFillName names the step fill a finding measured against: the
// accent's swatch, or the neutral that stands in for it on a template whose
// accent tint collides.
func valueChainStepFillName(ctx ExpandContext, accent string) string {
	if tonalAccentCollides(ctx, accent) {
		return "dk1 at 16%"
	}
	return valueChainLabelFillName
}

// valueChainHighlightMin is the luminance contrast the highlight must clear
// against the step fill: the bar the tonal system sets between the solid
// accent and its own content swatch (tonalEmphasisMin), which every shipped
// template's primary accent clears.
const valueChainHighlightMin = tonalEmphasisMin
