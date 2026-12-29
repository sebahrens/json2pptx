// This file implements diagram rendering by calling svggen directly.

package generator

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// DiagramRenderResult contains rendered image data and fit metadata for PPTX embedding.
// When FitMode is "contain" (auto-applied for all charts), the content dimensions
// and offsets are used to properly position the image within the placeholder.
type DiagramRenderResult struct {
	// SVG is the rendered SVG XML content (for native OOXML embedding via asvg:svgBlip).
	SVG []byte

	// PNG is the rendered image bytes (used as fallback for native SVG, or primary for raster strategy).
	PNG []byte

	// ContentWidth is the actual content width in pixels (after fit mode applied).
	ContentWidth float64

	// ContentHeight is the actual content height in pixels (after fit mode applied).
	ContentHeight float64

	// OffsetX is the horizontal offset to center the content in the container (pixels).
	OffsetX float64

	// OffsetY is the vertical offset to center the content in the container (pixels).
	OffsetY float64

	// FitMode indicates the fit mode used ("contain", "cover", or "" for stretch).
	FitMode string

	// ContainerWidth is the original container width before fit mode (pixels).
	ContainerWidth float64

	// ContainerHeight is the original container height before fit mode (pixels).
	ContainerHeight float64

	// Findings contains structured render-time findings from the chart/diagram
	// render (e.g., clamped values, data density warnings). Always non-nil
	// (empty slice when no findings). Consumed by the fit-report pipeline.
	Findings []svggen.Finding
}

// DiagramPlacement supplies the physical box and legibility floor for a
// shape-grid diagram. The authored DiagramSpec stays untouched.
type DiagramPlacement struct {
	WidthPt       float64
	HeightPt      float64
	MinReadablePt float64
	ViewingMode   tokens.ViewingMode
}

// RenderDiagramSpecInPlacement measures svggen text at the diagram's actual
// PPTX display size. Non-grid callers keep their existing render behavior.
func RenderDiagramSpecInPlacement(spec *types.DiagramSpec, themeColors []types.ThemeColor, placement DiagramPlacement) (*DiagramRenderResult, error) {
	return renderDiagramSpecFull(spec, themeColors, 0, true, "", placement.ViewingMode, &placement)
}

// RenderDiagramFallbackPNG renders a shape_grid diagram's PNG in-process with
// svggen's own rasteriser, for hosts without rsvg-convert or resvg. It draws
// the same layout as RenderDiagramSpecInPlacement, text included, which
// re-parsing the finished SVG would not (go-slide-creator-x1f6j).
func RenderDiagramFallbackPNG(spec *types.DiagramSpec, themeColors []types.ThemeColor, placement DiagramPlacement, maxPNGWidth int) ([]byte, error) {
	result, err := renderDiagramSpecFull(spec, themeColors, maxPNGWidth, false, "", placement.ViewingMode, &placement)
	if err != nil {
		return nil, err
	}
	return result.PNG, nil
}

