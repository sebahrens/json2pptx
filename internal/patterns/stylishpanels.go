package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// ---------------------------------------------------------------------------
// stylish-panels pattern — titled columns: a heading over an accent rule and
// an open bullet list (ribbon headers over body tiles as a style)
// ---------------------------------------------------------------------------

func init() {
	Default().Register(&stylishPanels{})
}

type stylishPanels struct{}

func (sp *stylishPanels) Name() string { return "stylish-panels" }
func (sp *stylishPanels) Description() string {
	return "3-5 titled columns for pillars, capabilities, or workstreams: a heading over an accent rule and an open bullet list, one column optionally emphasised"
}
func (sp *stylishPanels) UseWhen() string {
	return "3-5 titled content blocks with bullet lists, each representing a pillar, capability, or workstream; prefer card-grid when items need only header+body without bullets, icon-row when items are icon+caption pairs"
}
func (sp *stylishPanels) NotWhen() string {
	return "Items are icon+caption pairs (use icon-row), items need only header+body text (use card-grid), or content is a single metric (use stat-hero)"
}
func (sp *stylishPanels) Version() int      { return 1 }
func (sp *stylishPanels) CellsHint() string { return "2-5" }
func (sp *stylishPanels) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:      "structural",
		NarrativeRole: []string{"frame", "evidence"},
		PairsWith:     []string{"kpi-3up", "process-flow", "pull-quote"},
		ComposesWith:  []string{"pull-quote", "kpi-3up", "icon-row", "arch-stack"},
		RoleOnSlide:   []string{"pillars"},
		DensityClass:  "medium",
		AccentWeight:  "normal",
	}
}
func (sp *stylishPanels) SupportsCallout() bool        { return true }
func (sp *stylishPanels) SupportsInlineMarkdown() bool { return true }

func (sp *stylishPanels) BudgetConfigurations() []BudgetConfig {
	return []BudgetConfig{
		{Columns: 3, Rows: 2},
		{Columns: 4, Rows: 2},
		{Columns: 5, Rows: 2},
	}
}

