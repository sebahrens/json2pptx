package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ---------------------------------------------------------------------------
// pyramid pattern — 3-5 stacked trapezoids representing a hierarchy
// ---------------------------------------------------------------------------

func init() {
	Default().Register(&pyramid{})
}

type pyramid struct{}

func (p *pyramid) Name() string        { return "pyramid" }
func (p *pyramid) Description() string { return "Stacked trapezoid hierarchy (3-5 tiers)" }
func (p *pyramid) UseWhen() string {
	return "Hierarchy that narrows visually top-to-bottom (3-5 tiers, Maslow-style); prefer arch-stack when layers are equal-width technology tiers, process-flow when tiers are sequential"
}
func (p *pyramid) NotWhen() string {
	return "Layers are equal-width technology tiers (use arch-stack), layers are sequential steps (use process-flow), or more than 5 levels needed (use card-grid)"
}
func (p *pyramid) Version() int      { return 1 }
func (p *pyramid) CellsHint() string { return "3-5" }
func (p *pyramid) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:      "structural",
		NarrativeRole: []string{"frame"},
		PairsWith:     []string{"card-grid", "kpi-3up", "icon-row"},
		DensityClass:  "medium",
		AccentWeight:  "normal",
	}
}
func (p *pyramid) SupportsCallout() bool        { return true }
func (p *pyramid) SupportsInlineMarkdown() bool { return true }