// renderDiagramSpecFull is the internal implementation that accepts strictFit.
func renderDiagramSpecFull(spec *types.DiagramSpec, themeColors []types.ThemeColor, maxPNGWidth int, svgOnly bool, strictFit string, viewingMode tokens.ViewingMode, placement *DiagramPlacement) (*DiagramRenderResult, error) {
	if spec == nil {
		return nil, fmt.Errorf("diagram spec is required")
	}

	if spec.Type == "" {
		return nil, fmt.Errorf("diagram type is required")
	}

	// Convert DiagramSpec to svggen RequestEnvelope
	req := diagramSpecToSVGGen(spec, themeColors, maxPNGWidth, strictFit)
	req.Style.ViewingMode = string(viewingMode)
	if placement != nil {
		req.Style.PlacementWidthPt = placement.WidthPt
		req.Style.PlacementHeightPt = placement.HeightPt
		req.Style.MinReadablePt = placement.MinReadablePt
	}

	// Determine which formats to request from svggen.
	// When svgOnly is true (native SVG strategy), skip PNG rasterization entirely.
	var formats []string
	if svgOnly {
		formats = []string{"svg"}
	} else {
		formats = []string{"svg", "png"}
	}

	output, err := renderExhibit(req, formats...)
	if err != nil {
		return nil, fmt.Errorf("svggen render failed: %w", err)
	}

	// When PNG was requested, verify we got data back.
	if !svgOnly && len(output.PNG) == 0 {
		return nil, fmt.Errorf("svggen returned empty PNG data")
	}

	// Extract fit metadata from SVGDocument
	renderResult := &DiagramRenderResult{
		PNG:      output.PNG,
		Findings: append(append(output.Findings, DiagramStyleColorFindings(spec, themeColors)...), ChartPaletteFindings(req)...),
	}

	// Include SVG data for native embedding
	if output.SVG != nil && len(output.SVG.Content) > 0 {
		renderResult.SVG = output.SVG.Content
	}

	if output.SVG != nil {
		renderResult.FitMode = output.SVG.FitMode
		renderResult.ContentWidth = output.SVG.Width
		renderResult.ContentHeight = output.SVG.Height
		renderResult.OffsetX = output.SVG.OffsetX
		renderResult.OffsetY = output.SVG.OffsetY
		renderResult.ContainerWidth = output.SVG.ContainerWidth
		renderResult.ContainerHeight = output.SVG.ContainerHeight
	}

	return renderResult, nil
}

// DiagramRenderRequest is the svggen request generation renders spec with on
// a template whose theme is themeColors: the theme-derived palette (text,
// background and surface inks, the tonal chart series ladder or the spec's
// own colours), the transparent chart canvas, value format, chart-style
// overrides and the title drop for a title the slide carries. It is exported
// so the validate dry render measures that request instead of a second,
// thinner one that fell back to svggen's default palette
// (go-slide-creator-akleu). The caller sets the placement (size, viewing
// mode, readable floor) as its render path does.
func DiagramRenderRequest(spec *types.DiagramSpec, themeColors []types.ThemeColor, strictFit string) *svggen.RequestEnvelope {
	return diagramSpecToSVGGen(spec, themeColors, 0, strictFit)
}