func (sp *stylishPanels) ExemplarValues() any {
	return &StylishPanelsValues{
		{Title: "Strategy", Body: []string{"Market analysis", "Competitive positioning", "Growth targets"}},
		{Title: "Execution", Body: []string{"Sprint planning", "Resource allocation", "Risk management"}},
		{Title: "Measurement", Body: []string{"KPI tracking", "Quarterly reviews", "Course correction"}},
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// StylishPanelsItem is a single panel with a title and bullet list body.
type StylishPanelsItem struct {
	Title string   `json:"title"`
	Body  []string `json:"body"`
	// Highlight emphasises this column (at most one): its header takes the
	// solid accent, the only solid fill on the slide.
	Highlight bool `json:"highlight,omitempty"`
}

// UnmarshalJSON supports object {title, body} form.
func (item *StylishPanelsItem) UnmarshalJSON(data []byte) error {
	type alias StylishPanelsItem
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return fmt.Errorf("StylishPanelsItem must be {title, body}: %w", err)
	}
	*item = StylishPanelsItem(a)
	return nil
}

// StylishPanelsValues is the values type: 2–5 panel items.
type StylishPanelsValues = []StylishPanelsItem

// StylishPanelsOverrides contains pattern-level overrides.
type StylishPanelsOverrides struct {
	Accent         string  `json:"accent,omitempty"`
	SemanticAccent string  `json:"semantic_accent,omitempty"`
	HeaderSize     float64 `json:"header_size,omitempty"`
	BodySize       float64 `json:"body_size,omitempty"`
	CellAccentMode string  `json:"cell_accent_mode,omitempty"` // uniform | alternate | progressive
	// Ribbon is "dark" (default: the template's structural dark tone, dk2 or
	// a 60% neutral when dk2 is black) or "accent" (accent-filled ribbons;
	// cell_accent_mode applies).
	Ribbon string `json:"ribbon,omitempty"`
	// Style is "open" (default: a heading over an accent rule and an open
	// bullet list per column) or "ribbon" (a filled ribbon header over a
	// tinted body tile per column, the look before go-slide-creator-xvpu2).
	// Setting ribbon selects the ribbon style.
	Style string `json:"style,omitempty"`
	// Fill draws the columns as pillars: each body is a tinted tile that hugs
	// its content (plus padding), with type raised to the body step first.
	// The pillars kind sets it; authors need not.
	Fill bool `json:"fill,omitempty"`
}

// stylishPanelsStyles are the accepted overrides.style values.
var stylishPanelsStyles = []string{"open", "ribbon"}

// stylishPanelsOpen reports whether the panels render in the open style: the
// default, unless the author asked for ribbons by style or by ribbon colour.
func stylishPanelsOpen(ovr *StylishPanelsOverrides) bool {
	return ovr.Style != "ribbon" && (ovr.Style == "open" || ovr.Ribbon == "")
}

// stylishPanelsRulePt is the accent rule under an open column's heading.
const stylishPanelsRulePt = 1.5

// stylishPanelsRibbons are the accepted overrides.ribbon values.
var stylishPanelsRibbons = []string{"dark", "accent"}

// ---------------------------------------------------------------------------
// Interface methods
// ---------------------------------------------------------------------------

func (sp *stylishPanels) NewValues() any       { return &StylishPanelsValues{} }
func (sp *stylishPanels) NewOverrides() any    { return &StylishPanelsOverrides{} }
func (sp *stylishPanels) NewCellOverride() any { return &CellOverride{} }

// Average readable characters per bullet by panel count, longest ribbon title,
// and bullets in a panel, measured against the written size (no run stored
// below its role floor) on every shipped template at default text sizes, every
// shape keeping the uniform 0.5 cm text margin (go-slide-creator-n1muf).
// Individual bullets can be longer when other
// bullets are short because they share one body cell, up to
// stylishPanelSingleBulletMax.
type stylishPanelBudgetBand struct {
	maxTitle  int
	perBullet [8]int
}

var stylishPanelBodyBudgets = map[int][]stylishPanelBudgetBand{
	// Two panels (an unbalanced comparison) are wider than three: the
	// three-panel budgets hold with room to spare.
	2: {
		{25, [8]int{200, 200, 161, 121, 81, 75, 75, 40}},
		{45, [8]int{200, 200, 153, 115, 75, 75, 40, 38}},
		{80, [8]int{200, 200, 121, 81, 75, 40, 38, 38}},
	},
	3: {
		{25, [8]int{200, 200, 161, 121, 81, 75, 75, 40}},
		{45, [8]int{200, 200, 153, 115, 75, 75, 40, 38}},
		{80, [8]int{200, 200, 121, 81, 75, 40, 38, 38}},
	},
	4: {
		{5, [8]int{200, 200, 115, 83, 53, 52, 52, 38}},
		{25, [8]int{200, 175, 102, 77, 52, 52, 38, 32}},
		{80, [8]int{200, 143, 83, 53, 52, 38, 32, 31}},
	},
	5: {
		{5, [8]int{200, 141, 81, 61, 41, 41, 41, 38}},
		{25, [8]int{200, 121, 81, 61, 41, 41, 38, 25}},
		{45, [8]int{200, 101, 61, 41, 41, 38, 38, 25}},
		{65, [8]int{181, 81, 61, 41, 38, 25, 25, 25}},
		{80, [8]int{141, 61, 41, 38, 25, 25, 25, 25}},
	},
}

// stylishPanelSingleBulletMax is the longest single bullet a panel holds
// beside short neighbours (eight bullets, 80-character titles), by panel
// count; a panel's own average budget, when larger, still applies.
var stylishPanelSingleBulletMax = map[int]int{2: 121, 3: 121, 4: 83, 5: 38}

func stylishPanelBodyBudget(panels, longestTitle, bullets int) int {
	if bullets < 1 || bullets > 8 {
		return 200
	}
	for _, band := range stylishPanelBodyBudgets[panels] {
		if longestTitle <= band.maxTitle {
			return band.perBullet[bullets-1]
		}
	}
	return 200
}

func (sp *stylishPanels) PostExpandWarnings(ctx ExpandContext, values, overrides any) []string {
	v := asPtr[StylishPanelsValues](values)
	if v == nil {
		return nil
	}
	warnings := stylishPanelsBudgetWarnings(v)
	if len(warnings) > 0 || len(*v) == 0 || ctx.LayoutBounds.Width <= 0 || ctx.LayoutBounds.Height <= 0 {
		return warnings
	}
	// The character budgets assume a typical content area; with the
	// template's own area the panels are measured against it at the smallest
	// type they step to (go-slide-creator-n1muf).
	ovr := overridesOrZero[StylishPanelsOverrides](overrides)
	if fit := stylishPanelsFit(ctx, *v, ovr); !fit.fits {
		warnings = append(warnings, fmt.Sprintf("%s: stylish-panels ribbons and bullets need %.0fpt at readable sizes but the content area holds about %.0fpt — shorten the bullets or titles, drop bullets, or use fewer panels", ErrCodeBodyTooLong, fit.totalPt, fit.areaHPt))
	}
	return warnings
}

// stylishPanelsBudgetWarnings reports bullet bodies past the measured
// character budgets for their panel count, title length and bullet count.
func stylishPanelsBudgetWarnings(v *StylishPanelsValues) []string {
	longestTitle := 0
	for _, panel := range *v {
		if n := runeLen(panel.Title); n > longestTitle {
			longestTitle = n
		}
	}
	var warnings []string
	for i, panel := range *v {
		budget := stylishPanelBodyBudget(len(*v), longestTitle, len(panel.Body))
		chars := 0
		for _, bullet := range panel.Body {
			chars += runeLen(bullet)
		}
		if len(panel.Body) > 0 && chars > len(panel.Body)*budget {
			warnings = append(warnings, fmt.Sprintf("%s: stylish-panels values[%d].body has %d characters across %d bullets; %d panels with a longest title of %d characters hold about %d characters per bullet on average — shorten or redistribute bullets, use fewer panels, or shorten titles", ErrCodeBodyTooLong, i, chars, len(panel.Body), len(*v), longestTitle, budget))
			continue
		}
		if single, ok := stylishPanelSingleBulletMax[len(*v)]; ok {
			single = max(single, budget)
			for j, bullet := range panel.Body {
				if n := runeLen(bullet); n > single {
					warnings = append(warnings, fmt.Sprintf("%s: stylish-panels values[%d].body[%d] is %d characters; %d panels hold about %d characters in one bullet — shorten the bullet or use fewer panels", ErrCodeBodyTooLong, i, j, n, len(*v), single))
					break
				}
			}
		}
	}
	return warnings
}

func (sp *stylishPanels) Schema() *Schema {
	itemSchema := ObjectSchema(
		map[string]*Schema{
			"title":     StringSchema(80).WithDescription("Panel header title; longer titles leave less height for every panel's bullets"),
			"highlight": BooleanSchema().WithDescription("Emphasise this column (at most one): its header takes the solid accent, the only solid fill"),
			"body":      ArraySchema(StringSchema(200), 1, 8).WithDescription("Bullets share one panel body; readable characters per bullet on average at short titles, by 1-8 bullets: 3 panels 200/200/161/121/81/75/75/40, 4 panels 200/200/115/83/53/52/52/38, 5 panels 200/141/81/61/41/41/41/38. Long titles reduce dense limits; fit warnings name the measured target. A single bullet beside short neighbors may use 121 characters with 3 panels, 83 with 4, 38 with 5"),
		},
		[]string{"title", "body"},
	).WithAdditionalProperties(false).WithDescription("Column with a title and a bulleted body")

	return ObjectSchema(
		map[string]*Schema{
			"values": ArraySchema(itemSchema, 2, 5).WithDescription("2–5 panel items (two for an unbalanced comparison)"),
			"overrides": ObjectSchema(
				map[string]*Schema{
					"accent":           StringSchema(0).WithDescription("Accent scheme color (default accent2)").WithDefault("accent2"),
					"semantic_accent":  semanticAccentSchema(),
					"header_size":      NumberSchema(6, 120).WithDescription("Font size for panel headers in points"),
					"body_size":        NumberSchema(6, 120).WithDescription("Font size for body bullet text in points"),
					"cell_accent_mode": EnumSchema("uniform", "alternate", "progressive").WithDescription("Per-cell accent variation for ribbon=accent: uniform (default), alternate, progressive").WithDefault("uniform"),
					"style":            EnumSchema(stylishPanelsStyles...).WithDescription("open (default: a heading over an accent rule and an open bullet list per column) or ribbon (a filled ribbon header over a tinted body tile per column)").WithDefault("open"),
					"fill":             BooleanSchema().WithDescription("Pillars: each body is a tinted tile sized to its content"),
					"ribbon":           EnumSchema(stylishPanelsRibbons...).WithDescription("Ribbon style header fill (setting it selects style ribbon): dark (the template's structural dark tone) or accent (accent-filled ribbons; cell_accent_mode applies)"),
				},
				nil,
			).WithAdditionalProperties(false),
			"cell_overrides": CellOverridesSchema("cellOverride"),
		},
		[]string{"values"},
	).AsRoot().WithDefs(map[string]*Schema{
		"cellOverride": CellOverrideDefSchema(),
	}).WithDescription("Titled columns for pillars, capabilities, or workstreams: heading, accent rule and open bullets")
}

func (sp *stylishPanels) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(sp, overrides, sp.validate(values, overrides, cellOverrides))
}

