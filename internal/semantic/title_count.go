package semantic

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// Title count check (go-slide-creator-pm94w).
//
// "Three decisions" over a slide that lists one decision is a contradiction a
// reader sees before any other. The check is deliberately narrow and
// deterministic: a count word or numeral in the title, followed within three
// words by the name of one of the slide's own lists ("decisions", "risks",
// "steps"), must equal that list's length. "One" is not a count here (
// "one common foundation") and a comma ends the search. It makes no claim about meaning
// (a title saying revenue beat plan is the reviewer's to judge), never blocks
// and is not promoted by strict validation.

var titleCountWords = map[string]int{
	"two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7,
	"eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12,
}

// titleCountSkipBefore are words after which a number names something, not a
// count of items ("Phase 2", "Option three", "top 3", "first two").
var titleCountSkipBefore = map[string]bool{
	"phase": true, "step": true, "option": true, "scope": true, "tier": true,
	"stage": true, "wave": true, "sprint": true, "week": true, "day": true,
	"month": true, "year": true, "quarter": true, "level": true, "gate": true,
	"horizon": true, "plan": true, "approach": true, "pillar": true, "scenario": true,
	"case": true, "version": true, "q": true, "fy": true, "h": true, "no": true,
	"top": true, "first": true, "last": true, "next": true, "key": true,
	"main": true, "biggest": true, "largest": true, "leading": true, "any": true,
	"every": true, "each": true, "around": true, "about": true, "over": true,
	"under": true, "nearly": true, "almost": true, "than": true, "roughly": true,
}

// titleCountStopAfter ends the search for the counted noun: "three of the
// risks" counts a subset, not the list.
var titleCountStopAfter = map[string]bool{"of": true, "in": true, "out": true, "per": true, "to": true}

// titleWordStem folds a plural to its singular stem for matching.
func titleWordStem(w string) string {
	w = strings.ToLower(w)
	switch {
	case strings.HasSuffix(w, "ies") && len(w) > 4:
		return w[:len(w)-3] + "y"
	case strings.HasSuffix(w, "ses") && len(w) > 4, strings.HasSuffix(w, "xes") && len(w) > 4:
		return w[:len(w)-2]
	case strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && len(w) > 2:
		return w[:len(w)-1]
	}
	return w
}

func titleCountValue(w string) (int, bool) {
	if n, ok := titleCountWords[strings.ToLower(w)]; ok {
		return n, true
	}
	if len(w) <= 2 {
		if n, err := strconv.Atoi(w); err == nil && n >= 2 {
			return n, true
		}
	}
	return 0, false
}

// sliceLen is the length of a list-valued payload field.
func sliceLen(v any) (int, bool) {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice {
		return 0, false
	}
	return rv.Len(), true
}

// titleCountMismatch finds the first count in title that names one of the
// body's lists and disagrees with its length.
func titleCountMismatch(title string, body map[string]any) (count int, field string, items int, ok bool) {
	words := strings.Fields(title)
	keys := make([]string, 0, len(body))
	for k := range body {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, raw := range words {
		w := strings.Trim(raw, ".,;:!?()\"'“”‘’")
		n, isCount := titleCountValue(w)
		if !isCount {
			continue
		}
		if i > 0 {
			prev := strings.ToLower(strings.Trim(words[i-1], ".,;:!?()\"'“”‘’"))
			if titleCountSkipBefore[prev] || strings.ContainsAny(words[i-1], "$€£") {
				continue
			}
		}
		for j := i + 1; j < len(words) && j <= i+3; j++ {
			next := strings.Trim(words[j], ".,;:!?()\"'“”‘’")
			if titleCountStopAfter[strings.ToLower(next)] || strings.ContainsAny(words[j], "%") {
				break
			}
			clauseEnd := strings.ContainsAny(words[j][len(words[j])-1:], ",;:.—–")
			stem := titleWordStem(next)
			for _, key := range keys {
				val := body[key]
				last := key[strings.LastIndex(key, "_")+1:]
				if titleWordStem(last) != stem {
					continue
				}
				if l, isList := sliceLen(val); isList && l > 0 && l != n {
					return n, key, l, true
				}
			}
			if clauseEnd {
				break // the count belongs to the clause it opens
			}
		}
	}
	return 0, "", 0, false
}

// checkTitleCount emits SEMANTIC_TITLE_COUNT for a title whose count word
// disagrees with the list it names.
func checkTitleCount(path string, slide SlideSpec, s *semDiags) {
	title := strings.TrimSpace(slide.String("title"))
	if title == "" {
		return
	}
	n, field, items, ok := titleCountMismatch(title, slide.Body)
	if !ok {
		return
	}
	s.info(path+".title", string(diagnostics.CodeSemanticTitleCount),
		fmt.Sprintf("the title says %d but the slide's %s lists %d: change the count in the title, or the items", n, field, items),
		map[string]any{"title_count": n, "field": field, "items": items})
}
