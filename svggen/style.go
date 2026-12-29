package svggen

import (
	"fmt"
	"math"
	"strings"
)

// Default theme color hex values used when a PPTX theme cannot be parsed.
// These constants are the single source of truth for the fallback palette
// across both svggen.DefaultPalette and the native OOXML theme fallback in
// internal/template, so a parse failure on either side lands on identical
// hex values. The accent colors follow the Tableau 10 palette.
const (
	DefaultThemeDK1Hex     = "#000000"
	DefaultThemeLT1Hex     = "#FFFFFF"
	DefaultThemeDK2Hex     = "#212529"
	DefaultThemeLT2Hex     = "#F8F9FA"
	DefaultThemeAccent1Hex = "#4E79A7" // Blue
	DefaultThemeAccent2Hex = "#F28E2B" // Orange
	DefaultThemeAccent3Hex = "#E15759" // Red
	DefaultThemeAccent4Hex = "#76B7B2" // Teal
	DefaultThemeAccent5Hex = "#59A14F" // Green
	DefaultThemeAccent6Hex = "#EDC948" // Yellow
	// DefaultThemeAccent7Hex is the seventh Tableau-10 accent (Purple).
	// Charts that need more than 6 series fall back to this before extending
	// further. Not part of the 6-slot OOXML accent map but kept here so
	// chart factory defaults stop hard-coding the literal.
	DefaultThemeAccent7Hex = "#B07AA1" // Purple

	// Neutral fallbacks used by chart and diagram defaults. Centralised here
	// so factory configs (gantt, timeline, axes, legend, matrix2x2, etc.) can
	// reference DefaultTheme*Hex instead of repeating literal hex values.
	DefaultThemeBorderHex        = "#DEE2E6" // Subtle border / divider gray
	DefaultThemeTextSecondaryHex = "#495057" // Secondary text gray
	DefaultThemeTextMutedHex     = "#6C757D" // Muted text / connector gray
	DefaultThemeChartGridHex     = "#E0E0E0" // Chart grid / axis line gray
	DefaultThemeTimeGridHex      = "#E5E5E5" // Timeline / gantt grid gray
	DefaultThemeDependencyHex    = "#666666" // Mid-gray for dependency / arrow strokes
	DefaultThemeSwimlaneBgHex    = "#F8F8F8" // Off-white swimlane background
)

// StyleGuide provides a centralized design system for consulting-grade SVG output.
// It defines palettes, typography, spacing, and stroke configurations that ensure
// visual consistency across all diagram types.
type StyleGuide struct {
	// Palette defines the color scheme.
	Palette *Palette

	// Typography defines font settings.
	Typography *Typography

	// Spacing defines the spacing scale.
	Spacing *Spacing

	// Strokes defines stroke configurations.
	Strokes *Strokes
}

// DefaultStyleGuide returns the default style guide with consulting-grade settings.
func DefaultStyleGuide() *StyleGuide {
	return &StyleGuide{
		Palette:    DefaultPalette(),
		Typography: DefaultTypography(),
		Spacing:    DefaultSpacing(),
		Strokes:    DefaultStrokes(),
	}
}

// Clone creates a deep copy of the style guide.
func (s *StyleGuide) Clone() *StyleGuide {
	return &StyleGuide{
		Palette:    s.Palette.Clone(),
		Typography: s.Typography.Clone(),
		Spacing:    s.Spacing.Clone(),
		Strokes:    s.Strokes.Clone(),
	}
}

// =============================================================================
// Palette
// =============================================================================

// Palette defines a color scheme for diagrams.
type Palette struct {
	// Name is the palette identifier.
	Name string

	// Primary colors for main content.
	Primary   Color
	Secondary Color

	// Accent colors for highlights and emphasis.
	Accent1 Color
	Accent2 Color
	Accent3 Color
	Accent4 Color
	Accent5 Color
	Accent6 Color
	// Highlight is the fill of the one emphasised element when the caller
	// names it (StyleSpec.HighlightColor); zero means none. Read it through
	// EmphasisOr.
	Highlight Color
	// ExtraAccents preserves explicitly authored series colors beyond the six
	// theme slots. Theme-derived palettes leave it empty.
	ExtraAccents []Color

	// SeriesFixed marks the accent slots as a designed series sequence (the
	// accent series palette, go-slide-creator-7bsbd): its neighbours are separated by
	// luminance, so automatic series colours take it in order instead of
	// reordering it for hue distance.
	SeriesFixed bool

	// SeriesAvoid lists the accents a template names as semantic positive /
	// negative (green / red). Automatic series colours defer them behind
	// every other usable colour, so "EMEA" is not painted the alert red
	// (go-slide-creator-orqni). Explicit author colours are unaffected.
	SeriesAvoid []Color

	// Semantic colors.
	Success Color
	Warning Color
	Error   Color
	Info    Color

	// Neutral colors for backgrounds and text.
	Background    Color
	Surface       Color
	Border        Color
	TextPrimary   Color
	TextSecondary Color
	TextMuted     Color

	// Roles maps design intent to concrete colors, mirroring the native
	// json2pptx skill-info "color_roles" output. Diagrams that need a
	// header / body fill should consult Roles before iterating Accent1..6
	// so svggen output stays aligned with what the native engine would pick.
	Roles RoleMap
}

// RoleMap exposes design-intent colors a diagram can pick without manually
// iterating accents and re-running WCAG checks. Populated from theme colors
// in NewPaletteFromThemeColors using the same white-contrast heuristic as
// the native skill_info.buildColorRoles, or overridden via StyleSpec.RoleMap.
type RoleMap struct {
	// PrimaryFill is the dark accent for headers (white text safe).
	PrimaryFill Color

	// SecondaryFill is the second accent for headers (white text safe).
	SecondaryFill Color

	// BodyFill is the light fill for body / card cells.
	BodyFill Color

	// BodyText is the dark text color used on light backgrounds.
	BodyText Color

	// WhiteTextSafe lists every accent (in accent1..accent6 order) that passes
	// WCAG AA large-text contrast (≥3.0) against white. Empty when no accent
	// qualifies (rare; would only happen on a very light palette).
	WhiteTextSafe []Color
}

// IsZero returns true when none of the role colors were populated. Useful so
// callers can detect "no roles available" without comparing each field.
func (r RoleMap) IsZero() bool {
	zero := Color{}
	return r.PrimaryFill == zero && r.SecondaryFill == zero &&
		r.BodyFill == zero && r.BodyText == zero && len(r.WhiteTextSafe) == 0
}

// Color represents an RGBA color.
type Color struct {
	R, G, B uint8
	A       float64 // 0.0 to 1.0
}

// Hex returns the color as a hex string (#RRGGBB or #RRGGBBAA).
func (c Color) Hex() string {
	if c.A < 1.0 {
		return fmt.Sprintf("#%02X%02X%02X%02X", c.R, c.G, c.B, uint8(c.A*255))
	}
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// RGBA returns the color as RGBA values (0-255, 0-255, 0-255, 0-1).
func (c Color) RGBA() (uint8, uint8, uint8, float64) {
	return c.R, c.G, c.B, c.A
}

// WithAlpha returns a copy of the color with the specified alpha.
func (c Color) WithAlpha(a float64) Color {
	return Color{R: c.R, G: c.G, B: c.B, A: a}
}

// ParseColor parses a hex color string into a Color.
// Supports formats: #RGB, #RGBA, #RRGGBB, #RRGGBBAA.
func ParseColor(hex string) (Color, error) {
	hex = strings.TrimPrefix(hex, "#")

	var r, g, b uint8
	a := 1.0

	switch len(hex) {
	case 3: // #RGB
		if _, err := fmt.Sscanf(hex, "%1x%1x%1x", &r, &g, &b); err != nil {
			return Color{}, fmt.Errorf("invalid color format: %s", hex)
		}
		r = r * 17 // Expand to 0-255
		g = g * 17
		b = b * 17
	case 4: // #RGBA
		var aInt uint8
		if _, err := fmt.Sscanf(hex, "%1x%1x%1x%1x", &r, &g, &b, &aInt); err != nil {
			return Color{}, fmt.Errorf("invalid color format: %s", hex)
		}
		r = r * 17
		g = g * 17
		b = b * 17
		a = float64(aInt*17) / 255.0
	case 6: // #RRGGBB
		if _, err := fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b); err != nil {
			return Color{}, fmt.Errorf("invalid color format: %s", hex)
		}
	case 8: // #RRGGBBAA
		var aInt uint8
		if _, err := fmt.Sscanf(hex, "%02x%02x%02x%02x", &r, &g, &b, &aInt); err != nil {
			return Color{}, fmt.Errorf("invalid color format: %s", hex)
		}
		a = float64(aInt) / 255.0
	default:
		return Color{}, fmt.Errorf("invalid color length: %d", len(hex))
	}

	return Color{R: r, G: g, B: b, A: a}, nil
}