func (sp *stylishPanels) validate(values, overrides any, cellOverrides map[int]any) error {
	items := asPtr[StylishPanelsValues](values)
	if items == nil {
		return fmt.Errorf("stylish-panels: values must be []StylishPanelsItem, got %T", values)
	}

	const name = "stylish-panels"
	var errs []error

	// Validate overrides
	if overrides != nil {
		if ovr, ok := overrides.(*StylishPanelsOverrides); ok {
			if err := ValidateCellAccentMode(name, ovr.CellAccentMode); err != nil {
				errs = append(errs, err)
			}
			if ovr.Ribbon != "" && !slices.Contains(stylishPanelsRibbons, ovr.Ribbon) {
				errs = append(errs, errInvalidEnum(name, "overrides.ribbon", ovr.Ribbon, stylishPanelsRibbons))
			}
			if ovr.Style != "" && !slices.Contains(stylishPanelsStyles, ovr.Style) {
				errs = append(errs, errInvalidEnum(name, "overrides.style", ovr.Style, stylishPanelsStyles))
			}
		}
	}

	checkItemRange(&errs, name, "values", len(*items), 2, 5, "(hint: use card-grid for fewer items)", "")

	errs = append(errs, singleHighlightErrors(name, "column", "columns", len(*items),
		func(i int) bool { return (*items)[i].Highlight },
		func(i int) string { return fmt.Sprintf("values[%d].highlight", i) })...)
	for i, item := range *items {
		titlePath := fmt.Sprintf("values[%d].title", i)
		checkText(&errs, name, titlePath, item.Title, 80, textRequired)
		bodyPath := fmt.Sprintf("values[%d].body", i)
		if len(item.Body) == 0 {
			errs = append(errs, errRequired(name, bodyPath))
		}
		checkMaxItems(&errs, name, bodyPath, 8, len(item.Body), "")
		for j, bullet := range item.Body {
			bulletPath := fmt.Sprintf("values[%d].body[%d]", i, j)
			checkText(&errs, name, bulletPath, bullet, 200, textRequired)
		}
	}

	// Validate cell_overrides keys
	if coErr := validateCellOverrideKeys(name, cellOverrides, len(*items), ""); coErr != nil {
		errs = append(errs, coErr)
	}

	return errors.Join(errs...)
}