// diagramSpecToSVGGen converts a types.DiagramSpec to an svggen.RequestEnvelope.
// maxPNGWidth caps the PNG output width (0 = no cap).
// strictFit is threaded to OutputSpec.StrictFit for future severity promotion.
func diagramSpecToSVGGen(spec *types.DiagramSpec, themeColors []types.ThemeColor, maxPNGWidth int, strictFit string) *svggen.RequestEnvelope {
	// Build style spec
	style := svggen.StyleSpec{}
	effectiveTheme := themeColors
	if spec.Style != nil && len(spec.Style.ThemeColors) > 0 {
		effectiveTheme = spec.Style.ThemeColors
	}

	applyDiagramThemeColors(&style, spec, themeColors, effectiveTheme)

	// Embedded PPTX diagrams must render their theme accents with the exact
	// <a:schemeClr> hex that native shape_grid fills emit for the same accent
	// on the same slide. svggen's default StyleGuideFromSpec path runs
	// EnforceAccentContrast, which mutates low-contrast or near-duplicate
	// accents for chart legibility and so drifts away from the native palette.
	// Scope raw-theme parity to this embedded generator bridge only (it is
	// reached exclusively from PPTX render paths); standalone svggen CLI/MCP
	// keeps its readability-enforcement default. Explicit user colors arrive
	// via spec.Style.Colors / DataPalette above and are likewise preserved
	// verbatim, which is the desired behaviour. See go-slide-creator-gmv5.
	if len(style.ThemeColors) > 0 {
		style.DisablePaletteEnforcement = true
	}

	// Forward lt1 and lt2 from the effective theme for contrast calculations.
	// For charts, lt1 must not also paint an opaque rectangle over a tinted
	// slide/card: ThemeColors supplies the contrast reference, while an explicit
	// transparent background prevents PNG's white default from painting it.
	// Per-spec ThemeColors take priority over caller-supplied themeColors.
	bg, surface := lookupBackgroundAndSurface(effectiveTheme)
	contrastBackground := bg
	if surface != "" {
		style.Surface = surface
	}
	// org_chart draws translucent node fills and thin connectors like a chart,
	// so an lt1 canvas paints an opaque slab over tinted slides
	// (go-slide-creator-csclk.91).
	if isSVGChartType(spec.Type) || spec.Type == "org_chart" || themeIsDarkInk(effectiveTheme) {
		// A dark theme (lt1 darker than dk1: DarkDiagramTheme on a dark page)
		// draws on the page instead of painting a slab over it.
		style.Background = "transparent"
	} else if bg != "" {
		style.Background = bg
	}

	if spec.Style != nil {
		contrastBackground = applyDiagramStyleSpec(&style, spec.Style, effectiveTheme, contrastBackground)
	}

	applyChartPalette(&style, spec, contrastBackground)
	applyChartHighlight(&style, spec, contrastBackground)

	// Forward per-slide chart_style token overrides (vertical gridlines,
	// single-series legend, etc.) into the svggen StyleSpec. The two structs
	// are field-for-field copies — see internal/types.ChartStyleOverrides
	// and svggen/core.ChartStyleOverrides.
	if spec.ChartStyle != nil {
		style.ChartStyle = &svggen.ChartStyleOverrides{
			ShowVerticalGridlines:  spec.ChartStyle.ShowVerticalGridlines,
			ShowSingleSeriesLegend: spec.ChartStyle.ShowSingleSeriesLegend,
		}
	}

	style.SeriesSlots, style.SeriesSlotCount = spec.SeriesSlots, spec.SeriesSlotCount

	output := diagramOutputSpec(spec, maxPNGWidth, strictFit)

	title := spec.Title
	if spec.TitleOnSlide {
		title = ""
	}

	return &svggen.RequestEnvelope{
		Type:     spec.Type,
		Title:    title,
		Subtitle: spec.Subtitle,
		Data:     resolveDiagramDataColors(spec.Data, effectiveTheme),
		Output:   output,
		Style:    style,
	}
}

// applyDiagramThemeColors fills style.ThemeColors (and DataPalette for a long
// authored palette) from the spec's own colors or theme, else the template's.
func applyDiagramThemeColors(style *svggen.StyleSpec, spec *types.DiagramSpec, themeColors, effectiveTheme []types.ThemeColor) {
	// Apply explicit style colors if available.
	//
	// When the caller supplies spec.Style.Colors (an accent-only palette), we
	// must still forward dk1/dk2/lt1/lt2 from the effective theme so
	// StyleGuideFromSpec can populate TextPrimary/Secondary/Background/Surface
	// from the real template. Without this, svggen takes the PaletteSpec.Colors
	// branch and inherits text/bg from DefaultPalette (Tableau-10), which silently
	// drifts away from the native OOXML pipeline.
	//
	// Strategy (wbc7.7): synthesize a ThemeColors slice with accent1..accentN
	// pulled from spec.Style.Colors plus dk/lt slots from the effective theme,
	// and route through the ThemeColors branch.
	if spec.Style != nil && len(spec.Style.Colors) > 0 {
		// Theme slot names stop at accent6. Keep later authored colors in
		// DataPalette below so chart series retain their full ordered palette.
		accentLimit := len(spec.Style.Colors)
		if accentLimit > 6 {
			accentLimit = 6
		}
		inputs := make([]svggen.ThemeColorInput, 0, accentLimit+4)
		for i := 0; i < accentLimit; i++ {
			color, ok := ResolveDiagramStyleColor(spec.Style.Colors[i], effectiveTheme)
			if !ok {
				color = ChartAccentFallback(i, effectiveTheme)
			}
			inputs = append(inputs, svggen.ThemeColorInput{
				Name: fmt.Sprintf("accent%d", i+1),
				RGB:  color,
			})
		}
		for _, tc := range effectiveTheme {
			switch tc.Name {
			case "dk1", "dk2", "lt1", "lt2":
				inputs = append(inputs, svggen.ThemeColorInput{Name: tc.Name, RGB: tc.RGB})
			}
		}
		style.ThemeColors = inputs
		if len(spec.Style.Colors) > 6 {
			style.DataPalette = make([]string, len(spec.Style.Colors))
			for i, value := range spec.Style.Colors {
				color, ok := ResolveDiagramStyleColor(value, effectiveTheme)
				if !ok {
					color = ChartAccentFallback(i, effectiveTheme)
				}
				style.DataPalette[i] = color
			}
		}
	} else if spec.Style != nil && len(spec.Style.ThemeColors) > 0 {
		// Pass full theme colors so StyleGuideFromSpec can build a complete
		// palette with semantic colors (Success, Warning, Error, text colors, etc.)
		themeInputs := make([]svggen.ThemeColorInput, len(spec.Style.ThemeColors))
		for i, tc := range spec.Style.ThemeColors {
			themeInputs[i] = svggen.ThemeColorInput{
				Name: tc.Name,
				RGB:  tc.RGB,
			}
		}
		style.ThemeColors = themeInputs
	} else if len(themeColors) > 0 {
		// Pass full theme colors from template
		themeInputs := make([]svggen.ThemeColorInput, len(themeColors))
		for i, tc := range themeColors {
			themeInputs[i] = svggen.ThemeColorInput{
				Name: tc.Name,
				RGB:  tc.RGB,
			}
		}
		style.ThemeColors = themeInputs
	}
}