// MustParseColor parses a hex color string, panicking on error.
func MustParseColor(hex string) Color {
	c, err := ParseColor(hex)
	if err != nil {
		panic(err)
	}
	return c
}

// AccentColors returns the accent colors as a slice.
func (p *Palette) AccentColors() []Color {
	colors := []Color{p.Accent1, p.Accent2, p.Accent3, p.Accent4, p.Accent5, p.Accent6}
	return append(colors, p.ExtraAccents...)
}

// AccentColor returns the accent color at the specified index (wrapping if needed).
func (p *Palette) AccentColor(index int) Color {
	accents := p.AccentColors()
	return accents[index%len(accents)]
}

// EmphasisOr is the fill of the one emphasised element: the palette's Highlight
// when the caller set one, else fallback.
func (p *Palette) EmphasisOr(fallback Color) Color {
	if p == nil || p.Highlight == (Color{}) {
		return fallback
	}
	return p.Highlight
}

// Clone creates a copy of the palette.
func (p *Palette) Clone() *Palette {
	if p == nil {
		return nil
	}
	cp := *p
	cp.ExtraAccents = append([]Color(nil), p.ExtraAccents...)
	cp.SeriesAvoid = append([]Color(nil), p.SeriesAvoid...)
	return &cp
}

// Built-in palettes.

// DefaultPalette returns the default consulting palette based on Tableau 10.
// Accent and base colors are sourced from the DefaultTheme* constants so the
// native OOXML fallback and svggen agree on hex values when a theme fails to parse.
func DefaultPalette() *Palette {
	return &Palette{
		Name:      "corporate",
		Primary:   MustParseColor(DefaultThemeAccent1Hex),
		Secondary: MustParseColor(DefaultThemeAccent5Hex),

		Accent1: MustParseColor(DefaultThemeAccent1Hex), // Blue
		Accent2: MustParseColor(DefaultThemeAccent2Hex), // Orange
		Accent3: MustParseColor(DefaultThemeAccent3Hex), // Red
		Accent4: MustParseColor(DefaultThemeAccent4Hex), // Teal
		Accent5: MustParseColor(DefaultThemeAccent5Hex), // Green
		Accent6: MustParseColor(DefaultThemeAccent6Hex), // Yellow

		Success: MustParseColor(DefaultThemeAccent5Hex),
		Warning: MustParseColor(DefaultThemeAccent2Hex),
		Error:   MustParseColor(DefaultThemeAccent3Hex),
		Info:    MustParseColor(DefaultThemeAccent1Hex),

		Background:    MustParseColor(DefaultThemeLT1Hex),
		Surface:       MustParseColor(DefaultThemeLT2Hex),
		Border:        MustParseColor(DefaultThemeBorderHex),
		TextPrimary:   MustParseColor(DefaultThemeDK2Hex),
		TextSecondary: MustParseColor(DefaultThemeTextSecondaryHex),
		TextMuted:     MustParseColor(DefaultThemeTextMutedHex),
	}
}

// VibrantPalette returns a vibrant, contemporary color palette.
func VibrantPalette() *Palette {
	return &Palette{
		Name:      "vibrant",
		Primary:   MustParseColor("#FF6B6B"),
		Secondary: MustParseColor("#4ECDC4"),

		Accent1: MustParseColor("#FF6B6B"), // Coral
		Accent2: MustParseColor("#4ECDC4"), // Turquoise
		Accent3: MustParseColor("#45B7D1"), // Sky Blue
		Accent4: MustParseColor("#96CEB4"), // Sage
		Accent5: MustParseColor("#FFEAA7"), // Yellow
		Accent6: MustParseColor("#DDA0DD"), // Plum

		Success: MustParseColor("#96CEB4"),
		Warning: MustParseColor("#FFEAA7"),
		Error:   MustParseColor("#FF6B6B"),
		Info:    MustParseColor("#45B7D1"),

		Background:    MustParseColor("#FFFFFF"),
		Surface:       MustParseColor("#F7F9FC"),
		Border:        MustParseColor("#E1E8ED"),
		TextPrimary:   MustParseColor("#2C3E50"),
		TextSecondary: MustParseColor("#7F8C8D"),
		TextMuted:     MustParseColor("#BDC3C7"),
	}
}

// MutedPalette returns a subtle, muted color palette.
func MutedPalette() *Palette {
	return &Palette{
		Name:      "muted",
		Primary:   MustParseColor("#8B9DC3"),
		Secondary: MustParseColor("#9DC3C2"),

		Accent1: MustParseColor("#8B9DC3"), // Soft Blue
		Accent2: MustParseColor("#9DC3C2"), // Soft Teal
		Accent3: MustParseColor("#C3B299"), // Soft Tan
		Accent4: MustParseColor("#C9A9A6"), // Dusty Rose
		Accent5: MustParseColor("#A6C9B5"), // Sage
		Accent6: MustParseColor("#B5A6C9"), // Lavender

		Success: MustParseColor("#A6C9B5"),
		Warning: MustParseColor("#C3B299"),
		Error:   MustParseColor("#C9A9A6"),
		Info:    MustParseColor("#8B9DC3"),

		Background:    MustParseColor("#FAFAFA"),
		Surface:       MustParseColor("#F0F0F0"),
		Border:        MustParseColor("#D0D0D0"),
		TextPrimary:   MustParseColor("#3C3C3C"),
		TextSecondary: MustParseColor("#6B6B6B"),
		TextMuted:     MustParseColor("#9B9B9B"),
	}
}

// MonochromePalette returns a grayscale palette.
func MonochromePalette() *Palette {
	return &Palette{
		Name:      "monochrome",
		Primary:   MustParseColor("#333333"),
		Secondary: MustParseColor("#666666"),

		Accent1: MustParseColor("#1A1A1A"),
		Accent2: MustParseColor("#333333"),
		Accent3: MustParseColor("#4D4D4D"),
		Accent4: MustParseColor("#666666"),
		Accent5: MustParseColor("#808080"),
		Accent6: MustParseColor("#999999"),

		Success: MustParseColor("#4D4D4D"),
		Warning: MustParseColor("#808080"),
		Error:   MustParseColor("#333333"),
		Info:    MustParseColor("#666666"),

		Background:    MustParseColor("#FFFFFF"),
		Surface:       MustParseColor("#F5F5F5"),
		Border:        MustParseColor("#CCCCCC"),
		TextPrimary:   MustParseColor("#1A1A1A"),
		TextSecondary: MustParseColor("#4D4D4D"),
		TextMuted:     MustParseColor("#808080"),
	}
}

