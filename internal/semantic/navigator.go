package semantic

import (
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// The framework navigator (go-slide-creator-4sud6) is an engine default, not
// something an agent asks for. A pillars, cycle, process or framework slide
// introduces N items; when the slides after it are about those items (their
// titles name them) each of them carries a small thumbnail of the framework
// with its own item lit, so a reader keeps their place in the argument.
//
// The rule is deliberately narrow, because a navigator on slides that are not
// really about the framework is clutter:
//   - the framework slide has 3 to 7 items;
//   - a later slide matches an item when the item's label, or a distinctive
//     word of five or more letters in it, appears in the slide's title (or in
//     its heading);
//   - the run stops at the next section divider or the next framework slide;
//   - at least two slides of the run match, or none carries a navigator.
//
// meta.navigator: false is the only opt-out.
const (
	navigatorMinItems   = 3
	navigatorMaxItems   = 7
	navigatorMinMatches = 2
	// navigatorWordMin is the shortest word that can identify an item by itself.
	navigatorWordMin = 5
)

// navigatorStopwords are words too common to name an item on their own.
var navigatorStopwords = map[string]bool{
	"about": true, "after": true, "again": true, "before": true, "between": true,
	"could": true, "every": true, "other": true, "should": true, "their": true,
	"there": true, "these": true, "those": true, "through": true, "under": true,
	"where": true, "which": true, "while": true, "would": true, "across": true,
	"within": true, "without": true, "plans": true, "total": true,
}

// navigatorFrameworkKind reports whether a kind introduces a framework whose
// items later slides may elaborate.
func navigatorFrameworkKind(k SlideKind) bool {
	switch k {
	case KindPillars, KindCycle, KindProcess, KindFramework:
		return true
	}
	return false
}

// navigatorBlockedKind reports whether a slide of this kind never carries a
// navigator: covers and dividers have no running chrome, and escape-hatch
// slides are drawn by the author.
func navigatorBlockedKind(k SlideKind) bool {
	switch k {
	case KindTitle, KindSection, KindClosing, KindRawJSON2pptx, KindStencil, KindLayoutPage:
		return true
	}
	return false
}

// navigatorFor is the navigator the slide carries, nil when it has none.
func (ir *DeckIR) navigatorFor(si *SlideIR) *deckinput.NavigatorInput {
	if ir == nil || si == nil || ir.NavigatorOff {
		return nil
	}
	if ir.navigators == nil {
		ir.navigators = planNavigators(ir.Slides, ir.Title)
	}
	return ir.navigators[si.SourceIndex]
}

// planNavigators derives each slide's navigator from the deck's slide list,
// keyed by the slide's SourceIndex.
func planNavigators(slidesIR []SlideIR, deckTitle string) map[int]*deckinput.NavigatorInput {
	plan := map[int]*deckinput.NavigatorInput{}
	type run struct {
		labels  []string
		skip    map[string]bool // words of the framework slide's own title, and the deck's
		matches map[int]int     // slide index in slidesIR -> item index
		order   []int
	}
	var cur *run
	flush := func() {
		if cur != nil && len(cur.order) >= navigatorMinMatches {
			for _, idx := range cur.order {
				plan[slidesIR[idx].SourceIndex] = &deckinput.NavigatorInput{
					Labels:  append([]string(nil), cur.labels...),
					Current: cur.matches[idx],
				}
			}
		}
		cur = nil
	}
	for i := range slidesIR {
		s := &slidesIR[i]
		switch {
		case s.Kind == KindSection || s.Appendix:
			flush()
			continue
		case navigatorFrameworkKind(s.Kind):
			flush()
			labels := slides.NavigatorItems(string(s.Kind), s.Body)
			if len(labels) >= navigatorMinItems && len(labels) <= navigatorMaxItems {
				cur = &run{labels: labels, matches: map[int]int{}, skip: navigatorWordSet(s.Title, deckTitle)}
			}
			continue
		case cur == nil || navigatorBlockedKind(s.Kind):
			continue
		}
		text := s.Title
		if h, ok := s.Body["heading"].(string); ok {
			text += " " + h
		}
		if item := matchNavigatorItem(cur.labels, text, cur.skip); item >= 0 {
			cur.matches[i] = item
			cur.order = append(cur.order, i)
		}
	}
	flush()
	return plan
}

// matchNavigatorItem is the one item the text names, or -1 when it names none
// or more than one. A whole label in the text outranks distinctive words.
//
// A word names an item only when it is distinctive: five letters or more, no
// stopword, in no other label, and not a word of the framework slide's own title
// or the deck's (skip), which name the whole framework, not one part of it. A
// label of three or more full words ("Global finance services") is not named by
// one of them: it needs two.
func matchNavigatorItem(labels []string, text string, skip map[string]bool) int {
	words := navigatorTokens(text)
	if len(words) == 0 {
		return -1
	}
	joined := " " + strings.Join(words, " ") + " "
	best, bestScore, tied := -1, 0, false
	for i, label := range labels {
		score := 0
		toks := navigatorTokens(label)
		if letters(toks) >= 4 && strings.Contains(joined, " "+strings.Join(toks, " ")+" ") {
			score = 3
		} else {
			hits := 0
			for _, d := range navigatorDistinctive(labels, i, skip) {
				for _, w := range words {
					if navigatorWordsAgree(d, w) {
						hits++
						break
					}
				}
			}
			need := 1
			if navigatorFullWords(toks) >= 3 {
				need = 2
			}
			if hits >= need {
				score = 1 + min(hits, 1)
			}
		}
		switch {
		case score == 0:
		case score > bestScore:
			best, bestScore, tied = i, score, false
		case score == bestScore:
			tied = true
		}
	}
	if tied {
		return -1
	}
	return best
}

// navigatorFullWords counts the words of four letters or more.
func navigatorFullWords(toks []string) int {
	n := 0
	for _, t := range toks {
		if len([]rune(t)) >= 4 {
			n++
		}
	}
	return n
}

// navigatorWordSet is the set of words of the texts.
func navigatorWordSet(texts ...string) map[string]bool {
	set := map[string]bool{}
	for _, t := range texts {
		for _, w := range navigatorTokens(t) {
			set[w] = true
		}
	}
	return set
}

// navigatorDistinctive are the words of labels[i] that identify it alone.
func navigatorDistinctive(labels []string, i int, skip map[string]bool) []string {
	var out []string
	for _, w := range navigatorTokens(labels[i]) {
		if len([]rune(w)) < navigatorWordMin || navigatorStopwords[w] || skip[w] {
			continue
		}
		shared := false
		for j, other := range labels {
			if j == i {
				continue
			}
			for _, o := range navigatorTokens(other) {
				if navigatorWordsAgree(w, o) {
					shared = true
				}
			}
		}
		if !shared {
			out = append(out, w)
		}
	}
	return out
}

// navigatorWordsAgree reports whether two lower-case words are the same word,
// allowing an ending ("measure", "measurement"; "trust", "trusted"). Both must
// be long enough for the shared stem to mean something.
func navigatorWordsAgree(a, b string) bool {
	if a == b {
		return true
	}
	if len([]rune(a)) < navigatorWordMin || len([]rune(b)) < navigatorWordMin {
		return false
	}
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

// navigatorTokens splits text into lower-case words.
func navigatorTokens(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// letters is the total letter count of the words.
func letters(words []string) int {
	n := 0
	for _, w := range words {
		n += len([]rune(w))
	}
	return n
}
