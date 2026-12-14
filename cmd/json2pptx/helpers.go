package main

import (
	"github.com/sebahrens/json2pptx/internal/config"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen/fontcache"
)

// analyzeAndInstallFonts is template.Analyze that also installs the template's
// metadata font_map as the measurer's template alias layer, so every fit
// measurement that follows resolves the template's families through it
// (go-slide-creator-x5oj9). The layer is process-wide: each analysis sets it
// (nil for a template without one).
func analyzeAndInstallFonts(templatePath string, cache types.TemplateCache, strict bool) (*types.TemplateAnalysis, error) {
	analysis, err := template.Analyze(templatePath, cache, strict)
	if err == nil && analysis != nil {
		var fm map[string]types.FontAlias
		if analysis.Metadata != nil {
			fm = analysis.Metadata.FontMap
		}
		fontcache.SetTemplateAliases(config.FontAliases(fm))
	}
	return analysis, err
}

// getOrAnalyzeTemplate retrieves cached template analysis or analyzes on demand.
func getOrAnalyzeTemplate(templatePath string, cache types.TemplateCache) (*types.TemplateAnalysis, error) {
	return analyzeAndInstallFonts(templatePath, cache, false)
}

// resolveDataPalette resolves TemplateMetadata.DataPalette scheme color names
// (e.g. "accent1", "accent5") to hex strings using the template's theme colors.
// Returns nil if metadata has no DataPalette or resolution fails.
func resolveDataPalette(metadata *types.TemplateMetadata, themeColors []types.ThemeColor) []string {
	return template.ResolveDataPalette(metadata, themeColors)
}
