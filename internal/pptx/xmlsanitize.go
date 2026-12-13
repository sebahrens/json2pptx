package pptx

// IsIllegalXMLChar reports whether r is illegal in XML 1.0 document content and
// therefore must be stripped before it is written into a raw OOXML fragment.
//
// The legal character set per the XML 1.0 spec is:
//
//	#x9 | #xA | #xD | [#x20-#xD7FF] | [#xE000-#xFFFD] | [#x10000-#x10FFFF]
//
// Everything else is illegal. The cases that legal JSON string input can
// realistically carry are the C0 control characters (U+0000-U+0008, U+000B,
// U+000C, U+000E-U+001F) and the noncharacters U+FFFE/U+FFFF; left unstripped
// they make Office reject the generated file as non-well-formed (repair dialog
// or open failure). Tab, newline, and carriage return remain legal.
//
// Centralizing this predicate keeps every raw-OOXML escaper (a:t text, table
// cell text, attribute values, notes) consistent.
func IsIllegalXMLChar(r rune) bool {
	switch {
	case r == '\t' || r == '\n' || r == '\r':
		return false
	case r >= 0x20 && r <= 0xD7FF:
		return false
	case r >= 0xE000 && r <= 0xFFFD:
		return false
	case r >= 0x10000 && r <= 0x10FFFF:
		return false
	default:
		return true
	}
}

// softBreakChar is U+000B (vertical tab), the soft line break PowerPoint and
// Word put on the clipboard. It is illegal in XML 1.0, but it means "line
// break", not "nothing": the raw-fragment escapers write it as a space so two
// words are never joined, and SanitizeAuthoredText maps it to a newline where
// the text path supports a line break (go-slide-creator-aqweg).
const softBreakChar = '\v'

// SanitizeAuthoredText applies the one rule for authored text before it is
// written to a slide: U+000B becomes a line feed (the callers turn a line feed
// into a break or a paragraph), and every other XML 1.0 illegal character is
// removed without joining the words around it.
func SanitizeAuthoredText(s string) string {
	clean := true
	for _, r := range s {
		if IsIllegalXMLChar(r) {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r == softBreakChar:
			out = append(out, '\n')
		case IsIllegalXMLChar(r):
		default:
			out = append(out, r)
		}
	}
	return string(out)
}
