package patterns

import (
	"fmt"
	"strings"
)

// textField is one named text field of a list item for checkTextFields.
type textField struct {
	Field    string
	Text     string
	Max      int
	Required bool
}

// checkTextFields checks the text fields of item i of the list at listPath
// (paths read "<listPath>[i].<field>"). A required field is checked with
// textRequiredTrimmed, an optional one only for length.
func checkTextFields(errs *[]error, name, listPath string, i int, fields []textField) {
	for _, f := range fields {
		rule := textOptional
		if f.Required {
			rule = textRequiredTrimmed
		}
		checkText(errs, name, fmt.Sprintf("%s[%d].%s", listPath, i, f.Field), f.Text, f.Max, rule)
	}
}

// Field-validation helpers (go-slide-creator-mqez3). Each appends exactly the
// error the hand-written idiom it replaces appended, built by the same
// constructor, so messages, paths and fixes are unchanged.

// textRule says whether a text field must be present.
type textRule int

const (
	// textOptional: an empty field is fine; only its length is checked.
	textOptional textRule = iota
	// textRequired: s == "" is a required error.
	textRequired
	// textRequiredTrimmed: strings.TrimSpace(s) == "" is a required error
	// (whitespace alone does not count as content).
	textRequiredTrimmed
)

// checkText appends a required error (per rule) or, for a present field, a
// max-length error when s holds more than maxLen characters.
func checkText(errs *[]error, name, path, s string, maxLen int, rule textRule) {
	switch {
	case rule == textRequired && s == "", rule == textRequiredTrimmed && strings.TrimSpace(s) == "":
		*errs = append(*errs, errRequired(name, path))
	case runeLen(s) > maxLen:
		*errs = append(*errs, errMaxLength(name, path, maxLen, runeLen(s)))
	}
}

// checkMinItems appends a min_items error when n < minCount.
func checkMinItems(errs *[]error, name, path string, minCount, n int, hint string) {
	if n < minCount {
		*errs = append(*errs, errMinItems(name, path, minCount, n, hint))
	}
}

// checkMaxItems appends a max_items error when n > maxCount.
func checkMaxItems(errs *[]error, name, path string, maxCount, n int, hint string) {
	if n > maxCount {
		*errs = append(*errs, errMaxItems(name, path, maxCount, n, hint))
	}
}

// checkItemRange checks n against [minCount, maxCount]; each bound carries
// its own hint.
func checkItemRange(errs *[]error, name, path string, n, minCount, maxCount int, minHint, maxHint string) {
	checkMinItems(errs, name, path, minCount, n, minHint)
	checkMaxItems(errs, name, path, maxCount, n, maxHint)
}

// checkRange appends an out_of_range error when val lies outside [lo, hi].
func checkRange(errs *[]error, name, path string, val, lo, hi int) {
	if val < lo || val > hi {
		*errs = append(*errs, errOutOfRange(name, path, lo, hi, val))
	}
}

// checkNonZeroRange checks an optional numeric override: zero means unset and
// passes; any other value must lie in [lo, hi]. The error reports whole
// numbers, as errOutOfRange does.
func checkNonZeroRange[T ~int | ~float64](errs *[]error, name, path string, val, lo, hi T) {
	if val != 0 && (val < lo || val > hi) {
		*errs = append(*errs, errOutOfRange(name, path, int(lo), int(hi), int(val)))
	}
}
