package main

import (
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/types"
)

// nativePageFit is the fit check bindSemanticKindLayouts hands the default
// native binder: a slide that a pattern or compose envelope draws moves onto a
// content page of the template only when that page's content zone expands the
// pattern at its readable frame. Slides with no pattern (a shape grid already sized to its zone) pass.
func nativePageFit(input *PresentationInput, analysis *types.TemplateAnalysis) semantic.NativePageFit {
	return func(i int, lm *types.LayoutMetadata) bool {
		if i < 0 || i >= len(input.Slides) {
			return false
		}
		sl := input.Slides[i]
		if sl.Pattern == nil && sl.Compose == nil {
			return true
		}
		refused := func(layoutID string) bool {
			probe := sl
			probe.LayoutID = layoutID
			theme := themeForSlideLayout(&analysis.Theme, nil, analysis.Layouts, layoutID)
			geom, b := patternExpansionGeometry(probe, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight, nil)
			ctx := slideExpandContext(theme, analysis.Metadata, geom.Zone, patterns.LayoutBounds{X: b.X, Y: b.Y, Width: b.CX, Height: b.CY},
				analysis.SlideWidth, analysis.SlideHeight, "", i, 0)
			var warnings []string
			var err error
			if sl.Pattern != nil {
				_, warnings, err = expandPatternAt(sl.Pattern, ctx, patterns.Default())
			} else {
				_, warnings, err = expandComposeAt(sl.Compose, ctx, patterns.Default())
			}
			return patternExpansionRefused(err, warnings)
		}
		return !refused(lm.ID)
	}
}
