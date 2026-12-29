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
// image-text-split pattern — photo / case-study image beside a text column
// (eyebrow, heading, body, bullets) with an optional row of 1-3 result
// metrics.
// ---------------------------------------------------------------------------
//
// Layout (image_side = left):
//
//   ┌──────────────┐  CASE STUDY
//   │              │  Heading
//   │    image     │  Body paragraph …
//   │  (cover-fit) │  • bullet
//   │              │  • bullet
//   └──────────────┘  ▔▔▔▔▔▔  ▔▔▔▔▔▔  ▔▔▔▔▔▔
//   caption (italic)  $12M    -30%    4 wks   ← result metrics
//
// A real image (path or url) renders as a shape_grid image cell, which the
// generator cover-crops to the frame (no distortion), or places whole when
// image.fit is "contain". Without an image the
// pattern draws a dashed wireframe placeholder labelled with image_label.
// The grid is content-sized: its height is the larger of the text column's
// measured height and a ~4:3 image frame, capped at the content area and
// pinned in points so the pattern vertical_align default centres it.

func init() {
	Default().Register(&imageTextSplit{})
}

type imageTextSplit struct{}

// Pattern budgets.
const (
	itsEyebrowMax  = 30
	itsHeadingMax  = 80
	itsBodyMax     = 300
	itsBulletMax   = 140
	itsMaxBullets  = 5
	itsCaptionMax  = 120
	itsLabelMax    = 40
	itsMaxMetrics  = 3
	itsMetricValue = 10
	itsMetricLabel = 40

	itsColGapPt      = 20.0
	itsRowGapPt      = 10.0
	itsImageAspect   = 0.75 // preferred frame height / width (4:3)
	itsMinFillPct    = 60.0 // never shorter than this share of the content height
	itsMetricValuePt = sizeFigurePt
	itsMetricLabelPt = scaleBodyPt
	// itsSubGridInsetPt is the inset a nested grid resolves inside
	// (renderNestedSubGrids): the text column stacks its text over the metric
	// row in one, and the metric row is a nested grid of its own.
	itsSubGridInsetPt = 4.0
)

// ImageAssetRef names one image reference inside a pattern's values.
type ImageAssetRef struct {
	Field string                     // JSON path under values, e.g. "image"
	Image *jsonschema.GridImageInput // points into the decoded values
}

// ImageAssetPattern is implemented by patterns whose values reference image
// files or URLs. Hosts resolve those references (relative paths against the
// deck directory, URLs through the fetch cache) before expansion, exactly as
// they do for shape_grid image cells.
type ImageAssetPattern interface {
	ImageAssets(values any) []ImageAssetRef
}

func (p *imageTextSplit) Name() string { return "image-text-split" }
func (p *imageTextSplit) Description() string {
	return "Photo / case-study image beside a text column (eyebrow, heading, body, up to 5 bullets) with an optional row of 1-3 result metrics; cover-cropped image or dashed placeholder"
}
func (p *imageTextSplit) UseWhen() string {
	return "One image (photo, screenshot, site visit, product shot) paired with a short narrative — case study, customer story, location or product spotlight; prefer chart-insights-split when the visual is a data chart, team-bios for several people, agenda-with-images for an agenda with thumbnails"
}
func (p *imageTextSplit) NotWhen() string {
	return "The visual is a chart (use chart-insights-split), there are several people (use team-bios) or several images (use card-grid / agenda-with-images), or the slide is text-only (use exec-summary or card-grid)"
}
func (p *imageTextSplit) Version() int      { return 1 }
func (p *imageTextSplit) CellsHint() string { return "1 image + 1 text column (+ 1-3 metrics)" }
func (p *imageTextSplit) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:      "narrative",
		NarrativeRole: []string{"evidence", "open"},
		PairsWith:     []string{"kpi-3up", "pull-quote", "table-highlight"},
		DensityClass:  "medium",
		AccentWeight:  "subtle",
	}
}

func (p *imageTextSplit) SupportsInlineMarkdown() bool { return true }