// applyDiagramStyleSpec copies the per-spec style settings into style and
// returns the background the chart contrast is measured against.
func applyDiagramStyleSpec(style *svggen.StyleSpec, specStyle *types.DiagramStyle, effectiveTheme []types.ThemeColor, contrastBackground string) string {
	style.SemanticAccents = svggen.SemanticAccentSpec{
		Positive: specStyle.SemanticAccents["positive"],
		Negative: specStyle.SemanticAccents["negative"],
		Neutral:  specStyle.SemanticAccents["neutral"],
	}
	style.ShowLegend = specStyle.ShowLegend
	// nil leaves the renderer's labelled default (bar / short line
	// charts show their values); an explicit false opts out
	// (go-slide-creator-oocqj).
	if specStyle.ShowValues != nil {
		style.ShowValues = *specStyle.ShowValues
		style.ShowValuesSet = true
	}
	style.Scale = specStyle.Scale
	if specStyle.FontFamily != "" {
		style.FontFamily = specStyle.FontFamily
	}
	if specStyle.Background != "" {
		// An explicit per-spec background wins over transparency/theme lt1.
		if color, ok := ResolveDiagramStyleColor(specStyle.Background, effectiveTheme); ok {
			style.Background = color
			contrastBackground = color
		}
	}
	if len(specStyle.DataPalette) > 0 && len(specStyle.Colors) == 0 {
		style.DataPalette = specStyle.DataPalette
	}
	// One number format for the whole chart: the value axis, the data labels
	// and any in-mark label (go-slide-creator-e2ck9).
	if vf := specStyle.ValueFormat; vf != nil {
		style.ValueFormat = &svggen.ValueFormatSpec{
			Style:        vf.Style,
			Decimals:     vf.Decimals,
			Prefix:       vf.Prefix,
			Suffix:       vf.Suffix,
			ThousandsSep: vf.ThousandsSep,
			InputScale:   vf.InputScale,
		}
	}
	return contrastBackground
}

