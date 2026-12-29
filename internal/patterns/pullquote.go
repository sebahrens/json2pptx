package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/svggen"
)

// ---------------------------------------------------------------------------
// pull-quote pattern — italic quote block with attribution
// ---------------------------------------------------------------------------

func init() {
	Default().Register(&pullQuote{})
}

type pullQuote struct{}

func (pq *pullQuote) Name() string { return "pull-quote" }
func (pq *pullQuote) Description() string {
	return "Italic quote block with attribution and an optional headshot beside it"
}
func (pq *pullQuote) UseWhen() string {
	return "Emphasize a single quote or testimonial; prefer stat-hero when the focal point is a number, not words"
}
func (pq *pullQuote) NotWhen() string {
	return "The focal content is a number/metric (use stat-hero), or multiple quotes need comparison (use card-grid)"
}
func (pq *pullQuote) Version() int      { return 2 }
func (pq *pullQuote) CellsHint() string { return "1" }
func (pq *pullQuote) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:      "hero",
		NarrativeRole: []string{"open", "conclude"},
		PairsWith:     []string{"kpi-3up", "card-grid", "before-after"},
		ComposesWith:  []string{"stylish-panels", "kpi-3up", "card-grid", "icon-row", "arch-stack"},
		RoleOnSlide:   []string{"callout", "banner"},
		DensityClass:  "low",
		AccentWeight:  "subtle",
	}
}

func (pq *pullQuote) SupportsCallout() bool { return false }

func (pq *pullQuote) ExemplarValues() any {
	v := PullQuoteValues{
		Quote:       "The best way to predict the future is to invent it.",
		Attribution: "Alan Kay",
		Role:        "Computer Scientist",
	}
	return &v
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// PullQuoteValues holds the data for a pull-quote pattern.
type PullQuoteValues struct {
	Quote       string                     `json:"quote"`                 // The quote text
	Attribution string                     `json:"attribution"`           // Author/speaker name
	Role        string                     `json:"role,omitempty"`        // Optional role/title
	Image       *jsonschema.GridImageInput `json:"image,omitempty"`       // Optional headshot {path | url, alt}, cover-cropped into a column beside the quote
	AccentSide  string                     `json:"accent_side,omitempty"` // "left" (default), "right", or "none"
}

// PullQuoteOverrides contains pattern-level overrides for pull-quote.
type PullQuoteOverrides struct {
	Accent         string  `json:"accent,omitempty"`
	SemanticAccent string  `json:"semantic_accent,omitempty"`
	QuoteSize      float64 `json:"quote_size,omitempty"`
	AttrSize       float64 `json:"attr_size,omitempty"`
	ImageSide      string  `json:"image_side,omitempty"`      // "left" (default) or "right"
	ImageWidthPct  float64 `json:"image_width_pct,omitempty"` // Headshot column width, 15-40% (default 25)
}

// ---------------------------------------------------------------------------
// Interface methods
// ---------------------------------------------------------------------------

// ImageAssets exposes values.image so hosts resolve its path / url the way they
// do for shape_grid image cells (go-slide-creator-hdpq).
func (pq *pullQuote) ImageAssets(values any) []ImageAssetRef {
	v := asPtr[PullQuoteValues](values)
	if v == nil || v.Image == nil {
		return nil
	}
	return []ImageAssetRef{{Field: "image", Image: v.Image}}
}

func (pq *pullQuote) NewValues() any       { return &PullQuoteValues{} }
func (pq *pullQuote) NewOverrides() any    { return &PullQuoteOverrides{} }
func (pq *pullQuote) NewCellOverride() any { return nil }

func (pq *pullQuote) Schema() *Schema {
	return ObjectSchema(
		map[string]*Schema{
			"values": ObjectSchema(
				map[string]*Schema{
					"quote":       StringSchema(500).WithDescription("The quote text"),
					"attribution": StringSchema(60).WithDescription("Author/speaker name"),
					"role":        StringSchema(60).WithDescription("Optional role or title"),
					"image":       PhotoSchema("Optional headshot of the speaker, cover-cropped into a column beside the quote; narrows the quote column, so keep a photographed quote shorter (alt defaults to the attribution and role)", pullQuoteAltMaxChars),
					"accent_side": EnumSchema("left", "right", "none").WithDescription("Side of the large accent quote mark: left (default, opening mark) or right (closing mark); none drops it and sets the quote centred in inline quotation marks").WithDefault("left"),
				},
				[]string{"quote", "attribution"},
			).WithAdditionalProperties(false),
			"overrides": ObjectSchema(
				map[string]*Schema{
					"accent":          accentSchema(),
					"semantic_accent": semanticAccentSchema(),
					"quote_size":      NumberSchema(20, 80).WithDescription("Font size for quote text in points (default 36)"),
					"attr_size":       NumberSchema(6, 40).WithDescription("Font size for attribution in points (default 14)"),
					"image_side":      EnumSchema("left", "right").WithDescription("Which side the headshot sits on; ignored without values.image (default left)").WithDefault("left"),
					"image_width_pct": NumberSchema(pullQuoteImageMinPct, pullQuoteImageMaxPct).WithDescription("Headshot column width as a percentage of the grid (default 25)").WithDefault(pullQuoteImageDefaultPct),
				},
				nil,
			).WithAdditionalProperties(false),
		},
		[]string{"values"},
	).AsRoot().WithDescription("Italic quote block with attribution and an optional headshot beside it")
}

func (pq *pullQuote) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(pq, overrides, pq.validate(values, overrides, cellOverrides))
}

