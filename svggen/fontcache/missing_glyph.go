package fontcache

import (
	"strings"
	"unicode"

	"github.com/tdewolff/canvas"
)

// Missing-glyph advance estimation, shared by svggen and internal/textfit so
// chart labels, wrap, autofit and fit findings agree (go-slide-creator-lu4x4).
// A face that has no glyph for a character shapes it as .notdef, whose advance
// is about 0.75em regardless of script; the glyph a viewer substitutes is a
// full em for East Asian wide characters and emoji, a little over half an em
// for other scripts.
const (
	MissingGlyphWideEm   = 1.0
	MissingGlyphNarrowEm = 0.6
)

// IsIgnorableForGlyphCheck reports runes that legitimately have no glyph of
// their own: whitespace, controls, joiners and variation selectors.
func IsIgnorableForGlyphCheck(r rune) bool {
	if unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Mn, r) {
		return true
	}
	return r >= 0xFE00 && r <= 0xFE0F // variation selectors
}

// IsWideRune reports East Asian wide/fullwidth characters and emoji.
func IsWideRune(r rune) bool {
	switch {
	case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo):
		return true
	case r >= 0x3000 && r <= 0x303F, // CJK symbols and punctuation
		r >= 0xFF00 && r <= 0xFFEF,   // halfwidth and fullwidth forms
		r >= 0x1F000 && r <= 0x1FAFF, // emoji, pictographs, symbols
		r >= 0x2600 && r <= 0x27BF:   // misc symbols and dingbats
		return true
	}
	return false
}

// MissingGlyphRunes returns the runes of text the face has no glyph for.
func MissingGlyphRunes(face *canvas.FontFace, text string) []rune {
	if face == nil || face.Font == nil || face.Font.SFNT == nil {
		return nil
	}
	var missing []rune
	for _, r := range text {
		if r < 0x80 || IsIgnorableForGlyphCheck(r) {
			continue // the embedded faces always cover ASCII
		}
		if face.Font.GlyphIndex(r) == 0 {
			missing = append(missing, r)
		}
	}
	return missing
}

// SplitMissingGlyphs removes the runes the face lacks from text and returns
// the remainder together with the estimated advance of the removed runes in
// ems. ok is false when the face covers all of text.
func SplitMissingGlyphs(face *canvas.FontFace, text string) (kept string, missingEm float64, ok bool) {
	missing := MissingGlyphRunes(face, text)
	if len(missing) == 0 {
		return text, 0, false
	}
	set := make(map[rune]bool, len(missing))
	for _, r := range missing {
		set[r] = true
	}
	var b strings.Builder
	for _, r := range text {
		switch {
		case !set[r]:
			b.WriteRune(r)
		case IsWideRune(r):
			missingEm += MissingGlyphWideEm
		default:
			missingEm += MissingGlyphNarrowEm
		}
	}
	return b.String(), missingEm, true
}
