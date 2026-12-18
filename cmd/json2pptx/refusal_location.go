package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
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

// patternBodyRefusal returns the BODY_TOO_LONG refusal a pattern makes when its
// text needs more height than its frame allocates at the written readable
// size, or nil for any other error. It is not a generation refusal: the
// pattern refuses at expansion, and the answer is the same as for text below
// the floor, a continuation slide (go-slide-creator-vbs4p).
func patternBodyRefusal(err error) *patterns.ValidationError {
	var spe *slidePatternError
	if !errors.As(err, &spe) {
		return nil
	}
	idx := spe.slideIdx
	for _, ve := range patternValidationFindings(spe.err) {
		if ve != nil && ve.Code == patterns.ErrCodeBodyTooLong {
			loss := *ve
			loss.Path = slidepath.Slide(idx)
			return &loss
		}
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
		if ladder.fullFrame(genReq.Slides, specToInput, specIdx) || ladder.lower(genReq.Slides, specToInput, specIdx) {
			return nil, errFrameRetry
		}
		if specIdx >= 0 && specIdx < len(specToInput) && continueRefusedContent(input, specToInput[specIdx], specIdx, loss, ladder, res) {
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
		res.generatedInputIndexes = specToInput
		return genResult, nil
	}
	relocateAlsoRefusals(input, genReq.Slides, layouts, specToInput, genErr)
	if loss := generationRefusal(genErr); loss != nil {
		if _, location := locateRefusal(input, genReq.Slides, layouts, specToInput, loss); location != "" {
			return nil, fmt.Errorf("failed to generate PPTX: %s: %w", location, genErr)
		}
	}
	return nil, fmt.Errorf("failed to generate PPTX: %w", genErr)
}

// continueRefusedTable answers a table the frame cannot hold with a
// continuation slide instead of a refusal: the rows that fit stay, the rest
// move to the next slide with the header repeated, and the deck is converted
// and generated again (go-slide-creator-vbs4p). The ladder's per-slide steps
// follow their slides past the inserted one.
func continueRefusedTable(input *PresentationInput, inputIdx, specIdx int, loss *patterns.ValidationError, ladder *frameStepLadder, res *RenderResult) bool {
	if loss == nil || loss.Code != patterns.ErrCodeTableRowsTruncated || len(res.TableContinuations) >= maxTableContinuations {
		return false
	}
	local := *loss
	local.Path = slidepath.Slide(inputIdx) + strings.TrimPrefix(loss.Path, slidepath.Slide(specIdx))
	moved, ok := continueTable(input, inputIdx, &local)
	if !ok {
		return false
	}
	ladder.insertedAfter(inputIdx)
	res.TableContinuations = append(res.TableContinuations, moved)
	return true
}

// continueRefusedContent is the one answer to a slide generation refuses for
// content that does not fit: a table continues on the next slide, drawn text
// that would render below the readable floor splits across two slides before
// it is ever made smaller. Both leave the author's slide address intact.
func continueRefusedContent(input *PresentationInput, inputIdx, specIdx int, loss *patterns.ValidationError, ladder *frameStepLadder, res *RenderResult) bool {
	if continueRefusedTable(input, inputIdx, specIdx, loss, ladder, res) {
		return true
	}
	if loss == nil || len(res.TableContinuations) >= maxTableContinuations {
		return false
	}
	// A projected dense summary is first tried as two columns on one slide.
	if twoColumnBeforeSpill(input, inputIdx, loss, res.TemplateLayouts) {
		if ladder != nil {
			ladder.rewritten++
		}
		return true
	}
	address, why, ok := splitRefusedTextWhy(input, inputIdx, loss)
	if !ok {
		// The refusal stands; it says why the slide could not continue.
		if why != "" && !strings.Contains(loss.Message, why) {
			loss.Message += " (it cannot continue on a second slide: " + why + ")"
		}
		return false
	}
	ladder.insertedAfter(inputIdx)
	res.TableContinuations = append(res.TableContinuations, tableContinuation{Slide: address})
	return true
}

// splitRefusedText splits the grid or pattern slide inputIdx across two slides
// when loss is drawn text below the readable floor, marking the second a
// continuation of the authored slide. It returns the authored slide's address,
// and false (leaving the deck as it was) when the refusal is another code or
// the slide has no cell boundary to split at.
func splitRefusedText(input *PresentationInput, inputIdx int, loss *patterns.ValidationError) (string, bool) {
	address, _, ok := splitRefusedTextWhy(input, inputIdx, loss)
	return address, ok
}

// splitRefusedTextWhy is splitRefusedText with the reason the split was not
// made, when the slide is one it would split but has no legal cut.
func splitRefusedTextWhy(input *PresentationInput, inputIdx int, loss *patterns.ValidationError) (address, why string, ok bool) {
	switch loss.Code {
	case patterns.ErrCodeTextBelowReadableMin, patterns.ErrCodeTextTrimmed, patterns.ErrCodeReadabilityTrimmed, patterns.ErrCodeBodyTooLong:
	default:
		return "", "", false
	}
	if inputIdx < 0 || inputIdx >= len(input.Slides) {
		return "", "", false
	}
	if s := &input.Slides[inputIdx]; s.ShapeGrid == nil && s.Pattern == nil {
		return "", "", false
	} else if s.Pattern != nil && s.Pattern.Name == "table-highlight" {
		// An option matrix is one comparison: its options read against each
		// other on one slide, and a 3 + 2 split leaves neither page a matrix
		// (and the half-matrix budgets then flag copy the whole fits). The refusal
		// stands, with its cut that keeps the board (remove a detail).
		return "", "", false
	}
	if headerFitRefusal(input.Slides[inputIdx].Pattern, loss) {
		return "", "a page of fewer activities keeps every role column, so only a shorter role name clears it", false
	}
	deckinput.KeepSlideAddresses(input.Slides)
	address = input.Slides[inputIdx].Origin.Pointer
	before := len(input.Slides)
	fix := applySplitPattern(input, inputIdx, map[string]any{"title_part_2": "(cont.)"})
	if !fix.Applied || len(input.Slides) != before+1 {
		return "", fix.Message, false
	}
	input.Slides[inputIdx].Origin = &deckinput.SlideOrigin{Pointer: address}
	input.Slides[inputIdx+1].Origin = &deckinput.SlideOrigin{Pointer: address, Generated: true, Continuation: true}
	return address, "", true
}

// insertedAfter moves the per-slide ladder steps of the slides after idx up
// by one: a continuation slide was inserted right behind idx.
func (l *frameStepLadder) insertedAfter(idx int) {
	if l == nil {
		return
	}
	l.inserted++
	if len(l.steps) > 0 {
		moved := make(map[int]int, len(l.steps))
		for i, step := range l.steps {
			if i > idx {
				i++
			}
			moved[i] = step
		}
		l.steps = moved
	}
	if len(l.full) > 0 {
		moved := make(map[int]bool, len(l.full))
		for i, v := range l.full {
			if i > idx {
				i++
			}
			moved[i] = v
		}
		l.full = moved
	}
}

// relocateAlsoRefusals rewrites the paths of the other unreadable texts one
// generation refusal names (generator.ReadabilityRefusal.Also) from the
// generator's slide index to the authored one, as locateRefusal does for the
// first: once --partial has dropped a slide the two differ, and every path in
// one response must name the slide the author wrote (go-slide-creator-7hskf).
func relocateAlsoRefusals(input *PresentationInput, specs []generator.SlideSpec, layouts []types.LayoutMetadata, specToInput []int, err error) {
	var unreadable *generator.ReadabilityRefusal
	if !errors.As(err, &unreadable) || unreadable == nil {
		return
	}
	for _, also := range unreadable.Also {
		if _, location := locateRefusal(input, specs, layouts, specToInput, also); location != "" {
			also.Message = location + ": " + also.Message
		}
	}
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
	// full holds the authored slides that fell back to the full content frame:
	// the carve to the rectangle their layout's artwork leaves free did not fit
	// them (go-slide-creator-hnp68). It is tried before the scale steps, since
	// a slide that rendered at the full frame must never fail because of it.
	full map[int]bool
	// layouts and the slide size tell which slides a carve applies to.
	layouts        []types.LayoutMetadata
	slideW, slideH int64
	// rewritten counts the slides redrawn in place (two columns before a
	// spill); their findings were measured before the rewrite.
	rewritten int
	// inserted counts the continuation slides added behind authored ones.
	inserted int
}

// carved reports whether spec's content frame is the carve to the rectangle its
// layout's artwork leaves free, so the full frame is a step it can fall back to.
func (l *frameStepLadder) carved(spec generator.SlideSpec) bool {
	if l == nil || spec.FullFrame || l.slideW <= 0 || l.slideH <= 0 {
		return false
	}
	layout := template.FindLayout(l.layouts, spec.LayoutID)
	if layout == nil || !layout.BusyBackground || len(layout.ArtRegions) == 0 {
		return false
	}
	return template.ResolveChromeFrameForPlacedTakeaway(layout, template.ChromeReferenceLayout(l.layouts), l.slideW, l.slideH, spec.Takeaway, spec.TakeawayPlacement, spec.SourceNote != "").ArtFree
}

// fullFrame moves the slide at specIdx back to the full frame and reports
// whether it did: only a slide written in a carved frame has that to give.
func (l *frameStepLadder) fullFrame(specs []generator.SlideSpec, specToInput []int, specIdx int) bool {
	if l == nil || specIdx < 0 || specIdx >= len(specs) || specIdx >= len(specToInput) || !l.carved(specs[specIdx]) {
		return false
	}
	if l.full == nil {
		l.full = map[int]bool{}
	}
	l.full[specToInput[specIdx]] = true
	return true
}

// moved reports whether any slide left the full-scale carved frame.
func (l *frameStepLadder) moved() bool {
	return l != nil && (len(l.steps) > 0 || len(l.full) > 0 || l.inserted > 0 || l.rewritten > 0)
}

// retryBlocked moves slides a finding blocks one step down the ladder, the full
// frame first, and reports whether any moved. The findings are collected once.
func (l *frameStepLadder) retryBlocked(specs []generator.SlideSpec, specToInput []int, collect func() []patterns.FitFinding) bool {
	var found []patterns.FitFinding
	once := func() []patterns.FitFinding {
		if found == nil {
			found = collect()
		}
		return found
	}
	return l.fullFrameBlocked(specs, specToInput, once) || l.lowerBlocked(specs, specToInput, once)
}

// fullFrameBlocked moves every slide in a carved frame that a finding blocks
// back to the full frame, and reports whether any moved. The findings are
// collected only when a slide is carved, so a deck on plain layouts pays nothing.
func (l *frameStepLadder) fullFrameBlocked(specs []generator.SlideSpec, specToInput []int, collect func() []patterns.FitFinding) bool {
	if l == nil {
		return false
	}
	byInput := map[int]bool{}
	for specIdx, spec := range specs {
		if specIdx < len(specToInput) && l.carved(spec) {
			byInput[specToInput[specIdx]] = true
		}
	}
	if len(byInput) == 0 {
		return false
	}
	moved := false
	criteria := deterministic.DefaultQualityGateCriteria()
	for _, f := range collect() {
		if !deterministic.BlocksGate(f, criteria) {
			continue
		}
		inputIdx := slidepath.SlideIndex(f.Path)
		if !byInput[inputIdx] {
			continue
		}
		if l.full == nil {
			l.full = map[int]bool{}
		}
		l.full[inputIdx] = true
		delete(byInput, inputIdx)
		moved = true
	}
	return moved
}

// apply sets each recorded step on its slide's pattern, compose envelope or
// shape_grid.
func (l *frameStepLadder) apply(slides []SlideInput) {
	if l == nil {
		return
	}
	for i := range l.full {
		if i >= 0 && i < len(slides) {
			slides[i].FullFrame = true
		}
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
