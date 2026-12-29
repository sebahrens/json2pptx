package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// validateTemplateResult is the JSON-serializable output of validate-template.
// The structural fields (template, aspect_ratio, theme, layouts, capabilities)
// describe what the template can do; every coded error and warning is folded
// into the single Findings envelope (the shared agent-facing diagnostic
// surface). See docs/AGENT_DIAGNOSTICS.md for the envelope contract.
type validateTemplateResult struct {
	Valid       bool                     `json:"valid"`
	Template    string                   `json:"template"`
	AspectRatio string                   `json:"aspect_ratio"`
	Theme       validateTemplateTheme    `json:"theme"`
	Layouts     []validateTemplateLayout `json:"layouts"`
	// DeclaredLayouts is the number of layouts the file declares (the count
	// list_templates and examine_template report); Layouts also lists any
	// synthesised ones, marked.
	DeclaredLayouts int                         `json:"declared_layouts"`
	Capabilities    validateTemplateCapabilites `json:"capabilities"`
	// MetadataSources names the documents merged into the template's metadata
	// when a sidecar contributed; omitted otherwise (go-slide-creator-mewec).
	MetadataSources []template.MetadataSource `json:"metadata_sources,omitempty"`

	// Findings is the agent-facing diagnostic surface: a FindingEnvelope
	// carrying every coded TPL.* template-validation error and warning, ordered
	// highest-severity first.
	Findings diagnostics.FindingEnvelope `json:"findings"`
}

// validateTemplateTheme is the theme section of the JSON output.
type validateTemplateTheme struct {
	Name      string            `json:"name"`
	TitleFont string            `json:"title_font"`
	BodyFont  string            `json:"body_font"`
	Colors    map[string]string `json:"colors"`
}

// validateTemplateLayout is a single layout in the JSON output.
type validateTemplateLayout struct {
	Index int      `json:"index"`
	Name  string   `json:"name"`
	ID    string   `json:"id"`
	Tags  []string `json:"tags"`
	// PlaceholderCount is the number of placeholders in the layout part,
	// including the title; Placeholders lists them with --verbose or
	// --layouts-detail.
	PlaceholderCount int `json:"placeholder_count"`
	// Synthesized marks a layout the engine drew because the template lacked
	// it: it is not one of the file's declared layouts.
	Synthesized  bool                             `json:"synthesized,omitempty"`
	Placeholders []validateTemplatePlaceholder    `json:"placeholders,omitempty"`
	Capacity     validateTemplateCapacityEstimate `json:"capacity"`
}

// validateTemplatePlaceholder is a placeholder in the JSON output.
type validateTemplatePlaceholder struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	Index           int    `json:"index"`
	MaxChars        int    `json:"max_chars"`
	MaxCharsPerLine int    `json:"max_chars_per_line,omitempty"`

	// --layouts-detail only: the authored shape name and the box in points.
	ShapeName string  `json:"shape_name,omitempty"`
	XPt       float64 `json:"x_pt,omitempty"`
	YPt       float64 `json:"y_pt,omitempty"`
	WidthPt   float64 `json:"width_pt,omitempty"`
	HeightPt  float64 `json:"height_pt,omitempty"`
}

// validateTemplateCapacityEstimate is the capacity estimate in the JSON output.
type validateTemplateCapacityEstimate struct {
	MaxBullets    int  `json:"max_bullets"`
	MaxTextLines  int  `json:"max_text_lines"`
	HasImageSlot  bool `json:"has_image_slot"`
	HasChartSlot  bool `json:"has_chart_slot"`
	TextHeavy     bool `json:"text_heavy"`
	VisualFocused bool `json:"visual_focused"`
}

// validateTemplateCapabilites summarizes what the template can do.
type validateTemplateCapabilites struct {
	ChartCapable        bool `json:"chart_capable"`
	ImageCapable        bool `json:"image_capable"`
	HasChartPlaceholder bool `json:"has_chart_placeholder"`
	HasImagePlaceholder bool `json:"has_image_placeholder"`
	TwoColumn           bool `json:"two-column"`
	Synthesized         bool `json:"synthesized"`
	// SynthesizedTwoColumn / SynthesizedBlankTitle say which capability the
	// engine synthesizes: a native layout supplies the rest.
	SynthesizedTwoColumn  bool `json:"synthesized_two_column,omitempty"`
	SynthesizedBlankTitle bool `json:"synthesized_blank_title,omitempty"`
}

