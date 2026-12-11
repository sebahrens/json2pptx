package main

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// validateSlidesChartData runs svggen Validate() on chart/diagram content items
// across all slides, returning any validation issues as warning strings.
// This catches structural data problems (e.g., flat map for waterfall charts)
// before render time, surfacing them in the JSON output warnings array.
func validateSlidesChartData(slides []SlideInput) []string {
	var warnings []string
	for i, slide := range slides {
		for j, ci := range slide.Content {
			if ci.Type != "chart" && ci.Type != "diagram" {
				continue
			}
			warnings = append(warnings, validateContentDiagramData(ci, i+1, j+1)...)
		}
	}
	return warnings
}

// validateSlidesChartDiagnostics collects structured chart diagnostics from
// all chart/diagram content items across all slides. These are returned as
// FitFinding values suitable for inclusion in the fit_findings response array.
func validateSlidesChartDiagnostics(slides []SlideInput) []patterns.FitFinding {
	var findings []patterns.FitFinding
	for i, slide := range slides {
		for j, ci := range slide.Content {
			if ci.Type != "chart" && ci.Type != "diagram" {
				continue
			}
			findings = append(findings, collectChartDiagnostics(ci, i, j)...)
		}
	}
	return findings
}

// collectChartDiagnostics extracts structured ChartDiagnostic values from a
// content item's resolved DiagramSpec and converts them to FitFindings.
func collectChartDiagnostics(ci ContentInput, slideIdx, contentIdx int) []patterns.FitFinding {
	spec := contentDiagramSpec(ci)
	if spec == nil {
		return nil
	}

	var findings []patterns.FitFinding
	path := fmt.Sprintf("/slides/%d/content/%d", slideIdx, contentIdx)

	// Empty data → chart_data_empty finding.
	if len(spec.Data) == 0 {
		findings = append(findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    path,
				Code:    patterns.ErrCodeChartDataEmpty,
				Message: fmt.Sprintf("slide %d, content %d: %s data is empty; output will be blank", slideIdx+1, contentIdx+1, spec.Type),
				Fix: &patterns.FixSuggestion{
					Kind: "provide_data",
					Params: map[string]any{
						"chart_type": spec.Type,
					},
				},
			},
			Action: "refuse",
		})
	}

	// Convert ChartDiagnostics to FitFindings.
	for _, cd := range spec.ChartDiagnostics {
		f := patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    path,
				Code:    cd.Code,
				Message: fmt.Sprintf("slide %d, content %d: %s", slideIdx+1, contentIdx+1, cd.Message),
			},
			Action: "review",
		}
		// Attach fix suggestion based on diagnostic code.
		switch cd.Code {
		case patterns.ErrCodeChartValueCoerced:
			f.Fix = &patterns.FixSuggestion{
				Kind:   "provide_numeric_value",
				Params: cd.Details,
			}
		case patterns.ErrCodeChartShapeInferred:
			f.Fix = &patterns.FixSuggestion{
				Kind:   "provide_native_format",
				Params: cd.Details,
			}
		}
		if len(cd.Details) > 0 {
			f.ValidationError.Pattern = spec.Type
		}
		findings = append(findings, f)
	}

	return findings
}

// validateContentDiagramData resolves a chart/diagram ContentInput to a DiagramSpec
// and validates its data structure via the svggen registry. Returns warning
// strings for validation failures and flat-map auto-conversions.
func validateContentDiagramData(ci ContentInput, slideNum, contentNum int) []string {
	return validateDiagramSpecAll(contentDiagramSpec(ci), slideNum, contentNum)
}

// validateDiagramSpecAll checks a DiagramSpec for both flat-map conversion warnings
// and svggen data validation issues. Returns all warnings found.
func validateDiagramSpecAll(spec *types.DiagramSpec, slideNum, contentNum int) []string {
	if spec == nil || spec.Type == "" {
		return nil
	}

	var warnings []string

	// Collect flat-map auto-conversion warnings from buildChartData.
	for _, w := range spec.Warnings {
		warnings = append(warnings, fmt.Sprintf("slide %d, content %d: %s", slideNum, contentNum, w))
	}

	// Run svggen structural validation.
	if w := validateDiagramSpec(spec, slideNum, contentNum); w != "" {
		warnings = append(warnings, w)
	}

	return warnings
}

