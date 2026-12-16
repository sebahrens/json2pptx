package semantic

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// Repeated leads across neighbouring slides (go-slide-creator-uczkh).
//
// An executive summary and the list slide after it that open with the same
// four lines say one thing twice. SEMANTIC_DUPLICATE_CALLOUT already covers the
// takeaway and title; this reads the items of two adjacent content slides and
// warns when they share two or more leads, or most of their words, with a patch
// that removes the later slide.

var repeatedItemKeys = []string{"items", "points", "bullets"}
var repeatedLeadKeys = []string{"lead", "point", "statement", "headline", "title", "label", "text"}

const (
	repeatedLeadsMin     = 2
	repeatedWordsShare   = 0.6
	repeatedWordsMinimum = 12
)

// itemLeads lists the leads of a slide's list items, in order, and the field
// they came from.
func itemLeads(slide SlideSpec) (field string, leads []string) {
	for _, key := range repeatedItemKeys {
		list, _ := slide.Body[key].([]any)
		for _, it := range list {
			switch v := it.(type) {
			case string:
				leads = append(leads, v)
			case map[string]any:
				for _, k := range repeatedLeadKeys {
					if t, ok := v[k].(string); ok && strings.TrimSpace(t) != "" {
						leads = append(leads, t)
						break
					}
				}
			}
		}
		if len(leads) > 0 {
			return key, leads
		}
	}
	return "", nil
}

func structuralKind(k SlideKind) bool {
	switch k {
	case KindTitle, KindSection, KindAgenda, KindClosing, KindRawJSON2pptx:
		return true
	}
	return false
}

// sharedLeads counts the leads of cur that restate a lead of prev.
func sharedLeads(prev, cur []string) int {
	n := 0
	for _, c := range cur {
		for _, p := range prev {
			if slides.DuplicateConclusion(p, c) {
				n++
				break
			}
		}
	}
	return n
}

func validateRepeatedItems(sources []sourcedSlide, s *semDiags) {
	for i := 1; i < len(sources); i++ {
		if structuralKind(sources[i-1].Slide.Kind) || structuralKind(sources[i].Slide.Kind) {
			continue
		}
		_, prev := itemLeads(sources[i-1].Slide)
		field, cur := itemLeads(sources[i].Slide)
		if len(prev) == 0 || len(cur) == 0 {
			continue
		}
		shared := sharedLeads(prev, cur)
		pj, cj := strings.Join(prev, " "), strings.Join(cur, " ")
		words := len(strings.Fields(cj)) >= repeatedWordsMinimum && len(strings.Fields(pj)) >= repeatedWordsMinimum &&
			wordOverlap(pj, cj) >= repeatedWordsShare
		if shared < repeatedLeadsMin && !words {
			continue
		}
		path := sources[i].SourcePath
		n := len(s.out)
		s.advisory(path+"."+field, diagnostics.CodeSemanticDuplicateCallout,
			fmt.Sprintf("this slide repeats the previous slide's list (%s): %d of its %d lines restate it. Say it once: delete this slide, or rewrite it to add what follows from the list (details.patch deletes it)",
				sources[i-1].SourcePath, max(shared, 1), len(cur)))
		if len(s.out) > n {
			s.out[len(s.out)-1].Details = map[string]any{
				"previous": sources[i-1].SourcePath,
				"shared":   shared,
				"patch":    []map[string]any{{"op": "remove", "path": jsonPointer(path)}},
			}
		}
	}
}