// runValidateTemplate implements the validate-template subcommand.
func runValidateTemplate() error {
	fs := flag.NewFlagSet("validate-template", flag.ContinueOnError)
	metadataFlag(fs)
	strict := fs.Bool("strict", false, "fail on warnings, not just errors")
	jsonOutput := fs.Bool("json", false, "output as JSON")
	verbose := fs.Bool("verbose", false, "show placeholder details")
	detail := fs.Bool("layouts-detail", false, "list every placeholder per layout: canonical id, idx, type, authored shape name, box in points")
	var allow []string
	fs.Func("allow", "suppress conformance WARN checks whose name starts with this text (repeatable; FAILs are never suppressed)", func(v string) error {
		allow = append(allow, v)
		return nil
	})
	fs.Usage = cliDefaultUsage(fs, "validate-template [options] <template.pptx>",
		"Check that a template has the layouts and theme the engine needs.")

	if err := cliParse(fs, os.Args[1:]); err != nil {
		return err
	}

	args := fs.Args()
	if len(args) != 1 {
		return fmt.Errorf("usage: json2pptx validate-template [--strict] [--allow <check>] [--json] [--verbose] [--layouts-detail] <template.pptx>")
	}
	templatePath := args[0]

	// Open template
	reader, err := template.OpenTemplate(templatePath)
	if err != nil {
		return fmt.Errorf("failed to open template: %w", err)
	}
	defer func() { _ = reader.Close() }()

	analysis, err := getOrAnalyzeTemplate(templatePath, nil)
	if err != nil {
		return fmt.Errorf("analyze template: %w", err)
	}
	layouts, theme, aspectRatio := analysis.Layouts, analysis.Theme, analysis.AspectRatio
	// Strict inspection still reports the metadata evidence instead of silently
	// treating a cached soft-mode warning as valid.
	validationResult := template.ValidateTemplateMetadata(reader, *strict)

	// Determine capabilities
	caps := detectCapabilities(layouts, analysis.Synthesis)

	// Run heuristic checks
	sectionNumberDiags := checkSectionNumberNaming(layouts)
	sectionNumberDiags = append(sectionNumberDiags, checkRenderableCoverDiags(layouts)...)

	// Valid must not reflect only the optional metadata JSON, or templates with
	// no content layout, no theme or dangling relationships report
	// Valid: true and then fail to generate. Every template-check FAIL is
	// folded in as an error finding (go-slide-creator-csclk.35).
	templateName := filepath.Base(templatePath)
	conformance, err := template.CheckConformanceReader(reader, templateName)
	if err != nil {
		return fmt.Errorf("failed to check template conformance: %w", err)
	}
	conformance.ApplyAllow(allow)
	conformanceDiags := conformanceDiagnostics(conformance)
	valid := validationResult.Valid && conformance.FailCount() == 0 && len(checkRenderableCoverDiags(layouts)) == 0
	if *strict && conformance.WarnCount() > 0 {
		valid = false
	}

	// Build result
	result := validateTemplateResult{
		Valid:           valid,
		Template:        templateName,
		AspectRatio:     aspectRatio,
		Theme:           buildThemeOutput(theme),
		DeclaredLayouts: len(layouts) - analysis.SynthesizedLayoutCount(),
		Layouts:         buildLayoutsOutput(layouts, *verbose || *detail, shapeNamesFor(reader, layouts, *detail)),
		Capabilities:    caps,
		MetadataSources: validationResult.MetadataSources,
		Findings:        buildTemplateFindings(templateName, append(validationResult.Diagnostics, conformanceDiags...), sectionNumberDiags),
	}

	// Output
	if *jsonOutput {
		return outputJSON(result)
	}
	outputText(result, *verbose || *detail)

	// Return error for invalid templates so the caller (dispatch) sets exit code
	if !valid {
		return fmt.Errorf("template validation failed")
	}
	return nil
}