// swapIndistinguishablePalette replaces a declared series palette whose
// neighbouring colours sit closer than svggen.MinSeriesDeltaE (two slate
// blues, near-identical greys) with the accent series palette, and records
// the swap on style for the chart.palette_indistinguishable finding.
//
// It applies only to a chart that draws every palette slot: with fewer series
// svggen picks and reorders the slots so the series in use stay apart
// (distinctSeriesPalette), and a designed palette stays as declared. A
// palette whose neighbours separate is always kept; the ladder is used only
// if it separates them better.
func swapIndistinguishablePalette(style *svggen.StyleSpec, spec *types.DiagramSpec, contrastBackground string) {
	if chartSeriesCount(spec) < len(style.DataPalette) {
		return
	}
	have := svggen.MinAdjacentSeriesDeltaE(style.DataPalette)
	if have >= svggen.MinSeriesDeltaE {
		return
	}
	tonal := tonalChartPalette(style.ThemeColors, contrastBackground)
	if len(tonal) == 0 || svggen.MinAdjacentSeriesDeltaE(tonal) <= have {
		return
	}
	style.DataPalette = tonal
	style.DataPaletteFixed = true
	style.DataPaletteSwapped = true
	style.DataPaletteSwapDistance = have
}

// chartSeriesCount is the number of series (or pie / donut slices) the chart
// draws, 0 when its data does not say.
func chartSeriesCount(spec *types.DiagramSpec) int {
	if spec == nil {
		return 0
	}
	lengthOf := func(v any) int {
		if rv := reflect.ValueOf(v); rv.Kind() == reflect.Slice {
			return rv.Len()
		}
		return 0
	}
	if n := lengthOf(spec.Data["series"]); n > 0 {
		return n
	}
	if spec.Type == "pie_chart" || spec.Type == "donut_chart" {
		return lengthOf(spec.Data["values"])
	}
	return 0
}

// ChartPaletteFindings reports the series-palette decision recorded on req:
// the chart.palette_indistinguishable info finding when generation swapped a
// declared palette for the accent series palette.
func ChartPaletteFindings(req *svggen.RequestEnvelope) []svggen.Finding {
	if req == nil || !req.Style.DataPaletteSwapped {
		return nil
	}
	return []svggen.Finding{{
		Field: "style.data_palette", Code: "chart.palette_indistinguishable", Severity: "info",
		Message: fmt.Sprintf("the template's data_palette has neighbouring series colours that differ by only %.0f (CIE76 delta E, minimum %.0f), so the chart uses a palette derived from the theme accents instead", req.Style.DataPaletteSwapDistance, svggen.MinSeriesDeltaE),
		Fix:     &svggen.FixSuggestion{Kind: "review", Params: map[string]any{"reason": "template data_palette neighbours are not distinguishable"}},
	}}
}

// applyChartPalette picks the series palette of a chart.
func applyChartPalette(style *svggen.StyleSpec, spec *types.DiagramSpec, contrastBackground string) {
	// A chart's first series must not disappear merely because a template's
	// accent1 is nearly the canvas color. Preserve explicit author colors, but
	// filter automatic theme/data-palette choices below 2:1 on the effective
	// chart background. Diagrams retain their native theme-accent mapping.
	//
	// A template that declares a data_palette chose its series colours and
	// their order; one that does not gets the accent series palette
	// (go-slide-creator-7bsbd) rather than its raw accent slots, which on a
	// single-hue brand theme are three oranges and three pale greys.
	if len(style.ThemeColors) > 0 && isSVGChartType(spec.Type) &&
		(spec.Style == nil || len(spec.Style.Colors) == 0) {
		if len(style.DataPalette) == 0 {
			style.DataPalette = tonalChartPalette(style.ThemeColors, contrastBackground)
			style.DataPaletteFixed = len(style.DataPalette) > 0
		}
		if !style.DataPaletteFixed {
			style.DataPalette = visibleChartPalette(style.ThemeColors, style.DataPalette, contrastBackground)
			swapIndistinguishablePalette(style, spec, contrastBackground)
		}
	}
}

