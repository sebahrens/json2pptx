package semantic

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// thinSlideWords is the body-word count under which a content slide is thin: a
// one-page memo stretched over a slide per paragraph leaves each slide with a
// line or two (go-slide-creator-nbnb0).
const thinSlideWords = 40

// thinBodySkipKeys are payload keys whose strings are not body text: structure
// and routing fields, the title (the claim, not the body), sources and notes,
// and the exhibits (a chart or picture is the content, however few words
// annotate it).
var thinBodySkipKeys = map[string]bool{
	"kind": true, "id": true, "layout": true, "pattern": true, "notes": true,
	"source": true, "sticker": true, "title": true, "arrangement": true,
	"type": true, "style": true, "takeaway_placement": true, "chart": true,
	"image": true,
}

// thinNeverKinds are kinds that are sparse by design or are not a point of the
// argument to merge: covers, dividers, the ask, one-statement and image slides,
// and slides that already compose several views.
var thinNeverKinds = map[SlideKind]bool{
	KindTitle: true, KindSection: true, KindAgenda: true, KindClosing: true,
	KindSources: true, KindQuote: true, KindBigStatement: true, KindStat: true,
	KindImageCase: true, KindImageHero: true, KindPhotoGrid: true, KindTeam: true,
	KindRegions: true, KindNextSteps: true, KindDecision: true, KindRawJSON2pptx: true,
	KindLayoutPage: true, KindStencil: true,
}

// thinFamilies are the visual families a thin slide can be one of: text-led
// treatments. A chart, table or KPI strip is an exhibit, not a thin slide.
var thinFamilies = map[VisualFamily]bool{
	FamilyText: true, FamilyList: true, FamilyCards: true,
	FamilyComparison: true, FamilyPillars: true, FamilyProcess: true, FamilyTimeline: true,
}

// bodyWords counts the words of a slide payload that read as body text.
func bodyWords(v any) int {
	switch x := v.(type) {
	case string:
		return len(strings.Fields(x))
	case map[string]any:
		n := 0
		for k, child := range x {
			if !thinBodySkipKeys[k] {
				n += bodyWords(child)
			}
		}
		return n
	case []any:
		n := 0
		for _, child := range x {
			n += bodyWords(child)
		}
		return n
	case []map[string]any:
		n := 0
		for _, child := range x {
			n += bodyWords(child)
		}
		return n
	case []string:
		n := 0
		for _, child := range x {
			n += len(strings.Fields(child))
		}
		return n
	}
	return 0
}

// titleStopWords are title words that carry no topic.
var titleStopWords = map[string]bool{
	"about": true, "after": true, "also": true, "from": true, "have": true, "into": true,
	"more": true, "must": true, "need": true, "only": true, "over": true, "than": true,
	"that": true, "their": true, "them": true, "then": true, "these": true, "this": true,
	"what": true, "when": true, "where": true, "which": true, "with": true, "your": true,
	"each": true, "every": true, "four": true, "five": true, "three": true, "does": true,
}

func titleTopicWords(title string) map[string]bool {
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if len(w) >= 4 && !titleStopWords[w] {
			words[strings.TrimSuffix(w, "s")] = true
		}
	}
	return words
}

// makeOneIdea reports whether two adjacent slides read as one idea: the same
// kind, or a topic word in both titles.
func makeOneIdea(a, b *SlideIR) bool {
	if a.Kind == b.Kind {
		return true
	}
	wa := titleTopicWords(a.Title)
	for w := range titleTopicWords(b.Title) {
		if wa[w] {
			return true
		}
	}
	return false
}

// thinCandidate reports whether slide i is a thin content slide: text-led, not
// a deliberately sparse kind, outside the appendix, under thinSlideWords of body.
func (ir *DeckIR) thinCandidate(i int) bool {
	s := &ir.Slides[i]
	if s.Appendix || thinNeverKinds[s.Kind] || !thinFamilies[s.Visual.Family] {
		return false
	}
	return bodyWords(s.Body) < thinSlideWords
}

// thinSlideWarnings flags each run of two or more adjacent thin content slides
// that make one idea, names them, and suggests one split or composed slide. It
// only advises: the engine never merges or rearranges slides.
func (ir *DeckIR) thinSlideWarnings() []RhythmWarning {
	var out []RhythmWarning
	flush := func(start, n int) {
		if n < 2 {
			return
		}
		paths := make([]string, 0, n)
		for i := start; i < start+n; i++ {
			paths = append(paths, ir.slidePath(i))
		}
		out = append(out, RhythmWarning{
			Code: string(diagnostics.CodeSemanticRhythmThinSlides),
			Message: fmt.Sprintf("%d adjacent slides (%s) each carry under %d words and make one idea (%q, %q): merge them into one `regions` split or `raw_json2pptx` composed slide, an exhibit beside what it means, rather than a slide per sentence (%s)",
				n, strings.Join(paths, ", "), thinSlideWords, ir.Slides[start].Title, ir.Slides[start+1].Title, pathBaseNote),
			Path: paths[0],
			Run:  paths,
		})
	}
	start, n := 0, 0
	for i := range ir.Slides {
		if !ir.thinCandidate(i) {
			flush(start, n)
			n = 0
			continue
		}
		if n > 0 && !makeOneIdea(&ir.Slides[i-1], &ir.Slides[i]) {
			flush(start, n)
			n = 0
		}
		if n == 0 {
			start = i
		}
		n++
	}
	flush(start, n)
	return out
}
