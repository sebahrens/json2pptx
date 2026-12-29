package core

import (
	"encoding/json"
	"errors"
	"fmt"
)

// RequestEnvelope is the top-level container for diagram generation requests.
// It specifies the diagram type, content, and styling options.
type RequestEnvelope struct {
	// Type identifies the diagram type (e.g., "bar_chart", "matrix_2x2").
	// Required.
	Type string `json:"type" yaml:"type"`

	// Title is the diagram title. Optional.
	Title string `json:"title,omitempty" yaml:"title,omitempty"`

	// Subtitle is displayed below the title. Optional.
	Subtitle string `json:"subtitle,omitempty" yaml:"subtitle,omitempty"`

	// Data contains the diagram-specific payload.
	// Structure varies by diagram type.
	Data map[string]any `json:"data" yaml:"data"`

	// Output specifies the desired output format and dimensions.
	Output OutputSpec `json:"output,omitempty" yaml:"output,omitempty"`

	// Style contains theming and appearance options.
	Style StyleSpec `json:"style,omitempty" yaml:"style,omitempty"`
}

// OutputSpec defines the output format and dimensions.
type OutputSpec struct {
	// Format is the output format: "svg" (default), "png", or "pdf".
	Format string `json:"format,omitempty" yaml:"format,omitempty"`

	// Width in pixels (for raster) or points (for vector).
	// Default: 800.
	Width int `json:"width,omitempty" yaml:"width,omitempty"`

	// Height in pixels (for raster) or points (for vector).
	// Default: 600.
	Height int `json:"height,omitempty" yaml:"height,omitempty"`

	// Scale is the resolution multiplier for raster output.
	// Default: 2.0 (2x resolution).
	Scale float64 `json:"scale,omitempty" yaml:"scale,omitempty"`

	// Preset is a named layout preset for sizing (e.g., "slide_16x9", "half_16x9").
	// When set, overrides Width/Height unless explicit dimensions are also provided.
	// See layoutPresetDimensions for available presets.
	Preset string `json:"preset,omitempty" yaml:"preset,omitempty"`

	// FitMode controls how content is scaled to fit within the output dimensions.
	// Values: "stretch" (default), "contain" (letterbox), "cover" (crop).
	// Auto-applied as "contain" for all charts; can be overridden with explicit "stretch".
	FitMode string `json:"fit_mode,omitempty" yaml:"fit_mode,omitempty"`

	// AspectRatio is the target aspect ratio (width/height) for the content.
	// When set to 0 (default), uses the source content's natural aspect ratio.
	// When FitMode is "contain" or "cover", this ratio is used for scaling calculations.
	// Example: 1.0 for square content, 1.777 for 16:9, 1.333 for 4:3.
	AspectRatio float64 `json:"aspect_ratio,omitempty" yaml:"aspect_ratio,omitempty"`

	// MaxPNGWidth caps the pixel width of rasterized PNG output.
	// When the output width (= Width × Scale × 4/3) would exceed this value,
	// the scale is reduced automatically. 0 means no cap.
	MaxPNGWidth int `json:"max_png_width,omitempty" yaml:"max_png_width,omitempty"`

	// StrictFit controls how chart/diagram fit findings affect generation.
	// Values: "off" (skip fit checks), "warn" (default; report findings but proceed),
	// "strict" (refuse generation if unfittable findings exist).
	// Severity promotion is applied via the promotion table in finding_codes.go.
	StrictFit string `json:"strict_fit,omitempty" yaml:"strict_fit,omitempty"`
}

// PaletteSpec specifies a color palette by name or by custom hex colors.
// It accepts either a string (built-in palette name like "vibrant") or an
// array of hex color strings (e.g., ["#336699", "#993366"]).
type PaletteSpec struct {
	// Name is the built-in palette name (e.g., "corporate", "vibrant", "muted", "monochrome").
	// Empty when Colors is set.
	Name string

	// Colors is a list of custom hex color strings.
	// Empty when Name is set.
	Colors []string
}

// IsZero returns true if neither a name nor colors are set.
func (p PaletteSpec) IsZero() bool {
	return p.Name == "" && len(p.Colors) == 0
}

// MarshalJSON encodes PaletteSpec as a string (when Name is set) or as an
// array of strings (when Colors is set).
func (p PaletteSpec) MarshalJSON() ([]byte, error) {
	if p.Name != "" {
		return json.Marshal(p.Name)
	}
	if len(p.Colors) > 0 {
		return json.Marshal(p.Colors)
	}
	return []byte("null"), nil
}