// detectCapabilities scans layouts for known capability tags.
func detectCapabilities(layouts []types.LayoutMetadata, synthesis *types.SynthesisManifest) validateTemplateCapabilites {
	// The renderer can place charts and images in ordinary content/grid regions;
	// dedicated placeholder types only describe convenient authored slots.
	caps := validateTemplateCapabilites{ChartCapable: len(layouts) > 0, ImageCapable: len(layouts) > 0}
	synthesized := synthesis != nil && len(synthesis.LayoutIDs) > 0
	synthesizedIDs := map[string]bool{}
	if synthesis != nil {
		for _, id := range synthesis.LayoutIDs {
			synthesizedIDs[id] = true
		}
	}

	for _, layout := range layouts {
		caps.scanLayout(layout, synthesizedIDs[layout.ID])
	}
	// A native two-column layout wins over a synthesized one: only report the
	// capability as synthesized when no native layout carries it.
	for _, layout := range layouts {
		if synthesizedIDs[layout.ID] {
			continue
		}
		for _, tag := range layout.Tags {
			if tag == "two-column" {
				caps.SynthesizedTwoColumn = false
			}
			if tag == "blank-title" {
				caps.SynthesizedBlankTitle = false
			}
		}
	}

	caps.Synthesized = synthesized
	return caps
}

// scanLayout records the capabilities one layout's placeholders and tags show.
func (c *validateTemplateCapabilites) scanLayout(layout types.LayoutMetadata, isSynthetic bool) {
	for _, ph := range layout.Placeholders {
		if ph.Type == types.PlaceholderChart {
			c.HasChartPlaceholder = true
		}
		if ph.Type == types.PlaceholderImage {
			c.HasImagePlaceholder = true
		}
	}
	for _, tag := range layout.Tags {
		if tag == "two-column" {
			c.TwoColumn = true
			if isSynthetic {
				c.SynthesizedTwoColumn = true
			}
		}
		if tag == "blank-title" && isSynthetic {
			c.SynthesizedBlankTitle = true
		}
	}
}

// buildThemeOutput converts ThemeInfo to the output format.
func buildThemeOutput(theme types.ThemeInfo) validateTemplateTheme {
	colors := make(map[string]string, len(theme.Colors))
	for _, c := range theme.Colors {
		colors[c.Name] = c.RGB
	}
	return validateTemplateTheme{
		Name:      theme.Name,
		TitleFont: theme.TitleFont,
		BodyFont:  theme.BodyFont,
		Colors:    colors,
	}
}

// shapeNamesFor reads the authored placeholder shape names per layout (by
// layout id) for --layouts-detail; nil otherwise.
func shapeNamesFor(reader *template.Reader, layouts []types.LayoutMetadata, detail bool) map[string][]string {
	if !detail {
		return nil
	}
	names := make(map[string][]string, len(layouts))
	for _, l := range layouts {
		names[l.ID] = template.PlaceholderShapeNames(reader, l.ID)
	}
	return names
}