func (sp *stylishPanels) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	items, err := expandValuesAsNamed[StylishPanelsValues]("stylish-panels", "StylishPanelsValues", values)
	if err != nil {
		return nil, err
	}
	ovr, err := expandOverridesAs[StylishPanelsOverrides]("stylish-panels", overrides)
	if err != nil {
		return nil, err
	}

	baseAccent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	if baseAccent == "" {
		baseAccent = "accent2"
	}
	// Sizes step down towards the 12pt floor only when that makes the panels
	// fit their written height in the content area (go-slide-creator-n1muf).
	fit := stylishPanelsFit(ctx, *items, ovr)
	headerSize, bodySize := fit.headerSize, fit.bodySize
	bulletGap := 0.0
	if !ovr.Fill {
		// Pillars hug their text on tiles of their own; open columns and ribbon
		// panels spend the rest of the area on air between bullets.
		bulletGap = stylishBulletGap(ctx, *items, &fit)
	}
	cellAccentMode := ovr.CellAccentMode

	n := len(*items)

	// Row 1: ribbon header cells (short, coloured band). The default ribbon
	// is the structural dark tone: three to five solid accent ribbons were a
	// wall of colour (go-slide-creator-fl11f).
	open := stylishPanelsOpen(ovr)
	headerCells := make([]*jsonschema.GridCellInput, n)
	ruleCells := make([]*jsonschema.GridCellInput, n)
	for i, item := range *items {
		accent := ctx.ResolveCellAccent(baseAccent, i, cellAccentMode)
		ribbon := structuralDarkTone(ctx)
		if ovr.Ribbon == "accent" || item.Highlight {
			ribbon = fillTone{Color: accent}
		}
		headerCells[i] = &jsonschema.GridCellInput{
			Shape: &jsonschema.ShapeSpecInput{
				Geometry: "rect",
				Fill:     ribbon.fillJSON(),
				Line:     noLine,
				Text:     markSparseSteps(boldCtrText(item.Title, headerSize, "lt1")),
			},
		}
		if !open {
			continue
		}
		// Open: the heading stands on the slide over an accent rule. Only the
		// highlighted column's heading is filled — the one solid fill.
		ruleCells[i] = &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: accentFillJSON(accent), Line: noLine}}
		if item.Highlight {
			tone, ink := accentFillAndInk(ctx, fillTone{Color: accent}, 4.5)
			headerCells[i].Shape.Fill = tone.fillJSON()
			headerCells[i].Shape.Text = markSparseSteps(simpleText(item.Title, headerSize, true, ink, "l", "ctr"))
			continue
		}
		headerCells[i].Shape.Fill = noFill
		headerCells[i].Shape.Text = markSparseSteps(simpleText(item.Title, headerSize, true, "dk1", "l", "b"))
	}

	// Row 2: body cells (neutral tint, with bullet text). An lt1 body
	// vanished on white-paper templates, leaving bullets hanging under the
	// ribbons (go-slide-creator-95tp7).
	bodyFill := surfaceFillJSON(ctx)
	if open && !ovr.Fill {
		bodyFill = noFill
	}
	bodyCells := make([]*jsonschema.GridCellInput, n)
	for i, item := range *items {
		accent := ctx.ResolveCellAccent(baseAccent, i, cellAccentMode)
		bodyCells[i] = &jsonschema.GridCellInput{
			Shape: &jsonschema.ShapeSpecInput{
				Geometry: "rect",
				Fill:     bodyFill,
				Line:     noLine,
				Text:     buildStylishBodyText(item.Body, bodySize, bulletGap),
			},
		}

		applyCellOverride(bodyCells[i], cellOverrides, i, accent, "top", 4)
	}

	// Content-sized rows (go-slide-creator-3i7c): the ribbon header is a
	// band ~1.2x the header line height instead of 20% of the slide, and the
	// body row hugs the longest bullet list; the grid centres the block.
	font := ctx.Theme.BodyFont
	contentW, _ := contentAreaPt(ctx)
	colW := equalColumnWidthPt(contentW, n, ctx.Gap(12)) - 2*defaultShapeInsetLRPt
	titles := make([]string, n)
	bodyH := 0.0
	for i, item := range *items {
		titles[i] = item.Title
		bodyH = math.Max(bodyH, shapeTextHeightPt(font, bodyCells[i].Shape.Text, colW))
	}
	// Neither row is ever handed less than the written fit of its tallest
	// cell: sized by the theme-font model alone, the bodies were written at
	// 44-84% autofit on the short content areas (go-slide-creator-n1muf).
	// The ribbon is its written need: the band padding headerRowPt adds made
	// a one-line title a ~65px slab (go-slide-creator-95tp7).
	headerPt := math.Max(headerRowPt(font, titles, headerSize, colW)-headerBandPadPt, fit.headerPt)
	bodyMax := math.Max(math.Round(bodyH+2*defaultShapeInsetTBPt+cardPadPt), fit.bodyPt)
	if ovr.Fill {
		// Pillars hug their content: the tile is the written need plus
		// stylishPanelsPillarPadPt, so a few short lines stand on a short tile
		// and the type, not the tile, takes the room (go-slide-creator-1mvzr).
		// A dense set already needs the area; it is never taken past it.
		_, areaH := sizingAreaPt(ctx)
		above := headerPt + ctx.Gap(stylishPanelsGapPt)
		if open {
			above = headerPt + stylishPanelsRulePt + 2*math.Max((ctx.Gap(stylishPanelsGapPt)-stylishPanelsRulePt)/2, 0.01)
		}
		natural := bodyMax + stylishPanelsPillarPadPt
		// A tile never grows past that: a tall pale tile around one short
		// line is a placeholder, so a sparse set stays a band of hugging
		// tiles and the type, not the tile, takes the room (owner review,
		// road to 9/10).
		// A set whose tiles already hold a real block of text (natural at
		// least stylishPanelsTileGrowMinPt) and that has no larger type step
		// left may take up to stylishPanelsTileGrowMax of its written need to
		// stand on stylishPanelsFillTarget of the area, so the exhibit does
		// not float over empty space (go-slide-creator-v0q2z). Short tiles
		// keep hugging: a tall pale tile around one line is a placeholder.
		grown := natural
		if natural >= stylishPanelsTileGrowMinPt && (!ctx.FitTree || !deferToFit) {
			grown = math.Min(natural*stylishPanelsTileGrowMax, math.Max(natural, areaH*stylishPanelsFillTarget-above))
		}
		bodyMax = math.Min(grown, math.Max(areaH-above, bodyMax))
		fit.bodyPt = math.Max(fit.bodyPt, bodyMax)
	}
	bodyRow := jsonschema.GridRowInput{Cells: bodyCells, MaxHeight: bodyMax}
	valign := GridVerticalAlignDefault
	if ovr.Fill {
		valign = hugVerticalAlign
	}
	if fit.fits {
		bodyRow.MinHeight = fit.bodyPt
	}
	grid := &jsonschema.ShapeGridInput{
		Columns:       json.RawMessage(fmt.Sprintf(`%d`, n)),
		Gap:           ctx.Gap(stylishPanelsGapPt),
		VerticalAlign: valign,
		Rows: []jsonschema.GridRowInput{
			{Cells: headerCells, MinHeight: headerPt, MaxHeight: headerPt},
			bodyRow,
		},
	}
	if open {
		// The rule sits in the gap the ribbon and its tile had between them:
		// two half gaps and the rule are as tall as that gap, so the columns
		// keep the height (and the bullet budgets) of the ribbon style.
		gap := ctx.Gap(stylishPanelsGapPt)
		grid.Gap, grid.ColGap = 0, gap
		grid.RowGap = math.Max((gap-stylishPanelsRulePt)/2, 0.01)
		grid.Rows = []jsonschema.GridRowInput{
			grid.Rows[0],
			{Cells: ruleCells, MinHeight: stylishPanelsRulePt, MaxHeight: stylishPanelsRulePt},
			bodyRow,
		}
	}

	return grid, nil
}