// applyChartHighlight names the colour of the chart's emphasised element: the
// template's primary fill, the slot patterns, tables and native diagrams
// emphasise in (color_roles.primary_fill), judged against the page the chart
// is drawn on as a pattern's default accent is (go-slide-creator-2dy9q). A
// chart with authored colours keeps them. A single-series chart with no
// highlight is all emphasis, so its series takes the same colour
// (go-slide-creator-dqtmb); multi-series palettes are unchanged.
func applyChartHighlight(style *svggen.StyleSpec, spec *types.DiagramSpec, background string) {
	if len(style.ThemeColors) == 0 || (spec.Style != nil && len(spec.Style.Colors) > 0) {
		return
	}
	theme := make([]types.ThemeColor, len(style.ThemeColors))
	for i, c := range style.ThemeColors {
		theme[i] = types.ThemeColor{Name: c.Name, RGB: c.RGB}
	}
	slot := patterns.PrimaryFillOnCanvas(theme, background)
	style.HighlightColor = resolveSchemeColorToHex(slot, theme)
	if !singleSeriesChart(spec) {
		return
	}
	palette := []string{style.HighlightColor}
	for _, hex := range style.DataPalette {
		if !strings.EqualFold(hex, style.HighlightColor) {
			palette = append(palette, hex)
		}
	}
	style.DataPalette = palette
}

// singleSeriesColorTypes are the chart types that draw one series in one
// colour. Pie, donut, funnel and waterfall colour by category or sign.
var singleSeriesColorTypes = map[string]bool{
	"bar": true, "bar_chart": true, "column": true, "line": true, "line_chart": true,
	"area": true, "area_chart": true, "grouped_bar": true, "grouped_bar_chart": true,
	"stacked_bar": true, "stacked_bar_chart": true, "stacked_area": true, "stacked_area_chart": true,
}

// singleSeriesChart reports a one-series chart that names no highlight and no
// colours of its own.
func singleSeriesChart(spec *types.DiagramSpec) bool {
	if !singleSeriesColorTypes[spec.Type] || chartSeriesCount(spec) != 1 {
		return false
	}
	_, colors := spec.Data["colors"]
	highlight := spec.Data["highlight"]
	if list, ok := highlight.([]any); ok && len(list) == 0 {
		highlight = nil
	}
	return !colors && highlight == nil
}

// diagramOutputSpec builds the svggen output spec: size, fit mode and scale.
func diagramOutputSpec(spec *types.DiagramSpec, maxPNGWidth int, strictFit string) svggen.OutputSpec {
	// Build output spec
	output := svggen.OutputSpec{
		Format:      "png",
		FitMode:     spec.FitMode,
		MaxPNGWidth: maxPNGWidth,
		StrictFit:   strictFit,
	}

	if spec.Width > 0 {
		output.Width = spec.Width
	} else {
		output.Width = types.DefaultChartWidth
	}

	if spec.Height > 0 {
		output.Height = spec.Height
	} else {
		output.Height = types.DefaultChartHeight
	}

	// Use dynamic scale if set, otherwise use default minimum scale
	if spec.Scale > 0 {
		output.Scale = spec.Scale
	} else {
		output.Scale = types.DefaultMinScale
	}
	return output
}

// resolveDiagramDataColors makes data.colors accept the same scheme names as
// style.colors without mutating the caller's parsed deck. The SVG renderer
// consumes hex colors, so theme indirections are resolved at this boundary.
func resolveDiagramDataColors(data map[string]any, theme []types.ThemeColor) map[string]any {
	raw, present := data["colors"]
	if !present {
		return data
	}
	resolve := func(value string, index int) string {
		if color, ok := ResolveDiagramStyleColor(value, theme); ok {
			return color
		}
		return ChartAccentFallback(index, theme)
	}
	var resolved any
	switch colors := raw.(type) {
	case []any:
		items := make([]any, len(colors))
		for i, value := range colors {
			if color, ok := value.(string); ok {
				items[i] = resolve(color, i)
			} else {
				items[i] = ChartAccentFallback(i, theme)
			}
		}
		resolved = items
	case []string:
		items := make([]string, len(colors))
		for i, color := range colors {
			items[i] = resolve(color, i)
		}
		resolved = items
	default:
		return data
	}
	copyData := make(map[string]any, len(data))
	for key, value := range data {
		copyData[key] = value
	}
	copyData["colors"] = resolved
	return copyData
}