func (p *imageTextSplit) ExemplarValues() any {
	return &ImageTextSplitValues{
		ImageLabel: "Photo: distribution centre floor",
		Eyebrow:    "Case study",
		Heading:    "Regional retailer cut stock-outs by a third in two quarters",
		Body:       "A mid-size grocery chain rebuilt replenishment around store-level demand signals instead of weekly averages.",
		Bullets: []string{
			"Daily forecasts for 18,000 SKUs across 140 stores",
			"Automated orders for the top 60% of volume",
			"Store teams freed from manual counts",
		},
		Metrics: []ImageTextSplitMetric{
			{Value: "-34%", Label: "stock-outs"},
			{Value: "$12M", Label: "working capital released"},
			{Value: "6 mo", Label: "to full rollout"},
		},
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// ImageTextSplitMetric is a small result figure under the text column.
type ImageTextSplitMetric struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// ImageTextSplitValues holds the image reference and the text column.
type ImageTextSplitValues struct {
	Image      *jsonschema.GridImageInput `json:"image,omitempty"`       // {path | url, alt}
	ImageLabel string                     `json:"image_label,omitempty"` // placeholder label when no image is given
	Caption    string                     `json:"caption,omitempty"`     // italic line under the image
	Eyebrow    string                     `json:"eyebrow,omitempty"`     // small uppercase kicker, e.g. "Case study"
	Heading    string                     `json:"heading,omitempty"`
	Body       string                     `json:"body,omitempty"`
	Bullets    []string                   `json:"bullets,omitempty"`
	Metrics    []ImageTextSplitMetric     `json:"metrics,omitempty"`
}

// ImageTextSplitOverrides are the pattern-level overrides.
type ImageTextSplitOverrides struct {
	Accent         string  `json:"accent,omitempty"`
	SemanticAccent string  `json:"semantic_accent,omitempty"`
	ImageSide      string  `json:"image_side,omitempty"`      // left (default) | right
	ImageWidthPct  float64 `json:"image_width_pct,omitempty"` // 30-60, default 45
	HeadingSize    float64 `json:"heading_size,omitempty"`    // default 18
	BodySize       float64 `json:"body_size,omitempty"`       // default 14
}

func (p *imageTextSplit) NewValues() any       { return &ImageTextSplitValues{} }
func (p *imageTextSplit) NewOverrides() any    { return &ImageTextSplitOverrides{} }
func (p *imageTextSplit) NewCellOverride() any { return nil }

// ImageAssets exposes values.image so hosts resolve its path / url.
func (p *imageTextSplit) ImageAssets(values any) []ImageAssetRef {
	v := asPtr[ImageTextSplitValues](values)
	if v == nil || v.Image == nil {
		return nil
	}
	return []ImageAssetRef{{Field: "image", Image: v.Image}}
}

func (p *imageTextSplit) Schema() *Schema {
	imageSchema := ObjectSchema(map[string]*Schema{
		"focal_point": ImageFocalPointSchema(),
		"path":        StringSchema(0).WithDescription("Local .png / .jpg file (relative paths resolve against the deck JSON directory)"),
		"url":         StringSchema(0).WithDescription("HTTPS image URL (downloaded and cached)"),
		"alt":         StringSchema(200).WithDescription("Alt text (defaults to the caption or heading)"),
		"fit":         EnumSchema("cover", "contain").WithDescription("\"cover\" (default) fills the frame and crops the long axis (photos); \"contain\" keeps the whole picture (screenshots, exhibits)").WithDefault("cover"),
	}, nil).WithAdditionalProperties(false).WithDescription("The picture; omit to render a dashed placeholder labelled with image_label")

	metric := ObjectSchema(map[string]*Schema{
		"value": StringSchema(itsMetricValue).WithDescription("Short figure, e.g. \"-34%\" or \"$12M\""),
		"label": StringSchema(itsMetricLabel).WithDescription("What the figure measures"),
	}, []string{"value", "label"}).WithAdditionalProperties(false)

	valuesSchema := ObjectSchema(map[string]*Schema{
		"image":       imageSchema,
		"image_label": StringSchema(itsLabelMax).WithDescription("Placeholder label when no image is given, e.g. \"Photo: plant floor\""),
		"caption":     StringSchema(itsCaptionMax).WithDescription("Optional italic caption / source under the image"),
		"eyebrow":     StringSchema(itsEyebrowMax).WithDescription("Small uppercase kicker above the heading, e.g. \"Case study\""),
		"heading":     StringSchema(itsHeadingMax).WithDescription("Headline of the text column"),
		"body":        StringSchema(itsBodyMax).WithDescription("Short paragraph (≤300 chars)"),
		"bullets":     ArraySchema(StringSchema(itsBulletMax), 0, itsMaxBullets).WithDescription("0-5 bullets (≤140 chars each)"),
		"metrics":     ArraySchema(metric, 0, itsMaxMetrics).WithDescription("0-3 result figures shown under the text"),
	}, nil).WithAdditionalProperties(false)

	overridesSchema := ObjectSchema(map[string]*Schema{
		"accent":          StringSchema(0).WithDescription("Accent for the eyebrow, metric values and rules (default accent1)").WithDefault("accent1"),
		"semantic_accent": semanticAccentSchema(),
		"image_side":      EnumSchema("left", "right").WithDescription("Which side the image sits on (default left)").WithDefault("left"),
		"image_width_pct": NumberSchema(30, 60).WithDescription("Image column width as a percentage of the grid (default 45)").WithDefault(45),
		"heading_size":    NumberSchema(14, 40).WithDescription("Heading font size in points (default 18)"),
		"body_size":       NumberSchema(12, 24).WithDescription("Body / bullet font size in points (default 14)"),
	}, nil).WithAdditionalProperties(false)

	return ObjectSchema(map[string]*Schema{
		"values":    valuesSchema,
		"overrides": overridesSchema,
	}, []string{"values"}).AsRoot().WithDescription("Image beside a text column (eyebrow, heading, body, bullets) with optional result metrics")
}

func (p *imageTextSplit) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(p, overrides, p.validate(values, overrides, cellOverrides))
}

func (p *imageTextSplit) validate(values, overrides any, cellOverrides map[int]any) error {
	v, err := valuesAs[ImageTextSplitValues]("image-text-split", values)
	if err != nil {
		return err
	}
	const name = "image-text-split"
	var errs []error

	if overrides != nil {
		ovr, ok := overrides.(*ImageTextSplitOverrides)
		if !ok {
			errs = append(errs, errWrongType[ImageTextSplitOverrides]("image-text-split", "overrides", overrides))
		} else {
			errs = append(errs, itsValidateOverrides(ovr)...)
		}
	}
	if v.Image != nil {
		if !v.Image.FocalPoint.Valid() {
			errs = append(errs, newValidationError(name, "image.focal_point", ErrCodeInvalidShape, "focal_point x and y must be finite fractions in [0,1]", nil))
		}
		if strings.TrimSpace(v.Image.Path) == "" && strings.TrimSpace(v.Image.URL) == "" {
			errs = append(errs, newValidationError(name, "image", ErrCodeRequired,
				"image-text-split: image needs a path or url (omit image to render a placeholder)", ProvideValueFix("image.path")))
		}
		if v.Image.Overlay != nil || v.Image.Text != nil {
			errs = append(errs, errUnknownKey(name, "image", "overlay/text", "path, url, alt, fit"))
		}
		if err := validatePhotoFit(name, "image", v.Image.Fit); err != nil {
			errs = append(errs, err)
		}
	}
	if strings.TrimSpace(v.Body) == "" && len(v.Bullets) == 0 {
		errs = append(errs, newValidationError(name, "body", ErrCodeRequired,
			"image-text-split: provide body text or at least one bullet (hint: an image with no narrative is a plain image slide)", ProvideValueFix("body")))
	}
	for _, f := range []struct {
		path string
		val  string
		max  int
	}{
		{"image_label", v.ImageLabel, itsLabelMax}, {"caption", v.Caption, itsCaptionMax},
		{"eyebrow", v.Eyebrow, itsEyebrowMax}, {"heading", v.Heading, itsHeadingMax}, {"body", v.Body, itsBodyMax},
	} {
		checkText(&errs, name, f.path, f.val, f.max, textOptional)
	}
	checkMaxItems(&errs, name, "bullets", itsMaxBullets, len(v.Bullets), "(hint: move detail to a second slide or use card-grid)")
	for i, b := range v.Bullets {
		path := fmt.Sprintf("bullets[%d]", i)
		checkText(&errs, name, path, b, itsBulletMax, textRequiredTrimmed)
	}
	errs = append(errs, itsValidateMetrics(v.Metrics)...)
	if len(cellOverrides) > 0 {
		errs = append(errs, newValidationError(name, "cell_overrides", ErrCodeUnknownKey,
			"image-text-split: cell_overrides are not supported (use overrides)", RemoveFieldFix("cell_overrides")))
	}
	return errors.Join(errs...)
}

func itsValidateOverrides(ovr *ImageTextSplitOverrides) []error {
	const name = "image-text-split"
	var errs []error
	if ovr.ImageSide != "" && ovr.ImageSide != "left" && ovr.ImageSide != "right" {
		errs = append(errs, newValidationError(name, "overrides.image_side", ErrCodeUnknownEnum,
			fmt.Sprintf("image-text-split: overrides.image_side must be left or right, got %q", ovr.ImageSide), UseOneOfFix("overrides.image_side", []string{"left", "right"})))
	}
	checkNonZeroRange(&errs, name, "overrides.image_width_pct", ovr.ImageWidthPct, 30, 60)
	return errs
}

func itsValidateMetrics(metrics []ImageTextSplitMetric) []error {
	const name = "image-text-split"
	var errs []error
	checkMaxItems(&errs, name, "metrics", itsMaxMetrics, len(metrics), "(hint: use kpi-Nup for more figures)")
	for i, m := range metrics {
		vp, lp := fmt.Sprintf("metrics[%d].value", i), fmt.Sprintf("metrics[%d].label", i)
		checkText(&errs, name, vp, m.Value, itsMetricValue, textRequiredTrimmed)
		checkText(&errs, name, lp, m.Label, itsMetricLabel, textRequiredTrimmed)
	}
	return errs
}

// itsLayout carries the resolved geometry of one expansion.
type itsLayout struct {
	imgPct, textPct float64
	imgW, textW     float64
	headingSize     float64
	bodySize        float64
	textPt          float64 // text block (eyebrow + heading + body + bullets)
	metricsPt       float64 // metric row (0 = none)
	compactMetrics  bool    // each metric on one line ("2 clearers migrated") so the text keeps its size
	captionPt       float64 // caption row under the image (0 = none)
	metricsUnder    bool    // the metric row sits under the picture, so the text has the whole height
	metricsInline   bool    // the figures are the text column's closing line
	heightPt        float64 // whole grid
}

func (p *imageTextSplit) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	v, ovr, err := expandTyped[ImageTextSplitValues, ImageTextSplitOverrides]("image-text-split", values, overrides)
	if err != nil {
		return nil, err
	}
	accent := ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent)
	areaW, areaH := sizingAreaPt(ctx)
	lay := itsMeasure(ctx, v, ovr, areaW, areaH)

	imageCell := itsImageColumn(ctx, v, lay, accent)
	textCell := itsTextColumn(ctx, v, lay, accent)
	cells := []*jsonschema.GridCellInput{imageCell, textCell}
	cols := []float64{lay.imgPct, lay.textPct}
	if ovr.ImageSide == "right" {
		cells = []*jsonschema.GridCellInput{textCell, imageCell}
		cols = []float64{lay.textPct, lay.imgPct}
	}
	colsJSON, _ := json.Marshal(cols)
	grid := &jsonschema.ShapeGridInput{
		Columns: json.RawMessage(colsJSON),
		ColGap:  ctx.Gap(itsColGapPt),
		Rows:    []jsonschema.GridRowInput{{MinHeight: lay.heightPt, MaxHeight: lay.heightPt, Cells: cells}},
	}
	return grid, nil
}