// stylishPanelsPillarPadPt is the breathing room a pillars tile (overrides.fill)
// keeps under its last line beyond the written need.
const stylishPanelsPillarPadPt = 0.0

// stylishPanelsGapPt is the gutter between panels and between the ribbon
// header and the panel body.
const stylishPanelsGapPt = 12.0

// stylishStep is a heading and body size pair a set of panels may take.
type stylishStep struct{ header, body float64 }

// stylishPanelsFitResult is the type size the panels are written at and the
// written-fit heights of the ribbon row and the body row at that size.
type stylishPanelsFitResult struct {
	headerSize, bodySize float64
	headerPt, bodyPt     float64
	totalPt, areaHPt     float64
	fits                 bool
}

// stylishPanelsFit measures the ribbon titles and bullet bodies with the
// writer's own fit at their real column width. The defaults (16pt ribbon,
// 14pt bullets) step towards the 12pt floor — bullets first, then the
// ribbon — only when the panels would not otherwise fit the content area;
// authored sizes are kept.
func stylishPanelsFit(ctx ExpandContext, items []StylishPanelsItem, ovr *StylishPanelsOverrides) stylishPanelsFitResult {
	steps := stylishPanelsSteps(ctx, len(items), ovr)
	areaW, areaH := sizingAreaPt(ctx)
	colW := equalColumnWidthPt(areaW, len(items), ctx.Gap(stylishPanelsGapPt))
	titles := make([]string, len(items))
	for i, item := range items {
		titles[i] = item.Title
	}
	midStep := stylishStep{stylishMidHeadPt, stylishMidBodyPt}
	measure := func(st stylishStep) stylishPanelsFitResult {
		r := stylishPanelsFitResult{headerSize: st.header, bodySize: st.body, areaHPt: areaH}
		// The ribbon keeps the band padding the model gives it.
		r.headerPt = headerRowPt(ctx.Theme.BodyFont, titles, st.header, colW-2*defaultShapeInsetLRPt)
		for _, item := range items {
			r.headerPt = math.Max(r.headerPt, writtenNeedOrOverflowPt(ctx.Theme.BodyFont, boldCtrText(item.Title, st.header, "lt1"), colW))
			if st.header == scaleLeadPt || st.header == sparseHeadPt || st.body > scaleLeadPt || st == midStep {
				r.headerPt = math.Max(r.headerPt, writtenNeedOrOverflowPt(ctx.Theme.BodyFont, boldCtrText(item.Title, st.header, "lt1"), colW/shapegrid.RenderFaceSlack))
			}
			r.bodyPt = math.Max(r.bodyPt, writtenNeedOrOverflowPt(ctx.Theme.BodyFont, buildStylishBodyText(item.Body, st.body, 0), colW))
		}
		r.totalPt = r.headerPt + ctx.Gap(stylishPanelsGapPt) + r.bodyPt
		r.fits = r.totalPt <= areaH
		return r
	}
	// A title that would end on a lone word skips its step (TITLE_ORPHAN is a
	// cosmetic note), unless the panels the ladder then settles on stand on
	// under stylishPanelsOrphanOKBelow of the area: a band of empty page costs
	// more than a short last line (go-slide-creator-1goi6).
	pick := func(orphanOK bool) (stylishPanelsFitResult, bool) {
		for _, st := range steps {
			r := measure(st)
			if stylishStepSkipped(ctx, st, r.totalPt, areaH, titles, colW, orphanOK) {
				continue
			}
			if r.fits {
				return r, true
			}
		}
		return stylishPanelsFitResult{}, false
	}
	if r, ok := pick(false); ok {
		if r.totalPt >= areaH*stylishPanelsOrphanOKBelow {
			return r
		}
		if r2, ok2 := pick(true); ok2 {
			return r2
		}
		return r
	}
	// Nothing fits: keep the default (or authored) sizes, so an overflowing
	// payload is not also set smaller before it is shrunk. This is the step
	// the ladder starts from, not its first entry: the grown steps are
	// prepended, and an overflowing payload set at the largest of them
	// overflows further and is never refused for tiny text.
	return measure(stylishDefaultStep(ovr))
}