// ColorblindSafePalette returns a palette optimized for color-vision deficiency.
// Based on the Wong (2011) palette, widely used in scientific publishing.
func ColorblindSafePalette() *Palette {
	return &Palette{
		Name:      "colorblind-safe",
		Primary:   MustParseColor("#0072B2"), // Blue
		Secondary: MustParseColor("#009E73"), // Bluish green

		Accent1: MustParseColor("#0072B2"), // Blue
		Accent2: MustParseColor("#E69F00"), // Orange
		Accent3: MustParseColor("#009E73"), // Bluish green
		Accent4: MustParseColor("#CC79A7"), // Reddish purple
		Accent5: MustParseColor("#D55E00"), // Vermillion
		Accent6: MustParseColor("#56B4E9"), // Sky blue

		Success: MustParseColor("#009E73"),
		Warning: MustParseColor("#E69F00"),
		Error:   MustParseColor("#D55E00"),
		Info:    MustParseColor("#0072B2"),

		Background:    MustParseColor("#FFFFFF"),
		Surface:       MustParseColor("#F8F9FA"),
		Border:        MustParseColor("#DEE2E6"),
		TextPrimary:   MustParseColor("#212529"),
		TextSecondary: MustParseColor("#495057"),
		TextMuted:     MustParseColor("#6C757D"),
	}
}

// GetPaletteByName returns a palette by name.
func GetPaletteByName(name string) *Palette {
	switch strings.ToLower(name) {
	case "corporate", "default":
		return DefaultPalette()
	case "vibrant":
		return VibrantPalette()
	case "muted":
		return MutedPalette()
	case "monochrome", "grayscale":
		return MonochromePalette()
	case "colorblind-safe", "colorblind", "cb-safe":
		return ColorblindSafePalette()
	default:
		return DefaultPalette()
	}
}

// =============================================================================
// Typography
// =============================================================================

// Typography defines font settings for diagrams.
type Typography struct {
	// FontFamily is the primary font family.
	FontFamily string

	// FallbackFonts are fallback font families.
	FallbackFonts []string

	// Size scale in points.
	SizeTitle    float64 // Title text
	SizeSubtitle float64 // Subtitle text
	SizeHeading  float64 // Section headings
	SizeBody     float64 // Body text
	SizeSmall    float64 // Small labels
	SizeCaption  float64 // Captions and footnotes

	// Weight definitions.
	WeightNormal int
	WeightMedium int
	WeightBold   int

	// Line height multiplier.
	LineHeight float64

	// ReadableFloor is the smallest size any text of the chart may take when
	// the viewing mode sets one (12pt in live-presentation mode, see
	// applySmallTextFloor); zero means the role floors alone apply. Renderers
	// that size a label themselves (data labels, treemap and funnel text)
	// clamp to it, so no label on a presented slide is smaller than the body
	// text of the patterns beside it (go-slide-creator-9nk6a).
	ReadableFloor float64
}

// FontStack returns the font family with fallbacks as CSS-style string.
func (t *Typography) FontStack() string {
	fonts := append([]string{t.FontFamily}, t.FallbackFonts...)
	return strings.Join(fonts, ", ")
}

// Clone creates a copy of the typography settings.
func (t *Typography) Clone() *Typography {
	if t == nil {
		return nil
	}
	cp := *t
	cp.FallbackFonts = make([]string, len(t.FallbackFonts))
	copy(cp.FallbackFonts, t.FallbackFonts)
	return &cp
}

// Default reference dimensions for font scaling.
// Font sizes are designed for these dimensions.
const (
	ReferenceWidth  = 800.0
	ReferenceHeight = 600.0
)

// wholeSizes rounds every role down to a whole point, so layout arithmetic
// uses the sizes the text is drawn at.
func (t *Typography) wholeSizes() {
	for _, size := range []*float64{&t.SizeTitle, &t.SizeSubtitle, &t.SizeHeading, &t.SizeBody, &t.SizeSmall, &t.SizeCaption} {
		*size = wholeFontSize(*size)
	}
}

// ScaleForDimensions returns a copy of the typography with font sizes scaled
// for the given output dimensions. The scaling is based on the geometric mean
// of width and height ratios relative to the reference dimensions (800x600).
//
// This ensures that fonts remain proportionally sized across different canvas
// sizes. For example, a 1600x1200 canvas (2x in both dimensions) will have
// 2x larger fonts, maintaining readability at the larger size.
func (t *Typography) ScaleForDimensions(width, height float64) *Typography {
	if t == nil {
		return nil
	}

	// Calculate scaling factor based on geometric mean of dimension ratios.
	// This provides balanced scaling when width and height scale differently.
	widthRatio := width / ReferenceWidth
	heightRatio := height / ReferenceHeight

	// Use geometric mean for balanced scaling
	// sqrt(widthRatio * heightRatio) gives a scale factor that's fair to both dimensions
	// This avoids underscaling that occurs with min() on wide/tall canvases.
	scale := 1.0
	if widthRatio > 0 && heightRatio > 0 {
		scale = math.Sqrt(widthRatio * heightRatio)
	}

	// Clamp scale to reasonable bounds to avoid extreme sizes
	// Minimum 0.5x (for very small canvases) to 5.0x (for high-res outputs)
	if scale < 0.5 {
		scale = 0.5
	} else if scale > 5.0 {
		scale = 5.0
	}

	// Clone and scale all font sizes
	cp := t.Clone()
	cp.SizeTitle = t.SizeTitle * scale
	cp.SizeSubtitle = t.SizeSubtitle * scale
	cp.SizeHeading = t.SizeHeading * scale
	cp.SizeBody = t.SizeBody * scale
	cp.SizeSmall = t.SizeSmall * scale
	cp.SizeCaption = t.SizeCaption * scale

	// Enforce minimum and maximum font sizes for presentation scale.
	// Floors prevent text from becoming illegible on small canvases; caps
	// prevent oversized text on large canvases. Both are steps of the slide
	// type scale (type_roles.go): body text floors at the 11pt dense-body
	// step, labels and captions at the 10pt caption step, and each role caps
	// at the next display step above its reference size.
	const (
		minTitle    = ChartTitleMinPt // Chart titles stay on the slide subhead step
		minSubtitle = ChartTextMinPt  // Subtitles/section headers
		minHeading  = ChartTextMinPt  // Legend text, section headings
		minBody     = ChartTextMinPt  // Pie/donut outside labels, axis titles
		minSmall    = ChartLabelMinPt // Axis tick labels, value labels
		minCaption  = ChartLabelMinPt // Diagram badges, footnotes — 10pt floor for presentation readability

		maxTitle    = ChartTitleMaxPt
		maxSubtitle = ChartSubtitleMaxPt
		maxHeading  = ChartHeadingMaxPt
		maxBody     = ChartBodyMaxPt
		maxSmall    = ChartLabelMaxPt
		maxCaption  = ChartCaptionMaxPt
	)
	cp.SizeTitle = clampF(cp.SizeTitle, minTitle, maxTitle)
	cp.SizeSubtitle = clampF(cp.SizeSubtitle, minSubtitle, maxSubtitle)
	cp.SizeHeading = clampF(cp.SizeHeading, minHeading, maxHeading)
	cp.SizeBody = clampF(cp.SizeBody, minBody, maxBody)
	cp.SizeSmall = clampF(cp.SizeSmall, minSmall, maxSmall)
	cp.SizeCaption = clampF(cp.SizeCaption, minCaption, maxCaption)
	cp.wholeSizes()

	return cp
}

// DefaultTypography returns consulting-grade typography settings.
// Font sizes are in points and represent the actual rendered size in PPTX
// placeholders. The reference canvas is 800x600pt; ScaleForDimensions adjusts
// sizes for other canvas dimensions with floor/cap enforcement.
func DefaultTypography() *Typography {
	return &Typography{
		FontFamily:    "Arial",
		FallbackFonts: []string{"Helvetica", "sans-serif"},

		SizeTitle:    ChartTitlePt,
		SizeSubtitle: ChartSubtitlePt,
		SizeHeading:  ChartHeadingPt,
		SizeBody:     ChartBodyPt,
		SizeSmall:    ChartLabelPt,
		SizeCaption:  ChartCaptionPt,

		WeightNormal: 400,
		WeightMedium: 500,
		WeightBold:   700,

		LineHeight: 1.4,
	}
}