// itsMeasure resolves column widths, the type scale and the grid height.
// When the text column does not fit at the smallest type step, the image
// narrows (to 30%, unless image_width_pct pins it) so the text wraps to fewer
// lines on a template with a short or narrow content area.
func itsMeasure(ctx ExpandContext, v *ImageTextSplitValues, ovr *ImageTextSplitOverrides, areaW, areaH float64) itsLayout {
	pct := clampPct(ovr.ImageWidthPct, 45, 30, 60)
	lay, column := itsMeasureAt(ctx, v, ovr, areaW, areaH, pct)
	for ovr.ImageWidthPct <= 0 && column > areaH && pct > 30 {
		pct -= 5
		lay, column = itsMeasureAt(ctx, v, ovr, areaW, areaH, pct)
	}
	// The mirror: short text beside a default-width picture leaves a small
	// exhibit, so the picture takes the room the text does not need, 5 points
	// at a time up to 60%, while the text column stays no taller than the
	// picture column and both stay inside the content area
	// (go-slide-creator-bvo2w).
	for ovr.ImageWidthPct <= 0 && pct >= 45 && pct < 60 {
		next, nextColumn := itsMeasureAt(ctx, v, ovr, areaW, areaH, pct+5)
		// The text keeps its type step: no widening that costs it a size.
		if next.headingSize != lay.headingSize || next.bodySize != lay.bodySize || next.compactMetrics != lay.compactMetrics || nextColumn > areaH || nextColumn > itsImageColumnPt(ctx, next) || itsImageColumnPt(ctx, next) > areaH {
			break
		}
		pct, lay = pct+5, next
	}
	return lay
}