func (pq *pullQuote) validate(values, overrides any, _ map[int]any) error {
	v, err := valuesAs[PullQuoteValues]("pull-quote", values)
	if err != nil {
		return err
	}

	const name = "pull-quote"
	var errs []error

	checkText(&errs, name, "values.quote", v.Quote, 500, textRequired)

	checkText(&errs, name, "values.attribution", v.Attribution, 60, textRequired)

	checkText(&errs, name, "values.role", v.Role, 60, textOptional)

	errs = append(errs, validatePatternPhoto(name, "values.image", v.Image, pullQuoteAltMaxChars)...)
	if ovr := asPtr[PullQuoteOverrides](overrides); ovr != nil {
		errs = append(errs, pullQuoteValidateImageOverrides(ovr)...)
	}

	if v.AccentSide != "" && v.AccentSide != "left" && v.AccentSide != "right" && v.AccentSide != "none" {
		errs = append(errs, newValidationError(name, "values.accent_side", ErrCodeUnknownEnum,
			fmt.Sprintf("pull-quote: values.accent_side must be \"left\", \"right\", or \"none\", got %q", v.AccentSide),
			UseOneOfFix("values.accent_side", []string{"left", "right", "none"})))
	}

	return errors.Join(errs...)
}

// Pull-quote geometry (go-slide-creator-36ny).
//
// The quote and its attribution are two rows of one grid, not consecutive
// paragraphs in one cell: in one cell the attribution's baseline sits directly
// under the quote's descenders, the cell's autofit shrinks the attribution
// along with the quote (to ~7pt on a 500-character quote) and the accent rule
// runs the full height of a box whose bottom third is empty. They get
// separate text bodies, so the quote's
// autofit cannot touch the attribution, with an explicit gap between them and
// both rows sized to their own content so the rule stops where the text does.
const (
	// pullQuoteAttrMinPt is the floor for the attribution. Below it the
	// speaker's name is unreadable at the back of a room, and an unreadable
	// attribution is the same as no attribution.
	pullQuoteAttrMinPt = 11.0
	// pullQuoteMaxQuoteFrac caps the quote row so a very long quote still
	// leaves the attribution its row.
	pullQuoteMaxQuoteFrac = 0.8
	// pullQuoteMinQuoteFrac keeps the quote row its share when an oversized
	// attribution would otherwise take the whole area.
	pullQuoteMinQuoteFrac = 0.4
	// pullQuoteMinQuotePt is the quote_size schema minimum. The default
	// quote ladder ends on the 18pt lead step, the size a 20pt prose quote
	// renders at once settled onto the scale (go-slide-creator-vmdfm).
	pullQuoteMinQuotePt = 20.0
	// pullQuoteMarkColPt is the width of the column holding the display quote
	// mark, and pullQuoteMarkPt the mark's size. The mark replaced a thin
	// accent rule down the quote's edge (go-slide-creator-cpqzp).
	pullQuoteMarkColPt = 64.0
	pullQuoteMarkPt    = 60.0
	// pullQuoteMarkGapPt is the space between the mark and the text.
	pullQuoteMarkGapPt = 14.0
	// pullQuoteRowGapPt is the gap between the quote row and the attribution
	// row. The gap between the two texts is the cells' own bottom and top
	// margins (the uniform shape text inset), so this stays small; the rule
	// spans both rows, so it is not broken by it.
	pullQuoteRowGapPt = 1.0
	// pullQuoteImageDefaultPct / MinPct / MaxPct bound the optional headshot
	// column. The quote is the content here and the face is supporting
	// evidence, so the default is a quarter of the width — narrower than
	// image-text-split's 45%, where the picture is the subject
	// (go-slide-creator-hdpq).
	pullQuoteImageDefaultPct = 25.0
	pullQuoteImageMinPct     = 15
	pullQuoteImageMaxPct     = 40
	// pullQuoteAltMaxChars is the alt budget for the headshot.
	pullQuoteAltMaxChars = 200
)

