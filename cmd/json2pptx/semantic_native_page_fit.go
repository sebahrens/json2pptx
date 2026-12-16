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
		if refused(lm.ID) {
			return false
		}
		return !rendersWorse(input, analysis, i, lm.ID)
	}
}

// moveWorseCodes are the per-slide findings of text squeezed into narrow
// columns and of a block that leaves the zone empty: a page that narrows or
// shrinks the zone raises them, and a move must never render worse.
var moveWorseCodes = map[string]bool{
	patterns.ErrCodeTextWrapsNarrow:  true,
	patterns.ErrCodeSlideUnderused:   true,
	patterns.ErrCodeSlideNearlyEmpty: true,
	patterns.ErrCodeSparseFill:       true,
}

// rendersWorse reports that slide i on layoutID raises a narrow-text or
// underused finding the slide does not raise where it is now (its own layout, or
// the plain canvas when it names none).
func rendersWorse(input *PresentationInput, analysis *types.TemplateAnalysis, i int, layoutID string) bool {
	here := input.Slides[i].LayoutID
	if here == "" {
		for j := range analysis.Layouts {
			if analysis.Layouts[j].Synthesized {
				here = analysis.Layouts[j].ID
				break
			}
		}
	}
	codes := func(id string) map[string]bool {
		probe := *input
		sl := input.Slides[i]
		sl.LayoutID = id
		probe.Slides = []SlideInput{sl}
		out := map[string]bool{}
		for _, f := range collectFitFindings(&probe, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight, &analysis.Theme) {
			if moveWorseCodes[f.Code] {
				out[f.Code] = true
			}
		}
		return out
	}
	base := codes(here)
	for code := range codes(layoutID) {
		if !base[code] {
			return true
		}
	}
	return false
}
