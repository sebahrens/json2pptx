package fitfindings

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// UnrenderableDiagramFindings returns the diagram_render_failed refusals for a
// deck: every chart or diagram the renderer would reject outright (an unknown
// type such as "stacked-bar" for "stacked_bar", data it cannot draw). It is the
// one render-projection check plain validation always runs, because its result
// is not advisory — generation fails on the same input. A missing raster
// converter is an environment condition, not a defect in the deck, and is left
// to the full fit report.
func UnrenderableDiagramFindings(input *PresentationInput, analysis *types.TemplateAnalysis) []patterns.FitFinding {
	if input == nil || analysis == nil {
		return nil
	}
	theme := analysis.Theme
	if theme.Metadata == nil {
		theme.Metadata = analysis.Metadata
	}
	all := CollectChartDryRenderFindingsForTheme(input, &theme, "warn",
		true, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight)
	var failed []patterns.FitFinding
	for _, f := range all {
		if f.Code == patterns.ErrCodeDiagramRenderFailed && f.Action == "refuse" {
			failed = append(failed, f)
		}
	}
	return failed
}

// DiagramRenderFailures filters a finding set down to the charts and diagrams
// that failed to render.
func DiagramRenderFailures(findings []patterns.FitFinding) []patterns.FitFinding {
	var failed []patterns.FitFinding
	for _, f := range findings {
		if f.Code == patterns.ErrCodeDiagramRenderFailed && f.Action == "refuse" {
			failed = append(failed, f)
		}
	}
	return failed
}

// CollectChartDryRenderFindingsWithConverter iterates every slide's chart_value /
// diagram_value content item AND every diagram surface embedded in a slide's
// shape_grid (cell diagrams, composite sub_diagrams, and recursively nested
// sub-grids), invoking svggen.DryRender and converting the returned chart.*
// findings into patterns.FitFinding entries. This closes the
// validate → preview feedback loop for render-only findings (chart.tick_thinned,
// chart.label_clipped, chart.legend_overflow_dropped, chart.label_truncated,
// chart.scatter_label_skipped, etc.) so agents see them before paying the
// cost of a full generate — including for the embedded-diagram paths used in
// complex shape_grid slides (go-slide-creator-kzzl).
//
// It runs with no theme colours or body font (findings affected by geometry,
// not colour, are emitted) and the "warn" strict-fit mode; the template-aware
// entry point is CollectChartDryRenderFindingsInFrames.
// The explicit availability argument keeps dependency-state tests independent
// of the host PATH while production still probes the actual converter tools.
func CollectChartDryRenderFindingsWithConverter(input *PresentationInput, converterAvailable bool) []patterns.FitFinding {
	return CollectChartDryRenderFindingsResolved(input, nil, "", "warn", converterAvailable, nil, 0, 0)
}

// CollectChartDryRenderFindingsInFrames asks svggen about the frame generation
// will actually render into, not svggen's 800x600 default. A template's layout
// and post-fit grid cell can both materially change what labels fit.
func CollectChartDryRenderFindingsInFrames(
	input *PresentationInput,
	themeColors []types.ThemeColor,
	bodyFont, strictFit string,
	layouts []types.LayoutMetadata,
	slideWidth, slideHeight int64,
	tmpl ...chartTemplateStyle,
) []patterns.FitFinding {
	return CollectChartDryRenderFindingsResolved(input, themeColors, bodyFont, strictFit,
		generator.NewSVGConverter().IsPNGAvailable(), layouts, slideWidth, slideHeight, tmpl...)
}

// chartTemplateStyle is what a template's metadata adds to a chart's style on
// the generate path, beyond the theme colours: the declared series palette
// (data_palette, resolved to hex) and the semantic accent roles. The dry
// render applies it to each chart the way generation does, so both measure
// the same palette (go-slide-creator-xlkwt).
type chartTemplateStyle struct {
	DataPalette     []string
	semanticAccents map[string]string
}

// ChartTemplateStyleOf reads the template style from a theme that carries its
// template's metadata. A nil theme, or a template without metadata, adds
// nothing.
func ChartTemplateStyleOf(theme *types.ThemeInfo) chartTemplateStyle {
	if theme == nil {
		return chartTemplateStyle{}
	}
	tmpl := chartTemplateStyle{
		DataPalette:     resolveDataPalette(theme.Metadata, theme.Colors),
		semanticAccents: theme.SemanticAccents,
	}
	if len(tmpl.semanticAccents) == 0 && theme.Metadata != nil {
		tmpl.semanticAccents = theme.Metadata.SemanticAccents
	}
	return tmpl
}

