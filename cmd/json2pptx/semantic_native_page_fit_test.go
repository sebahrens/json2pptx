package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A refusal names its slide in words ("slide 10 (layout ...") or in a located
// path ("/slides/9/..."); both read as the 0-based index, once each.
func TestRefusedSlidesReadsTheSlideAFailureNames(t *testing.T) {
	err := errors.New(`slide 10 (layout "Content Corner Top Left", pattern "numbered-step-strip") at /slides/9/rendered_shapes/205: refused; slide 4: also`)
	if got, want := refusedSlides(err), []int{9, 3}; !slices.Equal(got, want) {
		t.Errorf("refusedSlides = %v, want %v", got, want)
	}
	if got := refusedSlides(errors.New("template not found")); len(got) != 0 {
		t.Errorf("refusedSlides of an error naming no slide = %v, want none", got)
	}
}

// A move must never render worse: a flow whose steps wrap into narrow columns
// on a page, and not on the plain canvas, stays on the canvas.
func TestNativePageFitRefusesAMoveThatNarrowsTheText(t *testing.T) {
	analysis, err := analyzeAndInstallFonts(filepath.Join("..", "..", "templates", "studio-rail.pptx"), nil)
	if err != nil {
		t.Skipf("studio-rail unavailable: %v", err)
	}
	steps := make([]string, 8)
	for i := range steps {
		steps[i] = fmt.Sprintf(`{"label":"Step %d reopen the enterprise agreement with twelve months of usage facts"}`, i+1)
	}
	var in PresentationInput
	spec := `{"template":"studio-rail","slides":[{"pattern":{"name":"process-flow","values":{"steps":[` + strings.Join(steps, ",") + `]}}}]}`
	if err := json.Unmarshal([]byte(spec), &in); err != nil {
		t.Fatal(err)
	}
	fit := nativePageFit(&in, analysis)
	narrow := false
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if lm.Name != "Three Content" { // three narrow columns hold the eight steps badly
			continue
		}
		if rendersWorse(&in, analysis, 0, lm.ID) {
			narrow = true
			if fit(0, lm) {
				t.Errorf("fit accepted %s although it raises a finding the canvas lacks", lm.ID)
			}
		}
	}
	if !narrow {
		t.Error("the rail page no longer narrows this flow; pick a flow that does")
	}
}
