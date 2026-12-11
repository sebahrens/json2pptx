package fitfindings

import (
	"slices"

	"github.com/sebahrens/json2pptx/internal/types"
)

// ThemeForSlideLayout is the theme a slide with the authored layout_id renders
// in. theme is the template-level (primary master) theme; a layout whose
// master names a different theme part, or whose master colour map / own
// clrMapOvr differs, resolves colours, fonts and scheme-slot renames through
// its own, with the deck's theme_override applied to it as it is to the
// template's (go-slide-creator-m6wue). A slide without a resolvable layout_id,
// or on a layout that renders like the template theme, gets theme itself.
func ThemeForSlideLayout(theme *types.ThemeInfo, override *PresentationInput, layouts []types.LayoutMetadata, layoutID string) *types.ThemeInfo {
	if theme == nil || layoutID == "" {
		return theme
	}
	own := theme.ForLayoutRef(layouts, layoutID)
	if theme.SameRenderSlots(own) {
		return theme
	}
	if override != nil && override.ThemeOverride != nil {
		own, _ = own.ApplyOverride(override.ThemeOverride.ToThemeOverride())
	}
	return &own
}

// SlideLayoutThemes is the theme each slide renders in and the distinct ones in
// first-appearance order. A slide that names no layout_id is resolved through
// the layout generation will pick for it, so a deck that leaves the layout to
// the engine still reads the colours and colour map of that layout's master.
func SlideLayoutThemes(input *PresentationInput, layouts []types.LayoutMetadata, theme *types.ThemeInfo) (themes, distinct []*types.ThemeInfo) {
	if input == nil {
		return nil, nil
	}
	var predicted []*types.LayoutMetadata
	byRef := map[string]*types.ThemeInfo{}
	themes = make([]*types.ThemeInfo, len(input.Slides))
	for i := range input.Slides {
		ref := input.Slides[i].LayoutID
		if ref == "" && theme != nil {
			if predicted == nil {
				predicted = predictSlideLayouts(input, layouts)
			}
			if i < len(predicted) && predicted[i] != nil {
				ref = predicted[i].ID
			}
		}
		th, ok := byRef[ref]
		if !ok {
			th = ThemeForSlideLayout(theme, input, layouts, ref)
			byRef[ref] = th
		}
		themes[i] = th
		if !slices.Contains(distinct, th) {
			distinct = append(distinct, th)
		}
	}
	return themes, distinct
}
