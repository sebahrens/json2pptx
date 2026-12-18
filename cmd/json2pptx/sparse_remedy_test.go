package main

import (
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
