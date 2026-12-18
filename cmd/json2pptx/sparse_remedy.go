package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/semantic"
)

// sparseSkipFields are slide fields that are not content the author left empty.
var sparseSkipFields = map[string]bool{"kind": true, "title": true, "source": true, "notes": true, "takeaway": true, "layout": true, "pattern": true, "appendix": true, "id": true}

// sparseThinKinds are kinds that never stand for a thin content slide.
var sparseThinKinds = map[string]bool{"title": true, "section": true, "closing": true, "raw_json2pptx": true}

// slideWeight is the words and list items a DeckSpec slide carries outside its
// title: the measure of how thin it is.
func slideWeight(slide map[string]any) (words, items int) {
	var walk func(v any, key string)
	walk = func(v any, key string) {
		switch t := v.(type) {
		case string:
			if !sparseSkipFields[key] {
				words += len(strings.Fields(t))
			}
		case []any:
			if !sparseSkipFields[key] {
				items += len(t)
			}
			for _, e := range t {
				walk(e, key)
			}
		case map[string]any:
			for k, e := range t {
				walk(e, k)
			}
		}
	}
	for k, v := range slide {
		walk(v, k)
	}
	return words, items
}

// sparseDeckHint is the remedy of a sparse-slide advisory drawn from the deck
// itself: the neighbouring thin slide this one can share a slide with, else the
// optional fields of its kind it left empty. It never asks for content that is
// not already in the brief. "" when the spec has no such slide.
func (rc *remedyContext) sparseDeckHint(slideIdx int) string {
	root, _ := rc.spec().(map[string]any)
	slides, _ := root["slides"].([]any)
	if slideIdx < 0 || slideIdx >= len(slides) {
		return ""
	}
	this, _ := slides[slideIdx].(map[string]any)
	if this == nil {
		return ""
	}
	kind, _ := this["kind"].(string)
	const thinWords = 60
	for _, n := range []int{slideIdx + 1, slideIdx - 1} {
		if n < 0 || n >= len(slides) {
			continue
		}
		other, _ := slides[n].(map[string]any)
		ok, _ := other["kind"].(string)
		if other == nil || sparseThinKinds[ok] || other["appendix"] == true {
			continue
		}
		if w, _ := slideWeight(other); w <= thinWords {
			return fmt.Sprintf("Slide %d (%s) is also short: carry both on one `regions` slide (one headed region each), or as one `%s` slide holding both sets of points.", n+1, ok, kind)
		}
	}
	var empty []string
	for k := range semantic.KindExample(semantic.SlideKind(kind)) {
		if _, set := this[k]; !set && !sparseSkipFields[k] {
			empty = append(empty, k)
		}
	}
	sort.Strings(empty)
	if len(empty) > 0 {
		if len(empty) > 5 {
			empty = empty[:5]
		}
		return fmt.Sprintf("The `%s` kind also takes %s, which this slide leaves empty: fill them from material the brief already holds, or move this slide's points onto its neighbour.", kind, "`"+strings.Join(empty, "`, `")+"`")
	}
	return ""
}