// ResolveDiagramStyleColor accepts authored hex colors and resolves semantic
// scheme names against the same effective theme used by native OOXML shapes.
func ResolveDiagramStyleColor(value string, theme []types.ThemeColor) (string, bool) {
	value = strings.TrimSpace(value)
	if color := resolveSchemeColorToHex(value, theme); color != "" {
		if _, err := svggen.ParseColor(color); err == nil {
			return color, true
		}
	}
	if strings.HasPrefix(value, "#") {
		if _, err := svggen.ParseColor(value); err == nil {
			return value, true
		}
	}
	return "", false
}

// ChartAccentFallback preserves series position when an authored color cannot
// be resolved, preferring the corresponding template accent.
func ChartAccentFallback(index int, theme []types.ThemeColor) string {
	if color := resolveSchemeColorToHex(fmt.Sprintf("accent%d", index+1), theme); color != "" {
		if _, err := svggen.ParseColor(color); err == nil {
			return color
		}
	}
	return svggen.DefaultPalette().AccentColor(index).Hex()
}

// DiagramStyleColorFindings reports authored colors the render path cannot
// resolve; otherwise svggen silently substitutes its default palette.
func DiagramStyleColorFindings(spec *types.DiagramSpec, themeColors []types.ThemeColor) []svggen.Finding {
	if spec == nil {
		return nil
	}
	if spec.Style != nil && len(spec.Style.ThemeColors) > 0 {
		themeColors = spec.Style.ThemeColors
	}
	var findings []svggen.Finding
	check := func(value, field string) {
		if _, ok := ResolveDiagramStyleColor(value, themeColors); ok {
			return
		}
		findings = append(findings, svggen.Finding{
			Field: field, Code: "CUSTOM_COLOR_DROPPED", Severity: "info",
			Message: fmt.Sprintf("chart color %q cannot be resolved against the effective theme; the corresponding template/default accent is used", value),
			Fix:     &svggen.FixSuggestion{Kind: "use_semantic_color", Params: map[string]any{"field": field}},
		})
	}
	if spec.Style != nil {
		for i, color := range spec.Style.Colors {
			check(color, fmt.Sprintf("style.colors[%d]", i))
		}
		if spec.Style.Background != "" {
			check(spec.Style.Background, "style.background")
		}
	}
	if colors, ok := spec.Data["colors"].([]any); ok {
		for i, value := range colors {
			if color, ok := value.(string); ok {
				check(color, fmt.Sprintf("data.colors[%d]", i))
			} else {
				check(fmt.Sprintf("%v", value), fmt.Sprintf("data.colors[%d]", i))
			}
		}
	} else if colors, ok := spec.Data["colors"].([]string); ok {
		for i, color := range colors {
			check(color, fmt.Sprintf("data.colors[%d]", i))
		}
	}
	return findings
}

func isSVGChartType(name string) bool {
	for _, capability := range svggen.ChartCapabilities() {
		if capability.Type == name {
			return true
		}
		for _, alias := range capability.Aliases {
			if alias == name {
				return true
			}
		}
	}
	return false
}

