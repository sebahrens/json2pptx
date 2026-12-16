package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

// ---------------------------------------------------------------------------
// arch-stack pattern — labeled tiers with optional cross-cutting side rails
// ---------------------------------------------------------------------------

func init() {
	Default().Register(&archStack{})
}

type archStack struct{}

func (a *archStack) Name() string { return "arch-stack" }
func (a *archStack) Description() string {
	return "Architecture stack diagram: 3-6 tier lanes, each a pentagon tab before one block per component (or a line of detail), and optional cross-cutting side rails as dark bars"
}
func (a *archStack) UseWhen() string {
	return "Architecture layers or technology stack with vertical ordering; prefer pyramid when the hierarchy narrows visually, process-flow when layers have sequential flow"
}
func (a *archStack) NotWhen() string {
	return "Hierarchy narrows top-to-bottom like Maslow (use pyramid), or layers are sequential steps (use process-flow)"
}
func (a *archStack) Version() int      { return 1 }
func (a *archStack) CellsHint() string { return "3-6 tiers (1-12 components each) + rails" }
func (a *archStack) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:      "structural",
		NarrativeRole: []string{"frame", "evidence"},
		PairsWith:     []string{"card-grid", "process-flow", "swimlane"},
		DensityClass:  "medium",
		AccentWeight:  "normal",
	}
}
func (a *archStack) SupportsCallout() bool        { return true }
func (a *archStack) SupportsInlineMarkdown() bool { return true }

