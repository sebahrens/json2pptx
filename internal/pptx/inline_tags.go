package pptx

import (
	"strings"
)

// formatState tracks the open nesting depth of each supported inline tag.
// Counting rather than flagging keeps nested and repeated tags
// (<b>a<b>b</b>c</b>) well-behaved.
type formatState struct {
	bold, italic, underline int
	superscript, subscript  int
	// accent is the depth of <accent> (the markup ==phrase== converts to): the
	// run takes the template's accent1 colour (go-slide-creator-f2bzu).
	accent int
}

// AccentScheme is the theme colour an accent run (==phrase==) is written in.
const AccentScheme = "accent1"

// counterFor maps a tag name (with or without a leading "/") to the depth
// counter it controls, or nil when the tag is not one the renderer supports.
func (s *formatState) counterFor(tag string) *int {
	switch strings.TrimPrefix(tag, "/") {
	case "b":
		return &s.bold
	case "i":
		return &s.italic
	case "u":
		return &s.underline
	case "sup":
		return &s.superscript
	case "sub":
		return &s.subscript
	case "accent":
		return &s.accent
	default:
		return nil
	}
}

// SplitInlineTags parses <b>, <i>, <u>, <sup>, <sub> and <accent> inline formatting tags
// in a Run's text and returns multiple Runs with the matching Bold / Italic /
// Underline / Baseline properties.
//
// <sup> and <sub> exist because footnote markers are near-universal in
// consulting decks: without them an author writing "+210bps<sup>1</sup>" got
// the tag printed literally on the slide (go-slide-creator-510u).
// The template Run provides base styling (font size, color, font family, etc.).
// If no tags are found, returns a single-element slice with the original Run.
func SplitInlineTags(base Run) []Run {
	text := base.Text
	if !strings.Contains(text, "<") {
		return []Run{base}
	}

	b := &runBuilder{base: base}
	if base.Bold {
		b.state.bold = 1
	}
	if base.Italic {
		b.state.italic = 1
	}
	if base.Underline {
		b.state.underline = 1
	}

	pos := 0
	for pos < len(text) {
		tagStart := strings.IndexByte(text[pos:], '<')
		if tagStart == -1 {
			b.emit(text[pos:])
			break
		}
		tagStart += pos

		// Emit text before tag
		if tagStart > pos {
			b.emit(text[pos:tagStart])
		}

		tagEnd := strings.IndexByte(text[tagStart:], '>')
		if tagEnd == -1 {
			b.emit(text[tagStart:])
			break
		}
		tagEnd += tagStart

		// A '<' inside the candidate means the first '<' is a bare
		// less-than, not a tag opener: emit it literally and rescan from the
		// next byte so a real tag after it is not swallowed
		// (go-slide-creator-s1uvj.25).
		if strings.IndexByte(text[tagStart+1:tagEnd], '<') != -1 {
			b.emit("<")
			pos = tagStart + 1
			continue
		}

		tag := strings.ToLower(strings.TrimSpace(text[tagStart+1 : tagEnd]))
		if !b.state.apply(tag) {
			// Unknown tag — preserve as literal text
			b.emit(text[tagStart : tagEnd+1])
		}

		pos = tagEnd + 1
	}

	if len(b.runs) == 0 {
		// All tags, no text content — return empty run
		r := base
		r.Text = ""
		return []Run{r}
	}

	return b.runs
}

// apply opens or closes the tag in the state; false when the tag is unknown.
func (s *formatState) apply(tag string) bool {
	counter := s.counterFor(tag)
	if counter == nil {
		return false
	}
	if strings.HasPrefix(tag, "/") {
		if *counter > 0 {
			*counter--
		}
	} else {
		*counter++
	}
	return true
}

// runBuilder accumulates the runs SplitInlineTags writes.
type runBuilder struct {
	base  Run
	state formatState
	runs  []Run
	// accented[i] says runs[i] is an accent run: Fill is not comparable, so the
	// merge test keeps the flag beside the runs.
	accented []bool
}

