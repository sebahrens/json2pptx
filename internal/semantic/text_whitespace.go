package semantic

import (
	"strings"
	"unicode"
)

// whitespaceSkipKeys name fields whose text is not prose: markup, source code,
// paths and identifiers keep their spacing exactly as written.
var whitespaceSkipKeys = []string{"svg", "code", "image", "src", "path", "url", "layout", "template", "base_dir", "icon"}

// normalizeSpecText collapses runs of spaces, tabs and no-break spaces in every
// authored string of a decoded spec value to one space and trims each line. A
// doubled space in a subtitle drew as a visible gap between words; newlines
// (paragraph breaks) and a single no-break space (a deliberate "10 %") stay.
func normalizeSpecText(v any, key string) any {
	switch t := v.(type) {
	case string:
		for _, skip := range whitespaceSkipKeys {
			if strings.Contains(strings.ToLower(key), skip) {
				return t
			}
		}
		return collapseHorizontalSpace(t)
	case []any:
		for i := range t {
			t[i] = normalizeSpecText(t[i], key)
		}
		return t
	case map[string]any:
		for k, val := range t {
			t[k] = normalizeSpecText(val, k)
		}
		return t
	}
	return v
}

func isHorizontalSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == ' ' || r == ' ' || r == ' ' || r == ' '
}

// collapseHorizontalSpace is normalizeSpecText for one string.
func collapseHorizontalSpace(s string) string {
	if !strings.ContainsFunc(s, isHorizontalSpace) {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = collapseLine(line, len(lines) > 1)
	}
	return strings.Join(lines, "\n")
}

// collapseLine collapses the runs of one line. A line of a multi-line string
// keeps its leading indent (a nested markdown list), a lone line does not.
func collapseLine(line string, keepIndent bool) string {
	var b strings.Builder
	runes := []rune(line)
	if keepIndent {
		for len(runes) > 0 && (runes[0] == ' ' || runes[0] == '\t') {
			b.WriteRune(runes[0])
			runes = runes[1:]
		}
	}
	for i := 0; i < len(runes); {
		if !isHorizontalSpace(runes[i]) {
			b.WriteRune(runes[i])
			i++
			continue
		}
		j := i
		for j < len(runes) && isHorizontalSpace(runes[j]) {
			j++
		}
		switch {
		case j-i == 1 && runes[i] != '\t':
			b.WriteRune(runes[i])
		default:
			b.WriteRune(' ')
		}
		i = j
	}
	out := b.String()
	if !keepIndent {
		return strings.TrimFunc(out, unicode.IsSpace)
	}
	return strings.TrimRightFunc(out, unicode.IsSpace)
}

// normalizeDeckText applies normalizeSpecText to everything a deck document
// authors as text: the slides, the structure's cover, sections and closing,
// and the meta title, subtitle and author.
func normalizeDeckText(raw *rawDeck) {
	raw.Meta.Title = collapseHorizontalSpace(raw.Meta.Title)
	raw.Meta.Subtitle = collapseHorizontalSpace(raw.Meta.Subtitle)
	raw.Meta.Author = collapseHorizontalSpace(raw.Meta.Author)
	for i := range raw.Slides {
		raw.Slides[i] = normalizeSpecText(raw.Slides[i], "")
	}
	st := raw.Structure
	if st == nil {
		return
	}
	if st.Cover != nil {
		normalizeSpecText(st.Cover, "")
	}
	if st.Closing != nil {
		normalizeSpecText(st.Closing, "")
	}
	for i := range st.Sections {
		st.Sections[i].Title = collapseHorizontalSpace(st.Sections[i].Title)
		for j := range st.Sections[i].Slides {
			st.Sections[i].Slides[j] = normalizeSpecText(st.Sections[i].Slides[j], "")
		}
	}
}