// itsImageColumnPt is the height the picture column asks for: the 4:3 frame
// at the image width, plus the caption row.
func itsImageColumnPt(ctx ExpandContext, lay itsLayout) float64 {
	h := lay.imgW * itsImageAspect
	if lay.captionPt > 0 {
		h += ctx.Gap(itsRowGapPt) + lay.captionPt
	}
	return h
}

// itsMeasureAt measures the layout at one image width, returning it with the
// text column's height.
func itsMeasureAt(ctx ExpandContext, v *ImageTextSplitValues, ovr *ImageTextSplitOverrides, areaW, areaH, imgPct float64) (itsLayout, float64) {
	lay := itsLayout{imgPct: imgPct}
	lay.textPct = 100 - lay.imgPct
	lay.imgW = (areaW - ctx.Gap(itsColGapPt)) * lay.imgPct / 100
	lay.textW = (areaW - ctx.Gap(itsColGapPt)) * lay.textPct / 100
	if len(v.Metrics) > 0 {
		lay.metricsPt = itsMetricValuePt*contentLineHeight + itsMetricLabelLines(ctx, v.Metrics, lay.textW-2*itsSubGridInsetPt, false)*itsMetricLabelPt*contentLineHeight + 2*defaultShapeInsetTBPt + sizingSafetyPt
	}
	if strings.TrimSpace(v.Caption) != "" {
		lay.captionPt = sizedBlockHeightPt(ctx, []sizedPara{{text: v.Caption, sizePt: scaleBodyPt}}, lay.imgW)
	}

	steps := [][2]float64{{scaleLeadPt, scaleSubheadPt}, {scaleLeadPt, scaleBodyPt}, {scaleSubheadPt, scaleBodyPt}}
	if ovr.HeadingSize > 0 || ovr.BodySize > 0 {
		steps = [][2]float64{{ResolveSize(ovr.HeadingSize, scaleLeadPt), ResolveSize(ovr.BodySize, scaleSubheadPt)}}
	}
	// With metrics the text sits in a nested grid, inset on every side; its
	// height is what the shape writer needs at that width, so the text row is
	// never written shrunk below the body floor (go-slide-creator-bzh34).
	textW := lay.textW
	if lay.metricsPt > 0 {
		textW -= 2 * itsSubGridInsetPt
	}
	var column float64
	for _, st := range steps {
		lay.headingSize, lay.bodySize = st[0], st[1]
		lay.textPt = math.Max(sizedBlockHeightPt(ctx, itsTextParas(v, st[0], st[1]), textW),
			writtenFitHeightPt(ctx.themeFonts(), itsTextJSON(ctx, v, lay, "accent1"), textW, 0))
		column = lay.textPt
		if lay.metricsPt > 0 {
			column += ctx.Gap(itsRowGapPt) + itsMetricRowPt(lay) + 2*itsSubGridInsetPt
		}
		if column <= areaH {
			break
		}
	}
	// Text that still does not fit at the smallest step would be stored
	// shrunk below the readable floor and the slide refused: the metrics drop
	// to one line each, value and label together, which frees the rows they
	// reserved without cutting any source (go-slide-creator-ptnuz).
	if column > areaH && lay.metricsPt > 0 {
		lay.compactMetrics = true
		lay.metricsPt = itsMetricLabelLines(ctx, v.Metrics, lay.textW-2*itsSubGridInsetPt, true)*itsMetricLabelPt*contentLineHeight + 2*defaultShapeInsetTBPt + sizingSafetyPt
		column = lay.textPt + ctx.Gap(itsRowGapPt) + itsMetricRowPt(lay) + 2*itsSubGridInsetPt
	}
	// An area too short for text over metrics puts the metrics under the
	// picture, which gives up their height (go-slide-creator-wuls3).
	// Not at the price of a picture cut to a strip: then the figures close the
	// text column as one line instead, where that fits
	// (go-slide-creator-qcxei).
	if column > areaH && lay.metricsPt > 0 && itsUnderPictureHeightPt(ctx, lay, areaH)*itsMaxPictureRatio < lay.imgW {
		inline := lay
		inline.metricsPt, inline.metricsInline = 0, true
		inline.textPt = math.Max(sizedBlockHeightPt(ctx, itsColumnParas(v, inline), inline.textW),
			writtenFitHeightPt(ctx.themeFonts(), itsTextJSON(ctx, v, inline, "accent1"), inline.textW, 0))
		if inline.textPt <= areaH {
			inline.heightPt = areaH
			return inline, inline.textPt
		}
	}
	if column > areaH && lay.textPt > 0 && lay.textPt <= areaH && lay.metricsPt > 0 {
		lay.metricsUnder = true
		lay.heightPt = areaH
		return lay, lay.textPt
	}
	imageColumn := itsImageColumnPt(ctx, lay)
	lay.heightPt = math.Min(math.Max(math.Max(column, imageColumn), areaH*itsMinFillPct/100), areaH)
	return lay, column
}

