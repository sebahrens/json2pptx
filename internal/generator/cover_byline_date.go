package generator

import (
	"regexp"
	"strings"
)

// A date the layout already prints (go-slide-creator-4gpoz). A designer cover
// often bakes the date of the meeting into its artwork as plain text ("March
// 2026" under the logo). A byline that states the same date shows it twice.
// The byline is matched against the layout's static texts by date, not by whole
// line, because the byline is "Jane Doe | 15 March 2026" and the layout says
// "March 2026".

const bylineMonthWords = `jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?`

var (
	// "15 March 2026", "March 15, 2026", "Mar 2026", "15th of" is not matched.
	bylineTextDateRE = regexp.MustCompile(`(?i)\b(?:\d{1,2}(?:st|nd|rd|th)?\s+)?(` + bylineMonthWords + `)\.?,?\s+(?:\d{1,2}(?:st|nd|rd|th)?,?\s+)?(\d{4})\b`)
	// "2026-03-15", "15/03/2026", "15.03.2026".
	bylineNumDateRE   = regexp.MustCompile(`\b(?:\d{4}-\d{2}-\d{2}|\d{1,2}[./]\d{1,2}[./]\d{2,4})\b`)
	bylineSeparatorRE = regexp.MustCompile(`\s*[|·•—–;,/]\s*(?:[|·•—–;,/]\s*)+`)
)

// bylineDate is one date found in a text: its span and a key two spellings of
// the same date share (month and year; a numeric date as written).
type bylineDate struct {
	start, end int
	key        string
}

// datesIn finds the dates written in text.
func datesIn(text string) []bylineDate {
	var out []bylineDate
	for _, m := range bylineTextDateRE.FindAllStringSubmatchIndex(text, -1) {
		month := strings.ToLower(text[m[2]:m[3]])[:3]
		out = append(out, bylineDate{start: m[0], end: m[1], key: month + " " + text[m[4]:m[5]]})
	}
	for _, m := range bylineNumDateRE.FindAllStringIndex(text, -1) {
		out = append(out, bylineDate{start: m[0], end: m[1], key: text[m[0]:m[1]]})
	}
	return out
}

// bylineWithoutLayoutDate removes from the byline every date the layout already
// prints and returns the rest, with the dates removed (nil when none). The
// remainder has its separators tidied ("Jane Doe |" becomes "Jane Doe").
func (ctx *singlePassContext) bylineWithoutLayoutDate(layoutID, byline string) (rest string, removed []string) {
	statics := ctx.layoutStaticTexts(layoutID)
	// A date joined with no-break spaces is the same date.
	byline = strings.ReplaceAll(byline, " ", " ")
	if len(statics) == 0 {
		return byline, nil
	}
	printed := map[string]bool{}
	for text := range statics {
		for _, d := range datesIn(text) {
			printed[d.key] = true
		}
	}
	if len(printed) == 0 {
		return byline, nil
	}
	rest = byline
	// Cut from the end so earlier offsets stay valid.
	found := datesIn(byline)
	for i := len(found) - 1; i >= 0; i-- {
		d := found[i]
		if !printed[d.key] {
			continue
		}
		removed = append([]string{byline[d.start:d.end]}, removed...)
		rest = rest[:d.start] + rest[d.end:]
	}
	if len(removed) == 0 {
		return byline, nil
	}
	rest = bylineSeparatorRE.ReplaceAllStringFunc(rest, func(s string) string {
		return " " + string([]rune(strings.TrimSpace(s))[:1]) + " "
	})
	rest = strings.Join(strings.Fields(rest), " ")
	rest = strings.Trim(rest, " |·•—–;,/-")
	return rest, removed
}