// Apply returns spec with the template style injected as the render path
// injects it, on a copy; spec itself is never changed. A placeholder chart
// takes the series palette (unless it names its own colours) and the semantic
// accents (unless it names its own) — processDiagramContent in
// internal/generator/media.go. A grid-cell chart takes the series palette
// only — generateDiagramCellInserts in shape_grid.go.
func (t chartTemplateStyle) Apply(spec *types.DiagramSpec, gridSurface bool) *types.DiagramSpec {
	if spec == nil {
		return nil
	}
	ownColors := spec.Style != nil && len(spec.Style.Colors) > 0
	ownAccents := spec.Style != nil && len(spec.Style.SemanticAccents) > 0
	setPalette := !ownColors && len(t.DataPalette) > 0
	setAccents := !gridSurface && !ownAccents && len(t.semanticAccents) > 0
	if !setPalette && !setAccents {
		return spec
	}
	styled := cloneDiagramSpecForCell(spec)
	if setPalette {
		styled.Style.DataPalette = t.DataPalette
	}
	if setAccents {
		styled.Style.SemanticAccents = t.semanticAccents
	}
	return styled
}

func CollectChartDryRenderFindingsResolved(
	input *PresentationInput,
	themeColors []types.ThemeColor,
	bodyFont, strictFit string,
	converterAvailable bool,
	layouts []types.LayoutMetadata,
	slideWidth, slideHeight int64,
	tmplStyle ...chartTemplateStyle,
) []patterns.FitFinding {
	var tmpl chartTemplateStyle
	if len(tmplStyle) > 0 {
		tmpl = tmplStyle[0]
	}
	st := chartSlideTheme{Colors: themeColors, BodyFont: bodyFont, tmpl: tmpl}
	return collectChartDryRenderFindingsPerSlide(input, strictFit, converterAvailable, layouts, slideWidth, slideHeight,
		func(int) chartSlideTheme { return st })
}

// chartSlideTheme is what a chart's dry render takes from the slide's theme:
// the colours scheme refs resolve through, the body font text is measured in,
// and the template's chart style (data palette, semantic accents).
type chartSlideTheme struct {
	Colors   []types.ThemeColor
	BodyFont string
	tmpl     chartTemplateStyle
}

// CollectChartDryRenderFindingsForTheme is the dry render with every slide
// resolved through the theme of its own layout's master, as generation does
// (go-slide-creator-m6wue). theme is the template theme carrying the
// template's metadata.
func CollectChartDryRenderFindingsForTheme(input *PresentationInput, theme *types.ThemeInfo, strictFit string, converterAvailable bool, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) []patterns.FitFinding {
	return collectChartDryRenderFindingsPerSlide(input, strictFit, converterAvailable, layouts, slideWidth, slideHeight,
		ChartThemeResolver(theme, input, layouts))
}

// ChartThemeResolver gives each slide's chart theme: the colours, body font and
// template chart style of the theme of the slide's layout.
func ChartThemeResolver(theme *types.ThemeInfo, input *PresentationInput, layouts []types.LayoutMetadata) func(slideIdx int) chartSlideTheme {
	cache := map[*types.ThemeInfo]chartSlideTheme{}
	themes, _ := SlideLayoutThemes(input, layouts, theme)
	return func(slideIdx int) chartSlideTheme {
		th := theme
		if slideIdx >= 0 && slideIdx < len(themes) {
			th = themes[slideIdx]
		}
		st, ok := cache[th]
		if !ok {
			if th != nil {
				st = chartSlideTheme{Colors: th.Colors, BodyFont: th.BodyFont, tmpl: ChartTemplateStyleOf(th)}
			}
			cache[th] = st
		}
		return st
	}
}