func (a *archStack) ExemplarValues() any {
	return &ArchStackValues{
		Tiers: []ArchStackTier{
			{Label: "Channels", Components: []string{"Web", "Mobile app", "Partner API"}},
			{Label: "Experience", Components: []string{"API gateway", "Identity"}},
			{Label: "Domain services", Components: []string{"Orders", "Pricing", "Inventory", "Billing"}},
			{Label: "Data platform", Components: []string{"Operational DB", "Event stream", "Lakehouse"}},
		},
		SideRails: []string{"Security", "Observability"},
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// ArchStackTier represents one horizontal layer in the architecture stack.
type ArchStackTier struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	// Components are the tier's building blocks, drawn as one block each
	// inside the tier band (archstack_components.go). A tier has components
	// or a description, not both.
	Components []string `json:"components,omitempty"`
}

// ArchStackValues holds tiers (top to bottom) and optional side rails.
type ArchStackValues struct {
	Tiers     []ArchStackTier `json:"tiers"`
	SideRails []string        `json:"side_rails,omitempty"` // Cross-cutting concerns shown as vertical bars
}

// ArchStackOverrides is the standard text overrides.
type ArchStackOverrides = TextOverrides

// ---------------------------------------------------------------------------
// Interface methods
// ---------------------------------------------------------------------------

func (a *archStack) NewValues() any       { return &ArchStackValues{} }
func (a *archStack) NewOverrides() any    { return &ArchStackOverrides{} }
func (a *archStack) NewCellOverride() any { return &CellOverride{} }

// archStackDescriptionMaxLen is the longest description a tier takes. Past the
// readable budget below it wraps (the tiers are content-sized) and a warning
// says so; only this ceiling refuses (go-slide-creator-7aa56).
const archStackDescriptionMaxLen = 240

// archStackDescriptionBudgets returns the worded and unbroken-word budgets
// for every tier description, measured against the written size (no run
// stored below its role floor) on every shipped template with all tiers
// populated and every shape keeping the uniform 0.5 cm text margin
// (go-slide-creator-n1muf). Six tiers hold a label and one line of description.
func archStackDescriptionBudgets(tiers, _ int) (words, wide int) {
	switch {
	case tiers <= 4:
		// Two lines of description: the tiers are content-sized, and four
		// tiers with three rails hold 200 characters at the 12pt floor.
		return 200, 120
	case tiers == 5:
		return 100, 100
	default:
		return 90, 90
	}
}

// archStackPillarsHint points a crowded stack at the pillars kind.
func archStackPillarsHint(tiers int) string {
	if tiers < 5 {
		return ""
	}
	return ", use fewer tiers, or draw the elements as kind pillars (6–12, a line each)"
}

// archStackRailWideBudget is the widest unbroken run a side rail holds.
const archStackRailWideBudget = 26

func (a *archStack) PostExpandWarnings(ctx ExpandContext, values, overrides any) []string {
	v := asPtr[ArchStackValues](values)
	if v == nil {
		return nil
	}
	if archStackHasComponents(v) {
		// The component layout sizes every band to its content; what can
		// still be written shrunk is a block's own name.
		ovr := asPtr[ArchStackOverrides](overrides)
		if ovr == nil {
			ovr = &ArchStackOverrides{}
		}
		return archStackComponentWarnings(ctx, v, ovr)
	}
	words, wide := archStackDescriptionBudgets(len(v.Tiers), len(v.SideRails))
	var warnings []string
	for i, tier := range v.Tiers {
		longest := 0
		for _, word := range strings.Fields(tier.Description) {
			longest = max(longest, runeLen(word))
		}
		switch {
		case words == 0 && strings.TrimSpace(tier.Description) != "":
			warnings = append(warnings, fmt.Sprintf("%s: arch-stack tiers[%d].description is %d characters; %d tiers hold a label and no readable description — drop the descriptions, use five tiers or fewer, or draw the elements as kind pillars (6–12, a line each)", ErrCodeBodyTooLong, i, runeLen(tier.Description), len(v.Tiers)))
		case longest > wide:
			warnings = append(warnings, fmt.Sprintf("%s: arch-stack tiers[%d].description contains a %d-character unbroken word; %d tiers with %d rails hold about %d wide characters per description — add word breaks, shorten the copy, or drop a rail", ErrCodeBodyTooLong, i, longest, len(v.Tiers), len(v.SideRails), wide))
		case runeLen(tier.Description) > words:
			warnings = append(warnings, fmt.Sprintf("%s: arch-stack tiers[%d].description is %d characters; %d tiers with %d rails hold about %d readable characters per description — shorten the copy%s", ErrCodeBodyTooLong, i, runeLen(tier.Description), len(v.Tiers), len(v.SideRails), words, archStackPillarsHint(len(v.Tiers))))
		}
	}
	for i, rail := range v.SideRails {
		longest := 0
		for _, word := range strings.Fields(rail) {
			longest = max(longest, runeLen(word))
		}
		if longest > archStackRailWideBudget {
			warnings = append(warnings, fmt.Sprintf("%s: arch-stack side_rails[%d] contains a %d-character unbroken word; a rail holds about %d wide characters — add a word break or shorten it", ErrCodeBodyTooLong, i, longest, archStackRailWideBudget))
		}
	}
	return warnings
}

func (a *archStack) Schema() *Schema {
	tierSchema := ObjectSchema(
		map[string]*Schema{
			"label":       StringSchema(60).WithDescription("Tier/layer name"),
			"description": StringSchema(archStackDescriptionMaxLen).WithDescription("Technologies or details for this tier as one line of text; about 200 readable characters with 3-4 tiers (two lines), 100 with 5 tiers, 90 with 6 (one line). Use components instead when the tier is a set of named parts"),
			"components":  ArraySchema(StringSchema(archStackComponentMaxLen), 1, archStackMaxComponents).WithDescription("The tier's parts, drawn as one block each beside the tier's label tab (1-12; 7 or more wrap to two rows of blocks). Not together with description. When any tier has components the whole stack takes the lane layout: labels on tabs at the left, a description-only tier shows its text in place of blocks"),
		},
		[]string{"label"},
	).WithAdditionalProperties(false)

	valuesSchema := ObjectSchema(
		map[string]*Schema{
			"tiers":      ArraySchema(tierSchema, 3, 6).WithDescription("Architecture tiers, top to bottom"),
			"side_rails": ArraySchema(StringSchema(30), 0, 3).WithDescription("Cross-cutting concerns shown as vertical side bars (0-3); keep unbroken runs near 26 characters"),
		},
		[]string{"tiers"},
	).WithAdditionalProperties(false)

	return ObjectSchema(
		map[string]*Schema{
			"values":         valuesSchema,
			"overrides":      textOverridesSchema(),
			"cell_overrides": CellOverridesSchema("cellOverride"),
		},
		[]string{"values"},
	).AsRoot().WithDefs(map[string]*Schema{
		"cellOverride": CellOverrideDefSchema(),
	}).WithDescription("Architecture stack diagram with tiers and optional side rails")
}

func (a *archStack) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(a, overrides, a.validate(values, overrides, cellOverrides))
}