// buildLayoutsOutput converts layouts to the output format. shapeNames, when
// non-nil, adds the authored shape name and the box in points per placeholder.
func buildLayoutsOutput(layouts []types.LayoutMetadata, verbose bool, shapeNames map[string][]string) []validateTemplateLayout {
	out := make([]validateTemplateLayout, len(layouts))
	for i, l := range layouts {
		vl := validateTemplateLayout{
			Index:            l.Index,
			Name:             l.Name,
			ID:               l.ID,
			Tags:             l.Tags,
			PlaceholderCount: len(l.Placeholders),
			Synthesized:      l.Synthesized,
			Capacity: validateTemplateCapacityEstimate{
				MaxBullets:    l.Capacity.MaxBullets,
				MaxTextLines:  l.Capacity.MaxTextLines,
				HasImageSlot:  l.Capacity.HasImageSlot,
				HasChartSlot:  l.Capacity.HasChartSlot,
				TextHeavy:     l.Capacity.TextHeavy,
				VisualFocused: l.Capacity.VisualFocused,
			},
		}
		if verbose {
			phs := make([]validateTemplatePlaceholder, len(l.Placeholders))
			for j, ph := range l.Placeholders {
				phs[j] = validateTemplatePlaceholder{
					ID:              ph.ID,
					Type:            string(ph.Type),
					Index:           ph.Index,
					MaxChars:        generator.ReportedMaxChars(&ph),
					MaxCharsPerLine: generator.ReportedMaxCharsPerLine(&ph),
				}
				if shapeNames != nil {
					if names := shapeNames[l.ID]; len(names) == len(l.Placeholders) {
						phs[j].ShapeName = names[j]
					}
					phs[j].XPt = float64(ph.Bounds.X) / types.EMUPerPoint
					phs[j].YPt = float64(ph.Bounds.Y) / types.EMUPerPoint
					phs[j].WidthPt = float64(ph.Bounds.Width) / types.EMUPerPoint
					phs[j].HeightPt = float64(ph.Bounds.Height) / types.EMUPerPoint
				}
			}
			vl.Placeholders = phs
		}
		if vl.Tags == nil {
			vl.Tags = []string{}
		}
		out[i] = vl
	}
	return out
}

// conformanceDiagnostics converts every template-check FAIL into an
// error-severity TEMPLATE_ERROR and every WARN into a warning-severity
// TEMPLATE_CHECK_WARNING diagnostic, so validate-template and template-check report the same set.
func conformanceDiagnostics(report *template.ConformanceReport) []diagnostics.Diagnostic {
	var ds []diagnostics.Diagnostic
	for _, c := range report.Checks {
		code, sev, label := diagnostics.CodeTemplateError, diagnostics.SeverityError, "FAIL"
		switch c.Status {
		case template.ConformanceStatusFail:
		case template.ConformanceStatusWarn:
			code, sev, label = diagnostics.CodeTemplateCheckWarning, diagnostics.SeverityWarning, "WARN"
		default:
			continue
		}
		msg := "template-check " + label + ": " + c.Check
		if c.Detail != "" {
			msg += " — " + c.Detail
		}
		ds = append(ds, diagnostics.Diagnostic{
			Code:     code,
			Severity: sev,
			Message:  msg,
			Details:  map[string]any{"category": c.Category, "check": c.Check},
		})
	}
	return ds
}

// buildTemplateFindings folds the metadata-validation diagnostics and the
// heuristic section-number diagnostics into the single FindingEnvelope returned
// by validate-template. Findings are stably sorted by descending severity so
// findings[0] is the highest-severity issue, matching the convention of the
// other diagnostic-bearing surfaces (see dry_run.go buildFindingsEnvelope).
func buildTemplateFindings(templateName string, metaDiags, sectionDiags []diagnostics.Diagnostic) diagnostics.FindingEnvelope {
	ds := make([]diagnostics.Diagnostic, 0, len(metaDiags)+len(sectionDiags))
	ds = append(ds, metaDiags...)
	ds = append(ds, sectionDiags...)
	sort.SliceStable(ds, func(i, j int) bool {
		return severityRank(ds[i].Severity) < severityRank(ds[j].Severity)
	})
	return diagnostics.BuildEnvelope(diagnostics.EnvelopeOptions{
		Subcommand: "validate-template",
		Template:   templateName,
	}, ds)
}

// outputJSON writes the result as JSON to stdout.
func outputJSON(result validateTemplateResult) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(result)
}

