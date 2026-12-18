package main

import (
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// A sparse-slide remedy names the adjacent thin slide it can share a slide
// with, or the optional fields its kind left empty (go-slide-creator-2wl9u).
func TestSparseDeckHintNamesNeighbourOrEmptyFields(t *testing.T) {
	rc := newRemedyContext("deck.json", []byte(`{"meta":{"title":"D"},"slides":[
		{"kind":"title","title":"D"},
		{"kind":"plain_list","title":"One","items":["a","b"]},
		{"kind":"plain_list","title":"Two","items":["c","d"]}]}`), "")
	hint := rc.sparseDeckHint(1)
	if !strings.Contains(hint, "Slide 3 (plain_list)") || !strings.Contains(hint, "regions") {
		t.Fatalf("hint = %q, want the thin next slide and the arrangement that holds both", hint)
	}
	rc = newRemedyContext("deck.json", []byte(`{"meta":{"title":"D"},"slides":[
		{"kind":"title","title":"D"},
		{"kind":"stat","title":"One","value":"7","label":"days"}]}`), "")
	hint = rc.sparseDeckHint(1)
	if hint == "" || strings.Contains(strings.ToLower(hint), "add detail") {
		t.Fatalf("hint = %q, want the kind's empty optional fields, never 'add detail'", hint)
	}
}

// A DeckSpec author sees one finding code for an under-filled slide: the
// aliases resolve to SLIDE_UNDERUSED and one slide reports it once; a raw
// slide keeps its own code (go-slide-creator-5ovie).
func TestSparseAliasesReportOneUnderusedPerSlide(t *testing.T) {
	ir := &semantic.DeckIR{Slides: []semantic.SlideIR{{Kind: semantic.SlideKind("stat")}, {Kind: semantic.KindRawJSON2pptx}}}
	mk := func(code, path string) patterns.FitFinding {
		return patterns.FitFinding{ValidationError: patterns.ValidationError{Code: code, Path: path, Message: code}}
	}
	fit := []patterns.FitFinding{
		mk(patterns.ErrCodeSparseFill, "/slides/0/pattern/rows/0"),
		mk(patterns.ErrCodeSlideUnderused, "/slides/0"),
		mk(patterns.ErrCodeSparseLayout, "/slides/0/shape_grid"),
		mk(patterns.ErrCodeSparseFill, "/slides/1/shape_grid"),
	}
	got := finishFitDiagnostics(nil, ir, fit)
	if len(got) != 2 {
		t.Fatalf("got %d diagnostics, want one per slide: %+v", len(got), got)
	}
	if got[0].Code != patterns.ErrCodeSlideUnderused {
		t.Errorf("slide 0 code = %q, want SLIDE_UNDERUSED", got[0].Code)
	}
	if got[1].Code != patterns.ErrCodeSparseFill {
		t.Errorf("raw slide code = %q, want it kept", got[1].Code)
	}
}

// Whichever producer found a slide sparse, a DeckSpec author reads one
// sentence with one measure: the share of the safe content area the slide's
// content covers (go-slide-creator-2wl9u). A slide's own SLIDE_UNDERUSED
// outranks an alias of it whatever order the collectors ran in.
func TestSparseAliasesStateOneMeasure(t *testing.T) {
	ir := &semantic.DeckIR{Slides: []semantic.SlideIR{{Kind: semantic.SlideKind("stat")}, {Kind: semantic.SlideKind("stat")}}}
	stamped := func(code, path string, pct, thr float64) patterns.FitFinding {
		return patterns.FitFinding{ValidationError: patterns.ValidationError{
			Code: code, Path: path, Message: "producer's own measure: 7% of the box",
			Fix: &patterns.FixSuggestion{Kind: "adopt_pattern", Params: map[string]any{"content_area_pct": pct, "threshold_pct": thr}},
		}}
	}
	for _, code := range []string{patterns.ErrCodeSparseFill, patterns.ErrCodeSparsePlaceholder, patterns.ErrCodeSparseLayout} {
		got := finishFitDiagnostics(nil, ir, []patterns.FitFinding{stamped(code, "/slides/0/pattern", 31, 45)})
		if len(got) != 1 || got[0].Code != patterns.ErrCodeSlideUnderused {
			t.Fatalf("%s: got %+v", code, got)
		}
		if !strings.HasPrefix(got[0].Message, "slide content covers 31% of the safe content area (threshold 45%) — ") || strings.Contains(got[0].Message, "box") {
			t.Errorf("%s: message = %q, want the one SLIDE_UNDERUSED sentence", code, got[0].Message)
		}
	}
	// Above its threshold the share is stated without it.
	got := finishFitDiagnostics(nil, ir, []patterns.FitFinding{stamped(patterns.ErrCodeSparseFill, "/slides/0", 62, 45)})
	if strings.Contains(got[0].Message, "threshold") || !strings.Contains(got[0].Message, "covers 62%") {
		t.Errorf("message = %q", got[0].Message)
	}
	// The slide's own finding wins when an alias comes first.
	own := patterns.FitFinding{ValidationError: patterns.ValidationError{Code: patterns.ErrCodeSlideUnderused, Path: "/slides/1", Message: "slide content covers 12% of the safe content area (threshold 45%) — own"}}
	got = finishFitDiagnostics(nil, ir, []patterns.FitFinding{stamped(patterns.ErrCodeSparseFill, "/slides/1/pattern", 31, 45), own})
	if len(got) != 1 || !strings.HasSuffix(got[0].Message, "— own") {
		t.Errorf("got %+v, want the slide's own SLIDE_UNDERUSED", got)
	}
}

// Every content kind a sparse slide can be written in has a concrete fuller
// kind to move to, and every kind it names exists (go-slide-creator-2wl9u).
func TestEverySparseKindNamesAFullerKind(t *testing.T) {
	tick := regexp.MustCompile("`([a-z_0-9]+)`")
	for _, kind := range semantic.AllSlideKinds() {
		if sparseThinKinds[string(kind)] {
			continue
		}
		advice := fullerKindAdvice(string(kind))
		named := 0
		for _, m := range tick.FindAllStringSubmatch(advice, -1) {
			if semantic.SlideKind(m[1]).Valid() {
				named++
			} else if m[1] != "source" {
				t.Errorf("%s: advice names `%s`, which is not a kind: %s", kind, m[1], advice)
			}
		}
		if named == 0 {
			t.Errorf("%s: advice names no fuller kind: %s", kind, advice)
		}
	}
}