// stylishBulletGapMaxPt and stylishBulletGapEm cap the air between bullets: a
// readable rhythm, not a column of islands.
const (
	stylishBulletGapMaxPt = 18.0
	stylishBulletGapEm    = 1.0
)

// stylishBulletGap is the space after each bullet that lets panels the type
// ladder could not grow any further (the next step would not fit) stand on
// stylishPanelsFillTarget of the content area instead of stopping at mid-page
// (go-slide-creator-1goi6). Type grows first; this only spends what is left,
// never more than stylishBulletGapEm of the body size, and updates fit so the
// body row is as tall as the spaced text. It is 0 for panels that do not fit,
// for single-bullet panels and for a compact deck.
func stylishBulletGap(ctx ExpandContext, items []StylishPanelsItem, fit *stylishPanelsFitResult) float64 {
	maxBullets := 0
	for _, it := range items {
		maxBullets = max(maxBullets, len(it.Body))
	}
	if !fit.fits || maxBullets < 2 || !ctx.growsType() {
		return 0
	}
	areaW, areaH := sizingAreaPt(ctx)
	colW := equalColumnWidthPt(areaW, len(items), ctx.Gap(stylishPanelsGapPt))
	for gap := math.Min(stylishBulletGapMaxPt, math.Round(stylishBulletGapEm*fit.bodySize)); gap >= 2; gap -= 2 {
		need := 0.0
		for _, it := range items {
			need = math.Max(need, writtenNeedOrOverflowPt(ctx.Theme.BodyFont, buildStylishBodyText(it.Body, fit.bodySize, gap), colW))
		}
		total := fit.headerPt + ctx.Gap(stylishPanelsGapPt) + need
		if total <= areaH*stylishPanelsFillTarget {
			fit.bodyPt, fit.totalPt = math.Max(fit.bodyPt, need), total
			return gap
		}
	}
	return 0
}

// stylishDefaultStep is the authored or default size pair the ladder starts
// from before any grown step is prepended.
func stylishDefaultStep(ovr *StylishPanelsOverrides) stylishStep {
	return stylishStep{ResolveSize(ovr.HeaderSize, sizeHeaderPt), ResolveSize(ovr.BodySize, scaleSubheadPt)}
}