// UnmarshalJSON decodes a string or array of strings into PaletteSpec.
func (p *PaletteSpec) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || string(data) == "null" {
		return nil
	}
	// Try string first
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		p.Name = s
		return nil
	}
	// Try array of strings
	var arr []string
	if err := json.Unmarshal(data, &arr); err == nil {
		p.Colors = arr
		return nil
	}
	return fmt.Errorf("svggen: palette must be a string or array of strings")
}

// MarshalYAML encodes PaletteSpec for YAML output.
func (p PaletteSpec) MarshalYAML() (interface{}, error) {
	if p.Name != "" {
		return p.Name, nil
	}
	if len(p.Colors) > 0 {
		return p.Colors, nil
	}
	return nil, nil
}

// UnmarshalYAML decodes a string or array of strings from YAML into PaletteSpec.
func (p *PaletteSpec) UnmarshalYAML(unmarshal func(interface{}) error) error {
	// Try string first
	var s string
	if err := unmarshal(&s); err == nil {
		p.Name = s
		return nil
	}
	// Try array of strings
	var arr []string
	if err := unmarshal(&arr); err == nil {
		p.Colors = arr
		return nil
	}
	return fmt.Errorf("svggen: palette must be a string or array of strings")
}

// ThemeColorInput carries a single theme color from the PPTX template.
type ThemeColorInput struct {
	// Name is the theme color name (e.g., "accent1", "accent2", "dk1", "lt1").
	Name string `json:"name" yaml:"name"`

	// RGB is the hex color value (e.g., "#FF0000").
	RGB string `json:"rgb" yaml:"rgb"`
}

// SemanticAccentSpec maps meaning to a template theme color name (for example,
// positive: accent3). These names are resolved before chart-series reordering.
type SemanticAccentSpec struct {
	Positive string `json:"positive,omitempty" yaml:"positive,omitempty"`
	Negative string `json:"negative,omitempty" yaml:"negative,omitempty"`
	Neutral  string `json:"neutral,omitempty" yaml:"neutral,omitempty"`
}