func collectChartDryRenderFindingsPerSlide(
	input *PresentationInput,
	strictFit string,
	converterAvailable bool,
	layouts []types.LayoutMetadata,
	slideWidth, slideHeight int64,
	themeOf func(slideIdx int) chartSlideTheme,
) []patterns.FitFinding {
	if input == nil || len(input.Slides) == 0 {
		return nil
	}
	var findings []patterns.FitFinding
	viewingMode := tokens.ParseViewingMode(input.ViewingMode)
	predictedLayouts := predictSlideLayouts(input, layouts)
	rhythmGrid := resolvedValidRhythmGrid(input, layouts, slideWidth, slideHeight)
	for slideIdx, slide := range input.Slides {
		layout := predictedLayouts[slideIdx]
		st := themeOf(slideIdx)
		themeColors, bodyFont, tmpl := st.Colors, st.BodyFont, st.tmpl
		// A placeholder chart is rendered at the deck's viewing mode and
		// without a title the slide title already carries; the dry render
		// measures that chart, not one with reading-mode labels under a title
		// band generate never draws (go-slide-creator-no0bx).
		_, slideTitle := extractTitleText(slide)
		// Placeholder content charts/diagrams use the same JSON Pointer
		// grammar as shape-grid findings and repair_slide.
		for contentIdx, item := range slide.Content {
			findings = append(findings, contentItemDryRenderFindings(item, input.ChartOutput, slideIdx, contentIdx, layout, slideTitle, themeColors, bodyFont, strictFit, viewingMode, tmpl)...)
		}

		// Shape-grid diagram surfaces. Paths use the slidepath JSON Pointer
		// convention shared with the structural detectors (e.g.
		// checkGridDiagramPreflight), so a dry-render finding and a structural
		// finding for the same cell agree on the cell identity.
		if slide.ShapeGrid != nil {
			geom, _ := patternExpansionGeometry(slide, layouts, slideWidth, slideHeight, rhythmGrid)
			result := resolveGridForStructural(slide.ShapeGrid, geom.OverrideBounds, geom.Zone, slideWidth, slideHeight)
			findings = append(findings, collectGridDryRenderFindingsResolved(
				slide.ShapeGrid, slidepath.ShapeGrid(slideIdx), themeColors, bodyFont, strictFit,
				converterAvailable, result, slideWidth, slideHeight, viewingMode, tmpl)...)
		} else if slide.Pattern != nil {
			// Named patterns that embed charts (chart-insights-split, ...)
			// are only expanded at generate time; expand them here so their
			// charts get the same dry-render as raw shape_grid diagrams
			// (go-slide-creator-yzbo). Paths are rooted at the pattern.
			geom, frame := patternExpansionGeometry(slide, layouts, slideWidth, slideHeight, rhythmGrid)
			pg, _ := hooks.ExpandSlidePatternGridWithWarningsAtBounds(&slide, slideIdx, slideWidth, slideHeight, nil,
				patterns.LayoutBounds{X: frame.X, Y: frame.Y, Width: frame.CX, Height: frame.CY}, geom.Zone)
			if pg == nil {
				continue
			}
			result := resolveGridForStructural(pg, geom.OverrideBounds, geom.Zone, slideWidth, slideHeight)
			findings = append(findings, collectGridDryRenderFindingsResolved(
				pg, slidepath.SlideField(slideIdx, "pattern"), themeColors, bodyFont, strictFit,
				converterAvailable, result, slideWidth, slideHeight, viewingMode, tmpl)...)
		}
	}
	return chartFindingsAtAuthoredPaths(input, findings)
}