// CompactTypography returns smaller typography for dense diagrams: the
// compact chart tier (see compactChartSizes), on the slide type scale.
func CompactTypography() *Typography {
	return &Typography{
		FontFamily:    "Arial",
		FallbackFonts: []string{"Helvetica", "sans-serif"},

		SizeTitle:    compactChartSizes.SizeTitle,
		SizeSubtitle: compactChartSizes.SizeSubtitle,
		SizeHeading:  compactChartSizes.SizeHeading,
		SizeBody:     compactChartSizes.SizeBody,
		SizeSmall:    compactChartSizes.SizeSmall,
		SizeCaption:  compactChartSizes.SizeCaption,

		WeightNormal: 400,
		WeightMedium: 500,
		WeightBold:   700,

		LineHeight: 1.3,
	}
}

// =============================================================================
// Preset Typography
// =============================================================================

// Chart typography tiers (go-slide-creator-vmdfm). Every preset names a tier
// whose sizes are steps of the slide type scale (type_roles.go). The tiers
// were derived from the former hand-tuned preset sizes by snapping each to
// the step at or below it — the rule the slide renderer applies to off-scale
// text (tokens.SnapTextHPt) — and then raising it to its role floor: the
// title to the 14pt subhead step (ChartTitleMinPt), labels and captions to the
// 10pt caption step (ChartLabelMinPt). TestPresetTypographyOnTypeScale pins
// every preset size to a step, at or above its floor, in role order.
var (
	// standardChartSizes is a full content-area chart (content_16x9): the
	// chart roles, with legend / section headings on the subhead step.
	standardChartSizes = Typography{
		SizeTitle: ChartTitlePt, SizeSubtitle: ChartSubtitlePt, SizeHeading: ChartStepSubheadPt,
		SizeBody: ChartBodyPt, SizeSmall: ChartLabelPt, SizeCaption: ChartCaptionPt,
	}
	// fullSlideChartSizes is a full-slide canvas (slide_16x9): labels and
	// captions sit on the 11pt dense-body step instead of the caption step.
	fullSlideChartSizes = Typography{
		SizeTitle: ChartTitlePt, SizeSubtitle: ChartSubtitlePt, SizeHeading: ChartStepSubheadPt,
		SizeBody: ChartBodyPt, SizeSmall: ChartStepDenseBodyPt, SizeCaption: ChartStepDenseBodyPt,
	}
	// slide4x3ChartSizes is a 4:3 full slide: the chart roles with body text
	// on the dense-body step.
	slide4x3ChartSizes = Typography{
		SizeTitle: ChartTitlePt, SizeSubtitle: ChartSubtitlePt, SizeHeading: ChartHeadingPt,
		SizeBody: ChartStepDenseBodyPt, SizeSmall: ChartLabelPt, SizeCaption: ChartCaptionPt,
	}
	// mediumChartSizes is a half-width or square chart: title at its floor,
	// subtitle on the body step, text at the dense-body floor.
	mediumChartSizes = Typography{
		SizeTitle: ChartTitleMinPt, SizeSubtitle: ChartStepBodyPt, SizeHeading: ChartTextMinPt,
		SizeBody: ChartTextMinPt, SizeSmall: ChartLabelMinPt, SizeCaption: ChartLabelMinPt,
	}
	// compactChartSizes is a third-width, small 4:3 or thumbnail chart (and
	// CompactTypography): every role at its floor.
	compactChartSizes = Typography{
		SizeTitle: ChartTitleMinPt, SizeSubtitle: ChartTextMinPt, SizeHeading: ChartTextMinPt,
		SizeBody: ChartTextMinPt, SizeSmall: ChartLabelMinPt, SizeCaption: ChartLabelMinPt,
	}
)

// chartTier returns a copy of a tier with its line height.
func chartTier(sizes Typography, lineHeight float64) *Typography {
	sizes.LineHeight = lineHeight
	return &sizes
}

// PresetTypography maps layout preset names to typography tiers. These
// replace the geometric-mean computation in ScaleForDimensions for known
// presets, providing deterministic font sizes on the slide type scale.
//
// Values are actual rendered point sizes in the PPTX placeholder.
// For unknown presets, ScaleForDimensions is used as a fallback.
var PresetTypography = map[string]*Typography{
	"content_16x9": chartTier(standardChartSizes, 1.4),  // full content area (1600x900)
	"slide_16x9":   chartTier(fullSlideChartSizes, 1.4), // full slide (1920x1080)
	"half_16x9":    chartTier(mediumChartSizes, 1.4),    // half width (760x720)
	"third_16x9":   chartTier(compactChartSizes, 1.3),   // third width (500x720)
	"slide_4x3":    chartTier(slide4x3ChartSizes, 1.4),  // 4:3 full slide (1024x768)
	"half_4x3":     chartTier(compactChartSizes, 1.3),   // 4:3 half width (420x540)
	"square":       chartTier(mediumChartSizes, 1.4),    // square (600x600), circular charts
	"thumbnail":    chartTier(compactChartSizes, 1.3),   // thumbnail (400x300)
}

// TypographyForPreset returns hand-tuned typography for a known layout preset.
// Returns nil if the preset is not found; callers should fall back to
// ScaleForDimensions for unknown presets.
func TypographyForPreset(preset string) *Typography {
	t, ok := PresetTypography[preset]
	if !ok {
		return nil
	}
	// Return a full Typography struct with defaults for fields the preset
	// table doesn't specify (font family, weights).
	base := DefaultTypography()
	base.SizeTitle = t.SizeTitle
	base.SizeSubtitle = t.SizeSubtitle
	base.SizeHeading = t.SizeHeading
	base.SizeBody = t.SizeBody
	base.SizeSmall = t.SizeSmall
	base.SizeCaption = t.SizeCaption
	base.LineHeight = t.LineHeight
	return base
}

// =============================================================================
// Spacing
// =============================================================================

// Spacing defines the spacing scale for consistent layouts.
type Spacing struct {
	// Base unit in points. All other values are multiples.
	Unit float64

	// Scale values (multiples of Unit).
	XS float64 // Extra small (0.5x)
	SM float64 // Small (0.75x)
	MD float64 // Medium (1x)
	LG float64 // Large (1.5x)
	XL float64 // Extra large (2x)

	// Specific use-case spacing.
	Padding float64 // Default padding
	Margin  float64 // Default margin
	Gap     float64 // Default gap between items
}

// Value returns a spacing value in points.
func (s *Spacing) Value(scale float64) float64 {
	return s.Unit * scale
}

// Clone creates a copy of the spacing settings.
func (s *Spacing) Clone() *Spacing {
	if s == nil {
		return nil
	}
	cp := *s
	return &cp
}

// DefaultSpacing returns the default spacing scale.
func DefaultSpacing() *Spacing {
	unit := 8.0
	return &Spacing{
		Unit: unit,

		XS: unit * 0.5,  // 4pt
		SM: unit * 0.75, // 6pt
		MD: unit,        // 8pt
		LG: unit * 1.5,  // 12pt
		XL: unit * 2,    // 16pt

		Padding: unit * 1.5, // 12pt
		Margin:  unit * 2,   // 16pt
		Gap:     unit,       // 8pt
	}
}

// =============================================================================
// Strokes
// =============================================================================

// Strokes defines stroke configurations for diagrams.
type Strokes struct {
	// Width scale in points.
	WidthHairline float64 // Very thin lines
	WidthThin     float64 // Thin lines
	WidthNormal   float64 // Normal weight
	WidthMedium   float64 // Medium weight
	WidthThick    float64 // Thick lines

	// Dash patterns [dash, gap, dash, gap, ...].
	PatternSolid  []float64
	PatternDashed []float64
	PatternDotted []float64
	PatternMixed  []float64
}

// Clone creates a copy of the stroke settings.
func (s *Strokes) Clone() *Strokes {
	if s == nil {
		return nil
	}
	cp := *s
	// Copy slices
	cp.PatternSolid = append([]float64{}, s.PatternSolid...)
	cp.PatternDashed = append([]float64{}, s.PatternDashed...)
	cp.PatternDotted = append([]float64{}, s.PatternDotted...)
	cp.PatternMixed = append([]float64{}, s.PatternMixed...)
	return &cp
}