// StyleSpec defines theming and appearance options.
type StyleSpec struct {
	// ViewingMode is supplied by the PPTX generator, not by chart JSON.
	// Projected slides need larger axis and value labels than dense reports.
	ViewingMode string `json:"-" yaml:"-"`
	// Placement dimensions are the physical PPTX box in points. They are not
	// author-facing SVG style: they let embedded diagrams size text for the
	// actual display size rather than an arbitrary SVG canvas/viewBox.
	PlacementWidthPt  float64 `json:"-" yaml:"-"`
	PlacementHeightPt float64 `json:"-" yaml:"-"`
	MinReadablePt     float64 `json:"-" yaml:"-"`
	// Palette is the color scheme name or custom colors.
	// Built-in palettes: "corporate", "vibrant", "muted", "monochrome".
	// Custom: array of hex colors ["#336699", "#993366", ...].
	Palette PaletteSpec `json:"palette,omitempty" yaml:"palette,omitempty"`

	// FontFamily is the primary font for text.
	// Default: "Arial".
	FontFamily string `json:"font_family,omitempty" yaml:"font_family,omitempty"`

	// Background is the background color.
	// Default: "transparent" for SVG, "white" for raster.
	Background string `json:"background,omitempty" yaml:"background,omitempty"`

	// Surface is the slide surface color (theme lt2).
	// Used for contrast calculations when the visible slide background
	// differs from Background (e.g. template_2's beige surface).
	Surface string `json:"surface,omitempty" yaml:"surface,omitempty"`

	// ThemeColors carries the raw theme color inputs from the PPTX template.
	// When set, StyleGuideFromSpec uses NewPaletteFromThemeColors to build
	// a full palette with semantic colors (Success, Warning, Error, etc.)
	// and text/background colors from the template theme—instead of only
	// carrying the 6 accent hex values.
	ThemeColors     []ThemeColorInput  `json:"theme_colors,omitempty" yaml:"theme_colors,omitempty"`
	SemanticAccents SemanticAccentSpec `json:"semantic_accents,omitempty" yaml:"semantic_accents,omitempty"`

	// DataPalette is an ordered list of hex colors for chart series rendering.
	// When set, these colors take priority over the accent color order from
	// ThemeColors, allowing templates to define an optimized series ordering
	// (e.g. maximizing perceptual distinctness between adjacent series).
	DataPalette []string `json:"data_palette,omitempty" yaml:"data_palette,omitempty"`

	// DataPaletteFixed marks DataPalette as a designed sequence (the tonal
	// series ladder) whose order must be kept: the renderer does not reorder
	// it for hue distance. Internal — set by the PPTX generator.
	DataPaletteFixed bool `json:"-" yaml:"-"`

	// HighlightColor ("#RRGGBB") is the fill of a chart's one emphasised
	// element (data.highlight, a waterfall's increases): the template's
	// primary fill, so a chart and the patterns of one deck emphasise in one
	// colour (go-slide-creator-2dy9q). Empty keeps the first series colour.
	// Internal — set by the PPTX generator.
	HighlightColor string `json:"-" yaml:"-"`

	// DataPaletteSwapped is set by the PPTX generator when it replaced a
	// declared DataPalette with the accent series palette because two neighbouring series
	// colours differ by less than MinSeriesDeltaE; DataPaletteSwapDistance holds
	// that smallest difference. Both feed the chart.palette_indistinguishable
	// finding. Internal.
	DataPaletteSwapped      bool    `json:"-" yaml:"-"`
	DataPaletteSwapDistance float64 `json:"-" yaml:"-"`

	// SeriesSlots gives each series of a multi-series chart the deck-wide
	// palette slot of its name, and SeriesSlotCount is how many slots the deck
	// uses: a series that recurs across charts keeps one colour wherever it
	// sits (go-slide-creator-th1xq). Set by the PPTX generator; ignored when
	// the chart carries its own colours.
	SeriesSlots     []int `json:"series_slots,omitempty" yaml:"series_slots,omitempty"`
	SeriesSlotCount int   `json:"series_slot_count,omitempty" yaml:"series_slot_count,omitempty"`

	// ShowLegend enables the legend display.
	ShowLegend bool `json:"show_legend,omitempty" yaml:"show_legend,omitempty"`

	// ShowValues enables value labels on data points.
	ShowValues bool `json:"show_values,omitempty" yaml:"show_values,omitempty"`

	// ShowValuesSet records that ShowValues was given explicitly (JSON
	// "show_values": false is otherwise indistinguishable from omitting it).
	// Charts whose default is labelled (bar / line / area with few points,
	// treemap) only drop their labels on an explicit false. Set by
	// UnmarshalJSON and by the json2pptx bridge.
	ShowValuesSet bool `json:"-" yaml:"-"`

	// Scale controls the value axis of bar and grouped_bar charts. Empty and
	// "linear" preserve bar lengths; "log" is an explicit opt-in.
	Scale string `json:"scale,omitempty" yaml:"scale,omitempty"`

	// ShowGrid enables background grid lines.
	ShowGrid bool `json:"show_grid,omitempty" yaml:"show_grid,omitempty"`

	// DisablePaletteEnforcement, when true, instructs StyleGuideFromSpec to skip
	// EnforceAccentContrast on the theme-derived palette. By default svggen mutates
	// accents that fail WCAG 3:1 contrast against Background or that have RGB
	// distance <55 from an adjacent accent, so that chart series stay legible.
	// That mutation diverges from the native OOXML pipeline, which emits raw
	// <a:schemeClr> values unchanged.
	//
	// Set this flag when palette parity with the native pipeline matters more
	// than chart-quality enforcement (e.g. when a shape_grid accent1 fill and an
	// svggen bar color must render with the same hex on the same slide).
	DisablePaletteEnforcement bool `json:"disable_palette_enforcement,omitempty" yaml:"disable_palette_enforcement,omitempty"`

	// RoleMap carries pre-resolved design-intent colors so diagrams can pick a
	// header / body fill without iterating accents and re-running WCAG checks.
	// Mirrors the native skill-info "color_roles" output (PrimaryFill,
	// SecondaryFill, BodyFill, BodyText, WhiteTextSafe) so an agent that gets
	// `color_roles` back from json2pptx skill-info can forward the same values
	// to svggen and have headers come out with the exact hex the native engine
	// would have chosen.
	//
	// When unset, StyleGuideFromSpec auto-derives the roles from ThemeColors
	// using the same white-contrast (≥3.0) heuristic as the native side.
	RoleMap RoleMapSpec `json:"role_map,omitempty" yaml:"role_map,omitempty"`

	// ChartStyle carries per-request overrides for the executive chart-style
	// tokens centralised in the json2pptx internal/tokens package. Nil means
	// "use the renderer default". Mirrors the json2pptx-side
	// ChartStyleOverrides shape so the override survives the StyleSpec
	// bridge.
	ChartStyle *ChartStyleOverrides `json:"chart_style,omitempty" yaml:"chart_style,omitempty"`

	// ValueFormat is the one number-format contract for a chart: it governs the
	// axis ticks, the data labels and any in-mark label alike. Nil means the
	// renderer picks a format from the data (see svggen.NewValueFormatter).
	//
	// It exists so one knob reaches both axis and labels: formatted separately,
	// one chart prints "1000 / 1200 / 1400" up the axis and "1,240 / 865 / 413"
	// on the bars (go-slide-creator-e2ck9).
	ValueFormat *ValueFormatSpec `json:"value_format,omitempty" yaml:"value_format,omitempty"`
}