// contentItemDryRenderFindings dry-renders one placeholder content item: a
// chart or a diagram. Other item types raise nothing.
func contentItemDryRenderFindings(item ContentInput, chartOutput string, slideIdx, contentIdx int, layout *types.LayoutMetadata, slideTitle string, themeColors []types.ThemeColor, bodyFont, strictFit string, viewingMode tokens.ViewingMode, tmpl chartTemplateStyle) []patterns.FitFinding {
	var findings []patterns.FitFinding
	bounds := tablePlaceholderBounds(item.PlaceholderID, layout)
	switch item.Type {
	case "chart":
		if item.ChartValue == nil {
			return findings
		}
		// ToDiagramSpec is the SAME conversion the render path runs: a
		// dry run must validate the payload the renderer builds, not
		// the authored shorthand (go-slide-creator-r87g).
		spec := tmpl.Apply(generator.WithoutDuplicateChartTitle(item.ChartValue.ToDiagramSpec(), slideTitle), false)
		path := slidepath.ContentField(slideIdx, contentIdx, "chart_value")
		// With chart_output native a simple chart is written as an
		// editable chart part: the picture analysis (negative slices
		// dropped, labels clipped) describes a drawing that is not in
		// the deck, so it is not raised (go-slide-creator-h4jqf).
		if chartOutput == generator.ChartOutputNative && generator.NativeChartWritten(spec) {
			// The native chart drops negative pie slices as the
			// picture does, so that one finding still holds.
			for _, f := range DryRenderSpecInBounds(spec, themeColors, bodyFont, strictFit, path, false, bounds, viewingMode) {
				if f.Code == "chart.negative_pie_slice" {
					findings = append(findings, f)
				}
			}
			return findings
		}
		findings = append(findings,
			DryRenderSpecInBounds(spec, themeColors, bodyFont, strictFit, path, false, bounds, viewingMode)...)
	case "diagram":
		if item.DiagramValue == nil {
			return findings
		}
		path := slidepath.ContentField(slideIdx, contentIdx, "diagram_value")
		findings = append(findings,
			DryRenderSpecInBounds(tmpl.Apply(generator.WithoutDuplicateChartTitle(item.DiagramValue, slideTitle), false), themeColors, bodyFont, strictFit, path, false, bounds, viewingMode)...)
		// Native diagrams: lay the shapes out in this template's
		// placeholder and run generation's written-scale scan, so a
		// refusal generate would raise is an error here first
		// (go-slide-creator-y72c3).
		findings = append(findings, generator.NativeDiagramReadabilityPreflight(
			item.DiagramValue, bounds, bodyFont, themeColors, viewingMode, path)...)
		// ... and the words its shapes break mid-word
		// (go-slide-creator-v74wv).
		findings = append(findings, generator.NativeDiagramWordFitPreflight(
			item.DiagramValue, bounds, bodyFont, themeColors, path)...)
	}
	return findings
}

// collectGridDryRenderFindings recursively walks a shape grid's rows and cells,
// invoking svggen.DryRender for every embedded diagram surface: a cell's direct
// diagram, a composite cell's sub_diagram, and any diagram inside a recursively
// nested sub-grid.
//
// basePath is the slidepath JSON Pointer of the grid itself —
// "/slides/{i}/shape_grid" for a top-level grid, or ".../cells/{c}/grid" for a
// nested one. Row/cell/field segments are appended so each finding pins the
// owning cell and subfield. For a top-level cell diagram this yields exactly
// slidepath.GridCellField(slideIdx, ri, ci, "diagram"), matching the path the
// structural diagram detectors emit.
func collectGridDryRenderFindingsResolved(
	grid *ShapeGridInput,
	basePath string,
	themeColors []types.ThemeColor,
	bodyFont, strictFit string,
	converterAvailable bool,
	result *shapegrid.ResolveResult,
	slideWidth, slideHeight int64,
	viewingMode tokens.ViewingMode,
	tmpl chartTemplateStyle,
) []patterns.FitFinding {
	if grid == nil {
		return nil
	}
	var findings []patterns.FitFinding
	for ri, row := range grid.Rows {
		for ci, cell := range row.Cells {
			if cell == nil {
				continue
			}
			cellPath := fmt.Sprintf("%s/rows/%d/cells/%d", basePath, ri, ci)
			// Bounds are resolved by column, which differs from ci after a
			// column-spanning cell — every horizontal compose segment after a
			// multi-column one. Looking them up by ci found none, and the
			// segment's diagrams were never dry-rendered
			// (go-slide-creator-epch2).
			col, ok := gridCellResolvedColumn(grid, ri, ci)
			if !ok {
				col = ci
			}
			diagramBounds := resolvedGridCellBounds(result, ri, col, shapegrid.CellKindDiagram)
			if cell.Diagram != nil {
				findings = append(findings, dryRenderGridSpecInBounds(
					cell.Diagram, themeColors, bodyFont, strictFit, cellPath+"/diagram", converterAvailable, diagramBounds, viewingMode, tmpl)...)
			}
			if cell.Composite != nil && cell.Composite.SubDiagram != nil {
				findings = append(findings, dryRenderGridSpecInBounds(
					cell.Composite.SubDiagram, themeColors, bodyFont, strictFit, cellPath+"/composite/sub_diagram", converterAvailable, diagramBounds, viewingMode, tmpl)...)
			}
			if cell.Grid != nil {
				var nested *shapegrid.ResolveResult
				if parent := resolvedGridCellBounds(result, ri, col, shapegrid.CellKindSubGrid); parent.Width > 0 && parent.Height > 0 {
					inset := pptx.RectEmu{X: parent.X + subGridInsetEMU, Y: parent.Y + subGridInsetEMU,
						CX: parent.Width - 2*subGridInsetEMU, CY: parent.Height - 2*subGridInsetEMU}
					if inset.CX <= 0 || inset.CY <= 0 {
						inset = pptx.RectEmu{X: parent.X, Y: parent.Y, CX: parent.Width, CY: parent.Height}
					}
					nested = resolveGridForStructural(cell.Grid, &inset, nil, slideWidth, slideHeight, result.SubGridPeers)
				}
				findings = append(findings, collectGridDryRenderFindingsResolved(
					cell.Grid, cellPath+"/grid", themeColors, bodyFont, strictFit,
					converterAvailable, nested, slideWidth, slideHeight, viewingMode, tmpl)...)
			}
		}
	}
	return findings
}