// outputText writes the result as human-readable text to stdout.
func outputText(result validateTemplateResult, verbose bool) {
	fmt.Printf("Template: %s\n", result.Template)
	fmt.Printf("Aspect Ratio: %s\n", result.AspectRatio)
	fmt.Printf("Valid: %t\n", result.Valid)
	for i, s := range result.MetadataSources {
		label := "Metadata sources: "
		if i > 0 {
			label = "                  "
		}
		fmt.Printf("%s%s (%s)\n", label, s.Path, s.Kind)
	}

	// Theme
	fmt.Println()
	fmt.Println("Theme:")
	fmt.Printf("  Name: %s\n", result.Theme.Name)
	fmt.Printf("  Title Font: %s\n", result.Theme.TitleFont)
	fmt.Printf("  Body Font: %s\n", result.Theme.BodyFont)
	if len(result.Theme.Colors) > 0 {
		colorStrs := make([]string, 0, len(result.Theme.Colors))
		for _, name := range themeColorOrder() {
			if rgb, ok := result.Theme.Colors[name]; ok {
				colorStrs = append(colorStrs, rgb)
			}
		}
		fmt.Printf("  Colors: %s\n", strings.Join(colorStrs, ", "))
	}

	// Layouts
	fmt.Println()
	if n := len(result.Layouts) - result.DeclaredLayouts; n > 0 {
		fmt.Printf("Layouts (%d declared, %d synthesised):\n", result.DeclaredLayouts, n)
	} else {
		fmt.Printf("Layouts (%d):\n", result.DeclaredLayouts)
	}
	printTemplateLayouts(result.Layouts, verbose)

	// Capabilities
	fmt.Println()
	fmt.Println("Capabilities:")
	fmt.Printf("  Chart-capable: %s\n", boolYesNo(result.Capabilities.ChartCapable))
	fmt.Printf("  Dedicated chart placeholder: %s\n", boolYesNo(result.Capabilities.HasChartPlaceholder))
	fmt.Printf("  Image-capable: %s\n", boolYesNo(result.Capabilities.ImageCapable))
	fmt.Printf("  Dedicated image placeholder: %s\n", boolYesNo(result.Capabilities.HasImagePlaceholder))
	twoCol := boolYesNo(result.Capabilities.TwoColumn)
	if result.Capabilities.TwoColumn && result.Capabilities.SynthesizedTwoColumn {
		twoCol += " (synthesized)"
	}
	fmt.Printf("  Two-column: %s\n", twoCol)
	if result.Capabilities.SynthesizedBlankTitle {
		fmt.Println("  Blank + Title: yes (synthesized)")
	}

	// Findings — render the envelope's errors and warnings as plain lines,
	// prefixing each with its coded TPL.* category for agent-readable text.
	fmt.Println()
	printTemplateFindings(result.Findings.Findings)
}

// printTemplateLayouts writes the numbered layout list, with placeholder
// detail when verbose.
func printTemplateLayouts(layouts []validateTemplateLayout, verbose bool) {
	for i, l := range layouts {
		tags := ""
		if len(l.Tags) > 0 {
			tags = " [" + strings.Join(l.Tags, ", ") + "]"
		}
		if l.Synthesized {
			tags += " (synthesised)"
		}
		fmt.Printf("  %d. %s%s (%s) -- %d placeholders\n", i+1, l.Name, tags, l.ID, l.PlaceholderCount)
		if verbose {
			printLayoutPlaceholders(l.Placeholders)
		}
	}
}

// printLayoutPlaceholders writes the verbose per-placeholder lines of a layout.
func printLayoutPlaceholders(placeholders []validateTemplatePlaceholder) {
	for _, ph := range placeholders {
		fmt.Printf("       [%s] %s (idx=%d, max_chars=%d)", ph.Type, ph.ID, ph.Index, ph.MaxChars)
		if ph.WidthPt > 0 || ph.ShapeName != "" {
			fmt.Printf(" name=%q box=%.0f,%.0f %.0fx%.0fpt", ph.ShapeName, ph.XPt, ph.YPt, ph.WidthPt, ph.HeightPt)
		}
		fmt.Println()
	}
}

// printTemplateFindings renders errors and warnings as plain lines.
func printTemplateFindings(findings []diagnostics.Finding) {
	var errLines, warnLines []string
	for _, f := range findings {
		line := fmt.Sprintf("[%s] %s", f.Code, f.Message)
		if f.Severity == diagnostics.SeverityError {
			errLines = append(errLines, line)
		} else {
			warnLines = append(warnLines, line)
		}
	}
	if len(errLines) > 0 {
		fmt.Printf("Errors (%d):\n", len(errLines))
		for _, e := range errLines {
			fmt.Printf("  - %s\n", e)
		}
	}
	if len(warnLines) > 0 {
		fmt.Printf("Warnings (%d):\n", len(warnLines))
		for _, w := range warnLines {
			fmt.Printf("  - %s\n", w)
		}
	}
	if len(errLines) == 0 && len(warnLines) == 0 {
		fmt.Println("Warnings: none")
	}
}