// UnmarshalJSON decodes a StyleSpec and records whether show_values was
// present, so an explicit false can opt out of a labelled default.
func (s *StyleSpec) UnmarshalJSON(b []byte) error {
	type plain StyleSpec
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*s = StyleSpec(p)
	var probe struct {
		ShowValues *bool `json:"show_values"`
	}
	if err := json.Unmarshal(b, &probe); err == nil && probe.ShowValues != nil {
		s.ShowValuesSet = true
	}
	return nil
}

// MarshalJSON keeps an explicit "show_values": false on the wire, so a
// request round-trips and the render cache key tells it apart from an
// omitted switch.
func (s StyleSpec) MarshalJSON() ([]byte, error) {
	type plain StyleSpec
	if s.ShowValues || !s.ShowValuesSet {
		return json.Marshal(plain(s))
	}
	return json.Marshal(struct {
		plain
		ShowValues bool `json:"show_values"`
	}{plain: plain(s)})
}

// ValuesShown resolves the value-label switch against a chart's default:
// an explicit show_values wins, otherwise def applies.
func (s StyleSpec) ValuesShown(def bool) bool {
	if s.ShowValues {
		return true
	}
	if s.ShowValuesSet {
		return false
	}
	return def
}

// ValueFormatSpec is the agent-facing number format for a chart's values.
// Every field is optional; an empty spec means "the default, uniformly".
//
// Keep this struct in sync with internal/types.ValueFormatSpec on the json2pptx
// side; the chart_render bridge copies field-for-field.
type ValueFormatSpec struct {
	// Style selects the notation: "plain" (grouped digits, the default),
	// "compact" (1.2K / 3.4M / 5.6B / 7.8T), "percent" (units set by
	// InputScale), or "currency" (grouped digits with Prefix; "¤" plus a
	// finding when Prefix is omitted).
	Style string `json:"style,omitempty" yaml:"style,omitempty"`

	// Decimals fixes the number of decimal places. Nil lets the renderer pick:
	// enough to keep the labels distinct, capped at 2.
	Decimals *int `json:"decimals,omitempty" yaml:"decimals,omitempty"`

	// Prefix is written before the number ("€", "$"). Applied to ticks and
	// labels alike, which is the point.
	Prefix string `json:"prefix,omitempty" yaml:"prefix,omitempty"`

	// Suffix is written after the number ("bn", " units"). A percent style
	// already supplies "%", so a suffix there is additional.
	Suffix string `json:"suffix,omitempty" yaml:"suffix,omitempty"`

	// ThousandsSep groups the integer part in threes. Nil means the style's
	// default: on for plain and currency, off for compact and percent.
	ThousandsSep *bool `json:"thousands_sep,omitempty" yaml:"thousands_sep,omitempty"`

	// InputScale declares the units of the data for style "percent":
	// "fraction" (0.25 is 25%, 1.2 is 120%), "percentage_points" (0.25 is
	// 0.25%, 25 is 25%) or "auto" / empty (fractions when every value is
	// within [-1, 1], percentage points otherwise; auto reports
	// chart.percent_scale_ambiguous either way). It applies to the ticks, the
	// data labels and any in-mark label alike, and is rejected with any other
	// style (go-slide-creator-b7qqg.22).
	InputScale string `json:"input_scale,omitempty" yaml:"input_scale,omitempty"`
}

// Percent input scales accepted by ValueFormatSpec.InputScale.
const (
	InputScaleAuto             = "auto"
	InputScaleFraction         = "fraction"
	InputScalePercentagePoints = "percentage_points"
)

// IsZero reports whether the spec asks for nothing.
func (v *ValueFormatSpec) IsZero() bool {
	return v == nil || (v.Style == "" && v.Decimals == nil && v.Prefix == "" &&
		v.Suffix == "" && v.ThousandsSep == nil && v.InputScale == "")
}

// ChartStyleOverrides carries per-request opt-ins/opt-outs that flip an
// executive chart-style default for a single render. The fields are pointers
// so a missing override is distinguishable from an explicit false.
//
// Keep this struct in sync with internal/types.ChartStyleOverrides on the
// json2pptx side; the chart_render bridge copies field-for-field.
type ChartStyleOverrides struct {
	// ShowVerticalGridlines forces vertical gridlines on or off for
	// Cartesian charts. Renderer default is suppressed (horizontal-only).
	ShowVerticalGridlines *bool `json:"show_vertical_gridlines,omitempty" yaml:"show_vertical_gridlines,omitempty"`

	// ShowSingleSeriesLegend forces the legend to render (or stay
	// suppressed) on charts with one series. Renderer default suppresses
	// the legend because the title already names the series.
	ShowSingleSeriesLegend *bool `json:"show_single_series_legend,omitempty" yaml:"show_single_series_legend,omitempty"`
}

