package main

import (
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/types"
)

// fitDefaultBesideTakeaways gives a takeaway the compiler set beside its
// exhibit (no takeaway_placement authored) back to the band where the narrowed
// column wraps the exhibit's text into fragments and the full width does not: a
// rail template's content column leaves a 2x2 matrix 185pt of text beside the
// callout (go-slide-creator-lyura). An authored placement is kept.
func fitDefaultBesideTakeaways(input *PresentationInput, cr *semantic.CompileResult, analysis *types.TemplateAnalysis) {
	if len(input.Slides) != len(cr.IR.Slides) {
		return
	}
	for i := range input.Slides {
		sl := &input.Slides[i]
		if sl.Pattern == nil || sl.TakeawayPlacement != patterns.TakeawayPlacementBeside {
			continue
		}
		if _, authored := cr.IR.Slides[i].Body["takeaway_placement"]; authored {
			continue
		}
		wraps := func(placement string) bool {
			probe := *input
			one := *sl
			one.TakeawayPlacement = placement
			probe.Slides = []SlideInput{one}
			for _, f := range collectFitFindings(&probe, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight, &analysis.Theme) {
				if f.Code == patterns.ErrCodeTextWrapsNarrow {
					return true
				}
			}
			return false
		}
		if wraps(patterns.TakeawayPlacementBeside) && !wraps("") {
			sl.TakeawayPlacement = ""
		}
	}
}
