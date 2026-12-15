package patterns

import (
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/tokens"
)

// The side panel of a takeaway set beside the exhibit is a "what it means"
// panel, not a tall box with a sentence in it: the lead sentence at the lead
// size, then up to TakeawayBesideMaxSupport short support points when the
// takeaway has several lines or sentences. It takes the height its text needs
// (go-slide-creator-gh5tj). No schema field carries the points: a multi-line
// takeaway, or one of several sentences, is the whole interface.
const (
	// TakeawayBesideLeadPt and TakeawayBesideLeadSmallPt are the lead
	// sentence's sizes: the lead step of the type scale, and the subhead step a
	// lead that would run past TakeawayBesideLeadMaxLines steps down to.
	TakeawayBesideLeadPt      = tokens.TypeScaleLeadPt
	TakeawayBesideLeadSmallPt = tokens.TypeScaleSubheadPt
	// TakeawayBesideLeadMaxLines is the longest lead at the lead size.
	TakeawayBesideLeadMaxLines = 6
	// TakeawayBesideSupportPt is the size of the support points.
	TakeawayBesideSupportPt = tokens.TypeScaleBodyPt
	// TakeawayBesideMaxSupport is the most support points under the lead.
	TakeawayBesideMaxSupport = 3
	// TakeawayBesidePadPt is the air between the panel's edges and its text.
	TakeawayBesidePadPt = 10.0
	// TakeawayBesideIndentPt is the hanging indent of a support point.
	TakeawayBesideIndentPt = 10.0
	// TakeawayBesideLeadGapPt and TakeawayBesidePointGapPt are the space after
	// the lead and between support points.
	TakeawayBesideLeadGapPt  = 8.0
	TakeawayBesidePointGapPt = 4.0
)

// sentenceBreak finds a sentence end: terminal punctuation, a space, and the
// start of a new sentence (a capital or a digit).
var sentenceBreak = regexp.MustCompile(`([.!?])\s+([A-Z0-9])`)

// takeawayLines is the takeaway's non-empty lines without list markers.
func takeawayLines(text string) []string {
	var parts []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-*• "))
		if line != "" {
			parts = append(parts, line)
		}
	}
	return parts
}

// SplitBesideTakeaway splits a takeaway into its lead sentence and up to
// TakeawayBesideMaxSupport support points. Lines (newlines) are the points
// when there are several; a single line of several sentences is split at its
// sentence ends. Anything past the last point is kept in it, so no text is
// dropped. A one-sentence takeaway is a lead with no points.
func SplitBesideTakeaway(text string) (lead string, support []string) {
	parts := takeawayLines(text)
	if len(parts) == 1 {
		parts = splitSentences(parts[0])
	}
	if len(parts) == 0 {
		return "", nil
	}
	if len(parts) > 1+TakeawayBesideMaxSupport {
		tail := strings.Join(parts[TakeawayBesideMaxSupport:], " ")
		parts = append(append([]string{}, parts[:TakeawayBesideMaxSupport]...), tail)
	}
	if len(parts) == 1 {
		return parts[0], nil
	}
	return parts[0], parts[1:]
}

// noSentenceEnd are words whose period does not end a sentence: titles, "e.g.",
// "vs.", "no." and the like. A single letter or number ("b." "1." "J.") is an
// enumerator or an initial and is handled by abbreviatedBefore.
var noSentenceEnd = map[string]bool{
	"e.g": true, "i.e": true, "vs": true, "no": true, "nos": true, "fig": true, "figs": true,
	"dr": true, "mr": true, "mrs": true, "ms": true, "prof": true, "inc": true, "ltd": true,
	"st": true, "cf": true, "approx": true, "vol": true, "pp": true, "al": true,
}

// abbreviatedBefore reports whether the period at s[dot] closes an enumerator,
// an initial or an abbreviation rather than a sentence: the word before it is
// one letter, a one- or two-digit number that opens the sentence ("1." is an
// enumerator, "in 2024." is not), or a known abbreviation. from is where the
// current sentence started.
func abbreviatedBefore(s string, dot, from int) bool {
	start := dot
	for start > 0 && s[start-1] != ' ' && s[start-1] != '\t' && s[start-1] != '(' {
		start--
	}
	word := strings.ToLower(strings.Trim(s[start:dot], "()\"'“”‘’"))
	if word == "" {
		return false
	}
	if noSentenceEnd[word] {
		return true
	}
	if strings.Contains(word, ".") {
		return true
	}
	if len([]rune(word)) == 1 {
		return true
	}
	if len(word) > 2 || start != from {
		return false
	}
	for _, r := range word {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func splitSentences(s string) []string {
	var out []string
	last := 0
	for _, m := range sentenceBreak.FindAllStringSubmatchIndex(s, -1) {
		if s[m[2]:m[3]] == "." && abbreviatedBefore(s, m[2], last) {
			continue
		}
		out = append(out, strings.TrimSpace(s[last:m[3]]))
		last = m[4]
	}
	return append(out, strings.TrimSpace(s[last:]))
}

// FlattenTakeaway is the takeaway as one line of text: the form the band
// under the content draws, and the form a side panel that does not fit falls
// back to.
func FlattenTakeaway(text string) string {
	if !strings.Contains(text, "\n") {
		return text
	}
	return strings.Join(takeawayLines(text), " ")
}