func resolvedGridCellBounds(result *shapegrid.ResolveResult, row, col int, kind shapegrid.CellKind) types.BoundingBox {
	if result == nil {
		return types.BoundingBox{}
	}
	for _, cell := range result.Cells {
		if cell.RowIdx == row && cell.ColIdx == col && cell.Kind == kind {
			return types.BoundingBox{X: cell.Bounds.X, Y: cell.Bounds.Y, Width: cell.Bounds.CX, Height: cell.Bounds.CY}
		}
	}
	return types.BoundingBox{}
}

// dryRenderGridSpecInBounds is dryRenderSpec for shape_grid
// (and pattern-expanded) diagram cells. Generate aborts the deck when such a
// cell fails to render, so a dry-render error is surfaced as a
// diagram_render_failed finding with action "refuse" instead of being
// dropped (go-slide-creator-yzbo).
func dryRenderGridSpecInBounds(
	spec *types.DiagramSpec,
	themeColors []types.ThemeColor,
	bodyFont, strictFit, path string,
	converterAvailable bool,
	bounds types.BoundingBox,
	viewingMode tokens.ViewingMode,
	tmpl chartTemplateStyle,
) []patterns.FitFinding {
	findings := DryRenderSpecInBounds(tmpl.Apply(spec, true), themeColors, bodyFont, strictFit, path, true, bounds, viewingMode)
	// A native diagram in a region is laid out at the region's actual size
	// with the same bounded adapter generate uses; a region too small for
	// readable text is refused here first (go-slide-creator-3grgs).
	if generator.DiagramGridPipeline(spec) == "native_ooxml" {
		if f := generator.NativeDiagramRegionPreflight(spec, generator.NativeDiagramRegion{
			Bounds: bounds, ThemeColors: themeColors, FontName: bodyFont, Path: path,
		}); f != nil {
			findings = append(findings, *f)
			return findings
		}
		findings = append(findings, generator.NativeDiagramWordFitPreflight(spec, bounds, bodyFont, themeColors, path)...)
		return findings
	}
	if converterAvailable || spec == nil || spec.Type == "" {
		return findings
	}
	return append(findings, patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: spec.Type,
			Path:    path,
			Code:    patterns.ErrCodeDiagramRenderFailed,
			Message: generator.GridDiagramConverterMissingMessage,
			Fix: &patterns.FixSuggestion{
				Kind:   "review",
				Params: map[string]any{"reason": generator.GridDiagramConverterMissingMessage},
			},
		},
		Action: "refuse",
	})
}