// DefaultStrokes returns the default stroke configuration.
func DefaultStrokes() *Strokes {
	return &Strokes{
		WidthHairline: 1.0,
		WidthThin:     1.5,
		WidthNormal:   2.5,
		WidthMedium:   3.0,
		WidthThick:    4.0,

		PatternSolid:  []float64{},
		PatternDashed: []float64{6, 3},
		PatternDotted: []float64{2, 2},
		PatternMixed:  []float64{8, 3, 2, 3},
	}
}

// =============================================================================
// StyleGuide from StyleSpec
// =============================================================================

// StyleGuideFromSpec creates a StyleGuide from a StyleSpec.
func StyleGuideFromSpec(spec StyleSpec) *StyleGuide {
	guide := DefaultStyleGuide()

	// Handle palette — prefer ThemeColors (full-fidelity) over Palette (accent-only).
	// When spec.DisablePaletteEnforcement is set, build the palette without the
	// EnforceAccentContrast mutation so svggen output stays in sync with the
	// raw schemeClr values emitted by the native OOXML pipeline.
	if len(spec.ThemeColors) > 0 {
		if spec.DisablePaletteEnforcement {
			guide.Palette = NewPaletteFromThemeColorsRaw(spec.ThemeColors)
		} else {
			guide.Palette = NewPaletteFromThemeColors(spec.ThemeColors)
		}
	} else if !spec.Palette.IsZero() {
		if spec.Palette.Name != "" {
			guide.Palette = GetPaletteByName(spec.Palette.Name)
		} else if len(spec.Palette.Colors) > 0 {
			colors := make([]Color, 0, len(spec.Palette.Colors))
			for _, hex := range spec.Palette.Colors {
				if c, err := ParseColor(hex); err == nil {
					colors = append(colors, c)
				}
			}
			if len(colors) > 0 {
				guide.Palette = CustomPalette(colors)
			}
		}
	}

	if c, err := ParseColor(spec.HighlightColor); err == nil && spec.HighlightColor != "" {
		guide.Palette.Highlight = c
	}

	// Handle font family
	if spec.FontFamily != "" {
		guide.Typography.FontFamily = spec.FontFamily
	}

	// Handle background
	if spec.Background != "" && spec.Background != "transparent" {
		if c, err := ParseColor(spec.Background); err == nil {
			guide.Palette.Background = c
		}
	}

	// Handle surface (theme lt2, used for contrast calculations)
	if spec.Surface != "" {
		if c, err := ParseColor(spec.Surface); err == nil {
			guide.Palette.Surface = c
		}
	}

	// Resolve semantic roles against the original theme slots, before DataPalette
	// reorders accent slots for chart series. Never infer meaning from slot index.
	if len(spec.ThemeColors) > 0 {
		applySemanticAccents(guide.Palette, spec.ThemeColors, spec.SemanticAccents)
	}

	// Handle DataPalette — override accent ordering for chart series
	if len(spec.DataPalette) > 0 {
		colors := make([]Color, 0, len(spec.DataPalette))
		for _, hex := range spec.DataPalette {
			if c, err := ParseColor(hex); err == nil {
				colors = append(colors, c)
			}
		}
		if len(colors) > 0 {
			applyDataPalette(guide.Palette, colors)
			guide.Palette.SeriesFixed = spec.DataPaletteFixed
		}
	}

	finalizeRoleMap(guide.Palette, spec.RoleMap)

	return guide
}

func applySemanticAccents(p *Palette, theme []ThemeColorInput, spec SemanticAccentSpec) {
	slots := make(map[string]Color, 6)
	for _, input := range theme {
		if len(input.Name) == len("accent1") && strings.HasPrefix(input.Name, "accent") && input.Name[len("accent")] >= '1' && input.Name[len("accent")] <= '6' {
			if color, err := ParseColor(input.RGB); err == nil {
				slots[input.Name] = color
			}
		}
	}
	if len(slots) == 0 {
		return
	}
	choose := func(name string, hue float64, neutral bool) Color {
		if color, ok := slots[name]; ok {
			return color
		}
		bestScore := math.Inf(1)
		var best Color
		for i := 1; i <= 6; i++ {
			color, ok := slots[fmt.Sprintf("accent%d", i)]
			if !ok {
				continue
			}
			h, s, _ := rgbToHSL(color.R, color.G, color.B)
			distance := math.Abs(h - hue)
			distance = math.Min(distance, 360-distance) / 180
			score := distance + (1-s)*0.5
			if neutral {
				score = s + distance*0.15
			}
			if score < bestScore {
				bestScore, best = score, color
			}
		}
		return best
	}
	p.Success, p.Error = resolveSuccessError(p, slots, spec)
	p.SeriesAvoid = nil
	if spec.Positive != "" {
		p.SeriesAvoid = append(p.SeriesAvoid, p.Success)
	}
	if spec.Negative != "" {
		p.SeriesAvoid = append(p.SeriesAvoid, p.Error)
	}
	p.Warning = choose(spec.Neutral, 210, true)
}

// Hue tolerance and saturation floor for picking a theme accent as the
// positive (green, hue 120) or negative (red, hue 0) role without the template
// naming one. An accent further than semanticHueTolerance degrees from the
// target hue, or a grey, is not that role: on a single-hue brand theme the
// nearest orange is not "green" and not "red" either.
const (
	semanticHueTolerance  = 60.0
	semanticMinSaturation = 0.2
)

// hueMatchedAccent returns the theme accent whose hue is nearest hue within
// semanticHueTolerance and that is saturated enough to read as a colour.
func hueMatchedAccent(slots map[string]Color, hue float64) (Color, bool) {
	bestDistance := math.Inf(1)
	var best Color
	for i := 1; i <= 6; i++ {
		color, ok := slots[fmt.Sprintf("accent%d", i)]
		if !ok {
			continue
		}
		h, s, _ := rgbToHSL(color.R, color.G, color.B)
		distance := math.Abs(h - hue)
		distance = math.Min(distance, 360-distance)
		if s < semanticMinSaturation || distance > semanticHueTolerance {
			continue
		}
		if distance < bestDistance {
			bestDistance, best = distance, color
		}
	}
	return best, !math.IsInf(bestDistance, 1)
}

// resolveSuccessError picks the Success and Error colours. A role the template
// names (spec.Positive / spec.Negative) takes that slot. An unnamed role takes
// the theme accent nearest green / red within semanticHueTolerance. When one of
// the two has no such accent, or both land on the same accent, hue cannot carry
// the meaning and one deterministic non-hue convention applies to the unnamed
// roles instead: Success is the solid brand accent (accent1), Error the text
// ink, so the pair always differs (go-slide-creator-38go8).
func resolveSuccessError(p *Palette, slots map[string]Color, spec SemanticAccentSpec) (success, failure Color) {
	pick := func(name string, hue float64) (c Color, ok, named bool) {
		if c, ok := slots[name]; ok {
			return c, true, true
		}
		c, ok = hueMatchedAccent(slots, hue)
		return c, ok, false
	}
	success, okS, namedS := pick(spec.Positive, 120)
	failure, okE, namedE := pick(spec.Negative, 0)
	// Hue only carries the meaning when both roles resolve to different
	// colours; otherwise the unnamed roles drop to the non-hue convention.
	if !(okS && okE) || (success == failure && !(namedS && namedE)) {
		okS, okE = okS && namedS, okE && namedE
	}
	brand, hasBrand := slots["accent1"]
	if !hasBrand {
		brand = p.Accent1
	}
	if !okS {
		success = brand
		if okE && failure == brand {
			success = p.TextPrimary
		}
	}
	if !okE {
		failure = p.TextPrimary
		if success == failure {
			failure = brand
		}
	}
	return success, failure
}

// finalizeRoleMap guarantees guide.Palette.Roles is populated (auto-deriving
// from the accent set when the palette path didn't already do it) and then
// overlays any caller-supplied RoleMap hints on top. Extracted from
// StyleGuideFromSpec to keep that function's branching under the gocognit cap.
func finalizeRoleMap(p *Palette, spec RoleMapSpec) {
	if p.Roles.IsZero() {
		p.Roles = deriveRoleMap(p)
	}
	if !spec.IsZero() {
		applyRoleMapSpec(&p.Roles, spec)
	}
}