func (b *runBuilder) emit(s string) {
	if s == "" {
		return
	}
	state := b.state
	r := b.base
	r.Text = s
	r.Bold = state.bold > 0
	r.Italic = state.italic > 0
	r.Underline = state.underline > 0
	switch {
	case state.superscript > 0:
		r.Baseline = BaselineSuperscript
	case state.subscript > 0:
		r.Baseline = BaselineSubscript
	default:
		r.Baseline = b.base.Baseline
	}

	// Merge with previous run if formatting matches
	accent := state.accent > 0
	if accent {
		r.Color = SchemeFill(AccentScheme)
	}
	if len(b.runs) > 0 {
		last := &b.runs[len(b.runs)-1]
		if last.Bold == r.Bold && last.Italic == r.Italic && last.Underline == r.Underline && last.Baseline == r.Baseline && b.accented[len(b.accented)-1] == accent {
			last.Text += s
			return
		}
	}
	b.runs = append(b.runs, r)
	b.accented = append(b.accented, accent)
}

// ConvertAccentMarkup converts ==phrase== to <accent>phrase</accent>, the span
// SplitInlineTags writes in the template's accent colour
// (go-slide-creator-f2bzu). The delimiters follow the **bold** rules: an opener
// followed by white space or another "=" is literal (a == b, a rule of ====),
// a closer must not follow white space, an empty span is literal, and \== is
// a literal "==". An unmatched opener stays as typed.
func ConvertAccentMarkup(text string) string {
	if !strings.Contains(text, "==") {
		return text
	}
	var buf strings.Builder
	buf.Grow(len(text) + 16)
	for i := 0; i < len(text); {
		if text[i] == '\\' && strings.HasPrefix(text[i+1:], "==") {
			buf.WriteString("==")
			i += 3
			continue
		}
		if !strings.HasPrefix(text[i:], "==") || (i > 0 && text[i-1] == '=') {
			buf.WriteByte(text[i])
			i++
			continue
		}
		open := i + 2
		if open >= len(text) || text[open] == ' ' || text[open] == '\t' || text[open] == '\n' || text[open] == '=' {
			buf.WriteString("==")
			i += 2
			continue
		}
		end := -1
		for j := open; j+1 < len(text); j++ {
			if text[j] == '=' && text[j+1] == '=' && j > open && text[j-1] != ' ' && text[j-1] != '\t' && text[j-1] != '\n' && text[j-1] != '=' && (j+2 >= len(text) || text[j+2] != '=') {
				end = j
				break
			}
		}
		if end < 0 {
			buf.WriteString("==")
			i += 2
			continue
		}
		buf.WriteString("<accent>" + text[open:end] + "</accent>")
		i = end + 2
	}
	return buf.String()
}

// StripAccentMarkup removes the accent span markers (==phrase== or
// <accent>phrase</accent>) from a title that is used as plain text: a footer
// crumb, a running tracker, a notes line.
func StripAccentMarkup(text string) string {
	if !strings.Contains(text, "==") && !strings.Contains(text, "<accent>") {
		return text
	}
	return strings.NewReplacer("<accent>", "", "</accent>", "").Replace(ConvertAccentMarkup(text))
}