// RoleMapSpec carries design-intent colors as hex strings. Empty fields mean
// "fall back to the palette's auto-derived role" — partial maps are honored.
type RoleMapSpec struct {
	// PrimaryFill is the dark accent used for headers; white text must be readable on it.
	PrimaryFill string `json:"primary_fill,omitempty" yaml:"primary_fill,omitempty"`

	// SecondaryFill is the second accent used for headers; white text must be readable on it.
	SecondaryFill string `json:"secondary_fill,omitempty" yaml:"secondary_fill,omitempty"`

	// BodyFill is the light fill used for body/card cells.
	BodyFill string `json:"body_fill,omitempty" yaml:"body_fill,omitempty"`

	// BodyText is the dark text color used on light backgrounds.
	BodyText string `json:"body_text,omitempty" yaml:"body_text,omitempty"`

	// WhiteTextSafe lists every accent (in template accent1..accent6 order) that
	// passes the WCAG AA large-text 3.0 contrast threshold against white.
	WhiteTextSafe []string `json:"white_text_safe,omitempty" yaml:"white_text_safe,omitempty"`
}

// IsZero returns true when no role hint was provided.
func (r RoleMapSpec) IsZero() bool {
	return r.PrimaryFill == "" && r.SecondaryFill == "" &&
		r.BodyFill == "" && r.BodyText == "" && len(r.WhiteTextSafe) == 0
}

// Validate checks that the RequestEnvelope has required fields.
func (r *RequestEnvelope) Validate() error {
	if r.Type == "" {
		return errors.New("svggen: type is required")
	}
	if r.Data == nil {
		return errors.New("svggen: data is required")
	}
	return nil
}

// SVGDocument represents a rendered SVG document.
type SVGDocument struct {
	// Content is the raw SVG XML content.
	Content []byte

	// Width is the document width in CSS pixels (matching the SVG viewport).
	Width float64

	// Height is the document height in CSS pixels (matching the SVG viewport).
	Height float64

	// ViewBox is the SVG viewBox attribute value.
	ViewBox string

	// FitMode indicates how the content was fit into the container.
	// Empty string or "stretch" means no fit mode was applied.
	FitMode string

	// ContainerWidth is the original container width before fit mode was applied.
	// Only set when FitMode is "contain" or "cover".
	ContainerWidth float64

	// ContainerHeight is the original container height before fit mode was applied.
	// Only set when FitMode is "contain" or "cover".
	ContainerHeight float64

	// OffsetX is the horizontal offset to center the content in the container.
	// Only set when FitMode is "contain" or "cover".
	OffsetX float64

	// OffsetY is the vertical offset to center the content in the container.
	// Only set when FitMode is "contain" or "cover".
	OffsetY float64
}

// String returns the SVG content as a string.
func (d *SVGDocument) String() string {
	return string(d.Content)
}

// Bytes returns the SVG content as bytes.
func (d *SVGDocument) Bytes() []byte {
	return d.Content
}

// RenderResult contains the output of a render operation.
type RenderResult struct {
	// SVG is the rendered SVG document (if format is "svg").
	SVG *SVGDocument

	// PNG is the rendered PNG bytes (if format is "png").
	PNG []byte

	// PDF is the rendered PDF bytes (if format is "pdf").
	PDF []byte

	// Format is the actual output format used.
	Format string

	// Width is the output width.
	Width int

	// Height is the output height.
	Height int
}

// RenderOutput wraps RenderResult with an optional Findings slice.
// Callers that want structured findings opt into this type via
// RenderMultiFormatWithFindings; the existing RenderResult-returning
// functions remain unchanged.
type RenderOutput struct {
	*RenderResult

	// Findings contains structured render-time findings (e.g. clamped values,
	// capacity limits, label truncation). Always non-nil (empty slice when
	// no findings). Each Finding carries a severity and optional fix suggestion.
	Findings []Finding
}

// ParseRequest parses a JSON request into a RequestEnvelope.
func ParseRequest(data []byte) (*RequestEnvelope, error) {
	var req RequestEnvelope
	if err := json.Unmarshal(data, &req); err != nil {
		return nil, fmt.Errorf("svggen: invalid JSON: %w", err)
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	return &req, nil
}