// pullQuoteValidateImageOverrides checks the two headshot knobs.
func pullQuoteValidateImageOverrides(ovr *PullQuoteOverrides) []error {
	const name = "pull-quote"
	var errs []error
	if ovr.ImageSide != "" && ovr.ImageSide != "left" && ovr.ImageSide != "right" {
		errs = append(errs, newValidationError(name, "overrides.image_side", ErrCodeUnknownEnum,
			fmt.Sprintf("pull-quote: overrides.image_side must be \"left\" or \"right\", got %q", ovr.ImageSide),
			UseOneOfFix("overrides.image_side", []string{"left", "right"})))
	}
	checkNonZeroRange(&errs, name, "overrides.image_width_pct", ovr.ImageWidthPct, pullQuoteImageMinPct, pullQuoteImageMaxPct)
	return errs
}

func (pq *pullQuote) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	v, ovr, err := expandTyped[PullQuoteValues, PullQuoteOverrides]("pull-quote", values, overrides)
	if err != nil {
		return nil, err
	}

	accent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	quoteSize := ResolveSize(ovr.QuoteSize, sizeQuotePt)
	attrSize := math.Max(ResolveSize(ovr.AttrSize, scaleSubheadPt), pullQuoteAttrMinPt)

	// Build attribution line
	attrLine := "\u2014 " + stripLeadingDashes(v.Attribution)
	if v.Role != "" {
		attrLine += ", " + v.Role
	}

	accentSide := v.AccentSide
	if accentSide == "" {
		accentSide = "left"
	}

	// The quote block hangs flush off its quote mark: left-aligned beside a
	// left mark, right-aligned beside a right one, centred only when there is
	// none. A centred quote left the mark orphaned 100+px from the first
	// glyph (go-slide-creator-wd6p6).
	align := pullQuoteTextAlign(accentSide)

	areaW, areaH := sizingAreaPt(ctx)

	// An optional headshot takes a column of its own, and the quote block is
	// measured against what is left — measuring against the full width would
	// set a type scale the narrower column cannot hold (go-slide-creator-hdpq).
	photoCell := patternPhotoCell(v.Image, pullQuoteImageAlt(v))
	imgPct := 0.0
	usableW := areaW
	if photoCell != nil {
		photoCell.RowSpan = 2
		imgPct = clampPct(ovr.ImageWidthPct, pullQuoteImageDefaultPct, pullQuoteImageMinPct, pullQuoteImageMaxPct)
		usableW = math.Max(usableW-ctx.Gap(pullQuoteMarkGapPt), 1)
	}

	// A display mark beside the quote stands for its quotation marks. A quote
	// too long to be written whole in the narrower column beside it takes the
	// column back and sets the marks inline, as accent_side "none" does.
	layout := func(withMark bool) pullQuoteBlock {
		return pq.block(ctx, pullQuoteBlockSpec{
			values: v, attrLine: attrLine, align: align, quoteSize: quoteSize, attrSize: attrSize,
			fixedSize: ovr.QuoteSize != 0, usableW: usableW, areaH: areaH, imgPct: imgPct, withMark: withMark,
		})
	}
	block := layout(accentSide != "none")
	if block.markPct > 0 && !block.fits {
		block = layout(false)
	}
	attrCell, quoteCell, attrRowPt, quoteRowPt, markPct := block.attr, block.quote, block.attrRowPt, block.quoteRowPt, block.markPct

	// The quote mark and the headshot are columns spanning both rows, not a
	// nested grid: nesting the quote hides it from the readability preflight,
	// which walks a slide's top-level cells (go-slide-creator-hdpq).
	var mark *jsonschema.GridCellInput
	if markPct > 0 {
		mark = pullQuoteMarkCell(ctx, accent, accentSide)
	}

	cols, quoteCells := pullQuoteColumns(pullQuoteColumnSpec{
		photo:      photoCell,
		imgPct:     imgPct,
		imageSide:  ovr.ImageSide,
		mark:       mark,
		markPct:    markPct,
		accentSide: accentSide,
		quote:      quoteCell,
		quotePct:   100 - markPct - imgPct,
	})
	colsJSON, _ := json.Marshal(cols)

	grid := &jsonschema.ShapeGridInput{
		Columns: json.RawMessage(colsJSON),
		ColGap:  ctx.Gap(pullQuoteMarkGapPt),
		RowGap:  pullQuoteRowGapPt,
		Rows: []jsonschema.GridRowInput{
			{MaxHeight: quoteRowPt, Cells: quoteCells},
			// The attribution row lists only its own cell: the resolver skips
			// the columns the row-spanning rule and headshot already occupy.
			{MinHeight: attrRowPt, MaxHeight: attrRowPt, Cells: []*jsonschema.GridCellInput{attrCell}},
		},
	}
	return grid, nil
}

