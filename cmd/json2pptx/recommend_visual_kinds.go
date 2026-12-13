package main

import (
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// kindCandidateScore ranks a DeckSpec kind the intent asks for by the words the
// catalogue itself uses for it (go-slide-creator-6y9s7).
const kindCandidateScore = 0.95

// kindSummaryMinCoverage is the share of a kind's catalogue-summary words the
// intent must repeat for the kind to be offered.
const kindSummaryMinCoverage = 0.75

// kindNeverRecommended are the kinds that are not a visual choice: framing
// slides and the escape hatches.
var kindNeverRecommended = map[semantic.SlideKind]bool{
	semantic.KindTitle: true, semantic.KindClosing: true, semantic.KindSection: true,
	semantic.KindRawJSON2pptx: true, semantic.KindStencil: true, semantic.KindLayoutPage: true,
}

var kindIntentStopwords = map[string]bool{
	"a": true, "an": true, "the": true, "of": true, "and": true, "or": true, "by": true, "in": true,
	"on": true, "to": true, "for": true, "with": true, "vs": true, "versus": true, "as": true, "at": true,
	"is": true, "are": true, "our": true, "we": true, "show": true,
}

// intentWords lowercases, splits on non-alphanumerics, drops stopwords and
// strips a plural "s", so "items" and "item" meet.
func intentWords(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if kindIntentStopwords[w] {
			continue
		}
		if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		out[w] = true
	}
	return out
}

// kindAskedFor reports whether the intent repeats a kind's catalogue summary
// (at least two of its words and three quarters of them), or names a
// multi-word kind outright ("issue tree", "nine box talent").
func kindAskedFor(intent string, intentSet map[string]bool, kind semantic.SlideKind, summary string) bool {
	if name := strings.ReplaceAll(string(kind), "_", " "); strings.Contains(string(kind), "_") && strings.Contains(strings.ToLower(intent), name) {
		return true
	}
	words := intentWords(summary)
	if len(words) < 2 {
		return false
	}
	hit := 0
	for w := range words {
		if intentSet[w] {
			hit++
		}
	}
	return hit >= 2 && float64(hit) >= kindSummaryMinCoverage*float64(len(words))
}

// candidateDeckSpecKind is the DeckSpec kind a candidate will carry once its
// recipe is attached ("" when none compiles to it).
func candidateDeckSpecKind(c patterns.VisualCandidate) string {
	switch c.Category {
	case patterns.VisualCategoryKind:
		return c.Name
	case patterns.VisualCategoryPattern:
		if c.Name == "spectrum" {
			return "" // recommended as a supporting band beside its argument
		}
		if kind, ok := semantic.PatternReach(c.Name); ok {
			return string(kind)
		}
	case patterns.VisualCategoryDiagram:
		if slide := kindSlideForDiagram(c.Name); slide != nil {
			kind, _ := slide["kind"].(string)
			return kind
		}
	case patterns.VisualCategoryChart:
		return string(semantic.KindChartInsight)
	case patterns.VisualCategoryPlaceholder:
		switch c.Name {
		case "table":
			return string(semantic.KindTable)
		case "image":
			return string(semantic.KindImageCase)
		}
	}
	return ""
}

// injectAskedForKinds adds, as a candidate of its own, every DeckSpec kind the
// intent describes in the catalogue's words and that no candidate already
// reaches. The rules rank patterns, charts and diagrams; the kinds added since
// they were tuned would otherwise stay unreachable from the tool that sends an
// agent to find a visual.
func injectAskedForKinds(rec *patterns.RecommendVisualResult, intent string, limit int) {
	intentSet := intentWords(intent)
	have := map[string]bool{}
	for _, c := range rec.Candidates {
		if k := candidateDeckSpecKind(c); k != "" {
			have[k] = true
		}
	}
	var added []patterns.VisualCandidate
	for _, kind := range semantic.AllSlideKinds() {
		if kindNeverRecommended[kind] || have[string(kind)] {
			continue
		}
		info, ok := semantic.LookupKind(kind)
		if !ok || semantic.KindExample(kind) == nil {
			continue
		}
		summary := catalogueKindSummary(kind, info.Summary)
		if !kindAskedFor(intent, intentSet, kind, summary) {
			continue
		}
		added = append(added, patterns.VisualCandidate{
			Category:       patterns.VisualCategoryKind,
			Name:           string(kind),
			Score:          kindCandidateScore,
			Rationale:      "DeckSpec kind " + string(kind) + ": " + summary,
			ConfidenceBand: "high",
		})
	}
	if len(added) == 0 {
		return
	}
	at := len(rec.Candidates)
	for i, c := range rec.Candidates {
		if c.Score < kindCandidateScore {
			at = i
			break
		}
	}
	merged := append([]patterns.VisualCandidate{}, rec.Candidates[:at]...)
	merged = append(merged, added...)
	merged = append(merged, rec.Candidates[at:]...)
	if limit > 0 && len(merged) > limit {
		merged = merged[:limit]
	}
	rec.Candidates = merged
}

// attachKindCandidateRecipe gives a candidate that is a DeckSpec kind in its
// own right its example slide as the runnable call.
func attachKindCandidateRecipe(c *patterns.VisualCandidate, templateName string) {
	slide := semantic.KindExample(semantic.SlideKind(c.Name))
	if slide == nil {
		return
	}
	setKindRecipe(c, slide, templateName, "")
}