// itsMaxPictureRatio bounds the picture's width to height: wider than 3:1 it
// is a strip, not a picture.
const itsMaxPictureRatio = 3

// itsColumnParas is the text column's paragraphs, with the result figures as
// its closing line when they have no row of their own.
func itsColumnParas(v *ImageTextSplitValues, lay itsLayout) []sizedPara {
	paras := itsTextParas(v, lay.headingSize, lay.bodySize)
	if lay.metricsInline && len(v.Metrics) > 0 {
		figures := make([]string, len(v.Metrics))
		for i, m := range v.Metrics {
			figures[i] = "**" + m.Value + "** " + m.Label
		}
		paras = append(paras, sizedPara{text: strings.Join(figures, "   "), sizePt: lay.bodySize})
	}
	return paras
}

// itsUnderPictureHeightPt is the picture's height when the metric row (and
// caption) sit under it.
func itsUnderPictureHeightPt(ctx ExpandContext, lay itsLayout, areaH float64) float64 {
	h := areaH - itsMetricRowPt(lay) - ctx.Gap(itsRowGapPt)
	if lay.captionPt > 0 {
		h -= lay.captionPt + ctx.Gap(itsRowGapPt)
	}
	return h
}

// itsMetricLabelLines is the line count the longest metric label wraps to in
// its cell: a one-line label no longer reserves two, which cost the text
// column the few points that made it autofit below the readable floor
// (go-slide-creator-ptnuz).
func itsMetricLabelLines(ctx ExpandContext, metrics []ImageTextSplitMetric, rowW float64, withValue bool) float64 {
	cellW := (rowW - float64(len(metrics)-1)*ctx.Gap(12)) / float64(len(metrics))
	lines := 1
	for _, m := range metrics {
		text := m.Label
		if withValue {
			text = m.Value + " " + m.Label
		}
		lines = max(lines, paragraphLines(ctx, sizedPara{text: text, sizePt: itsMetricLabelPt, bold: withValue}, cellW))
	}
	return float64(lines)
}

