package fitfindings

import (
	"regexp"
	"strings"
)

var headingNumberWord = regexp.MustCompile(`^[+−-]?[$€£]?[0-9]+(?:[.,][0-9]+)*$`)
var headingUnits = map[string]bool{"%": true, "percent": true, "pts": true, "points": true, "pp": true, "eur": true, "usd": true, "gbp": true, "million": true, "billion": true, "m": true, "bn": true, "weeks": true, "days": true, "hours": true, "months": true, "years": true, "kg": true, "km": true, "mw": true, "gw": true}

const (
	headingOrphanReasonWord = "A heading ends with one word on its final line"
	headingOrphanReasonUnit = "A heading line break separates a number from its unit"
)

// headingWidthPt is the rendered width of text at the paragraph's size, with
// the title's own letter spacing (spc) added per character: a tracked title
// (modern's 3pt) wraps earlier than the bare glyph widths say.
func headingWidthPt(m *GeomMeasurer, text string, p GeomParagraph) float64 {
	return m.WidthPt(text, p.SizePt, p.Bold) + p.TrackingPt*float64(len([]rune(text)))
}

func headingWords(part string) []string {
	return strings.FieldsFunc(part, func(r rune) bool { return r == ' ' || r == '\t' || r == '\r' })
}

// headingLines wraps each paragraph of p greedily at width, as lists of words.
func headingLines(m *GeomMeasurer, p GeomParagraph, width float64) [][]string {
	var lines [][]string
	for _, part := range strings.Split(p.Text, "\n") {
		var line []string
		for _, word := range headingWords(part) {
			trial := append(append([]string(nil), line...), word)
			if len(line) > 0 && headingWidthPt(m, strings.Join(trial, " "), p) > width {
				lines = append(lines, line)
				line = nil
			}
			line = append(line, word)
		}
		if len(line) > 0 {
			lines = append(lines, line)
		}
	}
	return lines
}

// headingBreakJoin returns the reason a wrapped heading reads badly and the
// index (into the flattened words) of the word that should be joined to the
// one before it, or "" and -1 when the wrap is fine.
func headingBreakJoin(lines [][]string) (string, int) {
	if len(lines) < 2 {
		return "", -1
	}
	index := 0
	for i := 1; i < len(lines); i++ {
		previous, next := lines[i-1], lines[i]
		index += len(previous)
		if headingNumberWord.MatchString(previous[len(previous)-1]) && headingUnits[strings.ToLower(strings.Trim(next[0], ".,:;()"))] {
			return headingOrphanReasonUnit, index
		}
	}
	if len(strings.Fields(strings.Join(lines[len(lines)-1], " "))) == 1 {
		return headingOrphanReasonWord, index
	}
	return "", -1
}

func HeadingOrphanReason(m *GeomMeasurer, p GeomParagraph, width float64) string {
	if m == nil || m.Family == nil || width <= 0 || p.Text == "" {
		return ""
	}
	reason, _ := headingBreakJoin(headingLines(m, p, width))
	return reason
}

// HeadingOrphanSuggestion is the heading with a non-breaking space where the
// wrap went wrong (between the last two words, or between a number and its
// unit), so an agent can set it as the title in one step. It is "" for a
// multi-paragraph heading and when the join would not repair the wrap.
func HeadingOrphanSuggestion(m *GeomMeasurer, p GeomParagraph, width float64) string {
	if m == nil || m.Family == nil || width <= 0 || p.Text == "" || strings.ContainsRune(p.Text, '\n') {
		return ""
	}
	_, at := headingBreakJoin(headingLines(m, p, width))
	words := headingWords(p.Text)
	if at < 1 || at >= len(words) {
		return ""
	}
	var b strings.Builder
	for i, w := range words {
		if i == at {
			b.WriteString(" ")
		} else if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(w)
	}
	fixed := p
	fixed.Text = b.String()
	if HeadingOrphanReason(m, fixed, width) != "" {
		return ""
	}
	return fixed.Text
}
