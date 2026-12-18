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
	fuller := fullerKindAdvice(kind)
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
		return fmt.Sprintf("%s The `%s` kind also takes %s, which this slide leaves empty: fill them from material the brief already holds.", fuller, kind, "`"+strings.Join(empty, "`, `")+"`")
	}
	return fuller
}

// fullerKinds is, for each content kind, the kinds that hold the same content
// on a fuller slide and what to bring across. An exhibit kind with no entry of
// its own takes the `regions` default: the exhibit beside what it means.
var fullerKinds = map[string]string{
	"stat":              "write it as a `kpi_snapshot` of this number and its neighbours from the brief, or as a `regions` slide with the number beside the chart or table it summarises",
	"plain_list":        "write each bold-lead item as one pillar of a `pillars` slide, or as the rows of a `comparison`",
	"checklist":         "write the items as the workstreams of a `status_board` (one row each, with status and owner)",
	"next_steps":        "write the actions as the dated stops of a `timeline`, or as the rows of a `status_board`",
	"executive_summary": "write each conclusion as one pillar of a `pillars` slide, or add the headline number as a `kpi_snapshot` beside them in a `regions` slide",
	"roadmap":           "write the phases as a `timeline` of dated milestones, or as `three_horizons` when there are three",
	"pillars":           "write them as a `comparison` of the pillars side by side, or as the tiers of a `pyramid`",
	"comparison":        "write the options as an `option_matrix` scored on the criteria the brief names",
	"decision":          "write the options as an `option_matrix` with the recommendation marked",
	"process":           "write the steps as a `layer_flow` or an `ipo_flow` with inputs and outputs, or give each step a description",
	"quote":             "write the quotes as a `regions` slide: the quote beside the figure or fact it supports",
	"big_statement":     "write it as a `regions` slide: the statement beside the number or fact that backs it",
	"agenda":            "write it as a `plain_list` with a line on what each section decides",
	"prose_2col":        "write the paragraphs as the items of a `pillars` slide, one pillar each",
	"sources":           "write it as a `plain_list` with a line on what each reference backs, or move the references onto the slides they back (each slide's `source` field) and drop this slide",
	"table":             "write it as a `regions` slide: the table beside the one number or sentence that reads it",
	"status_board":      "write the workstreams as a `kpi_snapshot` of the numbers behind each status, or as a `table` with owner and date columns",
}

// fullerKindAdvice is the sentence naming the fuller kind a thin slide of the
// given kind can be written as.
func fullerKindAdvice(kind string) string {
	if a, ok := fullerKinds[kind]; ok {
		return "Carry this on a fuller slide: " + a + "."
	}
	return "Carry this on a fuller slide: write it as a `regions` slide, the exhibit beside what it means."
}
