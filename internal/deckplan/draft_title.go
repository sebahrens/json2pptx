package deckplan

import (
	"strings"
	"unicode/utf8"
)

// maxHeadPhraseLen is the longest deck title the draft derives from the
// brief's opening clause.
const maxHeadPhraseLen = 80

// headPhraseTail are the words a derived title never ends on.
var headPhraseTail = map[string]bool{
	"a": true, "an": true, "the": true, "of": true, "for": true, "to": true, "in": true, "on": true,
	"at": true, "by": true, "with": true, "and": true, "or": true, "from": true, "into": true,
}

// headPhrase is the opening of a clause that fits max characters, cut at a word
// boundary and never on a joining word: a title that reads whole, without an
// ellipsis, in the brief's own words (go-slide-creator-k6g7p).
func headPhrase(clause string, max int) string {
	s := strings.Join(strings.Fields(clause), " ")
	s = strings.TrimRight(s, " .;:,")
	if utf8.RuneCountInString(s) <= max {
		return sentenceCase(s)
	}
	cut := string([]rune(s)[:max])
	if i := strings.LastIndex(cut, " "); i > 0 {
		cut = cut[:i]
	}
	words := strings.Fields(cut)
	for len(words) > 1 && headPhraseTail[strings.ToLower(words[len(words)-1])] {
		words = words[:len(words)-1]
	}
	return sentenceCase(balanceFactBrackets(strings.TrimRight(strings.Join(words, " "), " .;:,")))
}

// fullTopic is the brief's first clause, uncut.
func fullTopic(brief string) string {
	first := strings.TrimSpace(brief)
	if parts := splitBriefClauses(first); len(parts) > 0 && strings.TrimSpace(parts[0]) != "" {
		first = strings.TrimSpace(parts[0])
	}
	return strings.TrimRight(first, " ,;:")
}