// stylishPanelsSteps lists the type steps to try, largest first: the authored
// or default sizes, stepping towards the 12pt floor, and, when the template
// grows type, the larger steps sparse panels may take.
func stylishPanelsSteps(ctx ExpandContext, n int, ovr *StylishPanelsOverrides) []stylishStep {
	type step = stylishStep
	steps := []step{stylishDefaultStep(ovr)}
	if ovr.BodySize == 0 {
		steps = append(steps, step{steps[0].header, scaleBodyPt})
	}
	if ovr.HeaderSize == 0 && ovr.BodySize == 0 {
		steps = append(steps, step{scaleSubheadPt, scaleBodyPt})
	}
	if ovr.HeaderSize == 0 && ovr.BodySize == 0 && ctx.growsType() {
		// Short bullets read at the template's body step: the lead heading over
		// 18pt bullets comes before the 14pt bullets, on a narrow area as on a
		// wide one (decision 3 of the road to 9/10: sparse content takes the
		// room by stepping its type up before it leaves whitespace). Each step
		// is taken only when the panels then need at most
		// stylishPanelsLeadBodyMaxFill of the area (go-slide-creator-umknm).
		steps = append([]step{{sparseHeadPt, scaleLeadPt}, {stylishMidHeadPt, stylishMidBodyPt}, {scaleLeadPt, scaleSubheadPt}}, steps...)
		// A short set of panels takes the display step for its headings:
		// three short statements over an empty slide are the exhibit
		// (go-slide-creator-ivzyl). It is taken only when the panels then
		// need at most stylishPanelsDisplayMaxFill of the area and every
		// heading holds two lines.
		if n <= 4 && stylishPanelsOpen(ovr) {
			steps = append([]step{{scaleDisplayPt, scaleLeadPt}, {scaleDisplayPt, scaleSubheadPt}}, steps...)
		}
		// Sparse columns step the body above the lead step (20, then 24pt for
		// three or fewer) under a 24 or 28pt heading before they leave the
		// slide half empty (go-slide-creator-m273o).
		steps = append(sparseStepsFor(n), steps...)
		steps = keepHierarchySteps(steps)
	}
	return steps
}

// stylishDisplayTopPt is the heading of a set of three or fewer short panels
// at the top sparse step: a display figure above the 28pt display step, marked
// so the snap keeps it.
const stylishDisplayTopPt = 32.0

// stylishHierarchyMinRatio is how much larger a heading is than its body at
// every grown step: a heading within it of the body reads as flat
// (TYPE_HIERARCHY_FLAT) and a pillar is not a list.
const stylishHierarchyMinRatio = 1.25

// keepHierarchySteps drops the grown steps whose heading is not at least
// stylishHierarchyMinRatio times their body: the engine does not draw the flat
// hierarchy it then scores down. The authored step and the dense fallbacks
// stay, so a block always has a step that fits.
func keepHierarchySteps(steps []stylishStep) []stylishStep {
	out := steps[:0:0]
	for i, st := range steps {
		last := i >= len(steps)-3
		if !last && st.header < stylishHierarchyMinRatio*st.body-1e-9 {
			continue
		}
		out = append(out, st)
	}
	return out
}

// stylishStepSkipped reports whether a type step is passed over: its panels
// would need too much of the area for a step that exists to use whitespace, or
// its titles do not hold their lines.
func stylishStepSkipped(ctx ExpandContext, st stylishStep, totalPt, areaH float64, titles []string, colW float64, orphanOK bool) bool {
	textW := colW - 2*defaultShapeInsetLRPt
	if st.header == scaleLeadPt && st.body == scaleLeadPt && totalPt > areaH*stylishPanelsLeadBodyMaxFill {
		return true
	}
	if st == (stylishStep{stylishMidHeadPt, stylishMidBodyPt}) && totalPt > areaH*stylishPanelsMidMaxFill {
		return true
	}
	// The intermediate step is not drawn when a heading would end on a lone
	// word at it: it must not add a TITLE_ORPHAN the 18pt step did not have.
	if st == (stylishStep{stylishMidHeadPt, stylishMidBodyPt}) && !orphanOK && stylishTitlesOrphan(ctx, titles, st.header, textW) {
		return true
	}
	if st.header == sparseHeadPt && st.body == scaleLeadPt && (totalPt > areaH*stylishPanelsLeadBodyMaxFill || !stylishTitlesHoldIn(ctx, titles, st.header, textW, stylishPanelsSparseTitleLines)) {
		return true
	}
	if st.body > scaleLeadPt && (totalPt > areaH*stylishPanelsSparseMaxFill || !stylishTitlesHoldIn(ctx, titles, st.header, textW, stylishPanelsSparseTitleLines)) {
		return true
	}
	if st.header == scaleDisplayPt && st.body <= scaleLeadPt && (totalPt > areaH*stylishPanelsDisplayMaxFill || !stylishTitlesHold(ctx, titles, st.header, textW)) {
		return true
	}
	// Siblings resolve to one size: a ribbon title that sits within the
	// renderer's face slack of the column width would wrap, and shrink, in
	// a wider-running font while its peers stay put. Such a step is
	// skipped for the next smaller one, where every title is stable.
	// The lead step is the exception: its ribbon row is measured at the
	// slacked width, so a title that wraps once more in a wider face still
	// sits inside its row and no sibling shrinks alone
	// (go-slide-creator-umknm). The mid step is measured the same way: its
	// ribbon row holds the slacked wrap, so a title wrapping once more in a
	// wider face stays inside the row (go-slide-creator-v0q2z).
	return st.header > scaleSubheadPt && st.header != scaleLeadPt && st.header != sparseHeadPt && st != (stylishStep{stylishMidHeadPt, stylishMidBodyPt}) && st.body <= scaleLeadPt && !stylishTitlesStable(ctx, titles, st.header, textW)
}