// pullQuoteBlockSpec is what the quote and attribution rows are measured from.
type pullQuoteBlockSpec struct {
	values              *PullQuoteValues
	attrLine, align     string
	quoteSize, attrSize float64
	fixedSize           bool
	usableW, areaH      float64
	imgPct              float64
	withMark            bool
}

// pullQuoteBlock is the measured quote and attribution rows.
type pullQuoteBlock struct {
	attr, quote           *jsonschema.GridCellInput
	attrRowPt, quoteRowPt float64
	markPct               float64
	fits                  bool // the quote is written unshrunk in its row
}

func (pq *pullQuote) block(ctx ExpandContext, sp pullQuoteBlockSpec) pullQuoteBlock {
	out := pullQuoteBlock{}
	usableW, quoteLine := sp.usableW, "\u201C"+sp.values.Quote+"\u201D"
	if sp.withMark {
		out.markPct = pctOf(pullQuoteMarkColPt, usableW)
		usableW = math.Max(usableW-ctx.Gap(pullQuoteMarkGapPt), 1)
		quoteLine = sp.values.Quote
	}
	textW := usableW * (100 - out.markPct - sp.imgPct) / 100

	// Both rows hold the written fit of their text as well as the theme-font
	// estimate, so the writer stores neither shrunk (go-slide-creator-n1muf).
	out.attr = pullQuoteCell([]textPara{
		{Content: sp.attrLine, Size: sp.attrSize, Color: "dk1", Align: sp.align},
	}, "t", sp.align)
	out.attrRowPt = math.Max(sizedBlockHeightPt(ctx, []sizedPara{{text: sp.attrLine, sizePt: sp.attrSize}}, textW),
		writtenFitHeightPt(ctx.themeFonts(), out.attr.Shape.Text, textW, 0))

	// The quote row is capped so a long quote leaves the attribution its row.
	// The default quote size steps down until the quote is written unshrunk
	// in that row; a quote that overflows even at 18pt (or at an authored
	// quote_size) is left to the renderer's autofit — but only the quote's own
	// row shrinks, never the attribution.
	capPt := math.Max(math.Min(sp.areaH*pullQuoteMaxQuoteFrac, sp.areaH-out.attrRowPt-pullQuoteRowGapPt), sp.areaH*pullQuoteMinQuoteFrac)
	steps := []float64{sp.quoteSize}
	if !sp.fixedSize {
		steps = []float64{sizeQuotePt, scaleDisplayPt, scaleLeadPt}
	}
	for _, size := range steps {
		out.quote = pullQuoteCell([]textPara{
			{Content: quoteLine, Size: size, Italic: true, Color: "dk1", Align: sp.align},
		}, "b", sp.align)
		out.quoteRowPt = math.Max(sizedBlockHeightPt(ctx, []sizedPara{{text: quoteLine, sizePt: size}}, textW),
			writtenFitHeightPt(ctx.themeFonts(), out.quote.Shape.Text, textW, 0))
		if out.quoteRowPt <= capPt {
			out.fits = true
			break
		}
	}
	out.quoteRowPt = math.Min(out.quoteRowPt, capPt)
	return out
}

