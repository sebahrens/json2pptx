package semantic

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/types"
)

// HeadlineLayoutCandidates returns compatible native hosts for a drawn body
// slide whose headline needs more width. A candidate keeps the original
// master and page ground. The caller measures the headline and drawn body
// before moving the slide.
func HeadlineLayoutCandidates(analysis *types.TemplateAnalysis, current *types.LayoutMetadata, kind SlideKind, slide *deckinput.SlideInput) []*types.LayoutMetadata {
	if !drawnSlide(slide) || coverFamily(kind) || kind == KindRawJSON2pptx || groundKey(current) == "" {
		return nil
	}
	candidates := canvasCandidates(analysis, func(lm *types.LayoutMetadata) bool {
		return lm.ID != current.ID && lm.MasterPath == current.MasterPath &&
			groundKey(lm) == groundKey(current) && !titleOutOfPlace(lm)
	}, true)
	return rankedCanvases(analysis, candidates)
}

// HeadlineLayoutLocked reports whether an authored slide or deck layout
// choice takes precedence over the automatic headline move.
func HeadlineLayoutLocked(ir *DeckIR, i int) bool {
	si := &ir.Slides[i]
	name, _ := si.Body["layout"].(string)
	if strings.TrimSpace(name) != "" || si.Override.Layout != "" || ir.LayoutMap != nil {
		return true
	}
	for _, assignment := range ir.LayoutCoverage.Assigned {
		if assignment.SlideIndex == i {
			return true
		}
	}
	return false
}