// themeColorOrder returns the standard order for theme color names.
func themeColorOrder() []string {
	return []string{
		"dk1", "dk2", "lt1", "lt2",
		"accent1", "accent2", "accent3", "accent4", "accent5", "accent6",
		"hlink", "folHlink",
	}
}

// boolYesNo returns "yes" or "no" for a boolean value.
func boolYesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// checkSectionNumberNaming inspects section-header layouts for body-typed
// placeholders that look like decorative number frames but are not named
// "Section Number". The engine's normalizer (normalizer.go) skips shapes
// named "Section Number" during body normalization; a misnamed shape gets
// treated as body text, corrupting the visual.
//
// Heuristic thresholds (all must be true to trigger):
//   - Placeholder type is "body"
//   - FontSize > 4000 (> 40pt in hundredths-of-a-point)
//   - Y position in upper third of slide (Y < slideHeight/3 ≈ 2_286_000 EMU for 16:9)
//   - Name is NOT "Section Number" (case-insensitive)
//
// A tiny text capacity (low MaxChars) is *not* required. estimateMaxChars is
// now font-size-aware, so an oversized decorative number frame already reports a
// small MaxChars — but a wide banner-style number frame can still report >= 5
// chars at large font, and gating on MaxChars would let those slip through. The
// large-font + upper-third + body-typed combination on a section-header layout
// is itself the decisive signal; relying on it (rather than MaxChars) keeps the
// validator firing on misnamed frames regardless of their width.
func checkSectionNumberNaming(layouts []types.LayoutMetadata) []diagnostics.Diagnostic {
	const (
		minFontSize = 4000    // 40pt in hundredths-of-a-point
		upperThirdY = 2286000 // ~1/3 of 6858000 EMU (16:9 slide height)
	)

	var diags []diagnostics.Diagnostic
	for _, layout := range layouts {
		if !hasSectionHeaderTag(layout.Tags) {
			continue
		}
		for _, ph := range layout.Placeholders {
			if ph.Type != types.PlaceholderBody {
				continue
			}
			if strings.EqualFold(ph.ID, "Section Number") {
				continue
			}
			if ph.FontSize < minFontSize {
				continue
			}
			if ph.Bounds.Y >= upperThirdY {
				continue
			}
			diags = append(diags, diagnostics.Diagnostic{
				Code:     diagnostics.CodeTemplateSectionNumberNaming,
				Severity: diagnostics.SeverityWarning,
				Message: fmt.Sprintf(
					"Layout %q has a placeholder that looks like a decorative section number but is named %q. "+
						"Rename to \"Section Number\" so the engine preserves it correctly.",
					layout.Name, ph.ID,
				),
			})
		}
	}
	return diags
}

// checkRenderableCoverDiags reports a template on which no deck can be built:
// neither the title role nor the title-canvas role resolves to any layout, so a
// minimal probe deck (title slide, then a content slide with a heading) would
// be refused at render time (go-slide-creator-8pc3c).
func checkRenderableCoverDiags(layouts []types.LayoutMetadata) []diagnostics.Diagnostic {
	var missing []string
	for _, role := range []string{"title", "blank-title"} {
		if _, ok := layout.ResolveCanonicalLayoutID(role, layouts); !ok {
			missing = append(missing, role)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return []diagnostics.Diagnostic{{
		Code:     diagnostics.CodeTemplateError,
		Severity: diagnostics.SeverityError,
		Message: fmt.Sprintf(
			"no layout resolves to the %s role: the template has no layout with a title placeholder to host it, so no deck can be rendered. Add a layout with a title placeholder.",
			strings.Join(missing, " or ")),
	}}
}

// hasSectionHeaderTag returns true if the tags slice contains "section-header".
func hasSectionHeaderTag(tags []string) bool {
	for _, t := range tags {
		if t == "section-header" {
			return true
		}
	}
	return false
}