func (a *archStack) validate(values, overrides any, cellOverrides map[int]any) error {
	vals, err := valuesAs[ArchStackValues]("arch-stack", values)
	if err != nil {
		return err
	}

	const name = "arch-stack"
	var errs []error

	// Validate cell_accent_mode
	if overrides != nil {
		if ovr, ok := overrides.(*ArchStackOverrides); ok {
			if err := ValidateCellAccentMode(name, ovr.CellAccentMode); err != nil {
				errs = append(errs, err)
			}
		}
	}

	checkItemRange(&errs, name, "tiers", len(vals.Tiers), 3, 6, "", "")

	for i, tier := range vals.Tiers {
		path := fmt.Sprintf("tiers[%d].label", i)
		checkText(&errs, name, path, tier.Label, 60, textRequired)
		checkText(&errs, name, fmt.Sprintf("tiers[%d].description", i), tier.Description, archStackDescriptionMaxLen, textOptional)
		compPath := fmt.Sprintf("tiers[%d].components", i)
		checkMaxItems(&errs, name, compPath, archStackMaxComponents, len(tier.Components), "(hint: group related components, or split the tier in two)")
		if len(tier.Components) > 0 && strings.TrimSpace(tier.Description) != "" {
			errs = append(errs, newValidationError(name, fmt.Sprintf("tiers[%d].description", i), ErrCodeInvalidShape,
				fmt.Sprintf("arch-stack: tiers[%d] sets both components and description; a tier draws its components as blocks or its description as text — keep one", i), nil))
		}
		for j, c := range tier.Components {
			checkText(&errs, name, fmt.Sprintf("%s[%d]", compPath, j), c, archStackComponentMaxLen, textRequiredTrimmed)
		}
	}

	checkMaxItems(&errs, name, "side_rails", 3, len(vals.SideRails), "")
	for i, rail := range vals.SideRails {
		checkText(&errs, name, fmt.Sprintf("side_rails[%d]", i), rail, 30, textRequired)
	}

	// Total cells: tiers + side rails
	totalCells := len(vals.Tiers) + len(vals.SideRails)
	if coErr := validateCellOverrideKeys(name, cellOverrides, totalCells, ""); coErr != nil {
		errs = append(errs, coErr)
	}

	return errors.Join(errs...)
}

