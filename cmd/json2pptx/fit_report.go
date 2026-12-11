package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
)

// evaluateStrictFit runs the shared fit collector and applies the given mode's policy
// without any stderr side effects. It returns the raw findings and, in strict
// mode, a refuse error when any finding's action is "refuse". In warn mode it
// corrects conflicting authored numeric section labels before conversion and
// replaces their refusal with an informational renumbered finding.
// Callers are responsible for deciding how to surface findings
// (structured response, stderr, etc.).
//
// layouts/slideWidth/slideHeight carry the resolved template geometry so the
// shape_grid bounds measured here match what generation renders. Pass nil/0/0
// when no template has been analyzed (the report then falls back to generic
// default bounds — identical to the pre-geometry behavior).
func evaluateStrictFit(input *PresentationInput, mode string, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, theme *types.ThemeInfo) ([]patterns.FitFinding, error) {
	findings := collectFitFindings(input, layouts, slideWidth, slideHeight, theme)
	if len(findings) == 0 {
		return nil, nil
	}
	if mode == "warn" {
		var err error
		findings, err = renumberWarnModeSections(input, findings)
		if err != nil {
			return findings, err
		}
	}

	if mode == "strict" {
		if hasRefuseFinding(findings) {
			return findings, fmt.Errorf("strict-fit: %d finding(s), generation refused", len(findings))
		}
	}

	return findings, nil
}

func hasRefuseFinding(findings []patterns.FitFinding) bool {
	for _, finding := range findings {
		if finding.Action == "refuse" {
			return true
		}
	}
	return false
}

func renumberWarnModeSections(input *PresentationInput, findings []patterns.FitFinding) ([]patterns.FitFinding, error) {
	for i := range findings {
		f := &findings[i]
		if f.Code != patterns.ErrCodeSectionNumberSequenceMismatch {
			continue
		}
		if f.Fix == nil {
			return findings, fmt.Errorf("section-number finding at %s has no correction", f.Path)
		}
		slideIndex, slideOK := f.Fix.Params["slide_index"].(int)
		contentIndex, contentOK := f.Fix.Params["content_index"].(int)
		expected, expectedOK := f.Fix.Params["expected"].(string)
		if !slideOK || !contentOK || !expectedOK || slideIndex < 0 || slideIndex >= len(input.Slides) || contentIndex < 0 || contentIndex >= len(input.Slides[slideIndex].Content) {
			return findings, fmt.Errorf("section-number finding at %s has invalid correction target", f.Path)
		}
		item := &input.Slides[slideIndex].Content[contentIndex]
		item.TextValue = &expected
		item.Value = nil
		f.Code = patterns.ErrCodeSectionNumberRenumbered
		f.Message = fmt.Sprintf("slide %d section number was corrected from %q to %q in warn mode", slideIndex+1, f.Fix.Params["actual"], expected)
		f.Fix = nil
		f.NextToolCall = nil
		f.Action = "info"
	}
	// The collector sorted the mismatch as a refusal. After correction it is
	// informational, so restore the canonical severity-first wire order.
	patterns.SortCanonical(findings, slidepath.SlideIndex)
	return findings, nil
}

// writeFitReportNDJSON writes fit findings as NDJSON to the given writer.
func writeFitReportNDJSON[T any](w io.Writer, findings []T) {
	enc := json.NewEncoder(w)
	for _, f := range findings {
		_ = enc.Encode(f)
	}
}

// printFitFindingsBySlide prints fit findings grouped by slide index to stderr.
func printFitFindingsBySlide(findings []fitFinding) {
	if len(findings) == 0 {
		fmt.Fprintln(os.Stderr, "Fit report: no issues found")
		return
	}

	// Group by rendered slide: the finding's slide_number, else the index in
	// its path.
	groups := make(map[int][]fitFinding)
	var slideOrder []int
	for _, f := range findings {
		si := slidepath.SlideIndex(f.Path)
		if f.SlideNumber > 0 {
			si = f.SlideNumber - 1
		}
		if _, seen := groups[si]; !seen {
			slideOrder = append(slideOrder, si)
		}
		groups[si] = append(groups[si], f)
	}

	fmt.Fprintf(os.Stderr, "Fit report: %d finding(s)\n", len(findings))
	for _, si := range slideOrder {
		if si >= 0 {
			fmt.Fprintf(os.Stderr, "  Slide %d:\n", si+1)
		} else {
			fmt.Fprintf(os.Stderr, "  Unknown slide:\n")
		}
		for _, f := range groups[si] {
			fmt.Fprintf(os.Stderr, "    [%s] %s — %s\n", f.Action, f.Path, f.Message)
		}
	}
}
