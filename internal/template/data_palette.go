package template

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// ResolveDataPalette resolves the template metadata's ordered data_palette
// scheme names to "#RRGGBB" colours through themeColors, skipping names the
// theme does not define. Nil when the metadata has no palette or none of its
// names resolve. A layout on a second master resolves it through that
// master's theme (go-slide-creator-m6wue).
func ResolveDataPalette(metadata *types.TemplateMetadata, themeColors []types.ThemeColor) []string {
	if metadata == nil || len(metadata.DataPalette) == 0 {
		return nil
	}
	byName := make(map[string]string, len(themeColors))
	for _, tc := range themeColors {
		byName[tc.Name] = tc.RGB
	}
	resolved := make([]string, 0, len(metadata.DataPalette))
	for _, name := range metadata.DataPalette {
		if hex, ok := byName[name]; ok {
			if !strings.HasPrefix(hex, "#") {
				hex = "#" + hex
			}
			resolved = append(resolved, hex)
		}
	}
	if len(resolved) == 0 {
		return nil
	}
	return resolved
}