func (a *archStack) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	vals, err := expandValuesAs[ArchStackValues]("arch-stack", values)
	if err != nil {
		return nil, err
	}
	ovr, err := expandOverridesAsNamed[ArchStackOverrides]("arch-stack", "ArchStackOverrides", overrides)
	if err != nil {
		return nil, err
	}

	if ovr == nil {
		ovr = &ArchStackOverrides{}
	}
	if archStackHasComponents(vals) {
		return a.expandComponents(ctx, vals, ovr, cellOverrides)
	}

	baseAccent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	cellAccentMode := ovr.CellAccentMode

	// One cross-cutting concern over tiers with no components is the overseer
	// of the stack: a bar across its top, not a rotated side label
	// (go-slide-creator-umknm).
	topBar := archStackTopBar(vals)
	hasSideRails := len(vals.SideRails) > 0 && !topBar
	numRails := len(vals.SideRails)
	if topBar {
		numRails = 0
	}
	headerSize, bodySize := archStackSizes(ctx, vals, ovr)

	// Grid layout: tier column + side rail columns
	// If side rails: [80%, rail1%, rail2%, ...]
	numCols := 1 + numRails
	cols := make([]float64, numCols)
	if hasSideRails {
		railWidth := archStackRailWidthPct
		cols[0] = 100 - float64(numRails)*railWidth
		for i := 1; i <= numRails; i++ {
			cols[i] = railWidth
		}
	} else {
		cols[0] = 100
	}
	colsJSON, _ := json.Marshal(cols)

	cellIdx := 0
	var rows []jsonschema.GridRowInput

	// Tier rows
	for i, tier := range vals.Tiers {
		cells := make([]*jsonschema.GridCellInput, numCols)

		// Build tier text: label + optional description
		var text json.RawMessage
		if tier.Description != "" {
			text = buildArchStackTierContent(
				pptx.ConvertMarkdownEmphasis(tier.Label), headerSize,
				pptx.ConvertMarkdownEmphasis(tier.Description), bodySize,
			)
		} else {
			text = buildArchStackSimpleContent(pptx.ConvertMarkdownEmphasis(tier.Label), headerSize)
		}

		accent := ctx.ResolveCellAccent(baseAccent, i, cellAccentMode)

		// Tiers are the content: the accent's content swatch (tonalContent)
		// with dark text and no accent bar (it would mark nothing), separated by the 4pt white
		// gutter — one tone for every tier, since an alpha ramp encodes nothing
		// (go-slide-creator-8xsj3) and a 16% neutral is a stack of mid-grey
		// boxes (go-slide-creator-x5m8f); ApplyReadableInk darkens the text.
		cells[0] = &jsonschema.GridCellInput{
			Shape: &jsonschema.ShapeSpecInput{
				Geometry: "rect",
				Fill:     tonalContent(ctx, baseAccent).fillJSON(),
				Line:     noLine,
				Text:     text,
			},
		}
		applyCellOverride(cells[0], cellOverrides, cellIdx, accent, "left", 4)
		cellIdx++

		// Side rail cells: span all rows for visual continuity (we fill them on each row)
		for j := 0; j < numRails; j++ {
			if i == 0 {
				// First row: render the side rail label
				cells[j+1] = archStackRailCell(ctx, vals.SideRails[j], archStackRailLabelSize)
				cells[j+1].RowSpan = len(vals.Tiers)
				applyCellOverride(cells[j+1], cellOverrides, len(vals.Tiers)+j, accent, "left", 4)
			} else {
				// Subsequent rows: nil cell (covered by rowspan)
				cells[j+1] = nil
			}
		}

		rows = append(rows, jsonschema.GridRowInput{Cells: cells})
	}

	// Tiers are content-sized (go-slide-creator-3nsll): every tier takes the
	// tallest tier's written need plus padding, capped at
	// archStackTierMaxHeightFrac of the content height, so four one-line
	// tiers no longer stretch into ~85px slabs; a longer description still
	// grows past the cap rather than shrinking below the readable floor. The
	// grid centres the stack in the content area.
	contentW, contentH := contentAreaPt(ctx)
	tierW := contentW * cols[0] / 100
	need := 0.0
	for _, row := range rows {
		if c := row.Cells[0]; c != nil && c.Shape != nil {
			need = math.Max(need, writtenFitHeightPt(ctx.themeFonts(), c.Shape.Text, tierW, 0))
		}
	}
	if need > 0 && contentH > 0 {
		tierH := math.Ceil(math.Max(need, math.Min(need+archStackTierPadPt, contentH*archStackTierMaxHeightFrac)))
		// A short stack still uses the frame: the tiers share at least
		// archStackMinFillFrac of it, each within the slab cap
		// (go-slide-creator-umknm).
		n := float64(len(rows))
		share := math.Min((contentH*archStackMinFillFrac-(n-1)*ctx.Gap(4))/n, contentH*archStackTierMaxHeightFrac)
		tierH = math.Ceil(math.Max(tierH, share))
		for i := range rows {
			rows[i].MaxHeight = tierH
		}
	}
	if topBar {
		bar := archStackRailBar(ctx, vals.SideRails[0], headerSize)
		applyCellOverride(bar, cellOverrides, len(vals.Tiers), baseAccent, "left", 4)
		barH := math.Ceil(writtenFitHeightPt(ctx.themeFonts(), bar.Shape.Text, contentW, 0))
		rows = append([]jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{bar}, MaxHeight: barH}}, rows...)
	}

	grid := &jsonschema.ShapeGridInput{
		Columns:       json.RawMessage(colsJSON),
		Gap:           ctx.Gap(4),
		RowGap:        ctx.Gap(4),
		Rows:          rows,
		VerticalAlign: GridVerticalAlignDefault,
	}

	return grid, nil
}

// archStackTopBar reports whether the stack draws its one rail as a bar across
// the top: exactly one rail and no tier with components.
func archStackTopBar(vals *ArchStackValues) bool {
	return len(vals.SideRails) == 1 && !archStackHasComponents(vals)
}

// archStackRailBar is the overseer bar above the tiers: the rail's name
// horizontally at the tier-label size, in the anchor tone.
func archStackRailBar(ctx ExpandContext, label string, size float64) *jsonschema.GridCellInput {
	tone, ink := tonalBadge(ctx)
	return &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{
		Geometry: "rect",
		Fill:     tone.fillJSON(),
		Line:     noLine,
		Text:     buildArchStackSimpleContent(label, size, ink),
	}}
}

// archStackMinFillFrac is the least share of the content height a stack of
// tiers takes.
const archStackMinFillFrac = 0.6