// itsTextParas returns the measured paragraphs of the text column.
func itsTextParas(v *ImageTextSplitValues, headingSize, bodySize float64) []sizedPara {
	var paras []sizedPara
	if v.Eyebrow != "" {
		paras = append(paras, sizedPara{text: v.Eyebrow, sizePt: scaleBodyPt, bold: true, spaceAfterPt: 4})
	}
	if v.Heading != "" {
		paras = append(paras, sizedPara{text: v.Heading, sizePt: headingSize, bold: true, spaceAfterPt: 10})
	}
	if v.Body != "" {
		paras = append(paras, sizedPara{text: v.Body, sizePt: bodySize, spaceAfterPt: 8})
	}
	for _, b := range v.Bullets {
		paras = append(paras, sizedPara{text: b, sizePt: bodySize, spaceAfterPt: 6, bullet: true})
	}
	return paras
}

// itsImageColumn builds the image (or placeholder) cell, with the caption in
// a nested row underneath when present.
func itsImageColumn(ctx ExpandContext, v *ImageTextSplitValues, lay itsLayout, accent string) *jsonschema.GridCellInput {
	var picture *jsonschema.GridCellInput
	if v.Image != nil && (v.Image.Path != "" || v.Image.URL != "") {
		// Fit reaches the grid cell unchanged: cover (the default) for a
		// photograph, contain for a screenshot or exhibit whose header and
		// footer are part of the evidence (go-slide-creator-zifd3).
		img := &jsonschema.GridImageInput{Path: v.Image.Path, URL: v.Image.URL, Alt: v.Image.Alt, Fit: v.Image.Fit, FocalPoint: v.Image.FocalPoint}
		if strings.TrimSpace(img.Alt) == "" {
			img.Alt = firstNonEmpty(v.Caption, v.Heading, v.ImageLabel, "Image")
		}
		picture = &jsonschema.GridCellInput{Image: img}
	} else {
		// The slide never prints an authoring instruction (a raw field name
		// like "values.image.path" is wrong for a DeckSpec author and nonsense
		// to a client). The missing image is reported by validation instead
		// (go-slide-creator-zj4yq).
		paras := []textPara{
			{Content: "Image placeholder", Size: scaleSubheadPt, Bold: true, Color: inkOnLight(ctx, "dk2", 4.5), Align: "ctr"},
		}
		if label := strings.TrimSpace(v.ImageLabel); label != "" {
			paras[0].SpaceAfter = 4
			paras = append(paras, textPara{Content: label, Size: scaleBodyPt, Color: "dk1", Align: "ctr"})
		}
		textJSON := textBox{
			Paragraphs:    paras,
			Align:         "ctr",
			VerticalAlign: "ctr",
		}.json()
		picture = &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{
			Geometry: "rect",
			// A faint tint under the 20% "filled" threshold plus a dashed
			// border: reads as a wireframe slot, not an empty content block.
			Fill: fillTone{Color: "lt2", Alpha: 15}.fillJSON(),
			Line: json.RawMessage(`{"color":"dk2","width":1,"dash":"dash"}`),
			Text: textJSON,
		}}
	}
	if lay.captionPt <= 0 && !lay.metricsUnder {
		return picture
	}
	if lay.metricsUnder {
		rows := []jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{picture}}}
		if lay.captionPt > 0 {
			rows = append(rows, jsonschema.GridRowInput{MinHeight: lay.captionPt, MaxHeight: lay.captionPt, Cells: []*jsonschema.GridCellInput{itsCaption(v)}})
		}
		rows = append(rows, itsMetricRow(ctx, v, lay, accent))
		return &jsonschema.GridCellInput{Grid: &jsonschema.ShapeGridInput{
			Columns: json.RawMessage(`1`),
			RowGap:  ctx.Gap(itsRowGapPt),
			Rows:    rows,
		}}
	}
	caption := itsCaption(v)
	capPct := pctOf(lay.captionPt, lay.heightPt-ctx.Gap(itsRowGapPt))
	return &jsonschema.GridCellInput{Grid: &jsonschema.ShapeGridInput{
		Columns: json.RawMessage(`1`),
		RowGap:  ctx.Gap(itsRowGapPt),
		Rows: []jsonschema.GridRowInput{
			{Height: 100 - capPct, Cells: []*jsonschema.GridCellInput{picture}},
			{Height: capPct, Cells: []*jsonschema.GridCellInput{caption}},
		},
	}}
}

