package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
)

func TestSemanticLayoutRefusalFallback(t *testing.T) {
	for _, tc := range []struct {
		name      string
		moves     int
		stopEarly bool
	}{
		{name: "two successive refusals", moves: 2},
		{name: "three successive refusals after a continuation", moves: 3},
		{name: "unrelated refusal stops", moves: 3, stopEarly: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := &PresentationInput{Slides: make([]SlideInput, tc.moves+1)}
			moved := make(map[int]string, tc.moves)
			for i := 1; i < len(input.Slides); i++ {
				input.Slides[i].LayoutID = "native"
				moved[i] = "canvas"
			}
			runs, cleanups := 0, 0
			run := func() semanticRenderTrial {
				runs++
				trial := semanticRenderTrial{input: layoutComparisonInput(input), cleanup: func() { cleanups++ }}
				if tc.stopEarly {
					trial.err = fmt.Errorf("slide 1 has an unrelated refusal")
					return trial
				}
				if tc.moves == 3 {
					trial.input.Slides = slices.Insert(trial.input.Slides, 1, SlideInput{
						Origin: &deckinput.SlideOrigin{Continuation: true},
					})
				}
				for i, slide := range trial.input.Slides {
					if slide.LayoutID == "native" {
						trial.err = fmt.Errorf("slide %d refuses the new layout", i+1)
						break
					}
				}
				return trial
			}
			final := renderWithLayoutFallback(input, moved, run)
			defer final.cleanup()
			if tc.stopEarly {
				if runs != 1 || len(moved) != tc.moves || final.err == nil {
					t.Fatalf("unrelated refusal: runs=%d moves=%v err=%v", runs, moved, final.err)
				}
				return
			}
			if final.err != nil || runs != tc.moves+1 || cleanups != tc.moves || len(moved) != 0 {
				t.Fatalf("refusal fallback: runs=%d cleanups=%d moves=%v err=%v", runs, cleanups, moved, final.err)
			}
			for i := 1; i < len(input.Slides); i++ {
				if input.Slides[i].LayoutID != "canvas" {
					t.Errorf("source slide %d layout=%q, want canvas", i, input.Slides[i].LayoutID)
				}
			}
		})
	}
}

func TestLayoutComparisonMapsFindingsThroughContinuations(t *testing.T) {
	for _, tc := range []struct {
		name      string
		moveSplit int
		baseSplit int
		keep      bool
	}{
		{name: "unrelated continuation before moved slide", moveSplit: 0, baseSplit: 0},
		{name: "unrelated continuation after moved slide", moveSplit: 2, baseSplit: 2},
		{name: "only baseline paginates", moveSplit: -1, baseSplit: 0},
		{name: "same finding on split baseline", moveSplit: -1, baseSplit: 0, keep: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := &PresentationInput{Slides: []SlideInput{{}, {LayoutID: "native"}, {}}}
			moved := map[int]string{1: "canvas"}
			run := func() semanticRenderTrial {
				trial := semanticRenderTrial{input: layoutComparisonInput(input), cleanup: func() {}}
				newPage := trial.input.Slides[1].LayoutID == "native"
				split := tc.baseSplit
				if newPage {
					split = tc.moveSplit
				}
				if split >= 0 {
					trial.input.Slides = slices.Insert(trial.input.Slides, split+1, SlideInput{
						Origin: &deckinput.SlideOrigin{Continuation: true},
					})
				}
				count := len(trial.input.Slides)
				trial.result.GenResult = &generator.GenerationResult{SlideCount: count}
				trial.result.generatedInputIndexes = authoredSlideMap(count, nil)
				for i, slide := range trial.input.Slides {
					code := patterns.ErrCodeSiblingSizeMismatch
					if slide.LayoutID != "" {
						if !newPage && !tc.keep {
							continue
						}
						code = patterns.ErrCodeTitleOverflow
					}
					trial.result.GenResult.FitFindings = append(trial.result.GenResult.FitFindings, patterns.FitFinding{
						ValidationError: patterns.ValidationError{Path: slidepath.Slide(i) + "/content/0", Code: code},
					})
				}
				return trial
			}

			final := revertMovesThatRenderWorse(input, moved, run(), run)
			defer final.cleanup()
			wantLayout := "canvas"
			wantMoved := map[int]string{}
			if tc.keep {
				wantLayout = "native"
				wantMoved[1] = "canvas"
			}
			if input.Slides[1].LayoutID != wantLayout || !maps.Equal(moved, wantMoved) {
				t.Fatalf("layout=%q moved=%v, want layout=%q moved=%v", input.Slides[1].LayoutID, moved, wantLayout, wantMoved)
			}
			// The candidate and baseline must start with the same three
			// source slides, regardless of which one inserted a continuation.
			if len(input.Slides) != 3 || final.result.GenResult.SlideCount != len(final.input.Slides) {
				t.Fatalf("source has %d slides, selected input has %d, output has %d", len(input.Slides), len(final.input.Slides), final.result.GenResult.SlideCount)
			}
		})
	}
}

func TestMovedSlideCodesDoNotTreatMissingProvenanceAsClean(t *testing.T) {
	after := map[int]map[string]bool{1: {patterns.ErrCodeTitleOverflow: true}}
	if got := movesThatGainCodes(after, nil); len(got) != 0 {
		t.Errorf("missing baseline must not imply added findings, got %v", got)
	}
}

func TestGeneratedContinuationPreservesLayoutComparisonSource(t *testing.T) {
	input := continuationDeck(t, 40)
	input.Slides = append(input.Slides, SlideInput{LayoutID: "blank-title", Headline: "Totals follow the ledger"})
	trial := layoutComparisonInput(input)
	res, cleanup, err := RunPresentation(context.Background(), trial, RenderOptions{
		OutputDir: t.TempDir(), TemplatesDir: "../../templates", StrictFit: "warn",
	})
	defer cleanup()
	if err != nil {
		t.Fatal(err)
	}
	if len(trial.Slides) < 3 || res.GenResult.SlideCount != len(trial.Slides) {
		t.Fatalf("expected a continuation before the totals, got %d input slides and %d generated", len(trial.Slides), res.GenResult.SlideCount)
	}
	if len(input.Slides) != 2 || len(input.Slides[0].ShapeGrid.Rows[0].Cells[0].Table.Rows) != 40 {
		t.Fatal("the layout trial mutated the source deck")
	}

	// Feed one guarded generator finding at the actual rendered position of
	// the final slide. Existing findings on the ledger must stay on its source.
	res.GenResult.FitFindings = []patterns.FitFinding{{ValidationError: patterns.ValidationError{
		Path: slidepath.Slide(res.GenResult.SlideCount-1) + "/content/0",
		Code: patterns.ErrCodeTitleOverflow,
	}}}
	res.StrictFitFindings = nil
	res.GridVisualFindings = nil
	codes := movedSlideCodes(semanticRenderTrial{input: trial, result: res}, map[int]string{0: "canvas", 1: "canvas"})
	if !codes[1][patterns.ErrCodeTitleOverflow] || codes[0][patterns.ErrCodeTitleOverflow] {
		t.Fatalf("generated finding was not mapped to totals source slide: %v", codes)
	}
}
