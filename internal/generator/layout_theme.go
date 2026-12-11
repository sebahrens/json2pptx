package generator

import (
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// slideTheme is the theme a slide renders with: its layout's theme reached
// through layout -> master -> theme (go-slide-creator-m6wue). For every layout
// on the primary master's theme (every shipped template) it is the
// template-level theme, so single-theme output is unchanged.
type slideTheme struct {
	colors           []types.ThemeColor
	bodyFont         string
	titleFont        string
	whiteTextSafeHex map[string]bool
	dataPalette      []string
}

// loadLayoutThemes resolves the own theme of every layout whose master names a
// different theme part than the primary master, with the deck's theme_override
// applied like it is to the primary theme.
func (ctx *singlePassContext) loadLayoutThemes(metadata *types.TemplateMetadata) {
	themes := template.LayoutThemes(&ctx.templateReader.Reader)
	if len(themes) == 0 {
		return
	}
	ctx.layoutThemes = make(map[string]slideTheme, len(themes))
	for id, theme := range themes {
		if ctx.themeOverride != nil {
			theme, _ = theme.ApplyOverride(ctx.themeOverride)
		}
		ctx.layoutThemes[id] = slideTheme{
			colors:           theme.Colors,
			bodyFont:         theme.BodyFont,
			titleFont:        theme.TitleFont,
			whiteTextSafeHex: computeWhiteTextSafeHex(theme.Colors),
			// The chart data palette names scheme slots; when the deck uses one,
			// the layout resolves the same names through its own theme.
			dataPalette: ownPalette(ctx.dataPalette, metadata, theme.Colors),
		}
	}
}

func ownPalette(deckPalette []string, metadata *types.TemplateMetadata, colors []types.ThemeColor) []string {
	if len(deckPalette) == 0 {
		return nil
	}
	return template.ResolveDataPalette(metadata, colors)
}

// themeForLayout is the theme of a slide on layoutID.
func (ctx *singlePassContext) themeForLayout(layoutID string) slideTheme {
	if own, ok := ctx.layoutThemes[layoutID]; ok {
		return own
	}
	return slideTheme{colors: ctx.themeColors, bodyFont: ctx.themeFontName, titleFont: ctx.titleFontName, whiteTextSafeHex: ctx.whiteTextSafeHex, dataPalette: ctx.dataPalette}
}

// themeForSlide is the theme of the numbered slide, by its layout.
func (ctx *singlePassContext) themeForSlide(slideNum int) slideTheme {
	return ctx.themeForLayout(ctx.slideContentMap[slideNum].LayoutID)
}
