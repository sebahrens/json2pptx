package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/types"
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

// onePageFitInput compiles one DeckSpec slide on a shipped template, with no
// layout of its own: the canvas it is drawn on is the template's Blank + Title.
func onePageFitInput(t *testing.T, template string, kind semantic.SlideKind, body map[string]any) (*PresentationInput, *types.TemplateAnalysis) {
	t.Helper()
	analysis, err := analyzeAndInstallFonts(filepath.Join("..", "..", "templates", template+".pptx"), nil)
	if err != nil {
		t.Skipf("%s unavailable: %v", template, err)
	}
	spec := &semantic.DeckSpec{Meta: semantic.DeckMeta{Title: "Deck", Template: template}, Slides: []semantic.SlideSpec{{Kind: kind, Body: body}}}
	input, _, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessOff})
	if err != nil {
		t.Fatal(err)
	}
	return input, analysis
}

func layoutNamed(analysis *types.TemplateAnalysis, name string) *types.LayoutMetadata {
	for i := range analysis.Layouts {
		if analysis.Layouts[i].Name == name {
			return &analysis.Layouts[i]
		}
	}
	return nil
}

// A page whose title strip is shorter than the canvas's takes a long title only
// where it sets as large as the canvas sets it or the 20pt floor: atlas's Short
// Title page shrinks this headline to 19pt, which reads as TEXT_BELOW_READABLE_MIN
// on a slide the canvas draws at 24pt (go-slide-creator-qd93p).
func TestNativePageFitRefusesATitleShrunkBelowTheFloor(t *testing.T) {
	long := "One six-stage hiring process should become the standard in every country"
	input, analysis := onePageFitInput(t, "atlas-multimaster", semantic.KindExecutiveSummary, map[string]any{"title": long, "points": []any{
		map[string]any{"lead": "Today each country runs its own steps", "support": "Hiring managers see recruitment as a black box."},
		map[string]any{"lead": "Six stages cover the request to the first day", "support": "Request, Approve, Attract, Select, Offer and Onboard."},
	}})
	short := layoutNamed(analysis, "Content Short Title")
	if short == nil {
		t.Skip("atlas-multimaster has no Content Short Title page")
	}
	if titleKeepsFit(input.Slides[0], analysis, short) {
		t.Errorf("a %d-char headline moved to a title strip that sets it at 19pt", len(long))
	}
	// A short headline sets in the strip at the size the canvas sets it: the page stays open to it.
	shortInput, _ := onePageFitInput(t, "atlas-multimaster", semantic.KindExecutiveSummary, map[string]any{"title": "Two moves decide the year", "points": []any{
		map[string]any{"lead": "Fix retention first", "support": "Churn rose to 3.1%."},
		map[string]any{"lead": "Hold the enterprise motion", "support": "55% of new bookings."},
	}})
	if !titleKeepsFit(shortInput.Slides[0], analysis, short) {
		t.Error("a short headline was refused the Short Title page it sets in cleanly")
	}
}

// Findings the generated deck shows after a move are compared with the page the
// slide was on: a slide that gains a guarded code on its new page goes back, one
// that raised it there too does not (go-slide-creator-qd93p).
func TestMovesThatGainCodesAreTheOnesThePageAdded(t *testing.T) {
	after := map[int]map[string]bool{
		1: {"TEXT_BELOW_READABLE_MIN": true},
		2: {"TITLE_OVERFLOW": true, "fit_overflow": true},
		4: {"SIBLING_SIZE_MISMATCH": true},
	}
	before := map[int]map[string]bool{
		1: {},
		2: {"TITLE_OVERFLOW": true, "fit_overflow": true},
		4: {"fit_overflow": true},
	}
	got := movesThatGainCodes(after, before)
	slices.Sort(got)
	if want := []int{1, 4}; !slices.Equal(got, want) {
		t.Errorf("moves that gain a code = %v, want %v", got, want)
	}
}

// A pillars slide whose foundation row sets alike on the canvas stays there when
// the corner page would leave the sibling boxes unlike, though the page's fit
// check saw only narrow-text and underused findings before (go-slide-creator-qd93p).
func TestNativePageFitRefusesAMoveThatRaisesSiblingSizeMismatch(t *testing.T) {
	input, analysis := onePageFitInput(t, "harbor-artwork", semantic.KindPillars, map[string]any{
		"title":     "Three layers sit on one common foundation",
		"objective": "Controllers advise the business rather than produce its numbers",
		"pillars": []any{
			map[string]any{"title": "Business partnering", "body": []any{"In the units, with unit management", "Performance dialogue, pricing, investment advice"}},
			map[string]any{"title": "Centres of expertise", "body": []any{"At group, small specialist teams", "Policy, standards and complex cases"}},
			map[string]any{"title": "Global finance services", "body": []any{"Shared, from two hubs", "Processing, close, master data, reporting"}},
		},
		"foundation": []any{"One common foundation for all three layers", []any{"One chart of accounts", "One ERP template", "One data model", "One set of policies"}},
	})
	corner := layoutNamed(analysis, "Content Corner Top Left")
	if corner == nil {
		t.Skip("harbor-artwork has no Content Corner Top Left page")
	}
	if !rendersWorse(input, analysis, 0, corner.ID) {
		t.Fatal("the corner page no longer raises a finding the canvas lacks for this slide; pick a slide that does")
	}
	if nativePageFit(input, analysis)(0, corner) {
		t.Error("fit accepted a page that raises a sibling-size or overflow finding the canvas lacks")
	}
}