// The intermediate pillar step: 20pt headings over 16pt bullets (the 1.25x
// hierarchy floor) sit between the lead step (18 over 14) and the 24 over 18
// step, so a set of panels that is too tall for the larger step but only
// about 60% of the area at the smaller one still takes the room
// (go-slide-creator-v0q2z). It is taken while the panels need at most
// stylishPanelsMidMaxFill of the area.
const (
	stylishMidHeadPt        = 20.0
	stylishMidBodyPt        = 16.0
	stylishPanelsMidMaxFill = 0.9
)

const (
	// stylishPanelsOrphanOKBelow is the share of the area under which panels
	// accept a heading orphan to take the next type step.
	stylishPanelsOrphanOKBelow = 0.7
	stylishPanelsTileGrowMinPt = 140.0
	stylishPanelsTileGrowMax   = 1.3
	stylishPanelsFillTarget    = 0.85
)

// stylishPanelsSparseMaxFill is the share of the content area a set of panels
// may need at a sparse step (body over 18pt).
const stylishPanelsSparseMaxFill = 0.8

// sparseStepsFor lists the sparse type steps for n panels, largest first.
func sparseStepsFor(n int) []stylishStep {
	var out []stylishStep
	if n <= 3 {
		// Three short statements take the display heading one step above the
		// 28pt display step over the 24pt body cap (1.33x, inside the 1.25x
		// hierarchy rule) before they leave the slide half empty.
		out = append(out, stylishStep{stylishDisplayTopPt, sparseBodyTopPt}, stylishStep{scaleDisplayPt, sparseBodyTopPt})
	}
	if n <= 4 {
		out = append(out, stylishStep{scaleDisplayPt, sparseBodyMidPt}, stylishStep{sparseHeadPt, sparseBodyMidPt})
	}
	return out
}

// stylishPanelsDisplayMaxFill is the share of the content area a set of panels
// may need at the display heading step.
const stylishPanelsDisplayMaxFill = 0.55

// stylishPanelsLeadBodyMaxFill is the share of the content area a set of
// panels may need at the lead heading over the 18pt body step.
const stylishPanelsLeadBodyMaxFill = 0.93

// stylishTitlesOrphan reports whether any title wraps in textW at size so
// that its last line holds a single word: dropping that word saves a line.
func stylishTitlesOrphan(ctx ExpandContext, titles []string, size, textW float64) bool {
	for _, t := range titles {
		words := strings.Fields(t)
		if len(words) < 2 {
			continue
		}
		lines := measuredLines(t, ctx.Theme.BodyFont, true, size, textW)
		if lines >= 2 && measuredLines(strings.Join(words[:len(words)-1], " "), ctx.Theme.BodyFont, true, size, textW) < lines {
			return true
		}
	}
	return false
}

// stylishTitlesStable reports whether no title changes its line count when
// the renderer's face runs shapegrid.RenderFaceSlack wider than the measured
// one — the margin siblings need to stay at one size.
func stylishTitlesStable(ctx ExpandContext, titles []string, size, textW float64) bool {
	for _, t := range titles {
		if measuredLines(t, ctx.Theme.BodyFont, true, size, textW) != measuredLines(t, ctx.Theme.BodyFont, true, size, textW/shapegrid.RenderFaceSlack) {
			return false
		}
	}
	return true
}

// stylishTitlesHold reports whether every title sets in two lines or fewer at
// size in textW.
func stylishTitlesHold(ctx ExpandContext, titles []string, size, textW float64) bool {
	return stylishTitlesHoldIn(ctx, titles, size, textW, 2)
}

// stylishPanelsSparseTitleLines is the most lines a heading takes at a sparse
// step: three lines of 24pt over 20pt bullets still read as a heading.
const stylishPanelsSparseTitleLines = 3

// stylishTitlesHoldIn reports whether every title sets in maxLines lines or
// fewer at size in textW.
func stylishTitlesHoldIn(ctx ExpandContext, titles []string, size, textW float64, maxLines int) bool {
	for _, t := range titles {
		if measuredLines(t, ctx.Theme.BodyFont, true, size, textW) > maxLines {
			return false
		}
	}
	return true
}

// buildStylishBodyText creates bullet-list text on a light background.
func buildStylishBodyText(bullets []string, bodySize, gapPt float64) json.RawMessage {
	paras := make([]textPara, len(bullets))
	// The mid step's 16pt sits between the 14 and 18pt scale steps: unmarked,
	// the render snaps it down to 14pt while the fit measured 16 (4-column
	// panels drew 14pt over a quarter of an empty area).
	figure := isSparseStepPt(bodySize) || bodySize == stylishMidBodyPt
	for i, b := range bullets {
		paras[i] = textPara{
			// A line that opens with a tick or a cross is marked already
			// (a pro or a con); a bullet glyph before it would double the mark.
			Bullet:  !strings.HasPrefix(b, "✓") && !strings.HasPrefix(b, "✗"),
			Content: pptx.ConvertMarkdownEmphasis(b),
			Size:    bodySize,
			Color:   "dk1",
			Align:   "l",
			Figure:  figure,
		}
		if i < len(bullets)-1 {
			paras[i].SpaceAfter = gapPt
		}
	}
	return textOf("l", "t", paras...)
}
