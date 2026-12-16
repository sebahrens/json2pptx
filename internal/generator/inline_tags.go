package generator

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// TextRun represents a segment of text with optional formatting.
type TextRun struct {
	Text      string // The text content
	Bold      bool   // Whether this run should be bold
	Italic    bool   // Whether this run should be italic
	Underline bool   // Whether this run should be underlined
	// Baseline is the OOXML baseline shift in thousandths of a percent:
	// pptx.BaselineSuperscript for <sup>, pptx.BaselineSubscript for <sub>,
	// 0 for a normal run.
	Baseline int
	// Accent is set for an <accent> span (==phrase== in the DeckSpec): the run
	// is written in the template's accent1 colour (go-slide-creator-f2bzu).
	Accent bool
}

// ParseInlineTags parses HTML-like inline tags in text and returns a slice of
// TextRun with appropriate formatting.
//
// Supported tags:
//   - <b>...</b> for bold
//   - <i>...</i> for italic
//   - <u>...</u> for underline
//   - <sup>...</sup> / <sub>...</sub> for superscript / subscript (footnote
//     markers are near-universal in consulting decks; without them the tag
//     printed literally on the slide — go-slide-creator-510u)
//   - <accent>...</accent> for a phrase in the theme's accent colour
//   - Nesting is supported: <b><i>bold italic</i></b>
//
// Tags are matched case-insensitively. If no tags are found, returns a single
// TextRun with the original text. Unmatched or unknown tags are preserved as
// literal text. Adjacent runs with identical formatting are merged.
func ParseInlineTags(text string) []TextRun {
	if text == "" {
		return nil
	}

	// Fast path: no tags at all
	if !strings.Contains(text, "<") {
		return []TextRun{{Text: text}}
	}

	var runs []TextRun
	var st tagDepths
	pos := 0

	for pos < len(text) {
		// Find the next '<'
		tagStart := strings.IndexByte(text[pos:], '<')
		if tagStart == -1 {
			// No more tags — emit remaining text
			runs = st.appendRun(runs, text[pos:])
			break
		}
		tagStart += pos

		// Emit text before the tag
		if tagStart > pos {
			runs = st.appendRun(runs, text[pos:tagStart])
		}

		// Find the closing '>'
		tagEnd := strings.IndexByte(text[tagStart:], '>')
		if tagEnd == -1 {
			// No closing '>' — emit rest as literal text
			runs = st.appendRun(runs, text[tagStart:])
			break
		}
		tagEnd += tagStart

		tag := strings.ToLower(strings.TrimSpace(text[tagStart+1 : tagEnd]))
		if !st.apply(tag) {
			// Unknown tag — preserve as literal text
			runs = st.appendRun(runs, text[tagStart:tagEnd+1])
		}

		pos = tagEnd + 1
	}

	if len(runs) == 0 {
		return nil
	}

	return runs
}

// tagDepths is the open nesting depth of each supported inline tag.
type tagDepths struct {
	bold, italic, underline, superscript, subscript, accent int
}

// apply opens or closes tag; false when it is not a supported tag.
func (t *tagDepths) apply(tag string) bool {
	name := strings.TrimPrefix(tag, "/")
	var counter *int
	switch name {
	case "b":
		counter = &t.bold
	case "i":
		counter = &t.italic
	case "u":
		counter = &t.underline
	case "sup":
		counter = &t.superscript
	case "sub":
		counter = &t.subscript
	case "accent":
		counter = &t.accent
	default:
		return false
	}
	if name != tag {
		if *counter > 0 {
			*counter--
		}
	} else {
		*counter++
	}
	return true
}

// appendRun appends text in the formatting the open tags give it.
func (t *tagDepths) appendRun(runs []TextRun, text string) []TextRun {
	return appendMergedRun(runs, text, t.bold > 0, t.italic > 0, t.underline > 0, baselineFor(t.superscript, t.subscript), t.accent > 0)
}

// appendMergedRun appends a TextRun to the slice, merging with the last run if
// formatting matches (to avoid fragmented runs with identical styles).
func appendMergedRun(runs []TextRun, text string, bold, italic, underline bool, baseline int, accent bool) []TextRun {
	if text == "" {
		return runs
	}
	if len(runs) > 0 {
		last := &runs[len(runs)-1]
		if last.Bold == bold && last.Italic == italic && last.Underline == underline && last.Baseline == baseline && last.Accent == accent {
			last.Text += text
			return runs
		}
	}
	return append(runs, TextRun{
		Text:      text,
		Bold:      bold,
		Italic:    italic,
		Underline: underline,
		Baseline:  baseline,
		Accent:    accent,
	})
}

// baselineFor maps open <sup> / <sub> nesting depths to an OOXML baseline shift.
// Superscript wins when both are somehow open.
func baselineFor(superscript, subscript int) int {
	switch {
	case superscript > 0:
		return pptx.BaselineSuperscript
	case subscript > 0:
		return pptx.BaselineSubscript
	default:
		return 0
	}
}