func (p *pyramid) ExemplarValues() any {
	return &PyramidValues{
		Tiers: []string{"Strategy", "Tactics", "Operations", "Execution", "Measurement"},
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// PyramidValues holds the tier labels for the pyramid pattern.
type PyramidValues struct {
	Tiers []string `json:"tiers"` // Top to bottom (narrowest to widest)
}

// PyramidOverrides is the standard text overrides. header_size is not
// supported (tier labels are body text); cell_accent_mode colours each tier.
type PyramidOverrides = TextOverrides

// ---------------------------------------------------------------------------
// Interface methods
// ---------------------------------------------------------------------------

func (p *pyramid) NewValues() any       { return &PyramidValues{} }
func (p *pyramid) NewOverrides() any    { return &PyramidOverrides{} }
func (p *pyramid) NewCellOverride() any { return &CellOverride{} }

// pyramidFiveTierBudget is the readable copy per tier of a five-tier pyramid.
const pyramidFiveTierBudget = 81

func (p *pyramid) PostExpandWarnings(_ ExpandContext, values, _ any) []string {
	v := asPtr[PyramidValues](values)
	if v == nil || len(v.Tiers) < 4 {
		return nil
	}
	// Measured against the written size on every shipped template, every
	// shape keeping the uniform 0.5 cm text margin (go-slide-creator-n1muf):
	// the top tier's unbroken run, and at five tiers every tier's copy.
	budget := 73
	if len(v.Tiers) >= 5 {
		budget = 49
	}
	var warnings []string
	longest := 0
	apex, _, _ := pyramidSplitTier(v.Tiers[0])
	for _, word := range strings.Fields(apex) {
		longest = max(longest, runeLen(word))
	}
	if longest > budget {
		warnings = append(warnings, fmt.Sprintf("%s: pyramid tiers[0] contains a %d-character unbroken word; the top tier of a %d-tier pyramid holds about %d wide characters — add word breaks, shorten the label, or use fewer tiers", ErrCodeBodyTooLong, longest, len(v.Tiers), budget))
	}
	if len(v.Tiers) >= 5 {
		for i, tier := range v.Tiers {
			// A described tier ("Label: description") sets its description
			// beside the tier when it does not fit inside: only the label counts.
			label, _, _ := pyramidSplitTier(tier)
			if n := runeLen(label); n > pyramidFiveTierBudget {
				warnings = append(warnings, fmt.Sprintf("%s: pyramid tiers[%d] is %d characters; a %d-tier pyramid holds about %d readable characters per tier — shorten the label or use fewer tiers", ErrCodeBodyTooLong, i, n, len(v.Tiers), pyramidFiveTierBudget))
			}
		}
	}
	return warnings
}

func (p *pyramid) Schema() *Schema {
	valuesSchema := ObjectSchema(
		map[string]*Schema{
			"tiers": ArraySchema(StringSchema(120), 3, 5).WithDescription("Tier labels, top (narrowest) to bottom (widest); top tier with 4/5 tiers holds about 73/49 wide unbroken characters; five tiers hold about 81 characters each; add word breaks for longer copy"),
		},
		[]string{"tiers"},
	).WithAdditionalProperties(false)

	return ObjectSchema(
		map[string]*Schema{
			"values":         valuesSchema,
			"overrides":      textOverridesSchemaWithout("header_size"),
			"cell_overrides": CellOverridesSchema("cellOverride"),
		},
		[]string{"values"},
	).AsRoot().WithDefs(map[string]*Schema{
		"cellOverride": CellOverrideDefSchema(),
	}).WithDescription("Stacked trapezoid hierarchy (3-5 tiers)")
}

func (p *pyramid) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(p, overrides, p.validate(values, overrides, cellOverrides))
}

func (p *pyramid) validate(values, overrides any, cellOverrides map[int]any) error {
	vals, err := valuesAs[PyramidValues]("pyramid", values)
	if err != nil {
		return err
	}

	const name = "pyramid"
	var errs []error

	if ovr := asPtr[PyramidOverrides](overrides); ovr != nil {
		if err := ValidateCellAccentMode(name, ovr.CellAccentMode); err != nil {
			errs = append(errs, err)
		}
		errs = append(errs, rejectUnusedTextOverrides(name, ovr, "header_size")...)
	}

	checkItemRange(&errs, name, "tiers", len(vals.Tiers), 3, 5, "", "")

	for i, tier := range vals.Tiers {
		path := fmt.Sprintf("tiers[%d]", i)
		checkText(&errs, name, path, tier, 120, textRequired)
	}

	if coErr := validateCellOverrideKeys(name, cellOverrides, len(vals.Tiers), ""); coErr != nil {
		errs = append(errs, coErr)
	}

	return errors.Join(errs...)
}

func (p *pyramid) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	vals, err := expandValuesAs[PyramidValues]("pyramid", values)
	if err != nil {
		return nil, err
	}
	ovr, err := expandOverridesAsNamed[PyramidOverrides]("pyramid", "PyramidOverrides", overrides)
	if err != nil {
		return nil, err
	}

	baseAccent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	bodySize := ResolveSize(ovr.BodySize, scaleSubheadPt)
	n := len(vals.Tiers)
	if n == 0 {
		return nil, fmt.Errorf("pyramid: at least one tier is required")
	}

	// Geometry: a symmetric column grid [side×(n-1), centre, side×(n-1)].
	// Tier i (0 = top) starts at column n-1-i and spans 2i+1 columns, so each
	// tier is exactly one side-column wider on each edge than the tier above
	// it — widths grow linearly top→bottom and the bottom tier spans the full
	// grid. The top tier keeps pyramidTopWidthPct of the width regardless of
	// tier count.
	cols := pyramidColumnsFor(n, pyramidApexWidthPct(ctx, vals.Tiers, bodySize))
	// Descriptions that do not fit inside their tiers stand beside them; the
	// tiers then carry the labels alone (go-slide-creator-8hraj).
	tiers, descriptions := vals.Tiers, make([]string, n)
	if pyramidDescriptionsBeside(ctx, vals.Tiers, cols) {
		tiers = make([]string, n)
		for i, t := range vals.Tiers {
			tiers[i], descriptions[i], _ = pyramidSplitTier(t)
		}
		cols = pyramidBesideColumns(n, pyramidTopWidthPct)
	}
	colsJSON, _ := json.Marshal(cols)
	adj := pyramidTrapezoidAdj(ctx, n, cols[0])
	// Tiers are not peers to the grid's growth (each is a different width), so
	// each grew on its own: a narrow top tier stayed at 14pt over tiers grown
	// to 18pt. Under a growing scale the pattern picks ONE size for every tier
	// and pins it (go-slide-creator-jbugk).
	pinned := false
	if ovr.BodySize == 0 && ctx.growsType() {
		bodySize, pinned = pyramidTierSize(ctx, tiers, cols, bodySize)
	}

	rows := make([]jsonschema.GridRowInput, 0, n)
	for i, tier := range tiers {
		// cell_accent_mode picks each tier's accent (go-slide-creator-s1uvj.41);
		// the text colour below is chosen against that tier's own fill.
		accent := ctx.ResolveCellAccent(baseAccent, i, ovr.CellAccentMode)

		// Gradient the fill: top tier uses the full accent, lower tiers
		// lighten. Text colour is picked per tier against the effective
		// (alpha-composited) fill so light bottom tiers get dark text.
		alpha := 100 - i*15
		// A near-opaque tier whose accent lt1 misses is shaded until the white
		// label reads, instead of taking black type (go-slide-creator-v9tup).
		tone := fillTone{Color: accent, Alpha: float64(alpha)}
		minContrast := TextContrastThreshold(bodySize, true) // tier labels are bold
		textColor := readableInkOn(ctx, tone, pyramidFallbackTextColor(alpha), minContrast)
		fill := json.RawMessage(fmt.Sprintf(`{"color":"%s","alpha":%d}`, accent, alpha))
		if shaded, ok := shadeForLightInk(ctx, tone, minContrast); ok {
			textColor, fill = "lt1", shaded.fillJSON()
		}

		shape := &jsonschema.ShapeSpecInput{
			Geometry: "trapezoid",
			Fill:     fill,
			Text:     markSparseSteps(boldCtrText(tier, bodySize, textColor)),
		}
		if pinned {
			shape.TypeScale = peerTextTypeScale
		}
		if adj > 0 {
			shape.Adjustments = map[string]int64{"adj": adj}
		}
		cell := &jsonschema.GridCellInput{
			ColSpan: 2*i + 1,
			Shape:   shape,
		}

		// Apply cell overrides
		applyCellOverride(cell, cellOverrides, i, accent, "left", 4)

		// Leading empty cells advance the column cursor to the tier's
		// first column; trailing columns are simply left unfilled.
		rowCells := make([]*jsonschema.GridCellInput, 0, n-i)
		for k := 0; k < n-1-i; k++ {
			rowCells = append(rowCells, &jsonschema.GridCellInput{})
		}
		rowCells = append(rowCells, cell)
		if descriptions[i] != "" {
			rowCells = append(rowCells, pyramidBesideCells(i, n, descriptions[i], "dk1")...)
		}
		rows = append(rows, jsonschema.GridRowInput{Cells: rowCells})
	}

	grid := &jsonschema.ShapeGridInput{
		Columns: colsJSON,
		ColGap:  pyramidColGapPt,
		RowGap:  ctx.Gap(pyramidRowGapPt),
		Rows:    rows,
	}

	return grid, nil
}

