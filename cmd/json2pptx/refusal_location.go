package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/visualqa/deterministic"
)

// Locating a generation refusal (go-slide-creator-ygaln).
//
// The generator refuses a deck whose written text would be unreadable or lose
// source. Its error named only the element kind ("body text renders at 2.0pt")
// and a path indexed by the generator's own slide slice, so finding the slide
// in a 29-slide deck meant bisecting it. The helpers below name the authored
// slide (1-based), its layout and pattern / diagram, and rewrite the path to
// the authored slide index — which differs from the generator's once --partial
// has dropped a slide — and let --partial skip the refused slide instead of
// failing the whole deck.

// generationRefusal returns the source-preserving refusal carried by a
// generation error, or nil for any other failure.
func generationRefusal(err error) *patterns.ValidationError {
	var loss *patterns.ValidationError
	if !errors.As(err, &loss) || loss == nil {
		return nil
	}
	switch loss.Code {
	case patterns.ErrCodeTextTrimmed, patterns.ErrCodeReadabilityTrimmed,
		patterns.ErrCodeTableRowsTruncated, patterns.ErrCodeTextBelowReadableMin:
		return loss
	}
	return nil
}

// locateRefusal rewrites loss.Path from the generator's slide index to the
// authored one (specToInput maps the first to the second; nil is the
// identity), fills loss.Pattern from the authored slide when the generator did
// not name a diagram, and returns the authored slide index and a one-line
// location: `slide 3 (layout "Two Content", pattern "kpi-3up") at /slides/2/…`.
// It returns -1 and "" when the path names no slide.
func locateRefusal(input *PresentationInput, specs []generator.SlideSpec, layouts []types.LayoutMetadata, specToInput []int, loss *patterns.ValidationError) (int, string) {
	if loss == nil {
		return -1, ""
	}
	specIdx := slidepath.SlideIndex(loss.Path)
	if specIdx < 0 {
		return -1, ""
	}
	inputIdx := specIdx
	if specToInput != nil {
		if specIdx >= len(specToInput) {
			return -1, ""
		}
		inputIdx = specToInput[specIdx]
	}
	if rest := strings.TrimPrefix(loss.Path, slidepath.Slide(specIdx)); rest != loss.Path {
		loss.Path = slidepath.Slide(inputIdx) + rest
	}

	var details []string
	if specIdx < len(specs) {
		layout := specs[specIdx].LayoutID
		for _, l := range layouts {
			if l.ID == layout && l.Name != "" {
				layout = l.Name
				break
			}
		}
		if layout != "" {
			details = append(details, fmt.Sprintf("layout %q", layout))
		}
	}
	if input != nil && inputIdx < len(input.Slides) {
		slide := input.Slides[inputIdx]
		switch {
		case slide.Pattern != nil && slide.Pattern.Name != "":
			details = append(details, fmt.Sprintf("pattern %q", slide.Pattern.Name))
			if loss.Pattern == "" {
				loss.Pattern = slide.Pattern.Name
			}
		case slide.Compose != nil:
			details = append(details, "compose")
		}
	}
	if loss.Pattern != "" && !strings.Contains(strings.Join(details, " "), fmt.Sprintf("%q", loss.Pattern)) {
		details = append(details, fmt.Sprintf("diagram %q", loss.Pattern))
	}
	location := fmt.Sprintf("slide %d", inputIdx+1)
	if len(details) > 0 {
		location += " (" + strings.Join(details, ", ") + ")"
	}
	return inputIdx, location + " at " + loss.Path
}

// generateSkippingRefusedSlides runs generation for RunPresentation. In
// partial mode a slide generation refuses (unreadable or lossy text) is dropped
// and the rest of the deck regenerated, with a CONTENT_DROPPED finding and a
// warning naming the slide, instead of failing the whole deck; the last slide
// is never dropped, since an empty deck is not a partial one. A refusal that
// still fails the deck names the authored slide, layout, pattern / diagram and
// path (go-slide-creator-ygaln).
func generateSkippingRefusedSlides(ctx context.Context, input *PresentationInput, genReq *generator.GenerationRequest, layouts []types.LayoutMetadata, conversionFindings []patterns.FitFinding, partial bool, res *RenderResult, ladder *frameStepLadder) (*generator.GenerationResult, error) {
	specToInput := authoredSlideMap(len(input.Slides), conversionFindings)
	genResult, genErr := generator.Generate(ctx, *genReq)
	for genErr != nil {
		loss := generationRefusal(genErr)
		specIdx := -1
		if loss != nil {
			specIdx = slidepath.SlideIndex(loss.Path)
		}
		if ladder.lower(genReq.Slides, specToInput, specIdx) {
			return nil, errFrameRetry
		}
		if !partial || len(genReq.Slides) <= 1 {
			break
		}
		if specIdx < 0 || specIdx >= len(genReq.Slides) || specIdx >= len(specToInput) {
			break
		}
		inputIdx, location := locateRefusal(input, genReq.Slides, layouts, specToInput, loss)
		res.GridVisualFindings = append(res.GridVisualFindings,
			patterns.FitFinding{ValidationError: *loss, Action: "refuse"},
			refusedSlideSkipped(inputIdx, location, loss),
		)
		res.GridDiagWarnings = append(res.GridDiagWarnings, fmt.Sprintf("%s: skipped (partial mode), generation refused it: %s", location, loss.Message))
		genReq.Slides = append(append([]generator.SlideSpec(nil), genReq.Slides[:specIdx]...), genReq.Slides[specIdx+1:]...)
		specToInput = append(append([]int(nil), specToInput[:specIdx]...), specToInput[specIdx+1:]...)
		genReq.Footer = footerConfigForInput(input, len(genReq.Slides))
		res.SlideSpecs = genReq.Slides
		genResult, genErr = generator.Generate(ctx, *genReq)
	}
	if genErr == nil {
		return genResult, nil
	}
	if loss := generationRefusal(genErr); loss != nil {
		if _, location := locateRefusal(input, genReq.Slides, layouts, specToInput, loss); location != "" {
			return nil, fmt.Errorf("failed to generate PPTX: %s: %w", location, genErr)
		}
	}
	return nil, fmt.Errorf("failed to generate PPTX: %w", genErr)
}

