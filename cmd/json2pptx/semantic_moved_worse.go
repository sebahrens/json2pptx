package main

import (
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
	// A takeaway or body the page's bands cannot hold (go-slide-creator-wuls3).
	patterns.ErrCodeBodyTooLong: true,
}

// movedSlideCodes groups guarded findings by source slide. Generator paths
// index generated slides, while fit and conversion paths index the run's
// input. Continuations in either sequence map to the slide they continue.
func movedSlideCodes(trial semanticRenderTrial, want map[int]string) map[int]map[string]bool {
	result := trial.result
	if len(want) == 0 || result.GenResult == nil || len(result.generatedInputIndexes) != result.GenResult.SlideCount {
		return nil
	}
	source, _ := authoredSlideIndexes(trial.input)
	generated := make([]int, 0, len(result.generatedInputIndexes))
	out := map[int]map[string]bool{}
	for _, i := range result.generatedInputIndexes {
		if i < 0 || i >= len(source) {
			return nil
		}
		idx := source[i]
		generated = append(generated, idx)
		if _, ok := want[idx]; ok {
			out[idx] = map[string]bool{}
		}
	}
	collectMovedSlideCodes(out, generated, result.GenResult.FitFindings)
	collectMovedSlideCodes(out, source, result.SynthesisFindings)
	collectMovedSlideCodes(out, source, result.StrictFitFindings)
	collectMovedSlideCodes(out, source, result.GridVisualFindings)
	return out
}

func collectMovedSlideCodes(out map[int]map[string]bool, source []int, findings []patterns.FitFinding) {
	for _, f := range findings {
		i := slidepath.SlideIndex(f.Path)
		if i < 0 || i >= len(source) || !moveGuardCodes[f.Code] {
			continue
		}
		if codes, ok := out[source[i]]; ok {
			codes[f.Code] = true
		}
	}
}

// movesThatGainCodes are the slides of after that carry a guarded code the same
// slide lacks in before: the moves that made the render worse.
func movesThatGainCodes(after, before map[int]map[string]bool) []int {
	var bad []int
	for i, codes := range after {
		baseline, comparable := before[i]
		if !comparable {
			continue
		}
		for code := range codes {
			if !baseline[code] {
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
func revertMovesThatRenderWorse(input *PresentationInput, moved map[int]string, trial semanticRenderTrial,
	run func() semanticRenderTrial) semanticRenderTrial {
	after := movedSlideCodes(trial, moved)
	target := map[int]string{}
	for i, codes := range after {
		if len(codes) > 0 {
			target[i] = input.Slides[i].LayoutID
			input.Slides[i].LayoutID = moved[i]
		}
	}
	if len(target) == 0 {
		return trial
	}

	trial.cleanup()
	baseline := run()
	bad := movesThatGainCodes(after, movedSlideCodes(baseline, target))
	retry := false
	for i, layout := range target {
		if baseline.err == nil && slices.Contains(bad, i) {
			delete(moved, i)
		} else {
			input.Slides[i].LayoutID = layout
			retry = true
		}
	}
	if !retry {
		return baseline
	}
	baseline.cleanup()
	return run()
}
