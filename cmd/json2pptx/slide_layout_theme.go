package main

import (
	"slices"

	"github.com/sebahrens/json2pptx/internal/types"
)

// themeForSlideLayout is the theme a slide with the authored layout_id renders
// in. theme is the template-level (primary master) theme; a layout whose
// master names a different theme part resolves colours and fonts through its
// own theme, with the deck's theme_override applied to it as it is to the
// template's (go-slide-creator-m6wue). A slide without a resolvable layout_id,
// or on a layout that shares the template theme, gets theme itself.
func themeForSlideLayout(theme *types.ThemeInfo, override *PresentationInput, layouts []types.LayoutMetadata, layoutID string) *types.ThemeInfo {
	if theme == nil || layoutID == "" {
		return theme
	}
	for i := range layouts {
		if layouts[i].ID != layoutID && layouts[i].Name != layoutID {
			continue
		}
		own := theme.ForLayout(&layouts[i])
		if slices.Equal(own.Colors, theme.Colors) && own.BodyFont == theme.BodyFont && own.TitleFont == theme.TitleFont {
			return theme
		}
		if override != nil && override.ThemeOverride != nil {
			own, _ = own.ApplyOverride(override.ThemeOverride.ToThemeOverride())
		}
		return &own
	}
	return theme
}