func DryRenderSpecInBounds(
	spec *types.DiagramSpec,
	themeColors []types.ThemeColor,
	bodyFont, strictFit, path string,
	gridSurface bool,
	bounds types.BoundingBox,
	viewingModes ...tokens.ViewingMode,
) []patterns.FitFinding {
	if spec == nil || spec.Type == "" {
		return nil
	}
	colorFindings := generator.SvggenFindingsToFit(
		generator.DiagramStyleColorFindings(spec, themeColors), spec.Type, path)
	// Half the diagram catalogue is drawn as native OOXML shapes by
	// internal/generator, not by svggen, and svggen answers "unknown diagram
	// type" for those. Reporting that as a REFUSE would claim a grey "Data
	// unavailable" placeholder for a diagram that renders perfectly; validate is
	// the precondition gate SKILL.md tells agents to trust, so a false refuse
	// there is worse than no finding (go-slide-creator-r87g). A type neither
	// renderer owns still refuses: that one really does become a placeholder.
	if generator.IsNativeDiagramType(spec) {
		return generator.NativeDiagramPreflight(spec, bodyFont, path)
	}
	req := DryRenderRequest(spec, themeColors, bodyFont, strictFit, gridSurface, bounds, viewingModes...)
	dryFindings, renderErr := svggen.DryRender(req)
	dryFindings = append(dryFindings, generator.ChartPaletteFindings(req)...)
	out := colorFindings
	if renderErr != nil {
		// Both outcomes lose the visual, so both refuse. A grid/pattern surface
		// aborts generation outright; a content placeholder degrades to a
		// slide-sized grey "Data unavailable" box, which validate must predict
		// so a deck does not ship the placeholder unreported (go-slide-creator-rrjj).
		outcome := "render as a \"Data unavailable\" placeholder instead of the chart"
		if gridSurface {
			outcome = "fail to render and abort generation"
		}
		out = append(out, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Pattern: spec.Type,
				Path:    path,
				Code:    patterns.ErrCodeDiagramRenderFailed,
				Message: fmt.Sprintf("diagram would %s: %v", outcome, renderErr),
				Fix: &patterns.FixSuggestion{
					Kind:   "review",
					Params: map[string]any{"diagram_type": spec.Type, "reason": renderErr.Error()},
				},
			},
			Action: "refuse",
		})
	}
	if len(dryFindings) == 0 {
		return out
	}
	// One conversion, shared with the render path, so a dry-run finding and the
	// same finding raised while actually drawing agree on code, path and action.
	return append(out, generator.SvggenFindingsToFit(dryFindings, spec.Type, path)...)
}

// DryRenderRequest builds the svggen request the dry render measures: the
// chart generate will draw, at its size, viewing mode, title and palette.
func DryRenderRequest(
	spec *types.DiagramSpec,
	themeColors []types.ThemeColor,
	bodyFont, strictFit string,
	gridSurface bool,
	bounds types.BoundingBox,
	viewingModes ...tokens.ViewingMode,
) *svggen.RequestEnvelope {
	// Build the request with generation's own converter, so the dry render
	// sees the template's theme: its text and background inks, the tonal
	// series ladder a chart takes on a template without a data palette, the
	// transparent chart canvas, the value format and the title drop. A second
	// hand-built request measured every chart on svggen's default palette
	// (go-slide-creator-akleu).
	sized := *spec
	sized.Width, sized.Height, _ = generator.ResolveDiagramRenderDimensions(spec, bounds)
	req := generator.DiagramRenderRequest(&sized, themeColors, strictFit)
	req.Output.Width, req.Output.Height = sized.Width, sized.Height
	// Generate asks for the PNG fallback too; a dry render only reads findings,
	// which are measured on the drawing and not on its encoding, so it must not
	// pay for rasterising and compressing a picture nobody keeps.
	req.Output.Format = "svg"
	mode := tokens.ViewingModePresentation
	if len(viewingModes) > 0 {
		mode = viewingModes[0]
		if !gridSurface {
			// The placeholder render sets the viewing mode and nothing else
			// of the placement (renderDiagramSpecFull with a nil placement).
			req.Style.ViewingMode = string(mode)
		}
	}
	if gridSurface && bounds.Width > 0 && bounds.Height > 0 {
		req.Style.PlacementWidthPt = float64(bounds.Width) / float64(types.EMUPerPoint)
		req.Style.PlacementHeightPt = float64(bounds.Height) / float64(types.EMUPerPoint)
		req.Style.MinReadablePt = float64(tokens.MinReadableHPt(mode, tokens.TextRoleBody)) / 100
		req.Style.ViewingMode = string(mode)
	}
	// Font: measure label fit under the same typeface the renderer will use.
	// An explicit per-diagram style.font_family wins; otherwise fall back to the
	// template body font (matching resolveDiagramWithMetadata /
	// generateDiagramCellInserts on the render path). svggen defaults an empty
	// FontFamily to Arial, so leaving it unset would measure label-fit findings
	// under a different font than the rendered diagram.
	if spec.Style != nil && spec.Style.FontFamily != "" {
		req.Style.FontFamily = spec.Style.FontFamily
	} else if bodyFont != "" {
		req.Style.FontFamily = bodyFont
	}
	return req
}