// itsCaption is the caption cell under the picture.
func itsCaption(v *ImageTextSplitValues) *jsonschema.GridCellInput {
	capJSON := textBox{
		Paragraphs:    []textPara{{Content: pptx.ConvertMarkdownEmphasis(v.Caption), Size: scaleBodyPt, Italic: true, Color: "dk1", Align: "l"}},
		Align:         "l",
		VerticalAlign: "t",
	}.json()
	return &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: noFill, Text: capJSON}}
}

// itsMetricRowPt is the metric row height: the metric cells plus the inset
// of the nested grid that lays them out.
func itsMetricRowPt(lay itsLayout) float64 {
	return lay.metricsPt + 2*itsSubGridInsetPt
}

// itsTextJSON is the text cell's body: eyebrow, heading, body and bullets.
func itsTextJSON(ctx ExpandContext, v *ImageTextSplitValues, lay itsLayout, accent string) json.RawMessage {
	var paras []textPara
	for _, sp := range itsColumnParas(v, lay) {
		para := textPara{Content: pptx.ConvertMarkdownEmphasis(sp.text), Size: sp.sizePt, Bold: sp.bold, Color: "dk1", Align: "l", SpaceAfter: sp.spaceAfterPt, Bullet: sp.bullet}
		switch {
		case v.Eyebrow != "" && len(paras) == 0:
			para.Color = inkOnLight(ctx, accent, 4.5)
		case sp.sizePt == lay.headingSize && sp.bold:
			para.Color = inkOnLight(ctx, "dk2", 4.5)
		}
		paras = append(paras, para)
	}
	if n := len(paras); n > 0 {
		paras[n-1].SpaceAfter = 0
	}
	return textOf("l", "t", paras...)
}