// authoredSlideMap maps each generator slide to its authored slide, skipping
// the slides convertPresentationSlides dropped in partial mode (each leaves a
// CONTENT_DROPPED finding at its bare /slides/N path).
func authoredSlideMap(slideCount int, conversionFindings []patterns.FitFinding) []int {
	dropped := map[int]bool{}
	for _, f := range conversionFindings {
		if f.Code == patterns.ErrCodeContentDropped {
			if idx := slidepath.SlideIndex(f.Path); idx >= 0 && f.Path == slidepath.Slide(idx) {
				dropped[idx] = true
			}
		}
	}
	m := make([]int, 0, slideCount)
	for i := 0; i < slideCount; i++ {
		if !dropped[i] {
			m = append(m, i)
		}
	}
	return m
}

// refusedSlideSkipped is the CONTENT_DROPPED finding for a slide --partial
// dropped because generation refused it; the refusal's own code, path and
// message travel in its params.
func refusedSlideSkipped(inputIdx int, location string, loss *patterns.ValidationError) patterns.FitFinding {
	f := patterns.ContentDropped(slidepath.Slide(inputIdx), fmt.Sprintf("slide %d", inputIdx+1),
		fmt.Sprintf("skipped in partial mode, generation refused %s with %s: %s", location, loss.Code, loss.Message))
	f.Fix.Params["cause"] = loss.Code
	f.Fix.Params["refused_path"] = loss.Path
	if loss.Pattern != "" {
		f.Pattern = loss.Pattern
	}
	return f
}

// errFrameRetry tells RunPresentation a refused slide was moved one step down
// the frame ladder and the deck is to be converted and generated again.
var errFrameRetry = errors.New("frame ladder: retry")

// frameStepLadder records the frame ladder step each authored slide is
// converted at. A slide generation refuses at a frame scale above 1 is
// converted again one step lower (shapegrid.FrameStepScale), down to the
// pre-frame behaviour, so a canvas never loses a slide because of its framing
// (go-slide-creator-8gvch).
type frameStepLadder struct {
	steps map[int]int
}

// apply sets each recorded step on its slide's pattern, compose envelope or
// shape_grid.
func (l *frameStepLadder) apply(slides []SlideInput) {
	if l == nil {
		return
	}
	for i, step := range l.steps {
		if i < 0 || i >= len(slides) {
			continue
		}
		s := &slides[i]
		if s.Pattern != nil {
			s.Pattern.FrameStep = step
		}
		if s.Compose != nil {
			s.Compose.FrameStep = step
		}
		s.ShapeGrid.StampFrameStep(step)
	}
}

// lower moves the slide at specIdx one step down and reports whether it did:
// only a slide written at a frame scale above the unscaled one has a step to
// give.
func (l *frameStepLadder) lower(specs []generator.SlideSpec, specToInput []int, specIdx int) bool {
	if l == nil || specIdx < 0 || specIdx >= len(specs) || specIdx >= len(specToInput) {
		return false
	}
	spec := specs[specIdx]
	if spec.GridFrameScale <= 0 || spec.GridFrameScale == 1 || spec.GridFrameStep >= shapegrid.FrameSteps {
		return false
	}
	if l.steps == nil {
		l.steps = map[int]int{}
	}
	l.steps[specToInput[specIdx]] = spec.GridFrameStep + 1
	return true
}

// lowerBlocked moves every slide written at a frame scale above 1 that a
// finding blocks one step down the ladder, and reports whether any moved. The
// findings are collected only when a slide is framed, so a deck within the
// reference size's tolerance pays nothing.
func (l *frameStepLadder) lowerBlocked(specs []generator.SlideSpec, specToInput []int, collect func() []patterns.FitFinding) bool {
	if l == nil {
		return false
	}
	byInput := map[int]int{}
	for specIdx, spec := range specs {
		if specIdx < len(specToInput) && spec.GridFrameScale > 0 && spec.GridFrameScale != 1 && spec.GridFrameStep < shapegrid.FrameSteps {
			byInput[specToInput[specIdx]] = specIdx
		}
	}
	if len(byInput) == 0 {
		return false
	}
	lowered := false
	criteria := deterministic.DefaultQualityGateCriteria()
	for _, f := range collect() {
		if !deterministic.BlocksGate(f, criteria) {
			continue
		}
		inputIdx := slidepath.SlideIndex(f.Path)
		specIdx, ok := byInput[inputIdx]
		if !ok {
			continue
		}
		if l.steps == nil {
			l.steps = map[int]int{}
		}
		l.steps[inputIdx] = specs[specIdx].GridFrameStep + 1
		delete(byInput, inputIdx)
		lowered = true
	}
	return lowered
}