// pyramidTierSize is the largest body step at which every tier's label sets in
// its own width within its share of the row height: the lead step under a
// template that sets body text at 18pt, else the written size. pinned reports
// that the size was measured and the tiers must not grow again one by one.
func pyramidTierSize(ctx ExpandContext, tiers []string, cols []float64, written float64) (float64, bool) {
	w, h := expandContentSize(ctx)
	n := len(tiers)
	if w <= 0 || h <= 0 || n <= 1 {
		return written, false
	}
	areaW := float64(w) / types.EMUPerPoint
	rowH := (float64(h)/types.EMUPerPoint - ctx.Gap(pyramidRowGapPt)*float64(n-1)) / float64(n)
	// Largest first: a pyramid of short tier labels over a tall zone sets them
	// at the heading step (24pt) before the lead step, so the exhibit's type
	// grows into its tiers instead of leaving 14pt text in 70pt bands.
	for _, size := range []float64{pyramidTierMaxPt, scaleLeadPt} {
		if size <= written {
			continue
		}
		fits := true
		for i, tier := range tiers {
			span := cols[n-1] + 2*float64(i)*cols[0]
			// The slanted sides take about one side column off the text; the
			// band's own text margins are the row's padding.
			textW := areaW * (span - cols[0]) / 100 * pyramidTierWidthShare
			if textW <= 0 || sizedTextHeightPt(ctx.Theme.BodyFont, textW-2*defaultShapeInsetLRPt, textParagraph{text: tier, size: size, bold: true}) > rowH*pyramidTierFill {
				fits = false
				break
			}
		}
		if fits {
			return size, true
		}
	}
	return written, true
}

