package main

import (
	"context"
	"slices"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
)

// moveGuardCodes are the findings a moved slide must not gain: a page that
// shrinks the slide's text below its floor, makes its title overflow or wrap
// where the canvas set it plainly, or leaves sibling boxes setting unlike
// (go-slide-creator-qd93p). The fit-time check (rendersWorse, titleKeepsFit)
// refuses most such moves before generation; these are the ones only the
// generated deck shows, such as a title size shared by every title of a layout.
var moveGuardCodes = map[string]bool{
	patterns.ErrCodeTextBelowReadableMin: true,
	patterns.ErrCodeTitleOverflow:        true,
	patterns.ErrCodeSiblingSizeMismatch:  true,
	patterns.ErrCodeFitOverflow:          true,
}

// movedSlideCodes are the guarded finding codes the generated deck raises on the
// slides in want, by 0-based slide index. Nothing is reported when the deck holds
// more slides than the spec (a table or pattern continued on a slide of its own),
// because the finding paths no longer name the spec's slides then.
func movedSlideCodes(rr RenderResult, want map[int]string, specSlides int) map[int]map[string]bool {
	if len(want) == 0 || rr.GenResult == nil || rr.GenResult.SlideCount != specSlides {
		return nil
	}
	all := append(append(append([]patterns.FitFinding{}, rr.SynthesisFindings...), rr.GenResult.FitFindings...), rr.StrictFitFindings...)
	all = append(all, rr.GridVisualFindings...)
	out := map[int]map[string]bool{}
	for _, f := range all {
		i := slidepath.SlideIndex(f.Path)
		if _, ok := want[i]; !ok || !moveGuardCodes[f.Code] {
			continue
		}
		if out[i] == nil {
			out[i] = map[string]bool{}
		}
		out[i][f.Code] = true
	}
	return out
}

// movesThatGainCodes are the slides of after that carry a guarded code the same
// slide lacks in before: the moves that made the render worse.
func movesThatGainCodes(after, before map[int]map[string]bool) []int {
	var bad []int
	for i, codes := range after {
		for code := range codes {
			if !before[i][code] {
				bad = append(bad, i)
				break
			}
		}
	}
	return bad
}

// revertMovesThatRenderWorse puts the moved slides that carry a guarded finding
// back on the pages they were on and renders again. A slide that raises no code
// there that it lacked on its page was not made worse by the move, so it goes
// back to its page and the deck renders a last time. The slides put back are
// deleted from moved; the render returned is the last one made.
func revertMovesThatRenderWorse(ctx context.Context, input *PresentationInput, opts RenderOptions, moved map[int]string,
	rr RenderResult, cleanup func()) (RenderResult, func(), error) {
	after := movedSlideCodes(rr, moved, len(input.Slides))
	if len(after) == 0 {
		return rr, cleanup, nil
	}
	target := map[int]string{}
	for i := range after {
		target[i] = input.Slides[i].LayoutID
		input.Slides[i].LayoutID = moved[i]
	}
	cleanup()
	back, cleanup, err := RunPresentation(ctx, input, opts)
	if err != nil {
		// The pages the slides were on refuse them; the move was the render's own.
		for i, id := range target {
			input.Slides[i].LayoutID = id
		}
		cleanup()
		return RunPresentation(ctx, input, opts)
	}
	bad := movesThatGainCodes(after, movedSlideCodes(back, target, len(input.Slides)))
	innocent := false
	for i := range target {
		if !slices.Contains(bad, i) {
			input.Slides[i].LayoutID = target[i]
			innocent = true
		} else {
			delete(moved, i)
		}
	}
	if !innocent {
		return back, cleanup, nil
	}
	cleanup()
	return RunPresentation(ctx, input, opts)
}