// validateDiagramSpec checks a DiagramSpec's data against the svggen registry's
// diagram-specific Validate() method. Returns a warning string or "".
func validateDiagramSpec(spec *types.DiagramSpec, slideNum, contentNum int) string {
	if spec == nil || spec.Type == "" {
		return ""
	}
	kind, err := diagramSpecDataError(spec)
	if err == nil {
		return ""
	}
	return fmt.Sprintf("slide %d, content %d: %s data validation: %v", slideNum, contentNum, kind, err)
}

// diagramSpecDataError runs the heatmap checks and the svggen registry's
// Validate() on a spec's data. kind names what failed ("heatmap" or the spec
// type); err is nil when the data passes or the type is unknown here.
func diagramSpecDataError(spec *types.DiagramSpec) (kind string, err error) {
	if spec.Type == "heatmap" {
		if scale, present := spec.Data["color_scale"]; present {
			if err := generator.ValidateHeatmapColorScale(scale); err != nil {
				return "heatmap", err
			}
		}
		if err := generator.ValidateHeatmapData(spec.Data); err != nil {
			return "heatmap", err
		}
	}

	req := &svggen.RequestEnvelope{
		Type: spec.Type,
		Data: spec.Data,
	}

	d := svggen.DefaultRegistry().Get(req.Type)
	if d == nil {
		return "", nil // unknown types are caught elsewhere
	}
	if err := d.Validate(req); err != nil {
		return spec.Type, err
	}
	return "", nil
}

// checkDiagramData refuses a diagram or chart whose data its renderer would
// not draw: a native diagram whose data carries a key the builder does not
// read, or whose every label parses empty (go-slide-creator-hdx2l), and an
// svggen diagram or chart whose data carries a key the renderer does not read
// at any level, or whose labels all parse empty (go-slide-creator-x9s5i). In a
// body placeholder an svggen failure would only degrade to a "Data
// unavailable" image, so the payload is refused before generation. value is
// the converted content value; anything but a *types.DiagramSpec passes.
func checkDiagramData(value any, slideNum, contentNum int) error {
	spec, ok := value.(*types.DiagramSpec)
	if !ok || spec == nil {
		return nil
	}
	// A chart or diagram that names no type cannot be drawn by anything: the
	// renderer refused it after conversion, as a generation failure nothing
	// had predicted (go-slide-creator-9k5fh).
	if strings.TrimSpace(spec.Type) == "" {
		return cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, contentNum-1), "slide %d, content %d: chart or diagram type is required: set \"type\" (e.g. \"bar\", \"timeline\")", slideNum, contentNum)
	}
	if generator.IsNativeDiagramType(spec) {
		if err := generator.ValidateNativeDiagramData(spec); err != nil {
			return cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, contentNum-1), "slide %d, content %d: diagram data: %w", slideNum, contentNum, err)
		}
		return nil
	}
	if err := svggen.CheckDataContract(spec.Type, spec.Data); err != nil {
		return cliSlideErrorAt(slidepath.ContentIndex(slideNum-1, contentNum-1), "slide %d, content %d: %s data: %w", slideNum, contentNum, spec.Type, err)
	}
	return nil
}

// scoreDiagramData checks a chart or diagram content item for basic data
// structure problems. Returns a list of issue strings (empty if no problems
// detected).
func scoreDiagramData(item ContentInput) []string {
	spec := contentDiagramSpec(item)
	if spec == nil {
		return nil // no data to inspect
	}
	return checkDiagramDataStructure(spec.Type, spec.Data)
}

// checkDiagramDataStructure scores a diagram's data map with the svggen
// validators (the same ones validateDiagramSpec uses) and returns issue
// descriptions for any structural problems found.
func checkDiagramDataStructure(diagramType string, data map[string]any) []string {
	if data == nil {
		return []string{fmt.Sprintf("%s has no data", diagramType)}
	}
	// Validate normalises aliases in place; run it on a copy so the authored
	// data stays untouched.
	copied := make(map[string]any, len(data))
	for k, v := range data {
		copied[k] = v
	}
	spec := &types.DiagramSpec{Type: diagramType, Data: copied}
	if kind, err := diagramSpecDataError(spec); err != nil {
		return []string{fmt.Sprintf("%s data validation: %v", kind, err)}
	}
	return nil
}