// archStackSizes is the type the tier labels and descriptions are written at:
// the lead heading over a 14pt line where every tier then fits the content
// height, else the 14pt label over 12pt, else the floor the stack always had
// (14pt over the 12pt render floor). Authored sizes are kept
// (go-slide-creator-umknm).
func archStackSizes(ctx ExpandContext, vals *ArchStackValues, ovr *ArchStackOverrides) (header, body float64) {
	header, body = ResolveSize(ovr.HeaderSize, scaleSubheadPt), ResolveSize(ovr.BodySize, scaleDenseBodyPt)
	if ovr.HeaderSize != 0 || ovr.BodySize != 0 || !ctx.growsType() {
		return header, body
	}
	contentW, contentH := contentAreaPt(ctx)
	if contentW <= 0 || contentH <= 0 {
		return header, body
	}
	railPct := float64(len(vals.SideRails)) * archStackRailWidthPct
	if archStackTopBar(vals) {
		railPct = 0
	}
	tierW := contentW * (100 - railPct) / 100
	n := float64(len(vals.Tiers))
	// The 14pt description step sits between the two (Wave 20,
	// go-slide-creator-1hdn1): a stack that cannot take an 18pt heading still
	// sets its descriptions above the 12pt floor when the tiers have the room.
	for _, st := range [][2]float64{{scaleLeadPt, scaleSubheadPt}, {scaleSubheadPt, scaleSubheadPt}, {scaleSubheadPt, scaleBodyPt}} {
		total := 0.0
		for _, tier := range vals.Tiers {
			text := buildArchStackSimpleContent(pptx.ConvertMarkdownEmphasis(tier.Label), st[0])
			if tier.Description != "" {
				text = buildArchStackTierContent(pptx.ConvertMarkdownEmphasis(tier.Label), st[0], pptx.ConvertMarkdownEmphasis(tier.Description), st[1])
			}
			total += writtenFitHeightPt(ctx.themeFonts(), text, tierW, 0) + archStackTierPadPt
		}
		if total+(n-1)*ctx.Gap(4) <= contentH*archStackGrowMaxFill {
			return st[0], st[1]
		}
	}
	return header, body
}

// archStackGrowMaxFill is the share of the content height the tiers may need
// at a grown type step.
const archStackGrowMaxFill = 0.97

// archStackTierMaxHeightFrac caps a content-sized tier at this share of the
// content height.
const archStackTierMaxHeightFrac = 0.20

// archStackTierPadPt is the breathing room a tier gets beyond its written need.
const archStackTierPadPt = 8.0

func buildArchStackTierContent(label string, labelSize float64, desc string, descSize float64) json.RawMessage {
	return textBox{
		Paragraphs: []textPara{
			{Content: label, Size: labelSize, Bold: true, Color: "lt1", Align: "ctr"},
			{Content: desc, Size: descSize, Color: "lt1", Align: "ctr"},
		},
		Align:         "ctr",
		VerticalAlign: "ctr",
	}.json()
}

// archStackRailWidthPct is the width of one cross-cutting rail, as a share of
// the content area. A rail carries one short label and nothing else; at the old
// 12% two rails took a quarter of the slide's width to say "Security" and
// "Monitoring", leaving two tall empty columns beside the stack
// (go-slide-creator-pr3g). A band wide enough for the rotated label is the
// consulting convention and gives the width back to the tiers.
const archStackRailWidthPct = 4.0

// archStackRailLabelSize is the rail label size of the description layout
// (the component layout sets a rail's name at its blocks' size). It is the
// body step (never below 12pt): the rail names a concern, the tiers
// carry the content.
const archStackRailLabelSize = scaleBodyPt

// buildArchStackRailContent renders a cross-cutting rail label rotated to read
// bottom-to-top, so the band only needs to be as wide as one line of text.
func buildArchStackRailContent(label string, size float64, ink string) json.RawMessage {
	return textBox{
		Paragraphs: []textPara{
			{Content: label, Size: size, Bold: true, Color: ink, Align: "ctr"},
		},
		Align:         "ctr",
		VerticalAlign: "ctr",
		// vert270 rotates the TEXT inside an unrotated shape, so the band's
		// fill stays a clean vertical stripe beside the stack.
		Vert: "vert270",
	}.json()
}

func buildArchStackSimpleContent(content string, size float64, ink ...string) json.RawMessage {
	color := "dk1"
	if len(ink) > 0 {
		color = ink[0]
	}
	return textBox{
		Paragraphs: []textPara{
			{Content: content, Size: size, Bold: true, Color: color, Align: "ctr"},
		},
		Align:         "ctr",
		VerticalAlign: "ctr",
	}.json()
}