// pullQuoteColumnSpec is the set of columns one pull-quote grid can hold. A nil
// photo or mark drops that column.
type pullQuoteColumnSpec struct {
	photo      *jsonschema.GridCellInput
	imgPct     float64
	imageSide  string
	mark       *jsonschema.GridCellInput
	markPct    float64
	accentSide string
	quote      *jsonschema.GridCellInput
	quotePct   float64
}

// pullQuoteColumns lays the headshot, quote mark and quote out left to right,
// each on the side it was asked for, and returns the column widths with the
// matching first-row cells.
func pullQuoteColumns(sp pullQuoteColumnSpec) ([]float64, []*jsonschema.GridCellInput) {
	var widths []float64
	var cells []*jsonschema.GridCellInput
	add := func(pct float64, cell *jsonschema.GridCellInput) {
		if cell == nil {
			return
		}
		widths = append(widths, pct)
		cells = append(cells, cell)
	}
	if sp.imageSide != "right" {
		add(sp.imgPct, sp.photo)
	}
	if sp.accentSide != "right" {
		add(sp.markPct, sp.mark)
	}
	add(sp.quotePct, sp.quote)
	if sp.accentSide == "right" {
		add(sp.markPct, sp.mark)
	}
	if sp.imageSide == "right" {
		add(sp.imgPct, sp.photo)
	}
	return widths, cells
}

// pullQuoteMarkCell is the display quote mark beside the quote: the opening
// mark on the left, the closing mark on the right.
func pullQuoteMarkCell(ctx ExpandContext, accent, side string) *jsonschema.GridCellInput {
	glyph, align := "\u201C", "l"
	if side == "right" {
		glyph, align = "\u201D", "r"
	}
	ink := accentInkOnTone(ctx, accent, fillTone{Color: "lt1"}, svggen.WCAGAALarge)
	cell := pullQuoteCell([]textPara{
		{Content: glyph, Size: pullQuoteMarkPt, Bold: true, Color: ink, Align: align, Font: quoteClusterMarkFont, Figure: true},
	}, "t", align)
	cell.RowSpan = 2
	return cell
}

// pullQuoteImageAlt describes the headshot for a reader who cannot see it: who
// is speaking, which is the only thing the picture adds to the quote.
func pullQuoteImageAlt(v *PullQuoteValues) string {
	attr := stripLeadingDashes(v.Attribution)
	role := strings.TrimSpace(v.Role)
	switch {
	case attr != "" && role != "":
		return attr + ", " + role
	case attr != "":
		return attr
	default:
		return "Photo of the person quoted"
	}
}

// pullQuoteTextAlign is the horizontal alignment that keeps the quote block
// attached to its quote mark.
func pullQuoteTextAlign(accentSide string) string {
	switch accentSide {
	case "left":
		return "l"
	case "right":
		return "r"
	}
	return "ctr"
}

// pullQuoteCell wraps paragraphs in a text cell with the given vertical
// anchor and horizontal alignment; the cell keeps the uniform shape text
// margin.
func pullQuoteCell(paras []textPara, vAlign, align string) *jsonschema.GridCellInput {
	textJSON := textBox{
		Paragraphs:    paras,
		Align:         align,
		VerticalAlign: vAlign,
	}.json()
	return &jsonschema.GridCellInput{
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "rect",
			Text:     textJSON,
		},
	}
}

// stripLeadingDashes drops the dashes and spaces an author put in front of a
// name ("-- Ada", "— Ada", "----"): the pattern draws its own em dash, and an
// authored one doubled it into a row of hyphens (go-slide-creator-jy4s9).
func stripLeadingDashes(s string) string {
	return strings.TrimLeft(strings.TrimSpace(s), "-\u2010\u2011\u2012\u2013\u2014\u2015 \t")
}