// applyRoleMapSpec overlays caller-supplied role hex values on top of the
// auto-derived palette roles. Invalid hex values are silently skipped so a
// single bad entry doesn't poison the rest of the map; this matches the
// permissive parsing applied to Palette.Colors and DataPalette above.
func applyRoleMapSpec(dst *RoleMap, spec RoleMapSpec) {
	if c, err := ParseColor(spec.PrimaryFill); err == nil && spec.PrimaryFill != "" {
		dst.PrimaryFill = c
	}
	if c, err := ParseColor(spec.SecondaryFill); err == nil && spec.SecondaryFill != "" {
		dst.SecondaryFill = c
	}
	if c, err := ParseColor(spec.BodyFill); err == nil && spec.BodyFill != "" {
		dst.BodyFill = c
	}
	if c, err := ParseColor(spec.BodyText); err == nil && spec.BodyText != "" {
		dst.BodyText = c
	}
	if len(spec.WhiteTextSafe) > 0 {
		parsed := make([]Color, 0, len(spec.WhiteTextSafe))
		for _, hex := range spec.WhiteTextSafe {
			if c, err := ParseColor(hex); err == nil {
				parsed = append(parsed, c)
			}
		}
		if len(parsed) > 0 {
			dst.WhiteTextSafe = parsed
		}
	}
}

// applyDataPalette reorders the accent slots in the palette to match the
// provided data palette ordering. This ensures chart series colors follow
// the template's preferred sequence for maximum visual distinctness.
func applyDataPalette(p *Palette, colors []Color) {
	p.ExtraAccents = nil
	if len(colors) > 6 {
		p.ExtraAccents = append([]Color(nil), colors[6:]...)
	}
	if len(colors) >= 1 {
		p.Accent1 = colors[0]
		p.Primary = colors[0]
	}
	if len(colors) >= 2 {
		p.Accent2 = colors[1]
		p.Secondary = colors[1]
	}
	if len(colors) >= 3 {
		p.Accent3 = colors[2]
	}
	if len(colors) >= 4 {
		p.Accent4 = colors[3]
	}
	if len(colors) >= 5 {
		p.Accent5 = colors[4]
	}
	if len(colors) >= 6 {
		p.Accent6 = colors[5]
	}
}

// CustomPalette creates a palette from a slice of colors.
func CustomPalette(colors []Color) *Palette {
	p := DefaultPalette()
	p.Name = "custom"
	if len(colors) > 6 {
		p.ExtraAccents = append([]Color(nil), colors[6:]...)
	}

	// Assign colors to accent slots
	for i, c := range colors {
		switch i {
		case 0:
			p.Accent1 = c
			p.Primary = c
		case 1:
			p.Accent2 = c
			p.Secondary = c
		case 2:
			p.Accent3 = c
		case 3:
			p.Accent4 = c
		case 4:
			p.Accent5 = c
		case 5:
			p.Accent6 = c
		}
	}

	return p
}

// =============================================================================
// Color Utilities
// =============================================================================

// Lighten returns a lighter version of the color.
func (c Color) Lighten(amount float64) Color {
	return Color{
		R: uint8(min(255, float64(c.R)+(255-float64(c.R))*amount)),
		G: uint8(min(255, float64(c.G)+(255-float64(c.G))*amount)),
		B: uint8(min(255, float64(c.B)+(255-float64(c.B))*amount)),
		A: c.A,
	}
}

// Darken returns a darker version of the color.
func (c Color) Darken(amount float64) Color {
	return Color{
		R: uint8(float64(c.R) * (1 - amount)),
		G: uint8(float64(c.G) * (1 - amount)),
		B: uint8(float64(c.B) * (1 - amount)),
		A: c.A,
	}
}

// Luminance returns the relative luminance of the color.
func (c Color) Luminance() float64 {
	// sRGB to linear RGB
	r := toLinear(float64(c.R) / 255)
	g := toLinear(float64(c.G) / 255)
	b := toLinear(float64(c.B) / 255)

	return 0.2126*r + 0.7152*g + 0.0722*b
}