const (
	// pyramidTierMaxPt is the largest tier label size (the heading step the
	// zoom ladder tops out at) and pyramidTierFill the share of a tier's row
	// a label may take at that size.
	pyramidTierMaxPt = 24.0
	pyramidTierFill  = 0.92
	// pyramidTierWidthShare keeps a label off the slanted edges of its tier:
	// the trapezoid text rectangle is narrower than the band.
	pyramidTierWidthShare = 0.92
	// pyramidTopWidthPct is the share of the grid width the top tier spans;
	// pyramidApexMaxPct the widest the apex is drawn to hold its label in
	// pyramidApexLines lines.
	pyramidTopWidthPct = 40.0
	pyramidApexMaxPct  = 60.0
	pyramidApexLines   = 2
	// pyramidColGapPt is a hairline column gap: the pyramid's side columns
	// are purely geometric, so real gaps would only distort the tier widths.
	pyramidColGapPt = 0.01
	// pyramidRowGapPt separates the stacked tiers.
	pyramidRowGapPt = 4.0
)

// pyramidColumns returns the 2n-1 column percentages for an n-tier pyramid.
func pyramidColumns(n int) []float64 { return pyramidColumnsFor(n, pyramidTopWidthPct) }

// pyramidColumnsFor is pyramidColumns for an apex spanning top percent of the
// width.
func pyramidColumnsFor(n int, top float64) []float64 {
	if n <= 1 {
		return []float64{100}
	}
	side := (100 - top) / float64(2*(n-1))
	var cols []float64
	for k := 0; k < n-1; k++ {
		cols = append(cols, side)
	}
	cols = append(cols, top)
	for k := 0; k < n-1; k++ {
		cols = append(cols, side)
	}
	return cols
}

// pyramidApexWidthPct is the share of the width the apex spans: the default,
// widened until its label sets in two lines at the written size. A narrow apex
// kept its label in a few words per line, which the writer then shrank to the
// smallest tier text on the slide (go-slide-creator-6u6ht); the tiers below
// stay one side column wider each, so the shape is shallower, not different.
func pyramidApexWidthPct(ctx ExpandContext, tiers []string, size float64) float64 {
	w, _ := expandContentSize(ctx)
	n := len(tiers)
	if w <= 0 || n < 3 {
		return pyramidTopWidthPct
	}
	areaW := float64(w) / types.EMUPerPoint
	for top := pyramidTopWidthPct; top < pyramidApexMaxPct; top += 2 {
		side := (100 - top) / float64(2*(n-1))
		textW := areaW * (top - side) / 100 * pyramidTierWidthShare
		if textW-2*defaultShapeInsetLRPt <= 0 {
			continue
		}
		if sizedTextHeightPt(ctx.Theme.BodyFont, textW-2*defaultShapeInsetLRPt, textParagraph{text: tiers[0], size: size, bold: true}) <= pyramidApexLines*size*1.25 {
			return top
		}
	}
	return pyramidApexMaxPct
}

// pyramidTrapezoidAdj returns the trapezoid "adj" value that makes each
// tier's slanted edges line up with the tiers above and below: the
// horizontal inset of each side must equal one side column. OOXML measures
// adj against min(width, height) of the shape, which for pyramid tiers is the
// row height. Returns 0 (keep the preset default) when the layout size is
// unknown, e.g. in unit tests without a template.
func pyramidTrapezoidAdj(ctx ExpandContext, n int, sidePct float64) int64 {
	w, h := expandContentSize(ctx)
	if w <= 0 || h <= 0 || n <= 1 {
		return 0
	}
	rowGapEMU := int64(ctx.Gap(pyramidRowGapPt) * types.EMUPerPoint)
	rowH := float64(h-int64(n-1)*rowGapEMU) / float64(n)
	if rowH <= 0 {
		return 0
	}
	inset := float64(w) * sidePct / 100
	return int64(inset / rowH * 100000)
}

// pyramidFallbackTextColor is used only when the theme cannot be resolved:
// tiers at or above 70% accent opacity keep light text, lighter tiers flip
// to dark.
func pyramidFallbackTextColor(alpha int) string {
	if alpha >= 70 {
		return "lt1"
	}
	return "dk1"
}