// visibleChartPalette retains preferred chart order while replacing colors
// with less than 2:1 contrast on the chart canvas by a darker shade of the
// same accent, so a pale template accent stays in its hue family. Text inks
// (dk1 / dk2) are never a data colour: on a pale-accent template they would
// paint the third series solid black (go-slide-creator-orqni).
func visibleChartPalette(theme []svggen.ThemeColorInput, preferred []string, backgroundHex string) []string {
	background, err := svggen.ParseColor(backgroundHex)
	if err != nil {
		background = svggen.MustParseColor("#FFFFFF")
	}
	ordered := append([]string{}, preferred...)
	for i := 1; i <= 6; i++ {
		name := fmt.Sprintf("accent%d", i)
		for _, tc := range theme {
			if tc.Name == name {
				ordered = append(ordered, tc.RGB)
				break
			}
		}
	}
	// A malformed or monochrome theme may have fewer than six usable slots.
	// Borrow distinct default chart colors only after exhausting its own
	// palette, so multiple data series do not become identical.
	for _, color := range svggen.DefaultPalette().AccentColors() {
		ordered = append(ordered, color.Hex())
	}
	visible := make([]string, 0, 6)
	seen := make(map[string]bool, len(ordered))
	for _, hex := range ordered {
		color, err := svggen.ParseColor(hex)
		if err != nil {
			continue
		}
		if color = visibleShade(color, background); color.A == 0 {
			continue
		}
		key := strings.ToUpper(color.Hex())
		if seen[key] {
			continue
		}
		seen[key] = true
		visible = append(visible, key)
		if len(visible) == 6 {
			return visible
		}
	}
	if len(visible) == 0 {
		black := svggen.MustParseColor("#000000")
		white := svggen.MustParseColor("#FFFFFF")
		if white.ContrastWith(background) > black.ContrastWith(background) {
			visible = append(visible, white.Hex())
		} else {
			visible = append(visible, black.Hex())
		}
	}
	baseCount := len(visible)
	for len(visible) < 6 {
		visible = append(visible, visible[len(visible)%baseCount])
	}
	return visible
}

// tonalChartPalette returns the series palette derived from the theme's
// accents on the chart background (svggen.AccentSeriesPalette): accent1..6 in
// theme order, shaded to the fill contrast and, where two are too close to
// tell apart, replaced by shades of the accents. It never builds a grey ramp
// while the theme has an accent. It returns nil when the theme has no usable
// accent, so the caller falls back to the visible accent slots.
func tonalChartPalette(theme []svggen.ThemeColorInput, backgroundHex string) []string {
	background, err := svggen.ParseColor(backgroundHex)
	if err != nil {
		background = svggen.MustParseColor("#FFFFFF")
	}
	var accents []svggen.Color
	for _, name := range []string{"accent1", "accent2", "accent3", "accent4", "accent5", "accent6"} {
		for _, tc := range theme {
			if tc.Name != name {
				continue
			}
			if c, err := svggen.ParseColor(tc.RGB); err == nil {
				accents = append(accents, c)
			}
		}
	}
	palette := svggen.AccentSeriesPalette(accents, background)
	if len(palette) == 0 {
		return nil
	}
	out := make([]string, len(palette))
	for i, c := range palette {
		out[i] = strings.ToUpper(c.Hex())
	}
	return out
}

// visibleShade returns c when it has 2:1 contrast on background, otherwise the
// nearest shade of c (darker on a light canvas, lighter on a dark one) that
// does, or a zero Color when none does.
func visibleShade(c, background svggen.Color) svggen.Color {
	if c.ContrastWith(background) >= 2 {
		return c
	}
	for _, amount := range []float64{0.15, 0.3, 0.45, 0.6, 0.75} {
		d := c.Darken(amount)
		if !background.IsLight() {
			d = c.Lighten(amount)
		}
		if d.ContrastWith(background) >= 2 {
			return d
		}
	}
	return svggen.Color{}
}

// lookupBackgroundAndSurface returns the hex values for the theme's lt1 (slide
// background) and lt2 (alternate surface) colors. Either return value is "" if
// the corresponding entry is missing from the input.
// themeIsDarkInk reports a theme whose lt1 is darker than its dk1: the colours
// of a dark page after DarkDiagramTheme.
func themeIsDarkInk(colors []types.ThemeColor) bool {
	var dk, lt string
	for _, c := range colors {
		switch c.Name {
		case "dk1":
			dk = c.RGB
		case "lt1":
			lt = c.RGB
		}
	}
	d, derr := svggen.ParseColor(dk)
	l, lerr := svggen.ParseColor(lt)
	return derr == nil && lerr == nil && l.Luminance() < d.Luminance()
}

func lookupBackgroundAndSurface(colors []types.ThemeColor) (background, surface string) {
	for _, c := range colors {
		switch c.Name {
		case "lt1":
			background = c.RGB
		case "lt2":
			surface = c.RGB
		}
	}
	return background, surface
}