// itsTextColumn builds the text cell, stacking the metric row underneath
// (bottom-anchored) when metrics are present.
func itsTextColumn(ctx ExpandContext, v *ImageTextSplitValues, lay itsLayout, accent string) *jsonschema.GridCellInput {
	text := &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: noFill, Text: itsTextJSON(ctx, v, lay, accent)}}
	if lay.metricsPt <= 0 || lay.metricsUnder {
		return text
	}

	return &jsonschema.GridCellInput{Grid: &jsonschema.ShapeGridInput{
		Columns: json.RawMessage(`1`),
		RowGap:  ctx.Gap(itsRowGapPt),
		Rows: []jsonschema.GridRowInput{
			{Cells: []*jsonschema.GridCellInput{text}},
			itsMetricRow(ctx, v, lay, accent),
		},
	}}
}

// itsMetricRow is the row of metric cells, pinned in points so whatever shares
// its column takes the rest.
func itsMetricRow(ctx ExpandContext, v *ImageTextSplitValues, lay itsLayout, accent string) jsonschema.GridRowInput {
	valueInk := inkOnLight(ctx, accent, 3.0)
	metricCells := make([]*jsonschema.GridCellInput, 0, len(v.Metrics))
	for _, m := range v.Metrics {
		paras := []textPara{
			{Content: m.Value, Size: itsMetricValuePt, Bold: true, Color: valueInk, Align: "l"},
			{Content: pptx.ConvertMarkdownEmphasis(m.Label), Size: itsMetricLabelPt, Color: "dk1", Align: "l"},
		}
		if lay.compactMetrics {
			paras = []textPara{{Content: pptx.ConvertMarkdownEmphasis("**" + m.Value + "** " + m.Label), Size: itsMetricLabelPt, Color: "dk1", Align: "l"}}
		}
		mJSON := textBox{
			Paragraphs:    paras,
			Align:         "l",
			VerticalAlign: "t",
		}.json()
		metricCells = append(metricCells, &jsonschema.GridCellInput{
			Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: noFill, Text: mJSON},
		})
	}
	metricRowPt := itsMetricRowPt(lay)
	return jsonschema.GridRowInput{MinHeight: metricRowPt, MaxHeight: metricRowPt, Cells: []*jsonschema.GridCellInput{{Grid: &jsonschema.ShapeGridInput{
		Columns: json.RawMessage(fmt.Sprintf("%d", len(metricCells))),
		ColGap:  ctx.Gap(12),
		Rows:    []jsonschema.GridRowInput{{Cells: metricCells}},
	}}}}
}