// ConvertMarkdownEmphasis converts markdown-style bold (**text**) and italic
// (*text*) to inline HTML tags (<b>text</b>, <i>text</i>) that SplitInlineTags
// already understands.
//
// Supported syntax:
//   - **bold** → <b>bold</b>
//   - *italic* → <i>italic</i>
//   - ***bold-italic*** → <b><i>bold-italic</i></b>
//   - \* → literal asterisk (escape)
//
// Unmatched asterisks are left as-is. The function is safe for text that
// already contains <b>/<i> tags (they pass through unchanged).
func ConvertMarkdownEmphasis(text string) string {
	text = ConvertAccentMarkup(text)
	if !strings.Contains(text, "*") {
		return text
	}

	var buf strings.Builder
	buf.Grow(len(text) + 20) // small extra for tags

	i := 0
	for i < len(text) {
		// Handle escaped asterisks: \* → literal *
		if text[i] == '\\' && i+1 < len(text) && text[i+1] == '*' {
			buf.WriteByte('*')
			i += 2
			continue
		}

		if text[i] != '*' {
			buf.WriteByte(text[i])
			i++
			continue
		}

		// Count consecutive asterisks at position i
		totalStars := 0
		for i+totalStars < len(text) && text[i+totalStars] == '*' {
			totalStars++
		}

		// Clamp to 3 — more than *** treated as literal extra stars + bold-italic
		stars := totalStars
		if stars > 3 {
			stars = 3
		}

		// Look for matching closing delimiter. An opener followed by white
		// space is a literal star (a footnote mark), never emphasis.
		closeStart := -1
		if next := i + totalStars; next < len(text) && text[next] != ' ' && text[next] != '\t' && text[next] != '\n' {
			closeStart = findMatchingClose(text, next, stars)
		}
		if closeStart < 0 {
			// No match — emit all stars as literal text
			for k := 0; k < totalStars; k++ {
				buf.WriteByte('*')
			}
			i += totalStars
			continue
		}

		// Emit excess stars as literal before the tag
		for k := 0; k < totalStars-stars; k++ {
			buf.WriteByte('*')
		}

		inner := text[i+totalStars : closeStart]
		// Don't match empty spans like ** ** or * *
		if len(strings.TrimSpace(inner)) == 0 {
			for k := 0; k < totalStars; k++ {
				buf.WriteByte('*')
			}
			i += totalStars
			continue
		}

		switch stars {
		case 1:
			buf.WriteString("<i>")
			buf.WriteString(inner)
			buf.WriteString("</i>")
		case 2:
			buf.WriteString("<b>")
			buf.WriteString(inner)
			buf.WriteString("</b>")
		case 3:
			buf.WriteString("<b><i>")
			buf.WriteString(inner)
			buf.WriteString("</i></b>")
		}

		i = closeStart + stars
	}

	return buf.String()
}

// findMatchingClose finds the position of the matching closing asterisk
// sequence of length n, starting the search at pos. Returns -1 if not found.
// A closing delimiter must not be preceded by whitespace (standard markdown
// rule: right-flanking).
func findMatchingClose(text string, pos, n int) int {
	for j := pos; j <= len(text)-n; j++ {
		// Skip escaped asterisks
		if text[j] == '\\' && j+1 < len(text) && text[j+1] == '*' {
			j++ // skip the escaped char
			continue
		}
		if text[j] != '*' {
			continue
		}

		// Count consecutive asterisks
		count := 0
		for j+count < len(text) && text[j+count] == '*' {
			count++
		}

		// A bold close may be followed by a footnote star: "**X***" is a bold
		// X and a literal "*", the closer being the first two stars of the run.
		if count == n || (n == 2 && count == 3) {
			// Right-flanking check: character before closing delimiter must not
			// be whitespace (and must exist — j > pos guarantees content).
			if j > pos && text[j-1] != ' ' && text[j-1] != '\t' {
				return j
			}
		}

		// Skip past this asterisk run to avoid re-matching
		j += count - 1
	}
	return -1
}

// SplitEmphasis separates markdown emphasis from a text's words: plain is the
// text with its **bold** and *italic* markers removed, markup is the same text
// with the emphasis as <b>/<i> tags for SplitInlineTags, and markup is empty
// when the text carries no emphasis. A footnote star ("**X***") keeps its
// star in both.
func SplitEmphasis(text string) (plain, markup string) {
	if !strings.Contains(text, "*") && !strings.Contains(text, "==") {
		return text, ""
	}
	converted := ConvertMarkdownEmphasis(text)
	if converted == text {
		return text, ""
	}
	return strings.NewReplacer("<b>", "", "</b>", "", "<i>", "", "</i>", "", "<accent>", "", "</accent>", "").Replace(converted), converted
}