// toLinear converts an sRGB channel value to linear RGB. The 0.03928 knee is
// the one the contrast maths was written with; for an 8-bit channel (k/255)
// it selects the same branch as the 0.04045 of the sRGB spec, because no k/255
// lies between the two.
func toLinear(v float64) float64 {
	if v <= 0.03928 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// ContrastWith returns the contrast ratio between two colors.
func (c Color) ContrastWith(other Color) float64 {
	l1 := c.Luminance()
	l2 := other.Luminance()

	if l1 > l2 {
		return (l1 + 0.05) / (l2 + 0.05)
	}
	return (l2 + 0.05) / (l1 + 0.05)
}

// IsLight returns true if the color is considered light.
func (c Color) IsLight() bool {
	return c.Luminance() > 0.5
}

// Opaque returns the effective opaque color when composited over white.
// For fully opaque colors (A >= 1.0) the color is returned unchanged.
// For semi-transparent colors, the RGB channels are alpha-blended over white.
// This is the on-screen color only when the color really sits on a white
// canvas; when the backdrop is known (e.g. text on a filled shape), use
// BlendOver with that backdrop instead.
func (c Color) Opaque() Color {
	return c.BlendOver(Color{R: 255, G: 255, B: 255, A: 1.0})
}

// BlendOver returns the effective opaque color of c when alpha-composited
// (source-over) onto bg. bg is treated as opaque: callers with a
// semi-transparent backdrop should flatten it first (e.g. bg.Opaque()).
// For fully opaque colors (A >= 1.0) c is returned unchanged.
func (c Color) BlendOver(bg Color) Color {
	if c.A >= 1.0 {
		return c
	}
	a := c.A
	blend := func(fg, bg uint8) uint8 {
		return uint8(float64(fg)*a + float64(bg)*(1-a) + 0.5)
	}
	return Color{
		R: blend(c.R, bg.R),
		G: blend(c.G, bg.G),
		B: blend(c.B, bg.B),
		A: 1.0,
	}
}

// TextColorFor returns an appropriate text color for this background.
// Uses contrast ratio comparison to pick whichever text color (white or dark)
// provides better readability, rather than a simple luminance threshold.
// Semi-transparent backgrounds are composited over white first so the
// contrast check reflects the actual on-screen appearance.
func (c Color) TextColorFor() Color {
	bg := c.Opaque()
	dark := MustParseColor("#212529")
	white := MustParseColor("#FFFFFF")
	if bg.ContrastWith(white) >= bg.ContrastWith(dark) {
		return white
	}
	return dark
}

// =============================================================================
// CSS Helpers
// =============================================================================

// CSS returns the color as a CSS rgba() or hex string.
func (c Color) CSS() string {
	if c.A < 1.0 {
		return fmt.Sprintf("rgba(%d, %d, %d, %.3f)", c.R, c.G, c.B, c.A)
	}
	return c.Hex()
}

// NewPaletteFromThemeColors creates a Palette from theme colors extracted from a PPTX template.
// The theme colors should be in the format returned by template.ParseTheme().
// This enables charts to match the presentation's visual identity.
//
// The function expects colors with names like "accent1", "accent2", etc.
// If fewer than 6 accent colors are provided, it cycles through available colors.
// Falls back to DefaultPalette() if no accent colors are found.
//
// MUTATION POLICY: This function unconditionally calls EnforceAccentContrast on
// the resulting palette, which mutates accents that fail WCAG 3:1 contrast against
// Background or that have RGB distance <55 from an adjacent accent. This guarantees
// chart-quality output but diverges from the native OOXML pipeline, which emits
// raw <a:schemeClr> values unchanged. For palette parity with the native pipeline,
// use NewPaletteFromThemeColorsRaw (or set StyleSpec.DisablePaletteEnforcement=true).
func NewPaletteFromThemeColors(themeColors []ThemeColorInput) *Palette {
	return newPaletteFromThemeColors(themeColors, true)
}

// NewPaletteFromThemeColorsRaw is like NewPaletteFromThemeColors but skips the
// EnforceAccentContrast mutation step. Use this when palette parity with the
// native OOXML pipeline matters more than chart-readability enforcement.
//
// Charts rendered from the raw palette may have low-contrast series on light
// backgrounds or visually similar adjacent series; callers accept that trade-off
// in exchange for matching the schemeClr values emitted by the native side.
func NewPaletteFromThemeColorsRaw(themeColors []ThemeColorInput) *Palette {
	return newPaletteFromThemeColors(themeColors, false)
}

// newPaletteFromThemeColors is the shared builder for the two exported variants.
// When enforce is true it applies EnforceAccentContrast; when false it returns
// the raw theme-derived palette so callers can stay aligned with the native pipeline.
func newPaletteFromThemeColors(themeColors []ThemeColorInput, enforce bool) *Palette {
	// Start with default palette as base
	p := DefaultPalette()
	p.Name = "theme"

	// Extract accent colors from theme
	accentColors := make([]Color, 0, 6)
	var dk1, dk2, lt1, lt2 *Color

	for _, tc := range themeColors {
		color, err := ParseColor(tc.RGB)
		if err != nil {
			continue
		}

		switch tc.Name {
		case "accent1":
			p.Accent1 = color
			p.Primary = color
			accentColors = append(accentColors, color)
		case "accent2":
			p.Accent2 = color
			p.Secondary = color
			accentColors = append(accentColors, color)
		case "accent3":
			p.Accent3 = color
			accentColors = append(accentColors, color)
		case "accent4":
			p.Accent4 = color
			accentColors = append(accentColors, color)
		case "accent5":
			p.Accent5 = color
			accentColors = append(accentColors, color)
		case "accent6":
			p.Accent6 = color
			accentColors = append(accentColors, color)
		case "dk1":
			c := color
			dk1 = &c
		case "dk2":
			c := color
			dk2 = &c
		case "lt1":
			c := color
			lt1 = &c
		case "lt2":
			c := color
			lt2 = &c
		}
	}

	// A partial theme may declare only neutrals. Preserve them while using
	// the default accent ladder for unspecified series colors.
	if len(accentColors) == 0 {
		if dk1 == nil && dk2 == nil && lt1 == nil && lt2 == nil {
			return DefaultPalette()
		}
		accentColors = []Color{p.Accent1, p.Accent2, p.Accent3, p.Accent4, p.Accent5, p.Accent6}
	}

	// Set text colors based on dark/light theme colors
	if dk1 != nil {
		p.TextPrimary = *dk1
	}
	if dk2 != nil {
		p.TextSecondary = *dk2
	}
	if lt1 != nil {
		p.Background = *lt1
	}
	if lt2 != nil {
		p.Surface = *lt2
	}

	p.Border = p.TextPrimary.WithAlpha(0.15).BlendOver(p.Background)
	p.TextMuted = EnsureContrast(p.TextPrimary.WithAlpha(0.55).BlendOver(p.Background), p.Background, WCAGAALarge)

	// Info is a general accent; semantic Success/Error/Warning are resolved
	// separately by hue or explicit template metadata in StyleGuideFromSpec.
	p.Info = accentColors[0]
	applySemanticAccents(p, themeColors, SemanticAccentSpec{})

	// Enforce chart-quality constraints on the accent palette.
	// Some templates define accent colors that are too light or too
	// similar to each other, making chart series nearly invisible or
	// indistinguishable on a white background.
	//
	// Skipped when the caller has opted out (see NewPaletteFromThemeColorsRaw
	// or StyleSpec.DisablePaletteEnforcement) to preserve parity with the
	// native OOXML pipeline.
	if enforce {
		EnforceAccentContrast(p)
	}

	// Populate role mapping using the same white-contrast heuristic as the
	// native side (skill_info.buildColorRoles). This runs after any accent
	// mutation so the roles point at the colors charts will actually render.
	p.Roles = deriveRoleMap(p)

	return p
}

// deriveRoleMap mirrors skill_info.buildColorRoles: collect accents that pass
// WCAG AA large-text contrast (≥3.0) against white, then pick the first two
// as primary / secondary fill. BodyFill falls back to Surface (theme lt2) and
// BodyText to TextPrimary (theme dk1) so that constrained generation can use
// the palette role directly without re-reading the theme color list.
func deriveRoleMap(p *Palette) RoleMap {
	white := Color{R: 255, G: 255, B: 255, A: 1.0}
	accents := []Color{p.Accent1, p.Accent2, p.Accent3, p.Accent4, p.Accent5, p.Accent6}

	safe := make([]Color, 0, len(accents))
	for _, c := range accents {
		if c.ContrastWith(white) >= WCAGAALarge {
			safe = append(safe, c)
		}
	}

	rm := RoleMap{
		PrimaryFill:   p.Accent1,
		SecondaryFill: p.Accent2,
		BodyFill:      p.Surface,
		BodyText:      p.TextPrimary,
		WhiteTextSafe: safe,
	}
	if len(safe) >= 1 {
		rm.PrimaryFill = safe[0]
	}
	if len(safe) >= 2 {
		rm.SecondaryFill = safe[1]
	}
	return rm
}

// ThemeColorInput is now defined in core/types.go and aliased via core_aliases.go.

// =============================================================================
// Accent Palette Quality Enforcement
// =============================================================================

// MinAccentContrastRatio is the minimum contrast ratio each accent color must
// have against the palette background for chart readability.  This uses the
// WCAG 2.1 AA threshold for non-text graphical objects (3:1).
const MinAccentContrastRatio = 3.0

// MinAccentDistance is the minimum euclidean distance in RGB space between any
// pair of adjacent accent colors.  Below this threshold the two series become
// visually indistinguishable in charts.  Typical good palettes (Tableau 10,
// Office defaults) have adjacent distances of 70-200; problematic palettes
// like monochrome ramps have distances of 30-35.
const MinAccentDistance = 55.0

// MinAdjacentSeriesDeltaE returns the smallest CIE76 colour difference between
// two neighbouring colours of an ordered series palette (hex strings; entries
// that do not parse are skipped). It is +Inf when fewer than two colours parse,
// so a palette of one is never "too close". Callers compare it with
// MinSeriesDeltaE.
func MinAdjacentSeriesDeltaE(hexes []string) float64 {
	min := math.Inf(1)
	var prev Color
	havePrev := false
	for _, hex := range hexes {
		c, err := ParseColor(hex)
		if err != nil {
			continue
		}
		if havePrev {
			if d := DeltaE76(prev, c); d < min {
				min = d
			}
		}
		prev, havePrev = c, true
	}
	return min
}

// colorDistanceRGB returns the euclidean distance between two colors in RGB space.
// Range is 0 (identical) to ~441.67 (black vs white).
func colorDistanceRGB(a, b Color) float64 {
	dr := float64(a.R) - float64(b.R)
	dg := float64(a.G) - float64(b.G)
	db := float64(a.B) - float64(b.B)
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

// EnforceAccentContrast adjusts accent colors in a palette so that every accent
// meets MinAccentContrastRatio against the palette Background and every pair of
// adjacent accents has at least MinAccentDistance perceptual separation.
//
// The adjustments are minimal: colors are darkened (or lightened, on dark
// backgrounds) just enough to meet the contrast threshold, preserving the
// template's intended hue.  When two adjacent accents are too similar, the
// second is shifted in hue to create separation.
//
// This function mutates the palette in place and also updates Primary,
// Secondary to stay in sync with Accent1-2.
//
// MUTATION POLICY AND NATIVE-PALETTE DRIFT:
//
// The native OOXML pipeline emits <a:schemeClr val="accentN"/> tokens without
// any equivalent adjustment, so any low-contrast or close-pair template that
// triggers this enforcement will produce svggen output whose accents do not
// match the schemeClr values rendered by PowerPoint on the same slide.
//
// Callers that need palette parity with the native pipeline (for example, when
// a shape_grid accent1 fill and an svggen bar series must render with the same
// hex on one slide) should either:
//   - call NewPaletteFromThemeColorsRaw instead of NewPaletteFromThemeColors, or
//   - set StyleSpec.DisablePaletteEnforcement=true before calling StyleGuideFromSpec.
//
// Charts produced with enforcement disabled may have low-contrast or visually
// similar series; that is the explicit trade-off the caller accepts in exchange
// for color fidelity with native shapes.
func EnforceAccentContrast(p *Palette) {
	if p == nil {
		return
	}

	bg := p.Background

	// Collect accent color pointers for in-place mutation.
	accents := [6]*Color{
		&p.Accent1, &p.Accent2, &p.Accent3,
		&p.Accent4, &p.Accent5, &p.Accent6,
	}

	// Phase 1: Ensure every accent has sufficient contrast against the background.
	for _, ac := range accents {
		*ac = EnsureContrast(*ac, bg, MinAccentContrastRatio)
	}

	// Phase 2: Ensure adjacent pairs are sufficiently distinguishable.
	// Walk pairs (0,1), (1,2), ..., (4,5) and nudge the second color if needed.
	for i := 0; i < len(accents)-1; i++ {
		a := *accents[i]
		b := *accents[i+1]
		if colorDistanceRGB(a, b) < MinAccentDistance {
			// Shift b in hue while preserving lightness and saturation.
			shifted := nudgeDistinguishability(a, b, bg)
			*accents[i+1] = shifted
		}
	}

	// Keep Primary/Secondary in sync.
	p.Primary = p.Accent1
	p.Secondary = p.Accent2
}

// nudgeDistinguishability shifts color b away from color a in hue space
// until their RGB distance meets MinAccentDistance, while also keeping b above
// MinAccentContrastRatio against bg.
//
// Strategy: rotate b's hue in 20-degree increments (up to 120 degrees) and
// pick the first candidate that satisfies both constraints.  If no rotation
// works (e.g. both colors are achromatic greys), fall back to adjusting
// lightness to create luminance separation.
func nudgeDistinguishability(a, b, bg Color) Color {
	h, s, l := rgbToHSL(b.R, b.G, b.B)

	// Try progressive hue rotations.
	for step := 1; step <= 6; step++ {
		hCandidate := math.Mod(h+float64(step)*20, 360)
		r, g, bb := hslToRGB(hCandidate, s, l)
		candidate := Color{R: r, G: g, B: bb, A: b.A}
		// Ensure background contrast after hue shift.
		candidate = EnsureContrast(candidate, bg, MinAccentContrastRatio)
		if colorDistanceRGB(a, candidate) >= MinAccentDistance {
			return candidate
		}
	}

	// Hue rotation alone didn't help (colors might be achromatic/grey).
	// Darken or lighten b to create luminance separation from a.
	aLum := a.Luminance()
	bLum := b.Luminance()
	bgLum := bg.Luminance()

	// Decide direction: if a is lighter than b, darken b further (and vice versa).
	// But also consider the background -- avoid pushing b toward the background.
	var target Color
	if aLum > bLum {
		// b is darker -- try making it even darker
		if bgLum < 0.5 {
			// Dark background -- lighten b instead
			target = Color{R: 255, G: 255, B: 255, A: 1.0}
		} else {
			target = Color{R: 0, G: 0, B: 0, A: 1.0}
		}
	} else {
		// b is lighter -- try making it even lighter
		if bgLum > 0.5 {
			// Light background -- darken b instead
			target = Color{R: 0, G: 0, B: 0, A: 1.0}
		} else {
			target = Color{R: 255, G: 255, B: 255, A: 1.0}
		}
	}

	// Binary search for minimum blend that achieves both constraints.
	lo := 0.0
	hi := 1.0
	best := b
	for i := 0; i < 32; i++ {
		mid := (lo + hi) / 2
		candidate := lerpColors(b, target, mid)
		candidate.A = b.A
		meetsDist := colorDistanceRGB(a, candidate) >= MinAccentDistance
		meetsBg := candidate.ContrastWith(bg) >= MinAccentContrastRatio
		if meetsDist && meetsBg {
			best = candidate
			hi = mid
		} else {
			lo = mid
		}
	}
	return best
}

// =============================================================================
// Scaling Helpers for FitMode
// =============================================================================

// ScaleToFit calculates dimensions that fit within bounds while preserving aspect ratio.
// This implements "contain" fit mode - the content fits entirely within the bounds,
// potentially leaving letterbox space on sides or top/bottom.
//
// Parameters:
//   - srcW, srcH: source content dimensions (or aspect ratio, e.g., 1:1 for square)
//   - maxW, maxH: maximum container dimensions
//
// Returns:
//   - fitW, fitH: the scaled dimensions that fit within maxW x maxH
func ScaleToFit(srcW, srcH, maxW, maxH float64) (fitW, fitH float64) {
	if srcW <= 0 || srcH <= 0 || maxW <= 0 || maxH <= 0 {
		return maxW, maxH
	}

	srcRatio := srcW / srcH
	maxRatio := maxW / maxH

	if srcRatio > maxRatio {
		// Width-constrained: content is wider than container
		return maxW, maxW / srcRatio
	}
	// Height-constrained: content is taller than container
	return maxH * srcRatio, maxH
}

// ScaleToCover calculates dimensions that cover bounds while preserving aspect ratio.
// This implements "cover" fit mode - the content fills the entire bounds,
// potentially cropping on sides or top/bottom.
//
// Parameters:
//   - srcW, srcH: source content dimensions (or aspect ratio, e.g., 1:1 for square)
//   - minW, minH: minimum container dimensions to fill
//
// Returns:
//   - coverW, coverH: the scaled dimensions that cover minW x minH
func ScaleToCover(srcW, srcH, minW, minH float64) (coverW, coverH float64) {
	if srcW <= 0 || srcH <= 0 || minW <= 0 || minH <= 0 {
		return minW, minH
	}

	srcRatio := srcW / srcH
	minRatio := minW / minH

	if srcRatio < minRatio {
		// Width-constrained: need to scale up to match width
		return minW, minW / srcRatio
	}
	// Height-constrained: need to scale up to match height
	return minH * srcRatio, minH
}

// CenterInSlot calculates offset to center content within a container slot.
// Useful for positioning letterboxed content in the center of its viewport.
//
// Parameters:
//   - contentW, contentH: dimensions of the content to center
//   - slotW, slotH: dimensions of the container slot
//
// Returns:
//   - offsetX, offsetY: the translation offset to center the content
func CenterInSlot(contentW, contentH, slotW, slotH float64) (offsetX, offsetY float64) {
	return (slotW - contentW) / 2, (slotH - contentH) / 2
}

// FitDimensions calculates the final content dimensions and centering offset
// based on the fit mode. This is a convenience function that combines
// ScaleToFit/ScaleToCover with CenterInSlot.
//
// Parameters:
//   - fitMode: "stretch", "contain", or "cover"
//   - srcW, srcH: source content natural dimensions (for "contain"/"cover", this defines aspect ratio)
//   - containerW, containerH: container dimensions
//
// Returns:
//   - contentW, contentH: the final content dimensions
//   - offsetX, offsetY: the translation offset to center the content
func FitDimensions(fitMode string, srcW, srcH, containerW, containerH float64) (contentW, contentH, offsetX, offsetY float64) {
	switch fitMode {
	case "contain":
		contentW, contentH = ScaleToFit(srcW, srcH, containerW, containerH)
		offsetX, offsetY = CenterInSlot(contentW, contentH, containerW, containerH)
	case "cover":
		contentW, contentH = ScaleToCover(srcW, srcH, containerW, containerH)
		offsetX, offsetY = CenterInSlot(contentW, contentH, containerW, containerH)
	default: // "stretch" or empty (default)
		contentW, contentH = containerW, containerH
		offsetX, offsetY = 0, 0
	}
	return
}
