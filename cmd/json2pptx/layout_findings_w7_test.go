package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// The layout_map / layout_page findings as validate_deck_spec shows them
// (da-review-20261213: go-slide-creator-ycjiq, 0m6gf, u8v89).

func w7Validate(t *testing.T, spec map[string]any) deckSpecEnvelopeResponse {
	t.Helper()
	mc := newTestMC(t, withDeckHandles())
	return deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}))
}

func w7PatchAt(t *testing.T, env deckSpecEnvelopeResponse, path string) (ops []any, verified bool) {
	t.Helper()
	for _, f := range env.Findings {
		if f.Path != nil && *f.Path == path {
			if f.NextToolCall == nil {
				return nil, f.PatchVerified
			}
			return patchOf(t, f.NextToolCall), f.PatchVerified
		}
	}
	var paths []string
	for _, f := range env.Findings {
		if f.Path != nil {
			paths = append(paths, *f.Path)
		}
	}
	t.Fatalf("no finding at %s; paths: %v", path, paths)
	return nil, false
}

// A layout_map slot with a dot or a bracket in its name is addressed as the
// member it is, and the finding carries the verified rename the unknown-slot
// case of a plain name does.
func TestLayoutMapDottedSlotFindingsAreAddressedAndPatched(t *testing.T) {
	spec := map[string]any{
		"meta": map[string]any{"title": "Deck", "template": "midnight-blue", "layout_map": []any{
			map[string]any{"kind": "photo_grid", "layout": "Two Content", "slots": map[string]any{"item_2.img": "body_2"}},
			map[string]any{"kind": "photo_grid", "layout": "One Content", "slots": map[string]any{"items[2].heading": "body"}},
		}},
		"slides": []any{map[string]any{"kind": "title", "title": "Depot review", "subtitle": "Board pack"}},
	}
	env := w7Validate(t, spec)
	for path, want := range map[string]string{
		"/meta/layout_map/0/slots/item_2.img":       "/meta/layout_map/0/slots/item_2.image",
		"/meta/layout_map/1/slots/items[2].heading": "/meta/layout_map/1/slots/item_3.heading", // items[2] is the third item
	} {
		ops, verified := w7PatchAt(t, env, path)
		if len(ops) != 1 || !verified {
			t.Errorf("%s: patch = %v verified=%v, want one verified op", path, ops, verified)
			continue
		}
		op, _ := ops[0].(map[string]any)
		if op["op"] != "move" || op["from"] != path || op["path"] != want {
			t.Errorf("%s: patch = %v, want a move to %s", path, op, want)
		}
	}
}

// A misspelt layout name with one nearest name is a verified replace, not a
// placeholder to rewrite.
func TestMisspeltLayoutNameIsAVerifiedReplacePatch(t *testing.T) {
	spec := map[string]any{
		"meta": map[string]any{"title": "Deck", "template": "midnight-blue"},
		"slides": []any{
			map[string]any{"kind": "title", "title": "Depot review", "subtitle": "Board pack"},
			map[string]any{"kind": "layout_page", "layout": "Two Contnt", "title": "Two depots finished the year on schedule",
				"slots": map[string]any{"body": "Eastfield hall opened in October with 400 bays.", "body_2": "Northgate is step-free from platform to street."}},
		},
	}
	ops, verified := w7PatchAt(t, w7Validate(t, spec), "/slides/1/layout")
	if len(ops) != 1 || !verified {
		t.Fatalf("patch = %v verified=%v, want one verified op", ops, verified)
	}
	op, _ := ops[0].(map[string]any)
	if op["op"] != "replace" || op["value"] != "Two Content" {
		t.Errorf("patch = %v, want a replace with %q", op, "Two Content")
	}
}

// After a slide that does not compile, the messages number slides as the
// authored deck does: the slide_number field and the numbers in the text agree.
func TestFindingMessagesNumberSlidesInAuthoredOrder(t *testing.T) {
	slides := []any{map[string]any{"kind": "title", "title": "Depot review", "subtitle": "Board pack"}}
	// Slide 2 cannot compile (a slot value of no shape); slides 3.. follow it.
	slides = append(slides, map[string]any{"kind": "layout_page", "layout": "Two Content", "title": "Broken page",
		"slots": map[string]any{"body": map[string]any{"foo": 1}, "body_2": 42}})
	slides = append(slides,
		map[string]any{"kind": "layout_page", "layout": "One Content", "title": "A page with a title and some body text",
			"slots": map[string]any{"body": "Eastfield hall opened in October with 400 bays in service."}},
		map[string]any{"kind": "layout_page", "layout": "One Content"},
		map[string]any{"kind": "layout_page", "layout": "One Content"})
	env := w7Validate(t, map[string]any{"meta": map[string]any{"title": "Deck", "template": "midnight-blue"}, "slides": slides})
	number := regexp.MustCompile(`^slide (\d+)\b`)
	for _, f := range env.Findings {
		m := number.FindStringSubmatch(f.Message)
		if m == nil {
			continue
		}
		want := 0
		switch {
		case f.SlideNumber != nil:
			want = *f.SlideNumber
		case len(f.Paths) > 0:
			// A collapsed entry has no slide_number; its first member is the slide.
			var idx int
			if _, err := fmt.Sscanf(f.Paths[0], "/slides/%d", &idx); err != nil {
				t.Fatalf("path %q: %v", f.Paths[0], err)
			}
			want = idx + 1
		default:
			continue
		}
		if m[1] != fmt.Sprint(want) {
			t.Errorf("%s at %v: message says slide %s, the slide is number %d: %q", f.Code, f.Paths, m[1], want, f.Message)
		}
	}
	// Two findings of one kind on slides 4 and 5 are one entry that names them.
	if !slices.ContainsFunc(env.Findings, func(f diagnostics.Finding) bool { return strings.Contains(f.Message, "(slides 4, 5)") }) {
		t.Errorf("no collapsed finding names slides 4, 5 (authored numbers): %+v", env.Findings)
	}
}
