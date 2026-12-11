package main

import (
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// getOrAnalyzeTemplate retrieves cached template analysis or analyzes on demand.
func getOrAnalyzeTemplate(templatePath string, cache types.TemplateCache) (*types.TemplateAnalysis, error) {
	return template.Analyze(templatePath, cache, false)
}

// resolveDataPalette resolves TemplateMetadata.DataPalette scheme color names
// (e.g. "accent1", "accent5") to hex strings using the template's theme colors.
// Returns nil if metadata has no DataPalette or resolution fails.
func resolveDataPalette(metadata *types.TemplateMetadata, themeColors []types.ThemeColor) []string {
	return template.ResolveDataPalette(metadata, themeColors)
}
