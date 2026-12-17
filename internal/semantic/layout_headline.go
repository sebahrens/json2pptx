package semantic

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/types"
)

// HeadlineLayoutCandidates returns compatible native hosts for a body
// slide whose headline needs more width. A candidate keeps the original
// master and page ground. The caller measures the headline and body
// before moving the slide.
func HeadlineLayoutCandidates(analysis *types.TemplateAnalysis, current *types.LayoutMetadata, kind SlideKind, slide *deckinput.SlideInput) []*types.LayoutMetadata {
	drawn := drawnSlide(slide)
	if (!drawn && kind != KindChartInsight) || coverFamily(kind) || kind == KindRawJSON2pptx || groundKey(current) == "" {
		return nil
	}
	candidates := canvasCandidates(analysis, func(lm *types.LayoutMetadata) bool {
		return lm.ID != current.ID && lm.MasterPath == current.MasterPath &&
			groundKey(lm) == groundKey(current) && !titleOutOfPlace(lm) &&
			(drawn || preservesHeadlineSlots(slide, current, lm))
	}, true)
	return rankedCanvases(analysis, candidates)
}

// Native charts and their insights use authored content slots. Require
// a matching visible slot for each item so a missing body_2 cannot fall back
// to the chart's slot and cover it.
func preservesHeadlineSlots(slide *deckinput.SlideInput, current, candidate *types.LayoutMetadata) bool {
	for _, c := range slide.Content {
		if c.PlaceholderID == "title" {
			continue
		}
		var original *types.PlaceholderInfo
		for i := range current.Placeholders {
			if current.Placeholders[i].ID == c.PlaceholderID {
				original = &current.Placeholders[i]
				break
			}
		}
		if original == nil {
			return false
		}
		found := false
		for _, ph := range candidate.Placeholders {
			if ph.ID == original.ID && ph.Type == original.Type && ph.Bounds.Width > 0 && ph.Bounds.Height > 0 {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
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
